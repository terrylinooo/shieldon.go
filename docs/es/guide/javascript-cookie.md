# La cookie de JavaScript {#the-javascript-cookie}

[Toda la documentación](README.md)

`filters.CookieFilter` desafía a los clientes que no ejecutan JavaScript. Esta página explica cómo activarlo, el script que establece la cookie, qué peticiones la llevan (AJAX, aplicaciones de una sola página, otros hosts, clientes de API) y lo que el filtro no detiene. En la configuración predeterminada del proyecto PHP está desactivado.

## Activarlo {#turning-it-on}

1. Crea el filtro y añádelo al pipeline, junto con los demás filtros y después de las reglas:

   ```go
   cookieFilter, err := filters.NewCookieFilter(counters, clk, filters.DefaultCookieConfig())
   if err != nil {
   	log.Fatal(err)
   }
   pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), frequency, cookieFilter)
   ```

2. Imprime `cookieFilter.Script(nonce)` en el `<head>` de cada página que proteja el filtro, antes de tus propios scripts. Con `html/template`, pásalo como `template.HTML`:

   ```go
   var page = template.Must(template.New("page").Parse(
   	`<!doctype html><html><head>{{.Cookie}}<script src="/app.js"></script></head><body>Hello</body></html>`))

   mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
   	// Pass your Content-Security-Policy nonce instead of "", if you have one.
   	page.Execute(w, map[string]any{"Cookie": template.HTML(cookieFilter.Script(""))})
   })
   ```

   Imprime un único script en línea, que establece la cookie durante 30 días:

   ```html
   <script>document.cookie="ssjd=1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>
   ```

A partir de ese momento, el navegador envía la cookie en cada petición al mismo host, incluidas las llamadas `fetch` y XHR que haga la página, así que estas pasan. Las peticiones sin ella se cuentan por cliente: pasan `Limit` de ellas (5) en `Window` segundos (una hora), ya que una primera visita todavía no tiene la cookie; la siguiente recibe un desafío y el cliente queda bloqueado como cualquier otro visitante desafiado. `CookieConfig.Name` y `Value` cambian la cookie (tokens simples formados por letras, dígitos, `_` y `-`).

## AJAX y API {#ajax-and-apis}

Lo que importa es si el cliente ejecutó el script, no si la petición es AJAX:

| Petición | ¿Lleva la cookie? |
|---|---|
| `fetch` / XHR desde una página que imprimió el script | Sí, en el mismo host. |
| Una aplicación de una sola página cuyo HTML no renderiza tu código Go, en el mismo host | Solo si la propia aplicación establece la cookie (ver más abajo). |
| Un front-end en otro host (`app.example.com` llamando a `api.example.com`) | No: la cookie solo se establece para el host de la página. |
| curl, aplicaciones móviles, webhooks, otros servidores, clientes de API | No. |

Los clientes sin la cookie reciben un desafío tras `Limit` peticiones y se encuentran con la página del desafío, que un cliente de API no puede resolver. Las etapas se aplican a todas las peticiones sobre las que se ejecuta el middleware, así que asigna a las rutas de esos clientes un firewall propio, creado a partir de un pipeline sin el filtro de cookie:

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

## Un front-end que no renderiza Go {#a-front-end-not-rendered-by-go}

Un front-end cuyo HTML no renderiza tu código Go establece la misma cookie antes de su primera petición, con el nombre y el valor de `CookieConfig`:

```js
document.cookie = 'ssjd=1; path=/; max-age=2592000; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');
```

## Lo que no detiene {#what-it-does-not-stop}

La cookie no contiene ningún secreto y no puede ser `HttpOnly`, porque la escribe JavaScript. Un bot que la establezca a mano pasará: el filtro solo descarta a los clientes que no ejecutan ningún script, y el filtro de frecuencia sigue contando a todos.

## Consulta también {#see-also}

- [Cómo funciona](how-it-works.md#filters): los demás filtros.
- [Drivers de CAPTCHA](captcha.md): lo que ve un cliente desafiado.
