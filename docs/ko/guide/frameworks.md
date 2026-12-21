# 프레임워크 {#frameworks}

[전체 문서](README.md)

`middleware.New`는 일반적인 `func(http.Handler) http.Handler`를 반환하므로 표준 미들웨어를 받는 라우터라면 어디에나 바로 연결할 수 있고, 그 밖의 라우터에는 각 라우터의 어댑터를 통해 연결할 수 있습니다. 이 모듈은 어떤 프레임워크에도 의존하지 않으며, 아래 코드 조각은 각 프레임워크 자체의 API를 사용합니다. 어떤 경우든 [미들웨어](middleware.md)에서 설명한 대로 `shield`는 시작 시 한 번만 생성하세요.

```go
shield, err := middleware.New(firewall, middleware.Options{ /* ... */ })
if err != nil {
	log.Fatal(err)
}
```

Shieldon은 실제 작업을 수행하는 다른 미들웨어(세션의 데이터베이스 읽기, 인증, 렌더링 등)보다 먼저 실행하되, 패닉을 복구하는 미들웨어보다는 뒤에 두고, 세션 필터가 세션 쿠키를 필요로 할 때는 세션 미들웨어보다도 뒤에 두세요. "실제 IP" 미들웨어를 Shieldon 앞에 두지 말고, 대신 프록시 정보를 Shieldon에 전달하세요([CDN 또는 로드 밸런서 뒤에서](middleware.md#behind-a-cdn-or-a-load-balancer)).

## net/http {#net-http}

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /", home)

log.Fatal(http.ListenAndServe(":8080", shield(mux)))
```

일부 라우트만 보호하려면 해당 핸들러만 감싸세요: `mux.Handle("GET /shop/", shield(shopHandler))`. 스캐너 프로브와 허니팟 트랩은 서비스하지 않는 경로에 대한 요청이므로, [프로브](scanner-probes.md)나 [허니팟](honeypot.md)을 사용할 때는 mux 전체를 감싸세요.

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

`r.Use`는 미들웨어를 그대로 받습니다. chi와 이 모듈 모두 패키지 이름이 `middleware`이므로 chi의 패키지는 다른 이름으로 가져오세요(위의 `chimw`). Chi의 `chimw.RealIP`는 어떤 클라이언트든 보낼 수 있는 헤더로 `r.RemoteAddr`를 다시 쓰므로 Shieldon 앞에 두지 마세요.

## Gorilla mux {#gorilla-mux}

```go
r := mux.NewRouter()
r.Use(shield)
r.HandleFunc("/", home)
```

Gorilla는 `r.Use` 미들웨어를 라우트와 일치하는 요청에만 실행하므로, 서비스하지 않는 경로에 대한 프로브는 미들웨어에 도달하지 않습니다. 이러한 요청까지 확인하려면 대신 라우터 전체를 `http.ListenAndServe(":8080", shield(r))`처럼 감싸세요.

## Echo {#echo}

```go
e := echo.New()
e.Use(echo.WrapMiddleware(shield))
e.GET("/", home)
```

`echo.WrapMiddleware`는 표준 미들웨어를 Echo 미들웨어로 변환합니다. Echo는 `c.RealIP()`를 위해 자체 방식(`IPExtractor`)으로 클라이언트 주소를 읽고, Shieldon은 `r.RemoteAddr`와 전달받은 신뢰할 수 있는 프록시를 바탕으로 주소를 읽으므로, 두 쪽을 동일하게 구성하세요.

## Gin {#gin}

Gin의 미들웨어는 `gin.HandlerFunc`이며, 몇 줄의 코드로 표준 미들웨어를 변환할 수 있습니다.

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

Shieldon이 요청을 차단하면 응답을 직접 작성하고 체인을 중단합니다. 요청을 통과시키면 Gin 체인의 나머지 부분이 Shieldon 내부에서 실행되므로, 지연된 알림은 핸들러가 실행된 후에 전송됩니다. 핸들러가 표준 핸들러인 단일 라우트에는 `gin.WrapH(shield(handler))`를 사용할 수도 있습니다. 엔진에 `r.Use`로 추가한 미들웨어는 일치하지 않는 경로에도 실행되므로, 프로브와 허니팟 트랩도 미들웨어에 도달합니다.

## Fiber {#fiber}

Fiber는 `net/http`가 아니라 fasthttp 위에서 실행됩니다. Fiber의 adaptor로 표준 미들웨어를 변환할 수 있습니다.

```go
import "github.com/gofiber/fiber/v2/middleware/adaptor"

app := fiber.New()
app.Use(adaptor.HTTPMiddleware(shield))
app.Get("/", home)
```

adaptor는 각 요청을 `http.Request`로 복사하므로 요청마다 한두 번의 메모리 할당이 발생하며, `RemoteAddr`는 연결 정보로부터 설정합니다. 프록시 뒤에서 클라이언트 주소가 예상대로 Shieldon에 전달되는지 확인하세요.

## 기타 라우터 {#other-routers}

`http.Handler`인 라우터(httprouter, Gorilla, Beego 라우터, Buffalo 라우터 등)는 `shield(router)`처럼 통째로 감쌀 수 있습니다. 라우팅 여부와 관계없이 모든 요청이 방화벽을 거치도록 보장하는 방법이기도 합니다.
