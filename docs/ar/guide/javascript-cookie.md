# ملف تعريف الارتباط بـ JavaScript {#the-javascript-cookie}

[كل التوثيق](README.md)

يتحدى `filters.CookieFilter` العملاء الذين لا يشغّلون JavaScript. تشرح هذه الصفحة كيفية تفعيله، والسكربت الذي يضبط ملف تعريف الارتباط، والطلبات التي تحمله (AJAX، وتطبيقات الصفحة الواحدة، والمضيفات الأخرى، وعملاء API)، وما لا يستطيع المرشّح منعه. وهو معطّل في الإعدادات الافتراضية لمشروع PHP.

## تفعيله {#turning-it-on}

1. أنشئ المرشّح وضعه في خط أنابيب الفحص مع بقية المرشّحات بعد القواعد:

   ```go
   cookieFilter, err := filters.NewCookieFilter(counters, clk, filters.DefaultCookieConfig())
   if err != nil {
   	log.Fatal(err)
   }
   pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), frequency, cookieFilter)
   ```

2. اطبع `cookieFilter.Script(nonce)` داخل `<head>` في كل صفحة يحميها المرشّح، قبل سكربتاتك الخاصة. وإذا كنت تستخدم `html/template`، فمرّره بوصفه `template.HTML`:

   ```go
   var page = template.Must(template.New("page").Parse(
   	`<!doctype html><html><head>{{.Cookie}}<script src="/app.js"></script></head><body>Hello</body></html>`))

   mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
   	// Pass your Content-Security-Policy nonce instead of "", if you have one.
   	page.Execute(w, map[string]any{"Cookie": template.HTML(cookieFilter.Script(""))})
   })
   ```

   فيطبع سكربتًا مضمّنًا واحدًا يضبط ملف تعريف الارتباط لمدة 30 يومًا:

   ```html
   <script>document.cookie="ssjd=1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>
   ```

بعد ذلك يرسل المتصفح ملف تعريف الارتباط مع كل طلب إلى المضيف نفسه، بما في ذلك استدعاءات `fetch` وXHR الصادرة من الصفحة، فتمرّ هذه الطلبات. أما الطلبات التي لا تحمله فتُحصى لكل عميل على حدة: يُسمح بمرور `Limit` منها (5) خلال `Window` ثانية (ساعة واحدة)، لأن الزيارة الأولى لا تحمل ملف تعريف الارتباط بعد؛ ثم يخضع الطلب التالي للتحدي، ويُحظر العميل كأي زائر آخر خضع للتحدي. ويغيّر الحقلان `CookieConfig.Name` و`Value` اسم ملف تعريف الارتباط وقيمته (رموز بسيطة من الحروف والأرقام و`_` و`-`).

## AJAX وواجهات API {#ajax-and-apis}

العبرة بما إذا كان العميل قد شغّل السكربت، لا بما إذا كان الطلب من نوع AJAX:

| الطلب | هل يحمل ملف تعريف الارتباط؟ |
|---|---|
| `fetch` / XHR من صفحة طبعت السكربت | نعم، على المضيف نفسه. |
| تطبيق صفحة واحدة لا يعرض كود Go الخاص بك صفحات HTML الخاصة به، على المضيف نفسه | فقط إذا ضبط التطبيق ملف تعريف الارتباط بنفسه (انظر أدناه). |
| واجهة أمامية على مضيف آخر (`app.example.com` يستدعي `api.example.com`) | لا: يُضبط ملف تعريف الارتباط لمضيف الصفحة فقط. |
| curl، وتطبيقات الهاتف المحمول، وwebhooks، والخوادم الأخرى، وعملاء API | لا. |

يخضع العملاء الذين لا يحملون ملف تعريف الارتباط للتحدي بعد `Limit` طلبات، فتظهر لهم صفحة التحدي التي لا يستطيع عميل API حلّها. وبما أن المراحل تنطبق على كل طلب تعمل عليه البرمجية الوسيطة (Middleware)، فخصّص لمسارات هؤلاء العملاء جدار حماية مستقلًا مبنيًا من خط أنابيب فحص لا يتضمن مرشّح ملف تعريف الارتباط:

```go
apiShield, err := middleware.New(shieldon.NewFirewall(apiPipeline, shieldon.WithTemporaryBans(bans)), middleware.Options{})
if err != nil {
	log.Fatal(err)
}
root := http.NewServeMux()
root.Handle("/api/", apiShield(api))
root.Handle("/", shield(site))
log.Fatal(http.ListenAndServe(":8080", root))
```

## واجهة أمامية لا يعرضها Go {#a-front-end-not-rendered-by-go}

الواجهة الأمامية التي لا يعرض كود Go الخاص بك صفحات HTML الخاصة بها تضبط ملف تعريف الارتباط نفسه قبل طلبها الأول، باستخدام الاسم والقيمة المحددين في `CookieConfig`:

```js
document.cookie = 'ssjd=1; path=/; max-age=2592000; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');
```

## ما لا يمنعه {#what-it-does-not-stop}

لا يحمل ملف تعريف الارتباط أي سرّ، ولا يمكن أن يكون `HttpOnly` لأن JavaScript هي التي تكتبه. لذا فإن أي بوت يضبطه يدويًا سيمرّ: فالمرشّح لا يستبعد إلا العملاء الذين لا يشغّلون أي سكربت على الإطلاق، بينما يظل مرشّح التكرار يُحصي طلبات الجميع.

## انظر أيضًا {#see-also}

- [كيف يعمل](how-it-works.md#filters): بقية المرشّحات.
- [مشغّلات اختبار CAPTCHA](captcha.md): ما يراه العميل الذي يخضع للتحدي.
