# Il middleware {#the-middleware}

[Tutta la documentazione](README.md)

Il pacchetto `github.com/terrylinooo/shieldon.go/middleware` esegue il firewall davanti a qualsiasi handler `net/http`. `middleware.New` restituisce una `func(http.Handler) http.Handler`, la forma accettata da ogni router Go; consulta [Framework](frameworks.md). Questa pagina spiega come il middleware gestisce ciascun verdetto e descrive le sue opzioni, l'indirizzo del client dietro un proxy, le sessioni, le pagine e il loro aspetto, oltre a cosa succede quando uno store non è disponibile.

- [Cosa fa](#what-it-does)
- [Opzioni](#options)
- [Dietro una CDN o un load balancer](#behind-a-cdn-or-a-load-balancer)
- [Sessioni](#sessions)
- [Le pagine](#the-pages)
- [Quando il firewall non può decidere](#when-the-firewall-cannot-decide)
- [Avvisi dopo la risposta](#alerts-after-the-response)

## Cosa fa {#what-it-does}

Crea il firewall una sola volta, all'avvio (in [Installazione](installation.md#protect-your-routes) trovi un programma completo), poi avvolgi il tuo handler:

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

Per ogni richiesta, il middleware costruisce il `Visitor`, lo fa passare attraverso il firewall e agisce in base al verdetto:

| Verdetto | Risposta |
|---|---|
| allow | Il tuo handler gestisce la richiesta. |
| challenge | 403 e una pagina con il modulo del CAPTCHA. Il modulo viene inviato allo stesso URL. Se la risposta è corretta, il middleware rimuove il ban temporaneo del visitatore, azzera i suoi conteggi e lo reindirizza (303) all'URL richiesto. Se è errata, il modulo viene mostrato di nuovo insieme a un messaggio di errore. |
| deny | 403 e la pagina di blocco, con `Retry-After` quando il blocco ha una scadenza. |
| queue | 503 e la pagina di blocco («il sito è occupato»). |

Senza un CAPTCHA (`Options.Captcha` nil), un visitatore sfidato riceve la pagina di blocco. Le pagine vengono inviate con `Cache-Control: no-store` e `X-Content-Type-Options: nosniff`.

`Retry-After` viene inviato ogni volta che il contesto visibile del verdetto contiene `retry_after` (`inspection.ContextRetryAfter`, di qualsiasi tipo intero). Un ban con scadenza lo imposta, quindi l'header accompagna volutamente anche le pagine 403: un ban temporaneo ha una fine, e `Retry-After` è l'header che i client già leggono per «riprova più tardi». Il limite di visitatori online integrato (`filters.SessionLimitFilter`) mette in coda indicando solo la posizione del visitatore, quindi il suo 503 non include `Retry-After`; una tua fase che mette in coda può aggiungerlo. I codici di motivazione interni (come `minutely_limit`) non vengono mai mostrati, perché rivelerebbero a uno scraper quale limite ha raggiunto.

## Opzioni {#options}

Solo il firewall è obbligatorio. `New` restituisce un errore che incapsula `middleware.ErrInvalidOptions` quando il firewall è nil oppure quando viene fornito un CAPTCHA senza `Challenges`.

| Opzione | Predefinito | Cosa fa |
|---|---|---|
| `Visitors` | nessun proxy attendibile | Costruisce il visitatore; consulta [più avanti](#behind-a-cdn-or-a-load-balancer). |
| `SessionID` | nessuna sessione | Restituisce l'id di sessione della richiesta, per i filtri di sessione. |
| `Captcha` | nessuno | Il CAPTCHA che un visitatore sfidato deve risolvere; consulta [Driver CAPTCHA](captcha.md). |
| `Challenges` | nessuno | Un `middleware.ChallengeResolver` che verifica le risposte: `actions.NewResolveChallenge(...)` oppure un tuo resolver che lo incapsula. Obbligatorio con `Captcha`. |
| `FormOptions` | inglese, nessun nonce | La lingua del CAPTCHA, il nonce CSP della pagina e i testi tradotti, per ogni richiesta. |
| `Render` | `middleware.DefaultRender` | Genera le pagine di blocco e di sfida. |
| `Alerts` | nessuno | `alerts.DeferredAlerts`: gli avvisi di ban della richiesta vengono inviati dopo che il tuo handler ha terminato e la risposta è stata inviata al client (flush). |
| `Skip` | nessuno | Quando restituisce true, lascia passare la richiesta senza ispezionarla (un health check, le tue pagine di amministrazione). |
| `FailOpen` | false | Lascia passare una richiesta quando non può essere ispezionata; consulta [più avanti](#when-the-firewall-cannot-decide). |
| `MaxFormBytes` | 64 KiB | La dimensione massima del corpo di una risposta al CAPTCHA che viene letta. |
| `Logger` | `slog.Default()` | Riceve gli errori: di uno store, di un CAPTCHA, di una pagina. |

Il middleware non avvia goroutine e non mantiene uno stato proprio: i conteggi, i ban e i token CAPTCHA già usati si trovano negli store che fornisci alle fasi. È quindi sicuro per l'uso concorrente e funziona allo stesso modo su più server che condividono quegli store ([Archiviazione](storage.md)).

## Dietro una CDN o un load balancer {#behind-a-cdn-or-a-load-balancer}

Per impostazione predefinita il client è `r.RemoteAddr`. Dietro un proxy, però, ogni richiesta proviene dal proxy: ogni ban ricade su di esso, e quindi su tutti. Indica al middleware di quali proxy fidarsi:

```go
// Your own load balancers (addresses or CIDR ranges): the client is read
// from X-Forwarded-For, walking from the right past the trusted hops.
visitors, err := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})

// Behind an edge: its published ranges (shipped with the module) and your
// own proxies are trusted, and the client is read from the edge's header.
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})

shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

| Edge | Header letto |
|---|---|
| `TrustedEdgeCloudflare` | `CF-Connecting-IP` |
| `TrustedEdgeAWS` | `X-Forwarded-For` (gli intervalli di CloudFront rivolti all'origine) |
| `TrustedEdgeGoogle` | `X-Forwarded-For`, escluso l'indirizzo del load balancer stesso |
| `TrustedEdgeAzure` | `X-Azure-SocketIP` (mai `X-Azure-ClientIP`, che il client può impostare a piacere) |

Un header viene letto solo quando la connessione proviene da un indirizzo attendibile, così un client che raggiunge direttamente il server non può dichiarare un indirizzo a sua scelta. Per usare intervalli edge più aggiornati di quelli inclusi, scrivili con `httpx.WriteEdgeRanges` da un job pianificato, leggili con `ranges := httpx.LoadEdgeRanges(edge, directory)` e passa `&ranges` come secondo argomento di `ForEdge`. Trovi i dettagli in [Firewall edge](edge-firewalls.md#the-real-client-ip-behind-an-edge).

Non mettere il middleware «real IP» di un router (come `middleware.RealIP` di Chi) davanti a Shieldon: riscrive `r.RemoteAddr` a partire da header che qualsiasi client può inviare.

## Sessioni {#sessions}

I filtri di sessione (`filters.MultiSessionFilter`, `filters.SessionLimitFilter`) contano per id di sessione. Fornisci al middleware una funzione che lo legga dalla tua libreria di sessioni o da un cookie:

```go
SessionID: func(r *http.Request) string {
	if c, err := r.Cookie("session_id"); err == nil {
		return c.Value
	}
	return ""
},
```

Se il middleware di sessione imposta il cookie, deve essere eseguito prima di quello di Shieldon. Una richiesta senza sessione viene contata ogni volta come una sessione nuova, quindi mantieni il filtro di frequenza davanti ai filtri di sessione.

## Le pagine {#the-pages}

`DefaultRender` genera semplici pagine in inglese con `html/template`. Per adattarle all'aspetto e alle lingue del tuo sito, passa una `RenderFunc`:

```go
var pages = template.Must(template.ParseFS(templates, "shieldon/*.html"))

Render: func(w io.Writer, page middleware.Page) error {
	if page.Challenge {
		return pages.ExecuteTemplate(w, "challenge.html", page)
	}
	return pages.ExecuteTemplate(w, "blocked.html", page)
},
```

Una `Page` contiene il codice di stato, il verdetto, il visitatore, `Retry` (l'ultima risposta era errata), `RetryAfter` (in secondi, oppure 0), `Lang`, `Nonce` e, per la pagina di sfida, il `Form` e gli `Styles` del CAPTCHA:

- `Form` va inserito dentro `<form method="post">`, insieme a un input nascosto `middleware.ChallengeField` (`shieldon_challenge`) e a un pulsante di invio. È HTML già sottoposto a escape dal CAPTCHA; in `html/template`, convertilo con `template.HTML(page.Form)`.
- `Styles` (quelli del puzzle a scorrimento) va in un `<style>` nell'`<head>` della pagina, con il nonce quando presente (`template.CSS(page.Styles)`).
- Mostra al visitatore solo `page.Verdict.VisibleContext()` (il tempo di attesa, la posizione in coda), mai `Context()` o `Detail()`, che possono rivelare le tue regole.

`FormOptions` imposta per ogni richiesta la lingua del CAPTCHA (`Locale`, come `zh_TW`), il nonce CSP della pagina e i testi del CAPTCHA; la stessa lingua e lo stesso nonce vengono passati alla pagina. Se il rendering fallisce, l'errore viene registrato nel log e la pagina viene sostituita da una pagina di testo semplice con lo stesso codice di stato.

## Quando il firewall non può decidere {#when-the-firewall-cannot-decide}

Quando la richiesta non può essere ispezionata (il database non è raggiungibile, il visitatore non può essere costruito), l'errore viene registrato nel log e il visitatore riceve 503: il firewall è fail-closed, così come quello PHP lascia che l'errore interrompa la richiesta. Con `FailOpen: true`, invece, queste richieste arrivano comunque al tuo handler: il sito resta attivo durante un'interruzione degli store, ma senza alcuna protezione finché dura.

`FailOpen` non si applica alle sfide. Se un CAPTCHA non riesce a generare il proprio modulo, o se uno store delle regole fallisce mentre viene verificata una risposta, l'errore viene registrato nel log e la risposta è 503, qualunque sia il valore di `FailOpen`: comportarsi in modo fail-open in quel punto permetterebbe a un visitatore sfidato di aggirare la sfida. Se un provider CAPTCHA (reCAPTCHA, Turnstile) non è raggiungibile durante la verifica di una risposta, questa viene considerata errata, quindi il visitatore vede di nuovo il modulo con un 403.

## Avvisi dopo la risposta {#alerts-after-the-response}

Se `Options.Alerts` è impostato su un `alerts.DeferredAlerts` i cui listener sono registrati sul dispatcher del firewall, gli avvisi di ban di una richiesta vengono trattenuti e inviati dopo che il tuo handler ha terminato. Quando una richiesta ha avvisi da inviare, il middleware esegue prima il flush della risposta, così il visitatore la cui richiesta ha causato il ban riceve la pagina prima che vengano contattati Slack o Telegram (PHP chiama `fastcgi_finish_request()` per lo stesso motivo). Dietro un `ResponseWriter` che non supporta il flush (un wrapper che nasconde `http.Flusher` e non ha `Unwrap`), il client deve attendere l'invio ai canali. Consulta [Avvisi](alerts.md).

## Vedi anche {#see-also}

- [Framework](frameworks.md): il middleware in Gin, Echo, Chi e altri.
- [Senza il middleware](without-middleware.md): un handler scritto da te.
- [Come funziona](how-it-works.md): le fasi e i verdetti.
