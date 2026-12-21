# Come funziona {#how-it-works}

[Tutta la documentazione](README.md)

Questa pagina spiega cosa fa Shieldon con una richiesta: i termini che usa, i livelli, la pipeline di ispezione attraversata da ogni richiesta, i verdetti che può emettere, le regole e i filtri che li determinano e i ban che ne seguono.

## Terminologia {#terms}

| Termine | Significato |
|---|---|
| Fase (*Stage*) | Un passaggio della pipeline di ispezione: una regola o un filtro (`inspection.Stage`). |
| Regola (*Rule*) | Una fase che decide in base a come appare la richiesta (indirizzo, user agent, header, percorso). Package `inspection/checks`. |
| Filtro (*Filter*) | Una fase che decide in base a come si comporta il client nel tempo (i suoi conteggi). Package `inspection/filters`. |
| Verdetto (*Verdict*) | Ciò che decide una fase: consenti, nega, sfida o coda (`inspection.Verdict`). |
| Bloccata (*Blocked*) | Una richiesta che ha ricevuto qualsiasi verdetto diverso da consenti. |
| Crawler attendibile (*Trusted crawler*) | Un crawler di un motore di ricerca (Google, Bing e altri) verificato tramite DNS. |
| Ban temporaneo | Un ban che inizia quando una fase (di solito un filtro) sottopone una sfida a un visitatore; termina dopo un certo tempo oppure quando il visitatore risolve il CAPTCHA. |
| Ban permanente | Un ban che non termina mai da solo e che un CAPTCHA non può rimuovere: un ban per escalation, un ban manuale senza scadenza o un ban richiesto da una fase senza scadenza. Questi, insieme ai ban manuali con scadenza, vengono inviati ai [firewall edge](edge-firewalls.md). |
| Ban manuale | Un ban creato con `actions.BanIP`, con o senza scadenza. Un CAPTCHA non può rimuoverlo. |
| Ban richiesto da una fase | Un ban che una fase richiede quando nega l'accesso, come quello dell'honeypot: dura un giorno per impostazione predefinita, oppure non ha scadenza. |

## Livelli {#the-layers}

![Livelli di Shieldon: le richieste attraversano la blocklist edge (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) che scarta i client bannati, poi il middleware del firewall e la pipeline di ispezione della tua applicazione Go che restituiscono consenti, nega 403, sfida CAPTCHA o coda 503; i ban con scadenza restano nell'applicazione mentre i ban permanenti (per escalation, disattivati di default) e i ban manuali vengono inviati all'edge.](../../images/layers.svg)

Shieldon viene eseguito all'interno della tua applicazione, davanti ai tuoi handler. Un client sospetto riceve un CAPTCHA e un ban temporaneo; uno che insiste può essere bannato definitivamente, e i ban permanenti possono essere inviati al tuo [firewall edge](edge-firewalls.md), così che il client venga scartato prima di raggiungere i tuoi server.

## La pipeline di ispezione {#the-inspection-pipeline}

![Come una richiesta attraversa la pipeline di ispezione: le fasi vengono eseguite in ordine, prima la regola IP e le regole salvate, poi i crawler attendibili, l'honeypot, le sonde degli scanner e le altre regole, infine i filtri; decide la prima fase che restituisce un verdetto; consenti lascia passare la richiesta all'app, nega risponde 403, sfida mostra un CAPTCHA e avvia un ban temporaneo, coda risponde 503; una richiesta non decisa da alcuna fase viene consentita.](../../images/pipeline.svg)

Ogni richiesta diventa un `inspection.Visitor` (indirizzo, user agent, header, sessione, metodo, percorso), costruito da `httpx.VisitorFactory`. Il `shieldon.Firewall` lo fa passare attraverso la `inspection.InspectionPipeline`: le fasi che hai costruito, nell'ordine in cui le hai fornite. La prima fase che restituisce un verdetto decide; un visitatore che supera ogni fase viene consentito (`Verdict.Undecided()` segnala questo caso).

L'ordine adottato dal progetto PHP, un buon punto di partenza:

| Fase | Costruttore | In base a cosa decide |
|---|---|---|
| Regola IP | `checks.NewIPRule` | Liste di autorizzazione e di rifiuto IP (indirizzi e intervalli CIDR). |
| Lista delle regole | `checks.NewRuleListRule` | Le autorizzazioni e i ban salvati nello store delle regole. |
| Crawler attendibili | `checks.NewTrustedBotRule` | Motori di ricerca, verificati tramite DNS inverso e diretto. |
| Honeypot | `checks.NewHoneypotRule` | Una richiesta verso un [URL esca](honeypot.md). |
| Sonde degli scanner | `checks.NewProbeRule` | Un percorso provato dagli [scanner di vulnerabilità](scanner-probes.md). |
| User agent | `checks.NewUserAgentRule` | Frammenti di user agent da rifiutare. |
| Header | `checks.NewHeaderRule` | Valori di header da rifiutare, header che una richiesta deve possedere. |
| DNS inverso | `checks.NewRDNSRule` | Il nome DNS inverso del client. Disattivata nelle impostazioni predefinite di PHP. |
| Frequenza | `filters.NewFrequencyFilter` | Richieste al secondo, al minuto, all'ora e al giorno. |
| Cookie | `filters.NewCookieFilter` | Se il client ha eseguito uno script che imposta un cookie. |
| Referer | `filters.NewRefererFilter` | Richieste prive di `Referer`. |
| Sessioni per client | `filters.NewMultiSessionFilter` | Sessioni distinte per client. |
| Visitatori online | `filters.NewSessionLimitFilter` | Visitatori online contemporaneamente. |

Mantieni le regole prima dei filtri: un IP consentito o un crawler attendibile salta tutte le fasi successive alla propria regola. Una fase che non costruisci non costa nulla. `pipeline.Judge` controlla una disposizione delle fasi e segnala gli stessi errori segnalati dal pannello PHP (per esempio una fase che banna posta sopra una che consente); consulta [Componenti delle regole](rule-components.md).

## Verdetti {#verdicts}

| Verdetto | Costruttore | Cosa riceve il visitatore dal [middleware](middleware.md) |
|---|---|---|
| consenti | `inspection.Allow` | Il tuo handler. |
| nega | `inspection.Deny` | Una pagina 403. |
| sfida | `inspection.Challenge` | Una pagina 403 con un [CAPTCHA](captcha.md). Risolverlo rimuove il ban temporaneo del visitatore, azzera i suoi conteggi e lo rimanda alla pagina richiesta. |
| coda | `inspection.Queue` | Una pagina 503 che informa che il sito è occupato (il limite di utenti online). |

`Verdict.VisibleContext()` è ciò che un visitatore può vedere (`retry_after`, una `position` in coda); `Context()` e `Detail()` possono descrivere le tue regole e servono solo per i tuoi log. Verifica un verdetto con `IsAllowed()`, non confrontandolo con un valore tuo: una richiesta su cui nessuna fase decide è un'autorizzazione con motivazione vuota.

## Regole {#rules}

- **Regola IP**: indirizzi IPv4 e IPv6 e intervalli CIDR. Vince la lista di autorizzazione; `denyAll` rifiuta tutti quelli non consentiti.
- **Lista delle regole**: le autorizzazioni e i ban nello store delle regole (autorizzazioni e ban manuali, ban temporanei, i ban richiesti dalle fasi).
- **Crawler attendibili**: Google, Bing, Yahoo, Yandex, Facebook e Twitter (`checks.DefaultTrustedBots()`), più qualsiasi crawler aggiunto da te, verificati tramite DNS inverso e diretto. Un crawler attendibile viene consentito; gli impostori che usano il suo user agent vengono rifiutati. Ogni esito viene ricordato per indirizzo e i nuovi indirizzi vengono verificati entro un budget di lookup per client e complessivo, così un'ondata di finti crawler non può bloccare tutte le richieste in ricerche DNS. Forniscile un `dns.CachedResolver` sopra `dns.SystemResolver`.
- **Honeypot**: banna un client che richiede un URL esca; consulta [Honeypot](honeypot.md).
- **Sonde degli scanner**: rifiuta i percorsi provati dagli scanner, come `/.env` o `/wp-login.php`, e banna un client che continua a provare; consulta [Sonde degli scanner](scanner-probes.md).
- **User agent**: frammenti di user agent da rifiutare (per esempio crawler SEO e archiviatori) e, facoltativamente, uno user agent vuoto.
- **Header**: valori di header da rifiutare e header inviati da ogni browser che una richiesta deve possedere.
- **DNS inverso**: rifiuta gli hostname sotto i domini elencati e, facoltativamente, i client privi di hostname o il cui hostname non risolve all'indietro. Esegue una ricerca DNS per ogni nuovo indirizzo senza budget di lookup, quindi usala solo dietro qualcosa che limiti tali richieste, come una CDN o un limite di frequenza sul proxy.

## Filtri {#filters}

I filtri contano ciò che fa ciascun client e sottopongono una sfida al client che supera un limite:

- **Frequenza**: richieste al secondo, al minuto, all'ora e al giorno. Ogni limite è un `*int` in `filters.FrequencyConfig`; nil lo disattiva e `DefaultFrequencyConfig()` non ne imposta nessuno, quindi imposta quelli che ti servono. I valori predefiniti del progetto PHP sono 5, 60, 1.000 e 5.000.
- **Cookie**: un cookie impostato tramite JavaScript. Stampa `CookieFilter.Script(nonce)` nell'`<head>` delle tue pagine; un client che non lo esegue mai riceve una sfida. Consulta [Il cookie JavaScript](javascript-cookie.md).
- **Referer**: richieste prive di `Referer`.
- **Sessioni per client**: sessioni distinte per client (l'opzione `SessionID` del middleware).
- **Visitatori online**: visitatori online contemporaneamente. Invece di una sfida, un visitatore oltre il limite viene messo in coda (un 503). I visitatori sono contati per sessione, quindi un bot che scarta il cookie di sessione occupa un nuovo posto a ogni richiesta: mantieni il filtro di frequenza davanti.

Un client è un indirizzo IPv4 o una rete IPv6 (`/64` per impostazione predefinita, `IPv6Prefix` nella configurazione di ciascun filtro). I conteggi sono mantenuti nello store dei contatori, che ogni server deve condividere ([Archiviazione](storage.md)).

## Ban {#bans}

- **Ban temporanei** (`rules.NewTemporaryBans`, passati con `shieldon.WithTemporaryBans`). Un visitatore sfidato da una fase viene bannato per i secondi indicati (un'ora nelle impostazioni predefinite di PHP) e vede il CAPTCHA a ogni richiesta finché non lo risolve o il ban termina. Senza di essi, la sfida dura solo quanto la finestra che è scattata.
- **Escalation** (disattivata di default, come in PHP). Passa `rules.DefaultEscalation()` (o `rules.NewEscalation`) a `checks.NewRuleListRule`: un visitatore bannato che continua a inviare richieste in rapida successione (10 richieste, ciascuna al massimo 5 secondi dopo la precedente; una pausa di 1.800 secondi fa ripartire il conteggio) viene bannato definitivamente. Costa una scrittura per ogni richiesta proveniente da un visitatore bannato. Attivala con cautela: anche le persone reali possono farla scattare (chi ricarica la pagina di sfida, una single-page app che invia più richieste per vista, molti utenti dietro un unico indirizzo).
- **Ban manuali**: si creano con `actions.BanIP`; un CAPTCHA non può rimuoverli. `actions.UnbanIP` ne rimuove uno, `actions.AllowIP` consente un indirizzo.
- **Ban richiesti da una fase.** L'[honeypot](honeypot.md) e le [sonde degli scanner](scanner-probes.md) bannano direttamente il client; anche una tua fase può farlo, restituendo `inspection.Deny(reason, detail, ctx, inspection.BanFor(3600))` (oppure `inspection.BanForGood()`). Vengono salvati dal `rules.RequestedBans` che passi con `shieldon.WithRequestedBans`.

I ban vengono letti dalla fase della lista delle regole. Senza di essa, i ban temporanei vengono comunque salvati ma nulla agisce su di essi. I ban permanenti possono essere inviati ai [firewall edge](edge-firewalls.md).

## Eventi {#events}

Il firewall e le azioni emettono eventi (package `events`): `VisitorBlocked`, `IPBanned`, `BanEscalated`, `CaptchaPassed`, `IPUnbanned`, `IPAllowed`, `AllowRevoked`, `CountersReset`, `ExpiredPruned`, `SettingsUpdated` e `EdgeSynced`. Passa un `dispatch.EventDispatcher` con `shieldon.WithEvents` e mettiti in ascolto con `dispatch.On`:

```go
logBlocked := dispatch.On(func(ctx context.Context, e *events.VisitorBlocked) error {
	slog.InfoContext(ctx, "blocked", "ip", e.Visitor.IP(), "reason", e.Verdict.Reason())
	return nil
})
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatch.New(logBlocked)))
```

Per tenere un log delle richieste bloccate come fa il pannello PHP, scrivile con un `logs.Repository` (quello SQL è `sqlstore.NewLogRepository`) da un listener di questo tipo.

## Vedi anche {#see-also}

- [Il middleware](middleware.md) e [Framework](frameworks.md).
- [Configurazione](configuration.md): impostazioni di runtime e azioni.
