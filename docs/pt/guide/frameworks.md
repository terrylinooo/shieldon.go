# Frameworks {#frameworks}

[Toda a documentação](README.md)

`middleware.New` retorna um simples `func(http.Handler) http.Handler`, de modo que se encaixa em qualquer roteador que aceite middleware padrão e, nos demais, por meio dos adaptadores de cada um. Este módulo não depende de nenhum deles; os trechos abaixo usam a API própria de cada framework. Em todos os casos, construa `shield` uma única vez, na inicialização, como mostra [O middleware](middleware.md):

```go
shield, err := middleware.New(firewall, middleware.Options{ /* ... */ })
if err != nil {
	log.Fatal(err)
}
```

Execute o Shieldon antes dos outros middlewares que fazem trabalho de verdade (a leitura da sessão no banco de dados, a autenticação, a renderização), mas depois do middleware que se recupera de panics e depois do seu middleware de sessão quando os filtros de sessão precisarem do cookie dele. Não coloque um middleware de "IP real" à frente dele; em vez disso, informe a ele os seus proxies ([Atrás de uma CDN ou load balancer](middleware.md#behind-a-cdn-or-a-load-balancer)).

## net/http {#net-http}

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /", home)

log.Fatal(http.ListenAndServe(":8080", shield(mux)))
```

Para proteger apenas algumas rotas, envolva os handlers correspondentes: `mux.Handle("GET /shop/", shield(shopHandler))`. Sondas de scanner e armadilhas do honeypot são requisições para caminhos que você não serve; portanto, envolva o mux inteiro quando usar as [sondas](scanner-probes.md) ou o [honeypot](honeypot.md).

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

`r.Use` aceita o middleware como ele é. Tanto o chi quanto este módulo têm um pacote chamado `middleware`, então importe o do chi com outro nome (`chimw` acima). O `chimw.RealIP` do Chi reescreve `r.RemoteAddr` a partir de cabeçalhos que qualquer cliente pode enviar: não o coloque à frente do Shieldon.

## Gorilla mux {#gorilla-mux}

```go
r := mux.NewRouter()
r.Use(shield)
r.HandleFunc("/", home)
```

O Gorilla executa o middleware de `r.Use` apenas em requisições que correspondem a uma rota, de modo que sondas para caminhos que você não serve nunca chegam até ele. Para enxergá-las também, envolva o roteador: `http.ListenAndServe(":8080", shield(r))`.

## Echo {#echo}

```go
e := echo.New()
e.Use(echo.WrapMiddleware(shield))
e.GET("/", home)
```

`echo.WrapMiddleware` transforma um middleware padrão em um middleware do Echo. O Echo lê o endereço do cliente à sua maneira (`IPExtractor`) para `c.RealIP()`; o Shieldon o lê de `r.RemoteAddr` e dos proxies confiáveis que você informar, então configure os dois da mesma forma.

## Gin {#gin}

O middleware do Gin é um `gin.HandlerFunc`; poucas linhas adaptam um middleware padrão:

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

Quando o Shieldon bloqueia uma requisição, ele mesmo escreve a resposta e a cadeia é interrompida; quando a deixa passar, o restante da cadeia do Gin é executado dentro dele, de modo que os alertas adiados são enviados depois do seu handler. `gin.WrapH(shield(handler))` também funciona, para uma única rota cujo handler seja um handler padrão. O middleware adicionado com `r.Use` no engine também é executado para caminhos sem rota correspondente, então sondas e armadilhas do honeypot chegam até ele.

## Fiber {#fiber}

O Fiber é executado sobre o fasthttp, não sobre `net/http`. O adaptador dele converte um middleware padrão:

```go
import "github.com/gofiber/fiber/v2/middleware/adaptor"

app := fiber.New()
app.Use(adaptor.HTTPMiddleware(shield))
app.Get("/", home)
```

O adaptador copia cada requisição para um `http.Request`, o que custa uma ou duas alocações por requisição, e define `RemoteAddr` a partir da conexão; verifique se o endereço do cliente chega ao Shieldon como você espera atrás dos seus proxies.

## Outros roteadores {#other-routers}

Qualquer roteador que seja um `http.Handler` (httprouter, Gorilla, o do Beego, o do Buffalo...) pode ser envolvido por inteiro: `shield(router)`. Essa também é a forma de garantir que toda requisição, com ou sem rota correspondente, passe pelo firewall.
