# Framework'ler {#frameworks}

[Tüm dokümantasyon](README.md)

`middleware.New` düz bir `func(http.Handler) http.Handler` döndürür. Bu sayede standart middleware (ara yazılım) kabul eden her router'a (yönlendirici) doğrudan, diğerlerine ise onların kendi adaptörleri aracılığıyla takılır. Bu modül hiçbirine bağımlı değildir; aşağıdaki kod parçaları her framework'ün kendi API'sini kullanır. Her durumda `shield` değerini, [Middleware](middleware.md) sayfasında gösterildiği gibi, uygulama başlarken bir kez oluşturun:

```go
shield, err := middleware.New(firewall, middleware.Options{ /* ... */ })
if err != nil {
	log.Fatal(err)
}
```

Shieldon'u asıl işi yapan diğer middleware'lerinizden (oturumun veritabanından okunması, kimlik doğrulama, render etme) önce çalıştırın. Ancak panic'lerden kurtaran middleware'den sonra gelmelidir. Oturum filtreleri oturum çerezine ihtiyaç duyuyorsa oturum middleware'inizden de sonra çalışmalıdır. Önüne bir "gerçek IP" middleware'i koymayın; bunun yerine Shieldon'a proxy'lerinizi bildirin ([Bir CDN veya yük dengeleyici arkasında](middleware.md#behind-a-cdn-or-a-load-balancer)).

## net/http {#net-http}

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /", home)

log.Fatal(http.ListenAndServe(":8080", shield(mux)))
```

Yalnızca bazı rotaları korumak için o handler'ları (işleyici) sarın: `mux.Handle("GET /shop/", shield(shopHandler))`. Tarayıcı yoklamaları ve honeypot tuzakları, sunmadığınız yollara yapılan isteklerdir. Bu nedenle [yoklamaları](scanner-probes.md) veya [honeypot'u](honeypot.md) kullanıyorsanız mux'ın tamamını sarın.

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

`r.Use` middleware'i olduğu gibi kabul eder. Hem chi hem de bu modül paketlerinden birine `middleware` adını verir, bu yüzden chi'ninkini başka bir adla içe aktarın (yukarıda `chimw`). Chi'nin `chimw.RealIP` middleware'i, `r.RemoteAddr` değerini herhangi bir istemcinin gönderebileceği başlıklara göre yeniden yazar: Shieldon'un önünde bunu kullanmayın.

## Gorilla mux {#gorilla-mux}

```go
r := mux.NewRouter()
r.Use(shield)
r.HandleFunc("/", home)
```

Gorilla, `r.Use` ile eklenen middleware'i yalnızca bir rotayla eşleşen isteklerde çalıştırır. Dolayısıyla sunmadığınız yollara yönelik yoklamalar ona hiç ulaşmaz. Bunları da görmek için onun yerine router'ın tamamını sarın: `http.ListenAndServe(":8080", shield(r))`.

## Echo {#echo}

```go
e := echo.New()
e.Use(echo.WrapMiddleware(shield))
e.GET("/", home)
```

`echo.WrapMiddleware` standart bir middleware'i Echo middleware'ine dönüştürür. Echo, `c.RealIP()` için istemcinin adresini kendi yöntemiyle (`IPExtractor`) belirler. Shieldon ise bu adresi `r.RemoteAddr` değerinden ve kendisine verdiğiniz güvenilir proxy'lerden okur. Bu yüzden ikisini de aynı şekilde yapılandırın.

## Gin {#gin}

Gin'in middleware'i `gin.HandlerFunc` türündedir; standart bir middleware'i birkaç satırla buna uyarlayabilirsiniz:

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

Shieldon bir isteği engellediğinde yanıtı kendisi yazar ve zincir durdurulur. İsteğin geçmesine izin verdiğinde ise Gin zincirinin geri kalanı onun içinde çalışır; böylece ertelenen uyarılar handler'ınızdan sonra gönderilir. Handler'ı standart bir handler olan tek bir rota için `gin.WrapH(shield(handler))` da kullanılabilir. Engine üzerinde `r.Use` ile eklenen middleware eşleşmeyen yollar için de çalışır. Bu sayede yoklamalar ve honeypot tuzakları ona ulaşır.

## Fiber {#fiber}

Fiber, `net/http` üzerinde değil, fasthttp üzerinde çalışır. Kendi adaptörü standart bir middleware'i dönüştürür:

```go
import "github.com/gofiber/fiber/v2/middleware/adaptor"

app := fiber.New()
app.Use(adaptor.HTTPMiddleware(shield))
app.Get("/", home)
```

Adaptör her isteği bir `http.Request` nesnesine kopyalar; bu da istek başına bir iki bellek ayırma maliyeti getirir. Ayrıca `RemoteAddr` değerini bağlantıdan alır. Proxy'lerinizin arkasında istemcinin adresinin Shieldon'a beklediğiniz gibi ulaştığını kontrol edin.

## Diğer router'lar {#other-routers}

`http.Handler` olan her router (httprouter, Gorilla, Beego'nunki, Buffalo'nunki...) bütünüyle sarılabilir: `shield(router)`. Bir rotayla eşleşsin ya da eşleşmesin her isteğin güvenlik duvarından geçmesini sağlamanın yolu da budur.
