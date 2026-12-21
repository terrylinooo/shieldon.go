# مكوّنات القواعد {#rule-components}

[كل التوثيق](README.md)

تضم لوحة التحكم في مشروع PHP صفحة **مكوّنات القواعد**: فهي ترتّب مراحل الفحص، وتشغّلها وتوقفها، وتحكم على كل ترتيب قبل حفظه، وتبني مكوّنات دون كتابة كود، وتجرّب طلبًا نموذجيًا. لم تُنقل لوحة التحكم إلى نسخة Go، لكن كل ما تعمل به نُقل إليها: في الحزمة `pipeline` (التخطيط، وفحص الترتيب، والتشغيل التجريبي (Dry Run))، وفي الحزمة `components` (المكوّنات). توضّح هذه الصفحة كيف تستخدمها من صفحة إدارة أو أداة سطر أوامر (CLI) أو فحص نشر من إنشائك. أما المراحل نفسها، فراجع [كيف يعمل](how-it-works.md).

## من أين يأتي الترتيب {#where-the-order-comes-from}

يبني كودك المراحل، ويكون ترتيبها الافتراضي هو الترتيب الذي تختاره. ثم يضيف `pipeline.Layout` فوق ذلك ما هو مخزَّن وقت التشغيل، في ثلاثة إعدادات لا تحفظ إلا ما يختلف عن كودك:

- `pipeline.order` (`pipeline.SettingOrder`): الترتيب، ولا يُخزَّن إلا حين يختلف عن الترتيب الافتراضي.
- `pipeline.enabled` و`pipeline.disabled` (`SettingEnabled`، `SettingDisabled`): المراحل التي شُغّلت أو أُوقفت خلافًا لحالتها الافتراضية. أما المرحلة التي لم يُبدَّل وضعها قط فتظل تتبع كودك.

```go
// The stages your code builds, in the order you want by default.
configured := []inspection.Stage{ipRule, ruleList, userAgents, frequency}

entryOf := func(s inspection.Stage, enabled bool) pipeline.Entry {
	name := inspection.TypeName(s)
	source := enums.StageSourceApp
	if pipeline.IsBuiltin(name) {
		source = enums.StageSourceBuiltin
	}
	return pipeline.Entry{Stage: inspection.Describe(s), Source: source, Enabled: enabled, TypeName: name}
}
var entries, builtins []pipeline.Entry
for _, s := range configured {
	entries = append(entries, entryOf(s, true))
}
for _, s := range pipeline.BuiltinStages() {
	builtins = append(builtins, entryOf(s, false))
}
// What your admin page stored over it (pipeline.SettingOrder,
// SettingEnabled and SettingDisabled); the zero Stored is nothing.
layout, err := pipeline.Arrange(entries, builtins, nil, pipeline.Stored{})
if err != nil {
	log.Fatal(err)
}
fmt.Println(layout.IDs())
```

يطبع هذا كل المراحل، وتظهر المراحل التي يستبعدها كودك موقوفة، وتأتي كل منها بعد المرحلة المدمجة التي تسبقها في الترتيب الافتراضي:

```text
[ip rule_list trusted_bots honeypot probes user_agent header rdns frequency cookie referer multi_session session_limit]
```

- إن لم يُخزَّن شيء، تعمل المراحل المُعدّة بترتيبها.
- يُحتفظ بالترتيب المخزَّن. والمرحلة التي أُضيفت بعد تخزينه توضع بعد المرحلة التي تسبقها في الترتيب الافتراضي؛ أما المرحلة التي لم تعد موجودة فتُستبعد ويُدرجها `layout.Unknown()`.
- المرحلة الواردة في `pipeline.disabled` موقوفة، والواردة في `pipeline.enabled` مشغّلة، وأي مرحلة أخرى تكون مشغّلة متى أعدّها كودك.

اقرأ القيم المخزَّنة بدالة الجلب `Strings` في إعداداتك إلى `pipeline.Stored`، ثم ابنِ خط أنابيب الفحص من المراحل المشغّلة:

```go
// Build the pipeline from the stages switched on, in their order.
byID := map[string]inspection.Stage{}
for _, s := range configured {
	byID[inspection.Describe(s).ID] = s
}
var stages []inspection.Stage
for _, entry := range layout.Enabled() {
	if stage, ok := byID[entry.ID()]; ok {
		stages = append(stages, stage)
	}
}
p := inspection.NewInspectionPipeline(stages...)
```

المرحلة المشغّلة التي لم يبنِها كودك (مرحلة مدمجة مستبعدة من `configured`) يجب أن تُبنى هناك أيضًا؛ ويبيّن `entry.TypeName` أيّ مرحلة هي. ويمثّل `layout.Reset()` التخطيط الذي يعطيه كودك وحده، ويمثّل `layout.ToSettings()` الإعدادات التي تخزّن تخطيطًا ما.

## فحص الترتيب {#the-order-check}

تحكم `pipeline.Judge(layout, temporaryBans)` على الترتيب قبل تخزينه. ينبغي رفض الترتيب الذي ينطوي على خطأ؛ أما التحذير فيُعرض ويُسمح بمرور الترتيب. ولا يُحكم إلا على المراحل التي تصف طبيعتها ([`inspection.DescribedStage`](extending.md#describing-your-stage)).

```go
// Move the frequency filter above the IP rule: refused.
order := []string{"frequency", "ip", "rule_list", "user_agent"}
for _, id := range layout.IDs() {
	if !layout.IsEnabled(id) {
		order = append(order, id)
	}
}
next, err := layout.Rearranged(order, []string{"trusted_bots", "honeypot", "probes", "header", "rdns", "cookie", "referer", "multi_session", "session_limit"})
if err != nil {
	log.Fatal(err)
}
for _, finding := range pipeline.Judge(next, true) {
	fmt.Println(finding.Severity(), finding.Problem, finding.Stage, finding.Other)
}
```

```text
error allow_after_filter ip frequency
error allow_after_filter rule_list frequency
warning deny_after_filter user_agent frequency
```

تنطبق بعض القواعد على أي مرحلة، بناءً على ما تصرّح بأنها تفعله:

| النتيجة | النوع | السبب |
|---|---|---|
| `allow_after_filter`، `custom_allow_after_filter`: مرحلة يمكنها السماح تعمل بعد مرشّح | خطأ لمراحل Shieldon الخاصة، وتحذير لمكوّن أو لمرحلة من إنشائك | الزائر الذي تسمح بمروره يُحتسب أولًا، وقد يُواجَه بالتحدي. |
| `deny_after_filter`: مرحلة ترفض أو تتحدى (ليست مرشّحًا ولا يمكنها السماح) تعمل بعد مرشّح | تحذير | يُحتسب الطلب أولًا، وقد يتحداه المرشّح أو يحظره بدلًا منها. |
| `costly_before_cheap`: استعلام DNS لا يمكنه السماح يعمل قبل مرحلة أرخص ترفض | تحذير | الطلب الذي كانت المرحلة الرخيصة سترفضه يكلّف استعلامًا. |
| `nothing_enabled`: كل المراحل موقوفة | تحذير | يُسمح بمرور كل طلب. |

وتحرس قواعد أخرى ما يتوقعه المسؤول من مراحل Shieldon الخاصة، بحسب معرّفاتها:

| النتيجة | النوع | السبب |
|---|---|---|
| `manual_rules_shadowed`: القواعد المخزَّنة (`rule_list`) تعمل بعد مرحلة تحجب (ليست مرشّحًا) غير قاعدة IP | خطأ | يظل من الممكن حجب عنوان مسموح به. |
| `bans_skipped`، `custom_bans_skipped`: مرحلة يمكنها السماح، غير قاعدة IP، تعمل قبل القواعد المخزَّنة | خطأ للزواحف الموثوقة، وتحذير لمكوّن أو لمرحلة من إنشائك | من تسمح بدخوله يتخطى الحظر اليدوي والحظر المؤقت. |
| `allow_list_shadowed`: قاعدة IP (`ip`) تعمل بعد مرحلة تحجب، غير القواعد المخزَّنة | خطأ | لم تعد قائمة السماح الخاصة بها هي الغالبة. |
| `bans_over_allow_list`: القواعد المخزَّنة تعمل قبل قاعدة IP | تحذير | يغلب الحظرُ قائمةَ السماح لعناوين IP. |
| `custom_allow_before_ip`: مكوّن أو مرحلة من إنشائك يمكنها السماح تعمل قبل قاعدة IP | تحذير | من تسمح بدخوله يتخطى قائمة الرفض لعناوين IP. |
| `crawlers_blocked`: مرحلة تحجب (ليست مرشّحًا)، غير قاعدة IP والقواعد المخزَّنة والمراحل التي تطلب الحظر، تعمل قبل الزواحف الموثوقة | تحذير | محرك البحث الحقيقي الذي تطابقه يُحجب قبل التحقق منه. |
| `ban_before_allow`: مرحلة تطلب الحظر (مصيدة المخترقين، مسابر الفحص) تعمل قبل مرحلة يمكنها السماح، غير قاعدة IP والقواعد المخزَّنة | تحذير | كل من كانت تلك المرحلة ستسمح بدخوله، كالزاحف الموثوق، يُحظر بدلًا من ذلك. |
| `session_limit_unguarded`: حد الزوار المتصلين حاليًا يعمل دون أن يسبقه مرشّح التكرار | تحذير | البوت الذي يُسقط ملف تعريف الارتباط الخاص به يحجز مقعدًا مع كل طلب. |
| `stored_rules_off`: القواعد المخزَّنة موقوفة بينما الحظر المؤقت مفعّل | تحذير | يُخزَّن الحظر ولا يتصرف أي شيء بناءً عليه. |

التحذيرات التي تُرخي جدار الحماية (`custom_bans_skipped` و`custom_allow_before_ip` و`stored_rules_off` و`nothing_enabled`) تُرجع `NeedsConfirmation()` على `enums.OrderProblem` الخاص بها: إذ تطلب لوحة تحكم PHP كلمة المرور مجددًا قبل حفظها، وينبغي أن تطلب صفحة الإدارة الخاصة بك تأكيدًا كذلك.

لذا أبقِ [مصيدة المخترقين](honeypot.md) و[مسابر الفحص](scanner-probes.md#hits-that-do-not-ban) بعد قاعدة IP والقواعد المخزَّنة والزواحف الموثوقة، كما هي افتراضيًا.

## حفظ الترتيب {#saving-an-order}

تحكم `actions.NewArrangePipeline(update).Arrange(ctx, layout, order, disabled, temporaryBans)` على الترتيب الجديد وتخزّنه عبر `actions.UpdateSettings` ([الإعدادات](configuration.md#run-time-settings))، وتُرجع التخطيط الساري الآن مع التحذيرات. يُرجع الترتيب الذي ينطوي على خطأ `*pipeline.RefusedError` يسرد كل النتائج؛ أما الترتيب الذي لا يذكر كل مرحلة مرة واحدة بالضبط فيُرجع خطأً يغلّف `pipeline.ErrInvalidArgument`. ويطلق الإجراء الحدث `events.SettingsUpdated`، ليتمكن مستمع (Listener) من إنشائك من إعادة بناء خط أنابيب الفحص.

قد يُخزّن شخصان يحفظان في الوقت نفسه معًا ترتيبًا لم يكن أيٌّ من الفحصين ليسمح به: لذا شغّل `Arrange` تحت قفل من إنشائك (قفل في قاعدة البيانات أو في Redis) حين يمكن لعدة مسؤولين أو خوادم الحفظ في آن واحد.

## مكوّنات تُبنى دون كتابة كود {#components-built-without-code}

المكوّن مرحلة تُبنى من البيانات: اسم، والغرض منه، ومن شرط واحد إلى 20 شرطًا، وما إذا كان على الطلب استيفاء جميعها أو أيٍّ منها، وما يُفعل به (السماح أو الرفض أو التحدي). يقرأ الشرط المسار، أو الطريقة، أو ترويسة (مُرسَلة، تساوي، تحتوي)، أو وكيل المستخدم (يحتوي، يساوي)، أو العنوان (ضمن نطاق IPv4 أو IPv6)، ويمكن نفيه.

```go
condition, err := components.NewCondition(enums.ConditionFieldPath, enums.ConditionOperatorPrefix, "/admin", "", false)
if err != nil {
	log.Fatal(err)
}
office, err := components.NewCondition(enums.ConditionFieldIP, enums.ConditionOperatorInRange, "198.51.100.0/24", "", true)
if err != nil {
	log.Fatal(err)
}
component, err := components.NewComponent("Admin from the office only", "Denies /admin to everyone outside the office.",
	enums.ComponentMatchAll, enums.ComponentActionDeny, []*components.Condition{condition, office})
if err != nil {
	log.Fatal(err)
}
component, err = component.WithID(1) // the id your store gave it
if err != nil {
	log.Fatal(err)
}
adminOnly := components.NewStage(component) // stage id "component:1"
```

- يقرأ `components.FromValues` مكوّنًا من JSON بعد فك ترميزه، كما يرسله نموذج في صفحة إدارة، ويُرجع `*components.InvalidComponentError` يسمّي الحقل المخطئ (`conditions.2.value`).
- احفظ المكوّنات في مخزن من إنشائك يطبّق `components.Repository`؛ فالوحدة لا توفّر جدولًا لها. ومرّرها إلى `pipeline.Arrange` وسيطًا ثالثًا، على هيئة مدخلات تحمل `Source: enums.StageSourcePanel` و`Component` الخاص بكل منها، كي يمكن ترتيبها وتشغيلها وإيقافها كأي مرحلة. ويبدأ المكوّن الجديد موقوفًا.
- الطلب الذي يحجبه مكوّن يُسجَّل بالسبب `custom_rule`، مع اسم المكوّن تفصيلًا.

### كيف يُطابَق المسار {#how-a-path-is-matched}

- يُقرأ مسار الطلب بطريقتين: كما يطابقه الموجّه (Router) (`Visitor.RouterPath`)، وبعد حلّه (`Visitor.NormalizedPath`) بطيّ `//` و`.` و`..`. فالمكوّن الذي يرفض أو يتحدى يُطابِق حين تتحقق شروطه في أيٍّ من القراءتين، لذا يظل `/x/../admin` محجوبًا برفضٍ مكتوب لـ `/admin`؛ أما المكوّن الذي يسمح فلا يُطابِق إلا حين تتحقق شروطه في كلتيهما، فلا يستطيع `/x/../webhooks` استعارة سماحٍ مكتوب لـ `/webhooks`. ويتبع شرط المسار المنفيّ القاعدة نفسها.
- يُكتب مسار الشرط بصيغته المحلولة (تُرفض تسلسلات الهروب `%` و`//` و`.` و`..` والشرطة `/` الختامية).
- «يساوي» يقارن المسار كاملًا؛ و«يبدأ بـ» يتوقف عند حدود المقاطع، لذا يطابق `/webhooks` كلًّا من `/webhooks` و`/webhooks/github` ولا يطابق `/webhooksevil`؛ ويمثّل `*` في النمط أي سلسلة من المحارف، بما فيها `/`.
- الطريقة `GET` تطابق `HEAD` أيضًا.

لا توجد تعابير نمطية (Regular Expressions)، لذا لا يمكن جعل الشرط بطيئًا؛ ويحتوي النمط على 8 علامات `*` على الأكثر.

لا تستطيع المكوّنات قراءة سلسلة الاستعلام ولا جسم الطلب (فـ `Visitor` لا يحمل أيًّا منهما). ولكل ما لا يستطيع الشرط التعبير عنه، اكتب [مرحلة من إنشائك](extending.md#your-own-stage).

## جرّب طلبًا {#try-a-request}

يمرّر `pipeline.NewTrial` طلبًا نموذجيًا عبر تخطيط ما، ويبيّن أي مرحلة كانت ستحسمه ولماذا:

```go
trial := pipeline.NewTrial(func(entry pipeline.Entry) (inspection.Stage, error) {
	if entry.Component != nil {
		return components.NewStage(entry.Component), nil
	}
	return byID[entry.ID()], nil
})
sample, err := inspection.NewVisitor(inspection.VisitorParams{IP: "192.0.2.10", Method: "GET", Path: "/", UserAgent: "curl/8.5"})
if err != nil {
	log.Fatal(err)
}
result, err := trial.Run(ctx, layout, sample)
if err != nil {
	log.Fatal(err)
}
fmt.Println(result.Stage, result.Verdict.Action(), result.Skipped)
```

مع قاعدة وكيل مستخدم ترفض `curl`، يطبع هذا `user_agent deny [rule_list]`. لا تعمل إلا المراحل التي تُفحص في الذاكرة (قواعد IP ووكيل المستخدم والترويسات، ومصيدة المخترقين، والمسابر، والمكوّنات): أما القواعد المخزَّنة، والزواحف الموثوقة، وقاعدة DNS العكسي، والمرشّحات فتُتخطّى، فلا تحصي التجربة شيئًا ولا تخزّن شيئًا ولا تستعلم عن شيء. ويسرد `result.Skipped` المراحل التي تُخطّيت قبل الحكم، إذ كان من الممكن أن يُحسم طلب حقيقي عندها.

## انظر أيضًا {#see-also}

- [كيف يعمل](how-it-works.md): المراحل وأحكامها.
- [التوسيع](extending.md): مراحل من إنشائك، يحكم عليها فحص الترتيب بمجرد أن تصف نفسها.
