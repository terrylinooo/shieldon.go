# Die Middleware {#the-middleware}

[Gesamte Dokumentation](README.md)

Das Paket `github.com/terrylinooo/shieldon.go/middleware` schaltet die Firewall vor einen beliebigen `net/http`-Handler. `middleware.New` gibt eine `func(http.Handler) http.Handler` zurück, also genau die Form, die jeder Go-Router akzeptiert; siehe [Frameworks](frameworks.md). Diese Seite beschreibt, wie die Middleware auf jede Entscheidung reagiert, welche Optionen sie bietet, wie sie die Adresse des Clients hinter einem Proxy ermittelt, wie sie mit Sessions umgeht, welche Seiten sie ausliefert und wie diese aussehen, und was geschieht, wenn ein Store nicht erreichbar ist.

- [Was sie tut](#what-it-does)
- [Optionen](#options)
- [Hinter einem CDN oder Load Balancer](#behind-a-cdn-or-a-load-balancer)
- [Sessions](#sessions)
- [Die Seiten](#the-pages)
- [Wenn die Firewall nicht entscheiden kann](#when-the-firewall-cannot-decide)
- [Benachrichtigungen nach der Antwort](#alerts-after-the-response)

## Was sie tut {#what-it-does}

Erstellen Sie die Firewall einmalig beim Start (unter [Installation](installation.md#protect-your-routes) finden Sie ein vollständiges Programm) und umschließen Sie anschließend Ihren Handler:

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

Für jede Anfrage erzeugt die Middleware den `Visitor`, schickt ihn durch die Firewall und handelt gemäß der Entscheidung:

| Entscheidung | Antwort |
|---|---|
| allow | Ihr Handler bearbeitet die Anfrage. |
| challenge | 403 und eine Seite mit dem Formular des CAPTCHAs. Das Formular wird an dieselbe URL zurückgesendet; eine richtige Antwort hebt die temporäre Sperre des Besuchers auf, setzt seine Zähler zurück und leitet ihn (303) auf die ursprünglich angeforderte URL weiter. Bei einer falschen Antwort erscheint das Formular erneut, zusammen mit einem entsprechenden Hinweis. |
| deny | 403 und die Sperrseite, mit `Retry-After`, sofern die Sperre ein Ende hat. |
| queue | 503 und die Sperrseite („die Website ist ausgelastet“). |

Ohne CAPTCHA (`Options.Captcha` ist nil) erhält ein herausgeforderter Besucher die Sperrseite. Die Seiten werden mit `Cache-Control: no-store` und `X-Content-Type-Options: nosniff` ausgeliefert.

`Retry-After` wird immer dann gesendet, wenn der sichtbare Kontext der Entscheidung `retry_after` enthält (`inspection.ContextRetryAfter`, ein beliebiger Ganzzahltyp). Eine zeitlich begrenzte Sperre liefert diesen Wert, weshalb der Header bewusst auch bei den 403-Seiten mitgeschickt wird: Eine temporäre Sperre endet irgendwann, und Clients werten genau diesen Header bereits als „später wiederkommen“ aus. Das eingebaute Limit für gleichzeitig aktive Besucher (`filters.SessionLimitFilter`) stellt Besucher nur mit ihrer Position in die Warteschlange, daher enthält seine 503-Antwort kein `Retry-After`; eine eigene Warteschlangen-Stufe kann den Header ergänzen. Interne Grundcodes (wie `minutely_limit`) werden niemals angezeigt: Sie würden einem Scraper verraten, welches Limit er erreicht hat.

## Optionen {#options}

Erforderlich ist nur die Firewall. `New` gibt einen Fehler zurück, der `middleware.ErrInvalidOptions` umschließt, wenn die Firewall nil ist oder ein CAPTCHA ohne `Challenges` angegeben wird.

| Option | Standard | Funktion |
|---|---|---|
| `Visitors` | kein vertrauenswürdiger Proxy | Erzeugt den Besucher; siehe [unten](#behind-a-cdn-or-a-load-balancer). |
| `SessionID` | keine Session | Liefert die Session-ID der Anfrage für die Session-Filter. |
| `Captcha` | keines | Das CAPTCHA, das ein herausgeforderter Besucher löst; siehe [CAPTCHA-Treiber](captcha.md). |
| `Challenges` | keiner | Ein `middleware.ChallengeResolver`, der die Antworten prüft: `actions.NewResolveChallenge(...)` oder eine eigene Implementierung, die diesen umschließt. Zusammen mit `Captcha` erforderlich. |
| `FormOptions` | Englisch, keine Nonce | Die Sprache des CAPTCHAs, die CSP-Nonce der Seite und übersetzte Texte, jeweils pro Anfrage. |
| `Render` | `middleware.DefaultRender` | Schreibt die Sperr- und Herausforderungsseiten. |
| `Alerts` | keine | `alerts.DeferredAlerts`: Die Sperr-Benachrichtigungen der Anfrage werden erst versendet, wenn Ihr Handler zurückgekehrt und die Antwort ausgeliefert ist. |
| `Skip` | keine | Lässt eine Anfrage ungeprüft durch, wenn die Funktion true zurückgibt (etwa ein Health-Check oder Ihre eigenen Admin-Seiten). |
| `FailOpen` | false | Lässt eine Anfrage durch, wenn sie nicht inspiziert werden kann; siehe [unten](#when-the-firewall-cannot-decide). |
| `MaxFormBytes` | 64 KiB | Die maximale Größe des eingelesenen Antwort-Bodys. |
| `Logger` | `slog.Default()` | Erhält alles, was schiefgeht: einen Store, ein CAPTCHA, eine Seite. |

Die Middleware startet keine Goroutinen und hält keinen eigenen Zustand: Zähler, Sperren und bereits verwendete CAPTCHA-Tokens liegen in den Stores, die Sie den Stufen übergeben. Sie ist daher für die nebenläufige Nutzung sicher und verhält sich auf mehreren Servern, die sich diese Stores teilen, identisch ([Speicher](storage.md)).

## Hinter einem CDN oder Load Balancer {#behind-a-cdn-or-a-load-balancer}

Standardmäßig gilt `r.RemoteAddr` als Client. Hinter einem Proxy kommt jedoch jede Anfrage vom Proxy: Jede Sperre trifft ihn und damit alle Besucher. Teilen Sie der Middleware daher mit, welchen Proxys sie vertrauen soll:

```go
// Your own load balancers (addresses or CIDR ranges): the client is read
// from X-Forwarded-For, walking from the right past the trusted hops.
visitors, err := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})

// Behind an edge: its published ranges (shipped with the module) and your
// own proxies are trusted, and the client is read from the edge's header.
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})

shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

| Edge | Gelesener Header |
|---|---|
| `TrustedEdgeCloudflare` | `CF-Connecting-IP` |
| `TrustedEdgeAWS` | `X-Forwarded-For` (die zum Origin gerichteten Adressbereiche von CloudFront) |
| `TrustedEdgeGoogle` | `X-Forwarded-For`, ohne die eigene Adresse des Load Balancers |
| `TrustedEdgeAzure` | `X-Azure-SocketIP` (niemals das vom Client beschreibbare `X-Azure-ClientIP`) |

Ein Header wird nur ausgewertet, wenn die Verbindung von einer vertrauenswürdigen Adresse stammt; ein Client, der den Server direkt erreicht, kann seine Adresse also nicht selbst bestimmen. Um aktuellere Edge-Adressbereiche als die mitgelieferten zu verwenden, schreiben Sie diese mit `httpx.WriteEdgeRanges` aus einem regelmäßig laufenden Job, lesen sie mit `ranges := httpx.LoadEdgeRanges(edge, directory)` ein und übergeben `&ranges` als zweites Argument von `ForEdge`. Einzelheiten finden Sie unter [Edge-Firewalls](edge-firewalls.md#the-real-client-ip-behind-an-edge).

Schalten Sie keine „Real IP“-Middleware eines Routers (etwa `middleware.RealIP` von Chi) vor Shieldon: Sie überschreibt `r.RemoteAddr` anhand von Headern, die jeder Client senden kann.

## Sessions {#sessions}

Die Session-Filter (`filters.MultiSessionFilter`, `filters.SessionLimitFilter`) zählen anhand der Session-ID. Übergeben Sie der Middleware eine Funktion, die diese ausliest, entweder aus Ihrer Session-Bibliothek oder aus einem Cookie:

```go
SessionID: func(r *http.Request) string {
	if c, err := r.Cookie("session_id"); err == nil {
		return c.Value
	}
	return ""
},
```

Setzt die Session-Middleware den Cookie, muss sie vor der von Shieldon laufen. Eine Anfrage ohne Session zählt jedes Mal als neue Session; belassen Sie den Frequenzfilter daher vor den Session-Filtern.

## Die Seiten {#the-pages}

`DefaultRender` erzeugt schlichte englischsprachige Seiten mit `html/template`. Für das Erscheinungsbild und die Sprachen Ihrer Website übergeben Sie eine `RenderFunc`:

```go
var pages = template.Must(template.ParseFS(templates, "shieldon/*.html"))

Render: func(w io.Writer, page middleware.Page) error {
	if page.Challenge {
		return pages.ExecuteTemplate(w, "challenge.html", page)
	}
	return pages.ExecuteTemplate(w, "blocked.html", page)
},
```

Eine `Page` enthält den Status, die Entscheidung, den Besucher, `Retry` (die letzte Antwort war falsch), `RetryAfter` (in Sekunden oder 0), `Lang`, `Nonce` sowie für die Herausforderungsseite `Form` und `Styles` des CAPTCHAs:

- `Form` gehört in ein `<form method="post">`, zusammen mit einem versteckten Eingabefeld `middleware.ChallengeField` (`shieldon_challenge`) und einer Schaltfläche zum Absenden. Es handelt sich um vom CAPTCHA bereits maskiertes HTML; in `html/template` konvertieren Sie es mit `template.HTML(page.Form)`.
- `Styles` (die des Sliders) gehören in ein `<style>` im `<head>` der Seite, gegebenenfalls mit der Nonce (`template.CSS(page.Styles)`).
- Zeigen Sie dem Besucher nur `page.Verdict.VisibleContext()` (die Wartezeit, eine Position in der Warteschlange), niemals `Context()` oder `Detail()`, da diese Ihre Regeln offenlegen können.

`FormOptions` legt pro Anfrage die Sprache des CAPTCHAs (`Locale`, etwa `zh_TW`), die CSP-Nonce der Seite und die Texte des CAPTCHAs fest; dieselbe Sprache und Nonce werden an die Seite übergeben. Schlägt das Rendern fehl, wird dies protokolliert und durch eine schlichte Textseite mit demselben Status ersetzt.

## Wenn die Firewall nicht entscheiden kann {#when-the-firewall-cannot-decide}

Kann die Anfrage nicht inspiziert werden (die Datenbank ist ausgefallen, der Besucher lässt sich nicht erzeugen), wird der Fehler protokolliert und der Besucher erhält 503: Die Firewall arbeitet Fail Closed (im Zweifel blockieren), so wie im PHP-Projekt der Fehler die Anfrage abbricht. Mit `FailOpen: true` werden solche Anfragen stattdessen an Ihren Handler durchgereicht; das hält die Website während eines Ausfalls der Stores erreichbar, allerdings um den Preis, dass sie währenddessen ungeschützt ist.

`FailOpen` gilt nicht für Herausforderungen. Kann ein CAPTCHA sein Formular nicht erzeugen oder schlägt ein Regel-Store fehl, während eine Antwort geprüft wird, wird dies protokolliert und unabhängig von `FailOpen` mit 503 beantwortet: Fail Open (im Zweifel durchlassen) würde hier einen herausgeforderten Besucher an der Herausforderung vorbeilassen. Ist ein CAPTCHA-Anbieter (reCAPTCHA, Turnstile) während der Prüfung einer Antwort nicht erreichbar, zählt dies als falsche Antwort; der Besucher sieht das Formular also erneut, mit 403.

## Benachrichtigungen nach der Antwort {#alerts-after-the-response}

Ist `Options.Alerts` auf ein `alerts.DeferredAlerts` gesetzt, dessen Listener am Dispatcher der Firewall registriert sind, werden die Sperr-Benachrichtigungen einer Anfrage zurückgehalten und erst versendet, wenn Ihr Handler zurückgekehrt ist. Hat eine Anfrage Benachrichtigungen zu versenden, liefert die Middleware zuerst die Antwort aus, sodass der Besucher, dessen Anfrage die Sperre ausgelöst hat, seine Seite erhält, bevor Slack oder Telegram aufgerufen werden (PHP ruft aus demselben Grund `fastcgi_finish_request()` auf). Hinter einem `ResponseWriter`, der nicht flushen kann (ein Wrapper, der `http.Flusher` verbirgt und kein `Unwrap` besitzt), wartet der Client auf die Kanäle. Siehe [Benachrichtigungen](alerts.md).

## Siehe auch {#see-also}

- [Frameworks](frameworks.md): Die Middleware in Gin, Echo, Chi und weiteren Frameworks.
- [Ohne die Middleware](without-middleware.md): Ein eigener Handler.
- [Funktionsweise](how-it-works.md): Die Stufen und die Entscheidungen.
