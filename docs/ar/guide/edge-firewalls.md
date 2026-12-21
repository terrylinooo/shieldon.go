# جدران الحماية الطرفية {#edge-firewalls}

[كل التوثيق](README.md)

يقرّر Shieldon مَن المحظور، ويستطيع جدار الحماية الطرفي (Cloudflare وAWS WAF وGoogle Cloud Armor وAzure WAF) أن يُسقط هؤلاء العملاء قبل أن يصلوا إلى خادمك. وتتولى الحزمة `edge` دفع حالات الحظر الدائم إلى هناك. ولا حاجة إلى أي SDK سحابي، إذ تتواصل برامج التشغيل مع واجهات REST API الخاصة بالمزوّدين عبر أي `*http.Client`، وتوقّع طلباتها بنفسها: AWS SigV4، وJWT حساب الخدمة لدى Google، وبيانات اعتماد العميل (client credentials) لدى Azure.

- [ما الذي يُدفع](#what-is-pushed)
- [تشغيل المزامنة](#running-the-sync)
- [المزوّدون](#providers)
- [عنوان IP الحقيقي للعميل خلف الحافة](#the-real-client-ip-behind-an-edge)

## ما الذي يُدفع {#what-is-pushed}

- **الحظر الدائم والحظر اليدوي**: يُدفع كل حظر يدوي، سواء أكانت له مدة انتهاء أم لا، وكذلك حالات الحظر المؤقت التي صُعِّدت إلى حظر دائم، وحالات الحظر النهائي التي طلبتها مرحلة ما. أما الحظر الذي تطلبه مرحلة بمدة انتهاء فلا يُدفع.
- **تبقى حالات الحظر المؤقت في التطبيق**. فجدار الحماية يتحدى هؤلاء الزوار، وحلّ اختبار CAPTCHA يرفع الحظر عنهم، وهذا ما لا يستطيعه أبدًا عميل أُسقط عند الحافة.
- **الحظر اليدوي أولًا، ثم الأحدث فالأحدث، حتى حدٍّ أقصى** (`maxEntries` في `NewDesiredBlocklist`)، حتى لا يحلّ الحظر التلقائي أبدًا محلّ حظر يدوي. واحرص على أن يبقى هذا الحد ضمن الحد الذي يسمح به المزوّد.

لا يُدفع أي إدخال يشترك في أي عنوان مع أحد النطاقات المخصصة لأغراض خاصة (النطاقات الخاصة، والاسترجاع (loopback)، والمحلية للرابط (link-local)، وCGNAT، ونطاقات التوثيق، والبث المتعدد، والنطاقات المحجوزة)، أو مع قائمة `neverBlock` التي تمرّرها إلى `edge.NewSafety` (خوادمك وموازِنات الأحمال ومكتبك)، أو مع قائمة السماح لعناوين IP ‏(`allowed`). ولا يُدفع كذلك أي زاحف تحققت منه مرحلة الزواحف الموثوقة، على أن تمرّر `trustedBotRule.IsVerified` وسيطًا ثالثًا إلى `NewSafety`.

## تشغيل المزامنة {#running-the-sync}

تقرأ كل عملية تشغيل قائمةَ المزوّد، وتقارنها بحالات الحظر التي يجب أن تكون فيها، ثم تطبّق الفرق بينهما. وبذلك تخرج من القائمة حالات الحظر المرفوعة والمنتهية، ويصحّح التشغيلُ التالي أثرَ أي عملية فاشلة أو انقطاع في الخدمة أو تعديل يدوي. ويزيل Shieldon كل ما لم يضعه بنفسه، لذا **خصّص لـ Shieldon قائمة مستقلة**، تحجبها قاعدة WAF واحدة. شغّل المزامنة من cron، كل خمس دقائق مثلًا، ولا تشغّلها أبدًا في مسار الطلب:

```go
ctx := context.Background()
var ruleStore rules.RuleRepository // your rule store

safety, err := edge.NewSafety([]string{"198.51.100.10", "2001:db8::10"}, []string{"127.0.0.1"}, nil)
if err != nil {
	log.Fatal(err)
}
desired, err := edge.NewDesiredBlocklist(ruleStore, safety, 5000)
if err != nil {
	log.Fatal(err)
}
providers := edge.FromSettings(edge.NewHTTPSender(nil), map[string]any{
	"cloudflare_api_token":  os.Getenv("SHIELDON_CLOUDFLARE_API_TOKEN"),
	"cloudflare_account_id": os.Getenv("SHIELDON_CLOUDFLARE_ACCOUNT_ID"),
	"cloudflare_list_id":    os.Getenv("SHIELDON_CLOUDFLARE_LIST_ID"),
}, nil, nil)
sync, err := edge.NewSync(desired, providers)
if err != nil {
	log.Fatal(err)
}
dryRun := len(os.Args) > 1 && os.Args[1] == "--dry-run"
for _, result := range sync.Run(ctx, dryRun) {
	fmt.Println(result.Summary())
}
```

- لا يفشل `Run` ككلّ أبدًا: تبيّن نتيجة `edge.SyncResult` الخاصة بكل مزوّد ما الذي تغيّر، وتبيّن سبب الفشل إن حدث، مع حجب بيانات الاعتماد. أما `dryRun` فيحسب الفرق دون أن يغيّر شيئًا.
- لا تشغّل أكثر من مزامنة واحدة في الوقت نفسه لكل قائمة.
- يشغّل `actions.SyncEdge` المزامنة نفسها، ويسجّل كل نتيجة في مخزن حالة الحافة (`sqlstore.NewEdgeStateRepository`)، ويُطلق الحدث `events.EdgeSynced`. ويضيف `actions.KeepOffEdge` نطاقات إلى الإعداد المخزّن `edge.never_block`.

## المزوّدون {#providers}

يبني `edge.FromSettings` برامج التشغيل من إعدادات مسطّحة كما تأتي من متغيرات البيئة. ويُستبعد المزوّد الذي تكون إعداداته كلها فارغة، أما المزوّد الذي ضُبطت إعداداته بصيغة غير صالحة فيُستبعد ويُبلَّغ عنه. خطوات الإعداد والحدود الواردة أدناه خاصة بكل مزوّد، وتجد روابطها في [دليل جدران الحماية الطرفية](https://terrylinooo.github.io/shieldon/3.x/edge-firewalls.html#providers) لمشروع PHP.

### Cloudflare {#cloudflare}

**قائمة IP** واحدة على مستوى الحساب، تستخدمها **قاعدة WAF مخصصة** واحدة في كل منطقة (zone).

1. أنشئ في الحساب قائمة مخصصة من النوع IP، مثل `shieldon_bans`، ولا تستخدمها لأي غرض آخر.
2. أضف إلى المنطقة قاعدة WAF مخصصة بالتعبير `ip.src in $shieldon_bans` والإجراء Block.
3. أنشئ رمز API ‏(API token) بصلاحية واحدة فقط هي **Account Filter Lists Edit** لذلك الحساب.
4. اضبط `cloudflare_api_token` و`cloudflare_account_id` و`cloudflare_list_id`.

تقبل قائمة IP نطاقات IPv4 من /8 إلى /32، ونطاقات IPv6 من /12 إلى /128. ويبلغ الحد الأقصى لعناصر القوائم في جميع القوائم المخصصة مجتمعةً 10,000 في خطط Free وPro وBusiness، و500,000 في خطة Enterprise.

### AWS WAF {#aws-waf}

**مجموعتا IP** ‏(IP sets)، إحداهما `IPV4` والأخرى `IPV6`، تشير إلى كلٍّ منهما قاعدة Block في قائمة web ACL.

1. أنشئ مجموعتي IP في المنطقة (Region) التي توجد فيها قائمة web ACL (ولـ CloudFront استخدم النطاق `CLOUDFRONT` في `us-east-1`)، ولا تستخدمهما لأي غرض آخر.
2. أضف إلى قائمة web ACL قاعدةً بمطابقة «IP set» على كل مجموعة، والإجراء Block.
3. أنشئ للمزامنة هوية IAM لا يُسمح لها إلا بـ `wafv2:GetIPSet` و`wafv2:UpdateIPSet` على معرّفات ARN الخاصة بالمجموعتين.
4. اضبط `aws_access_key_id` و`aws_secret_access_key` و`aws_region`، و`aws_ipv4_set_name` مع `aws_ipv4_set_id`، و`aws_ipv6_set_name` مع `aws_ipv6_set_id`، و`aws_scope` (‏`REGIONAL` وهو الافتراضي، أو `CLOUDFRONT`). وإذا استخدمت بيانات اعتماد مؤقتة فاضبط `aws_session_token` أيضًا.

تتسع كل مجموعة IP لـ 10,000 عنوان، لذا أبقِ الحد الأقصى ضمن 10,000 لكل إصدار من إصدارات IP. وتُرفض مناطق الصين والمناطق المعزولة.

### Google Cloud Armor {#google-cloud-armor}

**مجموعات العناوين** (address groups) في Network Security، واحدة لـ IPv4 وأخرى لـ IPv6، تشير إليها قاعدة رفض واحدة في سياسة أمان عامة للواجهة الخلفية (global backend security policy). وتتطلب هذه المجموعات اشتراك Cloud Armor Enterprise.

1. فعّل Network Security API.
2. أنشئ المجموعات بالأمر `gcloud network-security address-groups create` (مع `--type IPv4` أو `IPv6`، و`--purpose CLOUD_ARMOR`، وقيمة لـ `--capacity`).
3. أضف قاعدة رفض بالتعبير: `evaluateAddressGroup('shieldon-v4', origin.ip) || evaluateAddressGroup('shieldon-v6', origin.ip)`.
4. أنشئ حساب خدمة ومفتاح JSON له، مع دور مخصص لا يتضمن إلا `networksecurity.addressGroups.get` و`networksecurity.addressGroups.update` و`networksecurity.operations.get`.
5. اضبط `google_credentials` (مفتاح JSON نفسه، أو مسار الملف الذي يحتويه)، و`google_ipv4_group` و/أو `google_ipv6_group`، واختياريًا `google_project_id` و`google_location` (‏`global`).

### Azure WAF {#azure-waf}

قواعد مخصصة بشرط `IPMatch` في سياسة WAF لـ **Front Door** أو لـ **Application Gateway**. ويتولى برنامج التشغيل القواعدَ المسماة `ShieldonBans1` و`ShieldonBans2` وهكذا، بالأولويات من 90 فصاعدًا، ويترك كل قاعدة أخرى في السياسة على حالها كما قرأها.

1. أبقِ الأولويات من `azure_first_priority` إلى `azure_first_priority + azure_max_rules - 1` شاغرة في السياسة.
2. سجّل تطبيقًا في Entra ID مع سرّ عميل (client secret)، وامنح كيان الخدمة (service principal) التابع له صلاحيتَي `read` و`write` الخاصتين بنوع السياسة، على السياسة وحدها.
3. اضبط `azure_tenant_id` و`azure_client_id` و`azure_client_secret` و`azure_subscription_id` و`azure_resource_group` و`azure_policy_name` و`azure_policy_type` (‏`front_door` وهو الافتراضي، أو `application_gateway`).

في Front Door يطابق برنامج التشغيل `SocketAddr`، وهو العنوان الذي لا يستطيع العميل تزويره؛ لذا حدّد العميل باستخدام `httpx.ForEdge(enums.TrustedEdgeAzure, ...)` الذي يقرأ `X-Azure-SocketIP`، فتتفق القاعدة وجدار الحماية على العنوان نفسه. أما `IPMatch` في Application Gateway فلا يقبل إلا عناوين IPv4.

## عنوان IP الحقيقي للعميل خلف الحافة {#the-real-client-ip-behind-an-edge}

خلف الحافة، يأتي الاتصال من الحافة نفسها، فيقع كل حظر على عنوان الحافة. لذا ابنِ الزوار باستخدام `httpx.ForEdge` (راجع [البرمجية الوسيطة](middleware.md#behind-a-cdn-or-a-load-balancer)): لا تُقرأ ترويسة الحافة إلا عندما يأتي الاتصال من النطاقات المنشورة للحافة أو من الوكلاء الذين تدرجهم، مع تتبّع `X-Forwarded-For` بدءًا من اليمين.

تأتي النطاقات مضمّنة في الوحدة (module) مع تاريخ نشرها. ولاستخدام نطاقات أحدث، اجلبها من مهمة مجدولة (نطاقات Cloudflare وAWS منشورة؛ ويعطيك `httpx.EdgeSource` عنوان URL، ويقرأ `httpx.ParseEdgeRanges` الاستجابة)، ثم اكتبها باستخدام `httpx.WriteEdgeRanges` في مجلد يقرؤه كل خادم، وحمّلها باستخدام `httpx.LoadEdgeRanges`. أما AWS Application Load Balancer فليست له نطاقات منشورة، لذا أضف شبكاته الفرعية إلى الوكلاء.
