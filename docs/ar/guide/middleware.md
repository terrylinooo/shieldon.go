# البرمجية الوسيطة (Middleware) {#the-middleware}

[كل التوثيق](README.md)

تشغّل الحزمة `github.com/terrylinooo/shieldon.go/middleware` جدار الحماية أمام أي معالِج (Handler) من نوع `net/http`. وتُرجع الدالة `middleware.New` قيمة من النوع `func(http.Handler) http.Handler`، وهو الشكل الذي يقبله كل موجّه (Router) في Go؛ راجع [أطر العمل](frameworks.md). تشرح هذه الصفحة ما تفعله البرمجية الوسيطة مع كل حكم، وخياراتها، وعنوان العميل خلف الوكيل، والجلسات، والصفحات ومظهرها، وما يحدث عند تعطّل أحد المخازن.

- [ما الذي تفعله](#what-it-does)
- [الخيارات](#options)
- [خلف شبكة CDN أو موازِن أحمال](#behind-a-cdn-or-a-load-balancer)
- [الجلسات](#sessions)
- [الصفحات](#the-pages)
- [عندما يعجز جدار الحماية عن اتخاذ القرار](#when-the-firewall-cannot-decide)
- [التنبيهات بعد الاستجابة](#alerts-after-the-response)

## ما الذي تفعله {#what-it-does}

أنشئ جدار الحماية مرة واحدة عند بدء التشغيل (تعرض صفحة [التثبيت](installation.md#protect-your-routes) برنامجًا كاملًا)، ثم غلّف به المعالِج الخاص بك:

```go
shield, err := middleware.New(firewall, middleware.Options{
	Captcha:    image,
	Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
})
if err != nil {
	log.Fatal(err)
}
http.ListenAndServe(":8080", shield(mux))
```

مع كل طلب، تبني البرمجية الوسيطة كائن `Visitor`، وتمرّره عبر جدار الحماية، ثم تتصرف وفق الحكم:

| الحكم | الاستجابة |
|---|---|
| السماح (allow) | يخدم المعالِج الخاص بك الطلب. |
| التحدي (challenge) | الرمز 403 وصفحة تحتوي على نموذج اختبار CAPTCHA. يُرسَل النموذج إلى عنوان URL نفسه؛ فإذا كانت الإجابة صحيحة رُفع الحظر المؤقت عن الزائر، وأُعيدت عدّاداته من الصفر، وأُعيد توجيهه (303) إلى عنوان URL الذي طلبه. أما الإجابة الخاطئة فتعرض النموذج مجددًا مع رسالة تفيد بذلك. |
| الرفض (deny) | الرمز 403 وصفحة الحجب، مع الترويسة `Retry-After` عندما يكون للحجب موعد انتهاء. |
| الطابور (queue) | الرمز 503 وصفحة الحجب («الموقع مزدحم»). |

من دون اختبار CAPTCHA (أي حين تكون قيمة `Options.Captcha` هي nil)، يحصل الزائر الذي يخضع للتحدي على صفحة الحجب. وتُرسَل الصفحات مع الترويستين `Cache-Control: no-store` و`X-Content-Type-Options: nosniff`.

تُرسَل الترويسة `Retry-After` كلما احتوى السياق المرئي للحكم على `retry_after` (`inspection.ContextRetryAfter`، بأي نوع عددي صحيح): والحظر المحدد بمدة يوفّرها، لذا تُرسَل مع صفحات 403 أيضًا عن قصد، فالحظر المؤقت ينتهي، وهذه هي الترويسة التي يقرؤها العملاء أصلًا بمعنى «عُد لاحقًا». أما حد المتصلين المدمج (`filters.SessionLimitFilter`) فيضع الزائر في الطابور مع ذكر موضعه فقط، ولذلك لا تحمل استجابة 503 الخاصة به الترويسة `Retry-After`؛ ويمكن لمرحلة طابور من إنشائك أن تضيفها. ولا تُعرض رموز الأسباب الداخلية (مثل `minutely_limit`) أبدًا، لأنها ستكشف للزاحف الكاشط الحد الذي اصطدم به.

## الخيارات {#options}

جدار الحماية هو الخيار الإلزامي الوحيد. وتُرجع الدالة `New` خطأً يغلّف `middleware.ErrInvalidOptions` إذا كان جدار الحماية nil، أو إذا مُرِّر اختبار CAPTCHA دون `Challenges`.

| الخيار | القيمة الافتراضية | ما الذي يفعله |
|---|---|---|
| `Visitors` | لا وكيل موثوق | يبني الزائر؛ راجع [أدناه](#behind-a-cdn-or-a-load-balancer). |
| `SessionID` | لا جلسة | يُرجع معرّف جلسة الطلب، لاستخدامه في مرشّحات الجلسات. |
| `Captcha` | لا شيء | اختبار CAPTCHA الذي يحلّه الزائر الخاضع للتحدي؛ راجع [مشغّلات اختبار CAPTCHA](captcha.md). |
| `Challenges` | لا شيء | كائن `middleware.ChallengeResolver` يتحقق من الإجابات: `actions.NewResolveChallenge(...)`، أو كائن من إنشائك يغلّفه. وهو إلزامي مع `Captcha`. |
| `FormOptions` | الإنجليزية، دون nonce | لغة اختبار CAPTCHA، وقيمة nonce الخاصة بسياسة CSP للصفحة، والنصوص المترجمة، لكل طلب. |
| `Render` | `middleware.DefaultRender` | يكتب صفحات الحجب والتحدي. |
| `Alerts` | لا شيء | `alerts.DeferredAlerts`: تُرسَل تنبيهات الحظر الخاصة بالطلب بعد أن يعود المعالِج الخاص بك وتُدفَع الاستجابة إلى العميل. |
| `Skip` | لا شيء | يمرّر الطلب دون فحص عندما يُرجع true (مثل فحص السلامة، أو صفحات الإدارة الخاصة بك). |
| `FailOpen` | false | يمرّر الطلب عندما يتعذر فحصه؛ راجع [أدناه](#when-the-firewall-cannot-decide). |
| `MaxFormBytes` | 64 KiB | الحجم الأقصى لجسم الإجابة الذي يُقرأ. |
| `Logger` | `slog.Default()` | يتلقى كل ما يقع من أخطاء: في مخزن، أو في اختبار CAPTCHA، أو في صفحة. |

لا تشغّل البرمجية الوسيطة أي goroutine ولا تحتفظ بأي حالة خاصة بها: فالعدّادات وحالات الحظر ورموز CAPTCHA المستخدمة موجودة في المخازن التي تمنحها للمراحل، ولذلك فهي آمنة للاستخدام المتزامن، وتعمل بالطريقة نفسها على عدة خوادم تتشارك تلك المخازن ([التخزين](storage.md)).

## خلف شبكة CDN أو موازِن أحمال {#behind-a-cdn-or-a-load-balancer}

افتراضيًا، يُعدّ العميل هو `r.RemoteAddr`. أما خلف الوكيل، فكل طلب يأتي من الوكيل نفسه: فيقع كل حظر عليه، ومن ثمّ على الجميع. لذا أخبر البرمجية الوسيطة بالوكلاء الذين تثق بهم:

```go
// Your own load balancers (addresses or CIDR ranges): the client is read
// from X-Forwarded-For, walking from the right past the trusted hops.
visitors, err := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})

// Behind an edge: its published ranges (shipped with the module) and your
// own proxies are trusted, and the client is read from the edge's header.
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})

shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

| الحافة | الترويسة المقروءة |
|---|---|
| `TrustedEdgeCloudflare` | `CF-Connecting-IP` |
| `TrustedEdgeAWS` | `X-Forwarded-For` (نطاقات CloudFront المواجهة للخادم الأصلي) |
| `TrustedEdgeGoogle` | `X-Forwarded-For`، مع استبعاد عنوان موازِن الأحمال نفسه |
| `TrustedEdgeAzure` | `X-Azure-SocketIP` (وليس أبدًا `X-Azure-ClientIP` التي يستطيع العميل كتابتها) |

لا تُقرأ الترويسة إلا إذا جاء الاتصال من عنوان موثوق، فلا يستطيع العميل الذي يصل إلى الخادم مباشرة أن يحدد عنوانه بنفسه. ولاستخدام نطاقات حافة أحدث من تلك المضمّنة في الحزمة، اكتبها باستخدام `httpx.WriteEdgeRanges` من مهمة مجدولة، واقرأها باستخدام `ranges := httpx.LoadEdgeRanges(edge, directory)`، ثم مرّر `&ranges` وسيطًا ثانيًا إلى `ForEdge`. وتجد التفاصيل في [جدران الحماية الطرفية](edge-firewalls.md#the-real-client-ip-behind-an-edge).

لا تضع البرمجية الوسيطة الخاصة بـ «عنوان IP الحقيقي» في الموجّه (مثل `middleware.RealIP` في Chi) أمام Shieldon: فهي تعيد كتابة `r.RemoteAddr` اعتمادًا على ترويسات يستطيع أي عميل إرسالها.

## الجلسات {#sessions}

تُحصي مرشّحات الجلسات (`filters.MultiSessionFilter` و`filters.SessionLimitFilter`) حسب معرّف الجلسة. لذا مرّر إلى البرمجية الوسيطة دالةً تقرؤه، من مكتبة الجلسات لديك أو من ملف تعريف ارتباط:

```go
SessionID: func(r *http.Request) string {
	if c, err := r.Cookie("session_id"); err == nil {
		return c.Value
	}
	return ""
},
```

إذا كانت البرمجية الوسيطة للجلسات هي التي تضبط ملف تعريف الارتباط، فيجب أن تعمل قبل برمجية Shieldon. والطلب الذي لا يحمل جلسة يُحسب جلسةً جديدة في كل مرة، لذا أبقِ مرشّح التكرار أمام مرشّحات الجلسات.

## الصفحات {#the-pages}

تكتب `DefaultRender` صفحات إنجليزية بسيطة باستخدام `html/template`. ولتطبيق مظهر موقعك ولغاته، مرّر `RenderFunc`:

```go
var pages = template.Must(template.ParseFS(templates, "shieldon/*.html"))

Render: func(w io.Writer, page middleware.Page) error {
	if page.Challenge {
		return pages.ExecuteTemplate(w, "challenge.html", page)
	}
	return pages.ExecuteTemplate(w, "blocked.html", page)
},
```

يحتوي الكائن `Page` على رمز الحالة، والحكم، والزائر، و`Retry` (فشل الإجابة الأخيرة)، و`RetryAfter` (بالثواني، أو 0)، و`Lang`، و`Nonce`، وكذلك `Form` و`Styles` الخاصين باختبار CAPTCHA في صفحة التحدي:

- يوضع `Form` داخل `<form method="post">`، مع حقل إدخال مخفي باسم `middleware.ChallengeField` (`shieldon_challenge`) وزر إرسال. وهو HTML سبق أن هرّبه اختبار CAPTCHA؛ وفي `html/template` حوّله باستخدام `template.HTML(page.Form)`.
- توضع `Styles` (الخاصة باللغز المنزلق) في وسم `<style>` داخل `<head>` الصفحة، مع قيمة nonce إن وُجدت (`template.CSS(page.Styles)`).
- لا تعرض على الزائر إلا `page.Verdict.VisibleContext()` (مدة الانتظار، أو موضعه في الطابور)، ولا تعرض أبدًا `Context()` أو `Detail()`، لأنهما قد يكشفان قواعدك.

يضبط `FormOptions` لغة اختبار CAPTCHA (`Locale`، مثل `zh_TW`)، وقيمة nonce الخاصة بسياسة CSP للصفحة، ونصوص اختبار CAPTCHA، لكل طلب؛ وتُمرَّر اللغة نفسها وقيمة nonce نفسها إلى الصفحة. وإذا فشل العرض، يُسجَّل الخطأ وتُستبدل به صفحة نصية بسيطة تحمل رمز الحالة نفسه.

## عندما يعجز جدار الحماية عن اتخاذ القرار {#when-the-firewall-cannot-decide}

عندما يتعذر فحص الطلب (كأن تكون قاعدة البيانات متوقفة، أو يتعذر بناء الزائر)، يُسجَّل الخطأ ويحصل الزائر على 503: أي أن جدار الحماية يعتمد الفشل بالإغلاق (fail-closed)، تمامًا كما يترك جدار الحماية في مشروع PHP الخطأَ يوقف الطلب. أما `FailOpen: true` فيمرّر مثل هذه الطلبات إلى المعالِج الخاص بك بدلًا من ذلك؛ فيُبقي الموقع متاحًا أثناء تعطّل المخازن، لكن على حساب غياب الحماية طوال مدة التعطّل.

لا يشمل `FailOpen` حالة التحدي. فاختبار CAPTCHA الذي يعجز عن رسم نموذجه، أو مخزن القواعد الذي يفشل أثناء التحقق من إجابة، يُسجَّل خطؤه ويُجاب عنه بـ 503 أيًّا كانت قيمة `FailOpen`: لأن الفشل بالفتح (fail-open) في هذه الحالة سيسمح للزائر الخاضع للتحدي بتجاوزه. أما مزوّد CAPTCHA الذي يتعذر الوصول إليه أثناء التحقق من إجابة (reCAPTCHA وTurnstile)، فيُعدّ ذلك إجابة خاطئة، فيرى الزائر النموذج مجددًا مع الرمز 403.

## التنبيهات بعد الاستجابة {#alerts-after-the-response}

عند ضبط `Options.Alerts` على كائن `alerts.DeferredAlerts` تكون مستمعاته (Listeners) مسجّلة على موزّع جدار الحماية، تُحتجز تنبيهات الحظر الخاصة بالطلب وتُرسَل بعد أن يعود المعالِج الخاص بك. وعندما يكون للطلب تنبيهات ينبغي إرسالها، تدفع البرمجية الوسيطة الاستجابة أولًا، فيحصل الزائر الذي تسبّب طلبه في الحظر على الصفحة قبل استدعاء Slack أو Telegram (ويستدعي مشروع PHP الدالة `fastcgi_finish_request()` للسبب نفسه). أما خلف `ResponseWriter` لا يستطيع دفع الاستجابة (غلاف يُخفي `http.Flusher` ولا يوفّر `Unwrap`)، فينتظر العميل حتى تنتهي القنوات. راجع [التنبيهات](alerts.md).

## انظر أيضًا {#see-also}

- [أطر العمل](frameworks.md): البرمجية الوسيطة في Gin وEcho وChi وغيرها.
- [من دون البرمجية الوسيطة](without-middleware.md): معالِج من إنشائك.
- [كيف يعمل](how-it-works.md): المراحل والأحكام.
