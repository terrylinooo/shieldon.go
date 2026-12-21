# أُطر العمل {#frameworks}

[كل التوثيق](README.md)

تُرجع `middleware.New` دالة عادية من النوع `func(http.Handler) http.Handler`، لذا تتكامل مباشرة مع أي موجّه (Router) يقبل البرمجيات الوسيطة القياسية، ومع غيره عبر المحوّلات (Adapters) الخاصة به. ولا تعتمد هذه الوحدة على أيٍّ منها؛ إذ تستخدم المقتطفات أدناه واجهة البرمجة الخاصة بكل إطار عمل. وفي جميع الحالات، أنشئ `shield` مرة واحدة عند بدء التشغيل، كما توضح صفحة [البرمجية الوسيطة](middleware.md):

```go
shield, err := middleware.New(firewall, middleware.Options{ /* ... */ })
if err != nil {
	log.Fatal(err)
}
```

شغّل Shieldon قبل البرمجيات الوسيطة الأخرى التي تؤدي عملًا فعليًا (كقراءة الجلسة من قاعدة البيانات، أو المصادقة، أو العرض)، ولكن بعد البرمجية الوسيطة التي تتعافى من حالات الذعر (panic)، وبعد البرمجية الوسيطة للجلسة إذا كانت مرشّحات الجلسة تحتاج إلى ملف تعريف الارتباط الخاص بها. ولا تضع أمامه برمجية وسيطة لاستخراج «عنوان IP الحقيقي»؛ بل زوّده بالوكلاء الخاصين بك بدلًا من ذلك ([خلف شبكة CDN أو موازِن أحمال](middleware.md#behind-a-cdn-or-a-load-balancer)).

## net/http {#net-http}

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /", home)

log.Fatal(http.ListenAndServe(":8080", shield(mux)))
```

لحماية بعض المسارات فقط، غلّف المعالِجات (Handlers) الخاصة بها: `mux.Handle("GET /shop/", shield(shopHandler))`. غير أن مسابر الفحص وفخاخ مصيدة المخترقين (Honeypot) هي طلبات لمسارات لا يقدّمها تطبيقك، لذا غلّف الـ mux بأكمله عند استخدام [مصيدة المسابر](scanner-probes.md) أو [مصيدة المخترقين](honeypot.md).

## Chi {#chi}

```go
import (
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware" // chi's, beside Shieldon's middleware
)

r := chi.NewRouter()
r.Use(chimw.Recoverer)
r.Use(shield)
r.Get("/", home)
```

تقبل `r.Use` البرمجية الوسيطة كما هي. ولأن كلًّا من Chi وهذه الوحدة يسمّيان حزمة باسم `middleware`، فاستورد حزمة Chi باسم آخر (`chimw` في المثال أعلاه). وتعيد `chimw.RealIP` في Chi كتابة `r.RemoteAddr` اعتمادًا على ترويسات يستطيع أي عميل إرسالها: فلا تضعها أمام Shieldon.

## Gorilla mux {#gorilla-mux}

```go
r := mux.NewRouter()
r.Use(shield)
r.HandleFunc("/", home)
```

لا يشغّل Gorilla البرمجيات الوسيطة المضافة عبر `r.Use` إلا على الطلبات المطابقة لمسار ما، لذا فإن المسابر التي تستهدف مسارات لا يقدّمها تطبيقك لا تصل إليها أبدًا. ولرصد هذه الطلبات أيضًا، غلّف الموجّه نفسه بدلًا من ذلك: `http.ListenAndServe(":8080", shield(r))`.

## Echo {#echo}

```go
e := echo.New()
e.Use(echo.WrapMiddleware(shield))
e.GET("/", home)
```

تحوّل `echo.WrapMiddleware` البرمجية الوسيطة القياسية إلى برمجية وسيطة خاصة بـ Echo. ويقرأ Echo عنوان العميل بطريقته الخاصة (`IPExtractor`) من أجل `c.RealIP()`؛ بينما يقرؤه Shieldon من `r.RemoteAddr` ومن الوكلاء الموثوقين الذين تزوّده بهم، لذا اضبط الاثنين على النحو نفسه.

## Gin {#gin}

البرمجية الوسيطة في Gin من النوع `gin.HandlerFunc`؛ وتكفي بضعة أسطر لتكييف برمجية وسيطة قياسية:

```go
// wrap runs a net/http middleware as Gin middleware: the request goes on
// down Gin's chain only when the middleware calls the handler it wraps.
func wrap(mw func(http.Handler) http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		passed := false
		mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			passed = true
			c.Request = r
			c.Next()
		})).ServeHTTP(c.Writer, c.Request)
		if !passed {
			c.Abort()
		}
	}
}

r := gin.New()
r.Use(gin.Recovery(), wrap(shield))
r.GET("/", home)
```

عندما يحجب Shieldon طلبًا، فإنه يكتب الاستجابة بنفسه وتُقطع السلسلة؛ وعندما يسمح بمروره، تعمل بقية سلسلة Gin بداخله، فتُرسَل التنبيهات المؤجلة بعد المعالِج الخاص بك. ويعمل `gin.WrapH(shield(handler))` أيضًا، لمسار واحد يكون معالِجه قياسيًا. أما البرمجيات الوسيطة المضافة عبر `r.Use` على المحرك فتعمل على المسارات غير المطابقة أيضًا، لذا تصل إليها المسابر وفخاخ مصيدة المخترقين.

## Fiber {#fiber}

يعمل Fiber على fasthttp لا على `net/http`. ويحوّل المحوّل الخاص به البرمجية الوسيطة القياسية:

```go
import "github.com/gofiber/fiber/v2/middleware/adaptor"

app := fiber.New()
app.Use(adaptor.HTTPMiddleware(shield))
app.Get("/", home)
```

ينسخ المحوّل كل طلب إلى `http.Request`، وهو ما يكلّف عملية تخصيص ذاكرة أو اثنتين لكل طلب، ويضبط `RemoteAddr` من الاتصال؛ لذا تحقّق من أن عنوان العميل يصل إلى Shieldon كما تتوقع خلف الوكلاء الخاصين بك.

## موجّهات أخرى {#other-routers}

يمكن تغليف أي موجّه يكون من النوع `http.Handler` (مثل httprouter وGorilla وموجّه Beego وموجّه Buffalo...) بأكمله: `shield(router)`. وهذه أيضًا هي الطريقة التي تضمن مرور كل طلب عبر جدار الحماية، سواء طابق مسارًا أم لا.
