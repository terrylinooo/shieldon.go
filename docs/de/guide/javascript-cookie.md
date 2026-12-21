# Der JavaScript-Cookie {#the-javascript-cookie}

[Gesamte Dokumentation](README.md)

`filters.CookieFilter` fordert Clients heraus, die kein JavaScript ausführen. Diese Seite erklärt, wie Sie den Filter aktivieren, welches Skript den Cookie setzt, welche Anfragen ihn mitsenden (AJAX, Single-Page-Apps, andere Hosts, API-Clients) und was der Filter nicht verhindert. In den Standardeinstellungen des PHP-Projekts ist er deaktiviert.

## Aktivieren {#turning-it-on}

1. Erstellen Sie den Filter und fügen Sie ihn zusammen mit den übrigen Filtern nach den Regeln in die Pipeline ein:

   ```go
   cookieFilter, err := filters.NewCookieFilter(counters, clk, filters.DefaultCookieConfig())
   if err != nil {
   	log.Fatal(err)
   }
   pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), frequency, cookieFilter)
   ```

2. Geben Sie `cookieFilter.Script(nonce)` im `<head>` jeder Seite aus, die der Filter schützt, und zwar vor Ihren eigenen Skripten. Mit `html/template` übergeben Sie den Wert als `template.HTML`:

   ```go
   var page = template.Must(template.New("page").Parse(
   	`<!doctype html><html><head>{{.Cookie}}<script src="/app.js"></script></head><body>Hello</body></html>`))

   mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
   	// Pass your Content-Security-Policy nonce instead of "", if you have one.
   	page.Execute(w, map[string]any{"Cookie": template.HTML(cookieFilter.Script(""))})
   })
   ```

   Dies erzeugt ein einzelnes Inline-Skript, das den Cookie für 30 Tage setzt:

   ```html
   <script>document.cookie="ssjd=1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>
   ```

Der Browser sendet den Cookie anschließend mit jeder Anfrage an denselben Host, einschließlich `fetch`- und XHR-Aufrufen der Seite, sodass diese durchgelassen werden. Anfragen ohne Cookie werden pro Client gezählt: `Limit` (5) davon werden innerhalb von `Window` Sekunden (einer Stunde) durchgelassen, da ein Erstbesuch noch keinen Cookie hat; die nächste wird herausgefordert, und der Client wird wie jeder andere herausgeforderte Besucher gesperrt. Mit `CookieConfig.Name` und `Value` ändern Sie den Cookie (einfache Tokens aus Buchstaben, Ziffern, `_` und `-`).

## AJAX und APIs {#ajax-and-apis}

Entscheidend ist, ob der Client das Skript ausgeführt hat, nicht, ob es sich um eine AJAX-Anfrage handelt:

| Anfrage | Hat sie den Cookie? |
|---|---|
| `fetch` / XHR von einer Seite, die das Skript ausgegeben hat | Ja, auf demselben Host. |
| Eine Single-Page-App auf demselben Host, deren HTML nicht von Ihrem Go-Code gerendert wird | Nur wenn die App den Cookie selbst setzt (siehe unten). |
| Ein Frontend auf einem anderen Host (`app.example.com` ruft `api.example.com` auf) | Nein: Der Cookie wird nur für den Host der Seite gesetzt. |
| curl, mobile Apps, Webhooks, andere Server, API-Clients | Nein. |

Clients ohne Cookie werden nach `Limit` Anfragen herausgefordert und erhalten die Herausforderungsseite, die ein API-Client nicht lösen kann. Die Stufen gelten für jede Anfrage, die die Middleware verarbeitet; geben Sie den Routen für solche Clients daher eine eigene Firewall mit einer Pipeline ohne den Cookie-Filter:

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

## Ein Frontend, das nicht von Go gerendert wird {#a-front-end-not-rendered-by-go}

Ein Frontend, dessen HTML nicht von Ihrem Go-Code gerendert wird, setzt vor seiner ersten Anfrage denselben Cookie mit dem Namen und Wert aus `CookieConfig`:

```js
document.cookie = 'ssjd=1; path=/; max-age=2592000; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');
```

## Was der Filter nicht verhindert {#what-it-does-not-stop}

Der Cookie enthält kein Geheimnis und kann nicht `HttpOnly` sein, da JavaScript ihn schreibt. Ein Bot, der ihn von Hand setzt, wird durchgelassen: Der Filter sortiert nur Clients aus, die überhaupt kein Skript ausführen, und der Frequenzfilter zählt weiterhin alle.

## Siehe auch {#see-also}

- [Funktionsweise](how-it-works.md#filters): die übrigen Filter.
- [CAPTCHA-Treiber](captcha.md): was ein herausgeforderter Client sieht.
