# Фреймворки {#frameworks}

[Вся документация](README.md)

`middleware.New` возвращает обычную функцию `func(http.Handler) http.Handler`, поэтому она подключается к любому роутеру, принимающему стандартные middleware, а к остальным — через их собственные адаптеры. Этот модуль не зависит ни от одного из них; в примерах ниже используется собственный API каждого фреймворка. Во всех случаях создавайте `shield` один раз, при запуске, как показано на странице [Middleware](middleware.md):

```go
shield, err := middleware.New(firewall, middleware.Options{ /* ... */ })
if err != nil {
	log.Fatal(err)
}
```

Запускайте Shieldon перед остальными middleware, выполняющими реальную работу (чтение сессии из базы данных, аутентификация, рендеринг), но после middleware, восстанавливающего работу после паники, и после middleware сессий, если фильтрам сессий нужна его cookie. Не ставьте перед ним middleware для «реального IP»; вместо этого передайте Shieldon свои прокси ([За CDN или балансировщиком нагрузки](middleware.md#behind-a-cdn-or-a-load-balancer)).

## net/http {#net-http}

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /", home)

log.Fatal(http.ListenAndServe(":8080", shield(mux)))
```

Чтобы защитить только часть маршрутов, оберните соответствующие обработчики: `mux.Handle("GET /shop/", shield(shopHandler))`. Запросы сканеров и срабатывания ловушек ханипота — это запросы к путям, которые вы не обслуживаете, поэтому при использовании этапов [Запросы сканеров](scanner-probes.md) или [Ханипот (honeypot)](honeypot.md) оборачивайте весь mux целиком.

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

`r.Use` принимает middleware как есть. И в Chi, и в этом модуле есть пакет с именем `middleware`, поэтому импортируйте пакет Chi под другим именем (выше — `chimw`). `chimw.RealIP` из Chi перезаписывает `r.RemoteAddr` на основе заголовков, которые может отправить любой клиент: не ставьте его перед Shieldon.

## Gorilla mux {#gorilla-mux}

```go
r := mux.NewRouter()
r.Use(shield)
r.HandleFunc("/", home)
```

Gorilla выполняет middleware из `r.Use` только для запросов, совпавших с каким-либо маршрутом, поэтому запросы сканеров к путям, которые вы не обслуживаете, до него никогда не доходят. Чтобы видеть и их, оберните роутер целиком: `http.ListenAndServe(":8080", shield(r))`.

## Echo {#echo}

```go
e := echo.New()
e.Use(echo.WrapMiddleware(shield))
e.GET("/", home)
```

`echo.WrapMiddleware` превращает стандартный middleware в middleware Echo. Echo определяет адрес клиента для `c.RealIP()` своим способом (`IPExtractor`), а Shieldon берёт его из `r.RemoteAddr` и переданных ему доверенных прокси, поэтому настройте оба одинаково.

## Gin {#gin}

Middleware в Gin — это `gin.HandlerFunc`; стандартный middleware адаптируется несколькими строками:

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

Когда Shieldon блокирует запрос, он сам записывает ответ, и цепочка прерывается; когда он пропускает запрос, остальная цепочка Gin выполняется внутри него, поэтому отложенные уведомления отправляются после вашего обработчика. Для отдельного маршрута со стандартным обработчиком подойдёт и `gin.WrapH(shield(handler))`. Middleware, добавленные через `r.Use` на движке, выполняются и для путей без совпавшего маршрута, поэтому запросы сканеров и обращения к ловушкам ханипота до них доходят.

## Fiber {#fiber}

Fiber работает на fasthttp, а не на `net/http`. Его адаптер преобразует стандартный middleware:

```go
import "github.com/gofiber/fiber/v2/middleware/adaptor"

app := fiber.New()
app.Use(adaptor.HTTPMiddleware(shield))
app.Get("/", home)
```

Адаптер копирует каждый запрос в `http.Request`, что обходится в одну-две аллокации на запрос, и берёт `RemoteAddr` из соединения; проверьте, что за вашими прокси адрес клиента доходит до Shieldon так, как вы ожидаете.

## Другие роутеры {#other-routers}

Любой роутер, являющийся `http.Handler` (httprouter, Gorilla, роутеры Beego, Buffalo и другие), можно обернуть целиком: `shield(router)`. Так же можно гарантировать, что каждый запрос — с совпавшим маршрутом или без — проходит через файрвол.
