# التوسيع {#extending}

[كل التوثيق](README.md)

صُمِّم Shieldon ليكون قابلًا للتوسيع عند بضع نقاط معروفة. تتناول هذه الصفحة كتابة مرحلة خاصة بك ووصفها لفحص الترتيب، وطلب الحظر من داخل مرحلة، وإضافة مشغّل لاختبار CAPTCHA، وإضافة إعدادات، واستبدال المخازن وقنوات التنبيه.

## مرحلتك الخاصة {#your-own-stage}

نفِّذ الواجهة `inspection.Stage` (وفيها تابع واحد هو `Inspect`) ومرِّرها إلى `inspection.NewInspectionPipeline` مع المراحل الأخرى. ونفِّذ `inspection.Resettable` أيضًا إن كانت مرحلتك تُحصي لكل زائر، حتى يُعيد حلُّ اختبار CAPTCHA عدَّها من الصفر. امنح أحكامها السبب `enums.ReasonCustomRule` واذكر في التفاصيل القاعدةَ التي طابقت: فتحصل سجلاتك على الاثنين معًا، وتبقى الأسباب المدمجة حكرًا على المراحل المدمجة.

```go
// BlockWpLoginProbes denies requests for WordPress's login page on a site
// that runs no WordPress.
type BlockWpLoginProbes struct{}

func (BlockWpLoginProbes) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	if strings.HasPrefix(visitor.NormalizedPath(), "/wp-login.php") {
		return inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, nil), nil
	}
	return nil, nil
}
```

أرجِع `nil, nil` لتترك القرار للمرحلة التالية، ولا تُرجِع خطأً إلا عند فشل شيء ما (مخزن، أو استعلام، أو سياق منتهٍ): فالخطأ يوقف خط أنابيب الفحص، وتجيب البرمجية الوسيطة (Middleware) بـ 503. وعندما لا تحسم أي مرحلة الأمر، يكون حكم خط الأنابيب هو `inspection.Undecided()`، وإجراؤه السماح: لذا اختبر الحكم بـ `IsAllowed()` أو بـ `Action()` الخاص به، ولا تقارنه أبدًا بحكم من إنشائك. واقرأ المسار بـ `NormalizedPath()` (مفكوك الترميز، مع حلّ `//` و`.` و`..`) حتى لا يتمكن مسار مثل `/x/../wp-login.php` من التسلل.

تظهر المرحلة البسيطة باسم نوعها (`inspection.TypeName`) في [التخطيط](rule-components.md)، ويمكن نقلها وتعطيلها هناك، ولا يحكم عليها فحص الترتيب أبدًا.

### وصف مرحلتك {#describing-your-stage}

لتمنح مرحلتك معرّفًا واسمًا ووصفًا وخيارات، وتحدّد ما تقرره، نفِّذ بدلًا من ذلك `inspection.DescribedStage`: ويجب ألا يقرأ `Describe` المستقبِل (receiver) الخاص به، حتى يمكن وصف المرحلة المعطّلة دون بنائها. والمعرّف هو ما يُشار به إلى المرحلة في الترتيب المخزَّن (حرف لاتيني صغير، تليه حروف صغيرة أو أرقام أو `_` أو `.` أو `-`، بحد أقصى 64 حرفًا)، لذا لا تغيّره بعد إصداره؛ ويحكم [فحص الترتيب](rule-components.md#the-order-check) على المرحلة بحسب نوعها وأحكامها وتكلفتها.

```go
// BlockCountries denies the countries Cloudflare names in CF-IPCountry.
// Trust that header only behind Cloudflare (httpx.ForEdge).
type BlockCountries struct {
	Blocked []string // ISO codes, such as "XX"
}

func (*BlockCountries) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:           "app.countries",
		Name:         "Countries",
		Description:  "Denies requests from the blocked countries, by Cloudflare's CF-IPCountry header.",
		Kind:         enums.StageKindRule,
		Verdicts:     []enums.Action{enums.ActionDeny},
		Cost:         enums.StageCostMemory,
		Settings:     []string{"app.countries."},
		Translations: map[string]inspection.Translation{"zh_TW": {Name: "國家"}},
	}
}

func (s *BlockCountries) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	country, _ := visitor.Header("CF-IPCountry")
	if slices.Contains(s.Blocked, strings.ToUpper(country)) {
		return inspection.Deny(enums.ReasonCustomRule, "country "+country, nil, nil), nil
	}
	return nil, nil
}
```

ما يَعِد به الوصف يُعتمَد عليه فعلًا: يسرد `Verdicts` كل إجراء يمكن أن يُرجِعه `Inspect`، ويَعِد `enums.StageCostMemory` بأن `Inspect` لا يفعل سوى قراءة الطلب دون أي أثر جانبي (لا مخزن، ولا عدّاد، ولا شبكة)، لأن [التشغيل التجريبي (Dry Run)](rule-components.md#try-a-request) يشغّلها حينئذٍ على طلب مُختلَق. ويسرد `Settings` بادئات مفاتيح الإعدادات التي تمثّل خياراتها (أضفها إلى [المخطط الخاص بك](#your-own-settings)). ويتحقق `inspection.NewStageDescription` من صحة الوصف ويُرجِع الخطأ الذي كان سيسببه وصف غير سليم.

### طلب الحظر {#asking-for-a-ban}

يمكن للمرحلة أن تطلب من جدار الحماية حظر الزائر، كما تفعل مصيدة المخترقين (Honeypot) ومسابر الفحص: أرجِع رفضًا مع `inspection.BanRequest`، وصِف المرحلة بـ `Bans: true` حتى يحذّرك فحص الترتيب إذا كانت تعمل قبل مرحلة تسمح بمرور الزوار.

```go
ban, err := inspection.BanFor(3600)
if err != nil {
	log.Fatal(err)
}
ban, err = ban.WaitingFor(3, 600) // the third such request within 600 seconds
if err != nil {
	log.Fatal(err)
}
verdict := inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, &ban)
```

يفرض `inspection.BanForGood()` حظرًا دائمًا. ويخزّن جدار الحماية الحظر عبر `rules.RequestedBans` الذي تمرّره بـ `shieldon.WithRequestedBans`؛ ومع وجود مخزن عدّادات، يُحصي الطلبات التي ينتظرها الحظر. ولا يُحظر العنوان الداخلي أبدًا. ويصدر بالحظر [تنبيه](alerts.md) باسم `stage_ban`؛ أما الحظر الدائم فيُدفع إلى [جدران الحماية الطرفية](edge-firewalls.md).

## اختبار CAPTCHA الخاص بك {#your-own-captcha}

نفِّذ `captcha.Captcha`: يُرجِع `Form(ctx, visitor, options)` الحقول والسكربتات التي توضع داخل نموذج التحدي، مع تهريب كل قيمة، ويُبيّن `Verify(ctx, visitor, input)` ما إذا كانت الحقول المُرسَلة تحلّ الاختبار؛ وأي خطأ يُعدّ إخفاقًا، لا نجاحًا أبدًا. لا تحتفظ بأي حالة بين الاستدعاءين، إذ قد يصل النموذج والإجابة إلى خادمين مختلفين. ومرِّر المشغّل إلى البرمجية الوسيطة بوصفه `Options.Captcha`.

المشغّل الذي يحتاج نموذجه إلى أنماط تنسيق ينفّذ أيضًا `captcha.HasStyles`؛ فتضعها البرمجية الوسيطة في `<head>` الخاص بالصفحة مع قيمة nonce الخاصة بسياسة CSP (راجع [البرمجية الوسيطة](middleware.md#the-pages)). واستخدم `options.TextOr(key, def)` لنصوصه، بمفاتيح تحت بادئة خاصة به، حتى يمكن للصفحة ترجمتها.

## إعداداتك الخاصة {#your-own-settings}

أضف إعداداتك الخاصة إلى المخطط (Schema) لتصبح قابلة للتعديل في وقت التشغيل، ويجري التحقق منها كما يجري مع إعدادات Shieldon:

```go
blocked, err := settings.NewSetting("app.countries.blocked", enums.SettingTypeStrings, settings.Bounds{})
if err != nil {
	log.Fatal(err)
}
schema := settings.DefaultSchema().With(blocked)
```

يأخذ `settings.Bounds` حدًا أدنى وحدًا أقصى للأعداد الصحيحة، أو نمطًا للسلاسل النصية، أو قائمة من الخيارات المسموح بها.

## مخازن وقنوات أخرى {#other-stores-and-channels}

- كل مخزن هو واجهة: `rules.RuleRepository` و`contracts.CounterStore` و`logs.Repository` و`contracts.SettingsRepository` و`edge.StateRepository` و`components.Repository`. نفِّذ أيًّا منها لتحفظ تلك الحالة في مكان آخر؛ وتسرد صفحة [التخزين](storage.md) المخازن المرفقة. ويقبل `cachestore.NewCounterStore` أي `contracts.Cache` (`Get`، و`Set` مع مدة صلاحية TTL، و`Delete`)، وهو عادةً أقل جهدًا من كتابة مخزن عدّادات خاص بك.
- لإضافة قناة تنبيه أخرى، نفِّذ `alerts.Sender` ومرِّرها إلى `alerts.NewChannels` بوصفها `alerts.Channel{Name: "...", Sender: ...}`؛ وللنشر عبر عميل HTTP آخر، نفِّذ `alerts.WebhookPoster`. راجع [التنبيهات](alerts.md#channels).
- تذهب الأحداث (الحزمة `events`) إلى أي `contracts.EventDispatcher`؛ والمرفق منها هو `dispatch.New`. راجع [كيف يعمل](how-it-works.md#events).

## انظر أيضًا {#see-also}

- [كيف يعمل](how-it-works.md): خط أنابيب الفحص الذي تنضم إليه مرحلتك.
- [مكوّنات القواعد](rule-components.md): فحص الترتيب والتشغيل التجريبي.
- [دون البرمجية الوسيطة](without-middleware.md): التصرف بناءً على الحكم بنفسك.
