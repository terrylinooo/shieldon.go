# الإعدادات {#configuration}

[كل التوثيق](README.md)

لا يحتاج Shieldon for Go إلى ملف إعدادات. فكل مرحلة ومخزن وخيار هو وسيط تمرّره إلى دالة إنشاء أو حقل في بنية إعدادات (config struct)، ولذلك يتحقق منه المصرّف. تسرد هذه الصفحة خيارات كل مرحلة وقيمها الافتراضية. ثم تشرح إعدادات وقت التشغيل التي تستطيع صفحة إدارة من إنشائك تغييرها أثناء عمل الموقع، والإجراءات التي تحظر العناوين أو تسمح بها، والصفحات التي تظهر للزائر وترجماتها.

## المراحل {#the-stages}

تأخذ كل مرحلة خياراتها في دالة إنشائها. وتُرجع الدالة `Default...Config()` القيم الافتراضية لمشروع PHP، فتعدّل منها ما تريد حقلًا تلو الآخر. أما المرحلة التي لا تبنيها فلا تكلّف شيئًا.

| المرحلة | دالة الإنشاء | الخيارات والقيم الافتراضية |
|---|---|---|
| قاعدة IP | `checks.NewIPRule(allow, deny, denyAll)` | عناوين ونطاقات CIDR من نوعي IPv4 وIPv6. تتقدّم قائمة السماح على غيرها، ويرفض `denyAll` كل عنوان غير مسموح له. |
| قائمة القواعد | `checks.NewRuleListRule(ruleStore, clk, escalation)` | إذا كانت `escalation` تساوي nil فلا تصعيد أبدًا. أما المؤشر إلى `rules.DefaultEscalation()` فيحظر العميل نهائيًا عند 10 طلبات لا يفصل بين كل طلب وسابقه أكثر من 5 ثوانٍ، والتوقف لمدة 1,800 ثانية يعيد العدّ من الصفر. |
| الزواحف الموثوقة | `checks.NewTrustedBotRule(resolver, counters, clk, cfg)` | `checks.DefaultTrustedBotConfig()`: Google وBing وYahoo وYandex وFacebook وTwitter، مع رفض المنتحلين. الحد 10 استعلامات لكل عميل و100 استعلام إجمالًا في الدقيقة. يُحفظ العملاء المتحقق منهم لمدة ساعة، والمنتحلون لمدة 5 دقائق. |
| مصيدة المخترقين (Honeypot) | `checks.NewHoneypotRule(traps, cfg)` | `checks.DefaultHoneypotConfig()`: حظر لمدة يوم، ولا تُحظر الطلبات القادمة من مواقع أخرى (cross-site). راجع [مصيدة المخترقين](honeypot.md). |
| مسابر الفحص | `checks.NewProbeRule(catalogue, cfg)` | `checks.DefaultProbeConfig()`: حظر لمدة يوم عند المسبار الثالث خلال 10 دقائق، ولا تُحظر الطلبات القادمة من مواقع أخرى. راجع [مسابر الفحص](scanner-probes.md). |
| وكيل المستخدم (User Agent) | `checks.NewUserAgentRule(deny, denyEmpty)` | أجزاء من وكلاء المستخدم المطلوب رفضها، وخيار يحدد هل يُرفض وكيل المستخدم الفارغ. |
| الترويسات | `checks.NewHeaderRule(deny, require)` | قيم `[]checks.HeaderFragments` المطلوب رفضها، وأسماء الترويسات التي يجب أن يحملها كل طلب. |
| DNS العكسي | `checks.NewRDNSRule(resolver, deny, requireHostname, requireForwardMatch)` | النطاقات المطلوب رفضها، وخيار يحدد هل يحتاج العميل إلى اسم مضيف يُحلّ عبر DNS إلى عنوانه نفسه. هذه المرحلة معطّلة في إعدادات PHP الافتراضية. |
| التكرار | `filters.NewFrequencyFilter(counters, clk, cfg)` | تعطّل `filters.DefaultFrequencyConfig()` كل الحدود. اضبط `PerSecond` و`PerMinute` و`PerHour` و`PerDay` (`*int`). يأتي PHP بالقيم 5 و60 و1,000 و5,000. |
| ملف تعريف الارتباط | `filters.NewCookieFilter(counters, clk, cfg)` | `filters.DefaultCookieConfig()`: ملف تعريف الارتباط `ssjd=1`، مع حد 5 طلبات دونه في الساعة. راجع [ملف تعريف الارتباط بـ JavaScript](javascript-cookie.md). |
| المُحيل (Referer) | `filters.NewRefererFilter(counters, clk, cfg)` | `filters.DefaultRefererConfig()`: حد 10 طلبات دون ترويسة `Referer` في الساعة. |
| الجلسات لكل عميل | `filters.NewMultiSessionFilter(counters, cfg)` | `filters.DefaultMultiSessionConfig()`: حد 5 جلسات في الساعة لكل عميل. |
| الزوار المتصلون حاليًا | `filters.NewSessionLimitFilter(counters, cfg)` | `filters.DefaultSessionLimitConfig()`: حد 1,000 زائر، ويُعدّ الزائر متصلًا لمدة 300 ثانية بعد آخر طلب أرسله. |

تحتسب المرشّحات كلها، والزواحف الموثوقة، وحالات الحظر التي لا تقع إلا بعد عدة طلبات، عميلَ IPv6 بالشبكة التي ينتمي إليها. يُضبط ذلك عبر الحقل `IPv6Prefix` في إعدادات كل مرشّح وفي إعدادات الزواحف الموثوقة، وعبر الوسيط الأخير لـ `rules.NewRequestedBans` بالنسبة لحالات الحظر تلك. والقيمة الافتراضية `/64`.

يتلقى جدار الحماية حالات الحظر التي تلي الحكم على هيئة خيارات:

```go
bans, err := rules.NewTemporaryBans(ruleStore, clk, rules.DefaultTemporaryBanSeconds) // an hour
if err != nil {
	log.Fatal(err)
}
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithTemporaryBans(bans),
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)),
)
```

يضيف `WithEvents` موزّعًا للأحداث (dispatcher) ([كيف يعمل](how-it-works.md#events))، ويضيف `WithClock` ساعةً تُستخدم في الاختبارات (`clock.NewFrozenAt`).

## إعدادات وقت التشغيل {#run-time-settings}

تتيح لوحة التحكم في مشروع PHP تعديل جدار الحماية أثناء عمل الموقع: حالات الحظر، وحالات السماح، والحدود، وترتيب المراحل. اللوحة نفسها ميزة خاصة بـ Laravel، لكن ما تستدعيه في الخلفية هو Core، وهذه الوحدة تنقله كله. تحتفظ الحزمة `settings` بما تعدّله صفحة الإعدادات، وتنفّذ الحزمة `actions` ما تفعله أزرار اللوحة. وعلى هذا الأساس تبني صفحات الإدارة أو واجهة سطر الأوامر (CLI) أو الـ API الخاصة بك.

تسرد `settings.DefaultSchema()` كل إعداد تعدّله لوحة PHP (`filters.frequency.per_minute` و`bans.temporary_seconds` و`rules.ip.allow` و`captcha.driver` وحقول مزوّدي الحافة، وغيرها)، ولكل إعداد نوع محدد وحدود مقبولة. وتضيف `With` إعدادات من إنشائك. أما `settings.Resolve` فتضع القيم المخزّنة فوق الإعداد الثابت الخاص بك، ثم تُقرأ النتيجة بدوال قراءة لكل منها نوع محدد:

```go
ctx := context.Background()
var db *sqlstore.Database // your database
store := sqlstore.NewSettingsRepository(db)
schema := settings.DefaultSchema()
static := map[string]any{"filters": map[string]any{"frequency": map[string]any{"per_minute": 60}}}

box, err := settings.NewAESGCMBox([]byte(os.Getenv("SHIELDON_SETTINGS_KEY"))) // 32 bytes
if err != nil {
	log.Fatal(err)
}
update := actions.NewUpdateSettings(store, schema, actions.UpdateSettingsConfig{Static: static, Secrets: box})
current, err := update.Update(ctx, map[string]any{"filters.frequency.per_minute": 30}, nil)
if err != nil {
	log.Fatal(err) // an *settings.InvalidSettingError names the setting
}
perMinute, err := current.NullableInt("filters.frequency.per_minute", nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(*perMinute)
```

- إذا رفض المخطط (Schema) قيمةً ما، تُرجَع `*settings.InvalidSettingError`، ويحمل الحقل `Key` فيها اسم الإعداد المعني، وهي تغلّف `settings.ErrInvalidSetting`.
- لا تُخزَّن بيانات الاعتماد (أسرار مزوّدي الحافة) إلا مختومة عبر `settings.SecretBox`. تختم `settings.NewAESGCMBox` القيم بخوارزمية AES-256-GCM باستخدام مفتاح طوله 32 بايت تحفظه خارج قاعدة البيانات، وتفتح `Settings.Secret` القيمة المختومة. والقيمة المختومة بمفتاح مختلف تُقرأ على أنها `settings.ErrUnreadableSecret`، ولا تُقرأ أبدًا على أنها بيانات عشوائية.
- إذا تشاركت خدمة PHP وخدمة Go جدول الإعدادات، فلن تستطيع أيٌّ منهما فتح بيانات الاعتماد التي ختمتها الأخرى. فـ PHP يختم بأداة التشفير في Laravel، بينما يختم `AESGCMBox` بالبادئة `aesgcm1:` ثم AES-256-GCM. لحل ذلك، امنح الخدمتين `SecretBox` تستطيع كلتاهما فتحه (صندوقًا يستدعي خدمة KMS نفسها مثلًا)، أو أبقِ بيانات الاعتماد في الإعداد الثابت. أما الإعدادات العادية فتتشاركها الخدمتان كما هي.
- تشغّل `UpdateSettingsConfig.Check` فحصك الخاص على الإعدادات قبل تخزينها، ويمكنها رفضها.
- أعِد بناء المراحل من الإعدادات المحسومة كلما تغيّرت، فجدار الحماية نفسه لا يحتفظ بأي إعدادات.

## الإجراءات {#actions}

يتلقى كل إجراء المخازن التي يحتاجها في دالة إنشائه، ويطلق الحدث الخاص به (مرّر موزّعًا بقيمة nil إن لم ترد إطلاق أي حدث)، ويتحقق من صحة مدخلاته (وتغلّف الأخطاء `actions.ErrInvalidArgument`):

| الإجراء | ما يفعله | الحدث |
|---|---|---|
| `NewBanIP(...).Ban(ctx, ip)`، `.BanFor(ctx, ip, seconds)` | يحظر عنوانًا نهائيًا أو لمدة محددة. | `IPBanned` |
| `NewUnbanIP(...).Unban(ctx, ip)` | يرفع الحظر. | `IPUnbanned` |
| `NewAllowIP(...).Allow(ctx, ip)`، `.AllowFor(...)` | يسمح لعنوان بتخطي كل المراحل. | `IPAllowed` |
| `NewRevokeAllow(...).Revoke(ctx, ip)` | يسحب السماح. | `AllowRevoked` |
| `NewResetCounters(...).Reset(ctx, ip)` | يعيد عدّادات العميل إلى الصفر. | `CountersReset` |
| `NewResolveChallenge(...).Resolve(...)` | يتحقق من إجابة اختبار CAPTCHA ويرفع الحظر المؤقت. | `CaptchaPassed` |
| `NewPruneExpired(...).Prune(ctx, &days)` | يحذف القواعد المنتهية والسجلات القديمة. | `ExpiredPruned` |
| `NewUpdateSettings(...).Update(ctx, values, forget)` | يتحقق من صحة الإعدادات ويخزّنها. | `SettingsUpdated` |
| `NewArrangePipeline(...).Arrange(...)` | يخزّن ترتيب المراحل وحالة تفعيلها بعد اجتياز فحص الترتيب. | `SettingsUpdated` |
| `NewKeepOffEdge(...).Keep(ctx, ranges)` | يستثني نطاقات من قوائم الحافة. | `SettingsUpdated` |
| `NewSyncEdge(...).Sync(ctx, dryRun)` | يشغّل المزامنة مع الحافة ويسجّلها. | `EdgeSynced` |

لا يرفع اختبار CAPTCHA الحظر اليدوي أبدًا، ويُدفع الحظر اليدوي إلى [جدران الحماية الطرفية](edge-firewalls.md) سواء كانت له مدة انتهاء أم لا.

## الصفحات والترجمات {#pages-and-translations}

تكتب [البرمجية الوسيطة (Middleware)](middleware.md#the-pages) صفحة الحجب (403، أو 503 في حالة الطابور) وصفحة التحدي عبر `middleware.DefaultRender`، وهي صفحات إنجليزية بسيطة. ولكي تلائم الصفحات مظهر موقعك ولغاته:

- يأخذ `Options.Render` دالة من النوع `middleware.RenderFunc` تكتب الصفحات بقوالبك الخاصة انطلاقًا من `middleware.Page`.
- يُرجع `Options.FormOptions` لكل طلب لغة اختبار CAPTCHA (`Locale`، مثل `zh_TW`)، وقيمة nonce الخاصة بـ CSP للصفحة، ونصوص اختبار CAPTCHA حسب المفتاح (`image.label` و`pow.working` و`slider.hint`، وغيرها). وإذا غاب مفتاح ما، يُستخدم النص الإنجليزي الذي يوفّره المشغّل. وتُمرَّر اللغة وقيمة nonce نفسهما إلى الصفحة.
- تأخذ [التنبيهات](alerts.md#wording) صياغتها من `alerts.ComposerConfig.Messages` أو من `MessagesFunc`.

## انظر أيضًا {#see-also}

- [كيف يعمل](how-it-works.md): ما تقرره كل مرحلة.
- [مكوّنات القواعد](rule-components.md): ترتيب المراحل في وقت التشغيل.
- [التوسيع](extending.md#your-own-settings): إضافة إعدادات من إنشائك.
