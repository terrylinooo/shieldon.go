# El middleware {#the-middleware}

[Toda la documentación](README.md)

El paquete `github.com/terrylinooo/shieldon.go/middleware` ejecuta el firewall delante de cualquier handler de `net/http`. `middleware.New` devuelve una `func(http.Handler) http.Handler`, la forma que acepta cualquier router de Go; consulta [Frameworks](frameworks.md). Esta página explica qué hace con cada veredicto, sus opciones, la dirección del cliente detrás de un proxy, las sesiones, las páginas y su aspecto, y qué ocurre cuando un almacén no está disponible.

- [Qué hace](#what-it-does)
- [Opciones](#options)
- [Detrás de un CDN o un balanceador de carga](#behind-a-cdn-or-a-load-balancer)
- [Sesiones](#sessions)
- [Las páginas](#the-pages)
- [Cuando el firewall no puede decidir](#when-the-firewall-cannot-decide)
- [Alertas después de la respuesta](#alerts-after-the-response)

## Qué hace {#what-it-does}

Crea el firewall una sola vez, al arrancar ([Instalación](installation.md#protect-your-routes) muestra un programa completo), y después envuelve tu handler:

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

En cada petición, el middleware construye el `Visitor`, lo pasa por el firewall y actúa según el veredicto:

| Veredicto | Respuesta |
|---|---|
| permitir | Tu handler atiende la petición. |
| desafiar | Un 403 y una página con el formulario del CAPTCHA. El formulario se envía a la misma URL; una respuesta correcta levanta el bloqueo temporal del visitante, reinicia sus contadores y lo redirige (303) a la URL que solicitó. Una respuesta incorrecta vuelve a mostrar el formulario indicando el error. |
| denegar | Un 403 y la página de bloqueo, con `Retry-After` cuando el bloqueo tiene fin. |
| poner en cola | Un 503 y la página de bloqueo («el sitio está ocupado»). |

Sin CAPTCHA (`Options.Captcha` nil), un visitante desafiado recibe la página de bloqueo. Las páginas se envían con `Cache-Control: no-store` y `X-Content-Type-Options: nosniff`.

`Retry-After` se envía siempre que el contexto visible del veredicto incluye `retry_after` (`inspection.ContextRetryAfter`, de cualquier tipo entero). Un bloqueo con duración lo proporciona, así que también acompaña a las páginas 403, y es intencionado: un bloqueo temporal termina, y es la cabecera que los clientes ya interpretan como «vuelve más tarde». El límite de visitantes en línea integrado (`filters.SessionLimitFilter`) pone en cola indicando solo la posición del visitante, por lo que su 503 no lleva `Retry-After`; una etapa propia que ponga en cola puede añadirla. Los códigos internos de motivo (como `minutely_limit`) nunca se muestran: revelarían a un scraper qué límite ha alcanzado.

## Opciones {#options}

Solo el firewall es obligatorio. `New` devuelve un error que envuelve `middleware.ErrInvalidOptions` cuando el firewall es nil o cuando se indica un CAPTCHA sin `Challenges`.

| Opción | Valor por defecto | Qué hace |
|---|---|---|
| `Visitors` | ningún proxy de confianza | Construye el visitante; consulta [más abajo](#behind-a-cdn-or-a-load-balancer). |
| `SessionID` | sin sesión | Devuelve el id de sesión de la petición, para los filtros de sesión. |
| `Captcha` | ninguno | El CAPTCHA que resuelve un visitante desafiado; consulta [Drivers de CAPTCHA](captcha.md). |
| `Challenges` | ninguno | Un `middleware.ChallengeResolver` que comprueba las respuestas: `actions.NewResolveChallenge(...)`, o uno propio que lo envuelva. Obligatorio junto con `Captcha`. |
| `FormOptions` | inglés, sin nonce | El idioma del CAPTCHA, el nonce CSP de la página y los textos traducidos, por petición. |
| `Render` | `middleware.DefaultRender` | Escribe las páginas de bloqueo y de desafío. |
| `Alerts` | ninguno | `alerts.DeferredAlerts`: las alertas de bloqueo de la petición se envían cuando tu handler ha terminado y la respuesta se ha vaciado (flush). |
| `Skip` | ninguno | Deja pasar una petición sin inspeccionarla cuando devuelve true (una comprobación de estado, tus propias páginas de administración). |
| `FailOpen` | false | Deja pasar una petición cuando no se puede inspeccionar; consulta [más abajo](#when-the-firewall-cannot-decide). |
| `MaxFormBytes` | 64 KiB | El tamaño máximo del cuerpo de respuesta que se lee. |
| `Logger` | `slog.Default()` | Recibe lo que falla: un almacén, un CAPTCHA, una página. |

El middleware no lanza goroutines ni guarda estado propio: los contadores, los bloqueos y los tokens de CAPTCHA usados están en los almacenes que entregas a las etapas, por lo que es seguro para uso concurrente y funciona igual en varios servidores que compartan esos almacenes ([Almacenamiento](storage.md)).

## Detrás de un CDN o un balanceador de carga {#behind-a-cdn-or-a-load-balancer}

Por defecto, el cliente es `r.RemoteAddr`. Detrás de un proxy, todas las peticiones llegan desde el proxy: cada bloqueo recae sobre él y, por tanto, sobre todo el mundo. Indica al middleware en qué proxies confiar:

```go
// Your own load balancers (addresses or CIDR ranges): the client is read
// from X-Forwarded-For, walking from the right past the trusted hops.
visitors, err := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})

// Behind an edge: its published ranges (shipped with the module) and your
// own proxies are trusted, and the client is read from the edge's header.
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})

shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

| Servicio perimetral | Cabecera leída |
|---|---|
| `TrustedEdgeCloudflare` | `CF-Connecting-IP` |
| `TrustedEdgeAWS` | `X-Forwarded-For` (los rangos de CloudFront orientados al origen) |
| `TrustedEdgeGoogle` | `X-Forwarded-For`, descontando la dirección del propio balanceador de carga |
| `TrustedEdgeAzure` | `X-Azure-SocketIP` (nunca `X-Azure-ClientIP`, que el cliente puede escribir) |

La cabecera solo se lee cuando la conexión procede de una dirección de confianza, de modo que un cliente que accede directamente al servidor no puede declarar su propia dirección. Para usar rangos perimetrales más recientes que los incluidos, escríbelos con `httpx.WriteEdgeRanges` desde una tarea programada, léelos con `ranges := httpx.LoadEdgeRanges(edge, directory)` y pasa `&ranges` como segundo argumento de `ForEdge`. [Firewalls perimetrales](edge-firewalls.md#the-real-client-ip-behind-an-edge) tiene los detalles.

No pongas el middleware de «IP real» de un router (como `middleware.RealIP` de Chi) delante de Shieldon: reescribe `r.RemoteAddr` a partir de cabeceras que cualquier cliente puede enviar.

## Sesiones {#sessions}

Los filtros de sesión (`filters.MultiSessionFilter`, `filters.SessionLimitFilter`) cuentan por id de sesión. Proporciona al middleware una función que lo lea, desde tu biblioteca de sesiones o desde una cookie:

```go
SessionID: func(r *http.Request) string {
	if c, err := r.Cookie("session_id"); err == nil {
		return c.Value
	}
	return ""
},
```

Si el middleware de sesión es el que establece la cookie, debe ejecutarse antes que el de Shieldon. Una petición sin sesión cuenta cada vez como una sesión nueva, así que mantén el filtro de frecuencia delante de los filtros de sesión.

## Las páginas {#the-pages}

`DefaultRender` escribe páginas sencillas en inglés con `html/template`. Para adaptarlas al aspecto y los idiomas de tu sitio, pasa una `RenderFunc`:

```go
var pages = template.Must(template.ParseFS(templates, "shieldon/*.html"))

Render: func(w io.Writer, page middleware.Page) error {
	if page.Challenge {
		return pages.ExecuteTemplate(w, "challenge.html", page)
	}
	return pages.ExecuteTemplate(w, "blocked.html", page)
},
```

Una `Page` contiene el código de estado, el veredicto, el visitante, `Retry` (la última respuesta fue incorrecta), `RetryAfter` (en segundos, o 0), `Lang`, `Nonce` y, para la página de desafío, el `Form` y los `Styles` del CAPTCHA:

- `Form` va dentro de `<form method="post">`, junto con un input oculto `middleware.ChallengeField` (`shieldon_challenge`) y un botón de envío. Es HTML ya escapado por el CAPTCHA; en `html/template`, conviértelo con `template.HTML(page.Form)`.
- `Styles` (los del rompecabezas deslizante) van en un `<style>` dentro del `<head>` de la página, con el nonce cuando lo haya (`template.CSS(page.Styles)`).
- Muestra al visitante solo `page.Verdict.VisibleContext()` (el tiempo de espera, la posición en la cola), nunca `Context()` ni `Detail()`, que pueden describir tus reglas.

`FormOptions` establece por petición el idioma del CAPTCHA (`Locale`, como `zh_TW`), el nonce CSP de la página y los textos del CAPTCHA; el mismo idioma y el mismo nonce se pasan a la página. Si el renderizado falla, se registra el error y se sustituye por una página de texto plano con el mismo código de estado.

## Cuando el firewall no puede decidir {#when-the-firewall-cannot-decide}

Cuando la petición no se puede inspeccionar (la base de datos no responde, no se puede construir el visitante), el error se registra y el visitante recibe un 503: el firewall falla de forma segura (fail-closed), igual que el de PHP deja que el error detenga la petición. `FailOpen: true` deja pasar esas peticiones a tu handler; mantiene el sitio en línea durante una caída de los almacenes, a costa de quedarse sin protección mientras dure.

`FailOpen` no se aplica a los desafíos. Un CAPTCHA que no puede generar su formulario, o un almacén de reglas que falla mientras se comprueba una respuesta, se registra y se responde con un 503 independientemente de `FailOpen`: fallar de forma permisiva en ese punto permitiría a un visitante desafiado saltarse el desafío. Un proveedor de CAPTCHA inaccesible mientras se comprueba una respuesta (reCAPTCHA, Turnstile) cuenta como respuesta incorrecta, así que el visitante vuelve a ver el formulario con un 403.

## Alertas después de la respuesta {#alerts-after-the-response}

Con `Options.Alerts` configurado con un `alerts.DeferredAlerts` cuyos listeners están en el dispatcher del firewall, las alertas de bloqueo de una petición se retienen y se envían cuando tu handler ha terminado. Cuando una petición tiene alertas pendientes, el middleware vacía primero la respuesta (flush), de modo que el visitante cuya petición provocó el bloqueo recibe la página antes de que se llame a Slack o Telegram (PHP llama a `fastcgi_finish_request()` por el mismo motivo). Detrás de un `ResponseWriter` que no puede vaciarse (un envoltorio que oculta `http.Flusher` y no tiene `Unwrap`), el cliente espera a que terminen los canales. Consulta [Alertas](alerts.md).

## Consulta también {#see-also}

- [Frameworks](frameworks.md): el middleware en Gin, Echo, Chi y otros.
- [Sin el middleware](without-middleware.md): un handler propio.
- [Cómo funciona](how-it-works.md): las etapas y los veredictos.
