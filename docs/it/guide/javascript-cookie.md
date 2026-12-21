# Il cookie JavaScript {#the-javascript-cookie}

[Tutta la documentazione](README.md)

`filters.CookieFilter` sottopone una sfida ai client che non eseguono JavaScript. Questa pagina spiega come attivarlo, lo script che imposta il cookie, quali richieste lo inviano (AJAX, single-page app, altri host, client API) e cosa il filtro non blocca. Nelle impostazioni predefinite del progetto PHP è disattivato.

## Attivazione {#turning-it-on}

1. Crea il filtro e inseriscilo nella pipeline, insieme agli altri filtri, dopo le regole:

   ```go
   cookieFilter, err := filters.NewCookieFilter(counters, clk, filters.DefaultCookieConfig())
   if err != nil {
   	log.Fatal(err)
   }
   pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), frequency, cookieFilter)
   ```

2. Stampa `cookieFilter.Script(nonce)` nell'`<head>` di ogni pagina protetta dal filtro, prima dei tuoi script. Con `html/template`, passalo come `template.HTML`:

   ```go
   var page = template.Must(template.New("page").Parse(
   	`<!doctype html><html><head>{{.Cookie}}<script src="/app.js"></script></head><body>Hello</body></html>`))

   mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
   	// Pass your Content-Security-Policy nonce instead of "", if you have one.
   	page.Execute(w, map[string]any{"Cookie": template.HTML(cookieFilter.Script(""))})
   })
   ```

   Stampa un unico script inline, che imposta il cookie per 30 giorni:

   ```html
   <script>document.cookie="ssjd=1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>
   ```

Da quel momento il browser invia il cookie con ogni richiesta verso lo stesso host, comprese le chiamate `fetch` e XHR effettuate dalla pagina, che quindi passano. Le richieste prive del cookie vengono contate per client: ne passano `Limit` (5) entro `Window` secondi (un'ora), perché alla prima visita il cookie non c'è ancora; la successiva riceve una sfida e il client viene bannato come qualsiasi altro visitatore sfidato. `CookieConfig.Name` e `Value` modificano il cookie (semplici token composti da lettere, cifre, `_` e `-`).

## AJAX e API {#ajax-and-apis}

Ciò che conta è se il client ha eseguito lo script, non se la richiesta è AJAX:

| Richiesta | Ha il cookie? |
|---|---|
| `fetch` / XHR da una pagina che ha stampato lo script | Sì, sullo stesso host. |
| Una single-page app il cui HTML non viene generato dal tuo codice Go, sullo stesso host | Solo se l'app imposta il cookie da sé (vedi sotto). |
| Un front-end su un altro host (`app.example.com` che chiama `api.example.com`) | No: il cookie viene impostato solo per l'host della pagina. |
| curl, app mobile, webhook, altri server, client API | No. |

I client privi del cookie ricevono una sfida dopo `Limit` richieste e vedono la pagina di sfida, che un client API non è in grado di risolvere. Le fasi si applicano a ogni richiesta su cui viene eseguito il middleware, quindi assegna alle route di questi client un firewall dedicato, costruito a partire da una pipeline senza il filtro del cookie:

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

## Un front-end non generato da Go {#a-front-end-not-rendered-by-go}

Un front-end il cui HTML non viene generato dal tuo codice Go imposta lo stesso cookie prima della sua prima richiesta, con il nome e il valore di `CookieConfig`:

```js
document.cookie = 'ssjd=1; path=/; max-age=2592000; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');
```

## Cosa non blocca {#what-it-does-not-stop}

Il cookie non contiene alcun segreto e non può essere `HttpOnly`, dato che viene scritto da JavaScript. Un bot che lo imposta manualmente passa: il filtro scarta soltanto i client che non eseguono alcuno script, mentre il filtro di frequenza continua a contare tutti.

## Vedi anche {#see-also}

- [Come funziona](how-it-works.md#filters): gli altri filtri.
- [Driver CAPTCHA](captcha.md): cosa vede un client sottoposto a sfida.
