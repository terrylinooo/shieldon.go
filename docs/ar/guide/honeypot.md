# مصيدة المخترقين (Honeypot) {#honeypot}

[كل التوثيق](README.md)

تستخرج الماسحات نقاط نهاية API من سكربتات الموقع وتجرّبها. وتقدّم لها مصيدة المخترقين ما تعثر عليه: عناوين URL وهمية تشبه نقاط نهاية الدفع والطلبات والحسابات، مخبّأة في ملفات JavaScript المبنية لديك، ولا يطلبها أي إنسان أبدًا.

![مصيدة المخترقين: يكتب TrapGenerator المسارات الوهمية في الملف shieldon-honeypot.json؛ وتضع عملية البناء لديك كودًا وهميًا يذكرها في ملفات JavaScript المبنية؛ يُرفض الماسح الذي يطلب مسارًا وهميًا ويُحظر، بينما يُرفض طلب المتصفح القادم من موقع آخر ويُسجَّل لكنه لا يُحظر افتراضيًا.](../../images/honeypot.svg)

## الإعداد {#setting-it-up}

أنشئ ملف الفخاخ مرة واحدة باستخدام `honeypot.TrapGenerator` واحفظه باستخدام `honeypot.TrapFile`. ضع `checks.HoneypotRule` في خط أنابيب الفحص بعد قاعدة IP والقواعد المخزنة والزواحف الموثوقة، وزوّد جدار الحماية بـ `rules.RequestedBans` لتخزين حالات الحظر التي تطلبها هذه المرحلة:

```go
traps := honeypot.NewTrapFile("/var/lib/myapp/shieldon-honeypot.json")
if !traps.Exists() {
	// 12 traps from the default keywords, drawn with crypto/rand.
	set, err := honeypot.NewTrapGenerator(nil).Generate(12, honeypot.DefaultKeywords(), nil, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	if err := traps.Write(set); err != nil {
		log.Fatal(err)
	}
}

day := int64(86400) // nil bans for good
trapRule, err := checks.NewHoneypotRule(traps, checks.HoneypotConfig{BanSeconds: &day})
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), trapRule /* ... */)
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, nil, 64)))
```

يجب أن تضع عملية البناء لديك المسارات في سكربتاتك: إذ يُدرجها `traps.Load().Traps()` (تُرجع `Load` القيمة nil عندما يكون الملف مفقودًا أو غير صالح للاستخدام، ويوضّح `Problem()` السبب). ويمكن للوسيط الثالث للمولّد أن يستبعد المسارات التي يخدمها تطبيقك. ويجب أن يصل كل طلب إلى جدار الحماية، سواء كان له مسار في الموجّه أم لا، لذا غلّف الموجّه بأكمله بـ [البرمجية الوسيطة](middleware.md).

## ما الذي يفعله الفخ {#what-a-trap-does}

الطلب الموجّه إلى فخ، بأي طريقة HTTP، يُرفض ويُحظر عنوانه لمدة `BanSeconds` (يوم واحد افتراضيًا؛ والقيمة nil تعني حظرًا دائمًا، وهو ما يدفعه أيضًا إلى [جدران الحماية الطرفية](edge-firewalls.md)). ويُسجَّل بالسبب `honeypot` ويُرسَل عنه [تنبيه](alerts.md) باسم `honeypot_ban`.

## الإصابات التي لا تؤدي إلى الحظر {#hits-that-do-not-ban}

تُرفض بعض الإصابات دون حظر، حتى لا يتمكن أحد من توجيه مصيدة المخترقين ضد زوارك أنفسهم:

- طلب المتصفح الذي لا يمثّل جلبًا من سكربت الموقع نفسه: لا يُحظر إلا ما يحمل `Sec-Fetch-Site` بالقيمة `same-origin` (أو `none`)، و`Sec-Fetch-Dest` بالقيمة `empty`، و`Sec-Fetch-Mode` بالقيمة `cors` (أو `same-origin`)، ولا يحمل `Sec-Purpose`. فالوسم `<img>` في موقع آخر يشير إلى فخ، أو رابط إلى فخ، أو `<a ping>` أو `<link rel=prefetch>` في محتوى HTML ينشره مستخدموك، لا يؤدي أيٌّ منها إلى حظر أحد. أما الطلب الذي يخلو من كل هذه الترويسات (الماسحات، والسكربتات، وعملاء سطر الأوامر) فيُحظر، ما لم يرسل `Sec-Purpose`.

  هذه الترويسات مجرد ادعاء من العميل: فالماسح الذي يرسل `Sec-Fetch-Site: cross-site` مع كل طلب ينجو من الحظر (وإن ظل كل طلب منه إلى فخ يُرفض). ويحظر الخيار `BanCrossSite: true` هذه الطلبات أيضًا، لكن على حساب الهجوم الذي يمنعه الإعداد الافتراضي: إذ يصبح بإمكان أي صفحة يفتحها زوارك أن تضع فخًا في وسم `<img>` فتتسبب في حظرهم. راجع [حظر الطلبات المُرسلة لصالح مواقع أخرى](cross-site-bans.md).
- العنوان الداخلي (loopback أو خاص أو CGNAT). فخلف وكيل لم تُعلِم به البرمجية الوسيطة، يبدو كل عميل كأنه الوكيل نفسه؛ وحظره يعني حظر الجميع. لذا اضبط الوكلاء الموثوقين أولًا.
- العميل الذي يدّعي وكيل مستخدم خاصًا بزاحف لم تتمكن مرحلة الزواحف الموثوقة من التحقق منه يُحظر لمدة 10 دقائق على الأكثر (مرّر الزواحف في `Crawlers`، مع وضع تلك المرحلة قبل مصيدة المخترقين).

## إدارة الفخاخ {#managing-the-traps}

لتغيير الفخاخ، اكتب ملفًا جديدًا، وأعد بناء الواجهة الأمامية، وانشر الاثنين معًا. تقرأ المرحلة ملف الفخاخ الجديد أو المعدَّل عند الطلب التالي. واحفظ الملف ضمن ما تنشره، كي يملك كل خادم الفخاخ نفسها.

## انظر أيضًا {#see-also}

- [مسابر الفحص](scanner-probes.md): المرحلة الأخرى التي تحظر الماسحات.
- [كيف يعمل](how-it-works.md#bans).
