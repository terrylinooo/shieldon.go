# Configurazione {#configuration}

[Tutta la documentazione](README.md)

Shieldon for Go non ha un file di configurazione: ogni fase, store e opzione è un argomento del costruttore o una struct di configurazione, quindi il compilatore li verifica. Questa pagina elenca le opzioni e i valori predefiniti di ciascuna fase. Descrive poi le impostazioni di runtime che una tua pagina di amministrazione può modificare mentre il sito è in funzione, le azioni che bannano e consentono gli indirizzi e le pagine mostrate ai visitatori con le relative traduzioni.

## Le fasi {#the-stages}

Ogni fase riceve le proprie opzioni nel costruttore. Una funzione `Default...Config()` restituisce i valori predefiniti del progetto PHP, che puoi modificare campo per campo. Una fase che non costruisci non costa nulla.

| Fase | Costruttore | Opzioni e valori predefiniti |
|---|---|---|
| Regola IP | `checks.NewIPRule(allow, deny, denyAll)` | Indirizzi e intervalli CIDR, IPv4 e IPv6. Vince la lista di autorizzazione; `denyAll` nega l'accesso a chiunque non sia consentito. |
| Lista delle regole | `checks.NewRuleListRule(ruleStore, clk, escalation)` | Con `escalation` nil non c'è mai escalation. Con un puntatore a `rules.DefaultEscalation()` il client viene bannato definitivamente alla decima richiesta, ciascuna al massimo 5 secondi dopo la precedente; una pausa di 1.800 secondi fa ripartire il conteggio. |
| Crawler attendibili | `checks.NewTrustedBotRule(resolver, counters, clk, cfg)` | `checks.DefaultTrustedBotConfig()`: Google, Bing, Yahoo, Yandex, Facebook e Twitter, con gli impostori rifiutati. Consente 10 lookup al minuto per client e 100 in totale. I client verificati vengono ricordati per un'ora, gli impostori per 5 minuti. |
| Honeypot | `checks.NewHoneypotRule(traps, cfg)` | `checks.DefaultHoneypotConfig()`: un ban di un giorno; le richieste cross-site non vengono bannate. Consulta [Honeypot](honeypot.md). |
| Sonde degli scanner | `checks.NewProbeRule(catalogue, cfg)` | `checks.DefaultProbeConfig()`: un ban di un giorno alla terza sonda entro 10 minuti; le richieste cross-site non vengono bannate. Consulta [Sonde degli scanner](scanner-probes.md). |
| User agent | `checks.NewUserAgentRule(deny, denyEmpty)` | Frammenti di user agent da rifiutare e se rifiutare uno user agent vuoto. |
| Header | `checks.NewHeaderRule(deny, require)` | I `[]checks.HeaderFragments` da rifiutare e i nomi degli header che una richiesta deve avere. |
| DNS inverso | `checks.NewRDNSRule(resolver, deny, requireHostname, requireForwardMatch)` | Domini da rifiutare e se un client deve avere un hostname che risolva all'indietro. Disattivata nei valori predefiniti del progetto PHP. |
| Frequenza | `filters.NewFrequencyFilter(counters, clk, cfg)` | `filters.DefaultFrequencyConfig()` disattiva ogni limite; imposta `PerSecond`, `PerMinute`, `PerHour` e `PerDay` (`*int`). Il progetto PHP usa 5, 60, 1.000 e 5.000. |
| Cookie | `filters.NewCookieFilter(counters, clk, cfg)` | `filters.DefaultCookieConfig()`: cookie `ssjd=1`, 5 richieste all'ora senza il cookie. Consulta [Il cookie JavaScript](javascript-cookie.md). |
| Referer | `filters.NewRefererFilter(counters, clk, cfg)` | `filters.DefaultRefererConfig()`: 10 richieste all'ora senza `Referer`. |
| Sessioni per client | `filters.NewMultiSessionFilter(counters, cfg)` | `filters.DefaultMultiSessionConfig()`: 5 sessioni all'ora per client. |
| Visitatori online | `filters.NewSessionLimitFilter(counters, cfg)` | `filters.DefaultSessionLimitConfig()`: 1.000 visitatori, ciascuno considerato online per 300 secondi dopo la sua ultima richiesta. |

Tutti i filtri, i crawler attendibili e i ban che attendono più richieste contano un client IPv6 in base alla sua rete, `/64` per impostazione predefinita. Per i filtri e i crawler attendibili la rete si imposta con `IPv6Prefix` nella rispettiva configurazione. Per i ban che attendono si imposta con l'ultimo argomento di `rules.NewRequestedBans`.

Il firewall riceve come opzioni i ban che seguono un verdetto:

```go
bans, err := rules.NewTemporaryBans(ruleStore, clk, rules.DefaultTemporaryBanSeconds) // an hour
if err != nil {
	log.Fatal(err)
}
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithTemporaryBans(bans),
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)),
)
```

`WithEvents` aggiunge un dispatcher ([Come funziona](how-it-works.md#events)) e `WithClock` un orologio per i test (`clock.NewFrozenAt`).

## Impostazioni di runtime {#run-time-settings}

Il pannello di amministrazione del progetto PHP modifica il firewall mentre il sito è in funzione: ban, autorizzazioni, limiti, ordine delle fasi. Il pannello è una funzionalità Laravel, ma ciò che richiama è Core, e questo modulo lo porta tutto in Go. Il package `settings` contiene ciò che modifica la pagina Settings e il package `actions` fa ciò che fanno i pulsanti del pannello. Su queste basi puoi costruire le tue pagine di amministrazione, la tua CLI o la tua API.

`settings.DefaultSchema()` elenca ogni impostazione modificata dal pannello PHP (`filters.frequency.per_minute`, `bans.temporary_seconds`, `rules.ip.allow`, `captcha.driver`, i campi dei provider edge, ...), ciascuna tipizzata e con i propri limiti. `With` aggiunge impostazioni tue. `settings.Resolve` sovrappone i valori salvati alla tua configurazione statica, e il risultato si legge con getter tipizzati:

```go
ctx := context.Background()
var db *sqlstore.Database // your database
store := sqlstore.NewSettingsRepository(db)
schema := settings.DefaultSchema()
static := map[string]any{"filters": map[string]any{"frequency": map[string]any{"per_minute": 60}}}

box, err := settings.NewAESGCMBox([]byte(os.Getenv("SHIELDON_SETTINGS_KEY"))) // 32 bytes
if err != nil {
	log.Fatal(err)
}
update := actions.NewUpdateSettings(store, schema, actions.UpdateSettingsConfig{Static: static, Secrets: box})
current, err := update.Update(ctx, map[string]any{"filters.frequency.per_minute": 30}, nil)
if err != nil {
	log.Fatal(err) // an *settings.InvalidSettingError names the setting
}
perMinute, err := current.NullableInt("filters.frequency.per_minute", nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(*perMinute)
```

- Un valore rifiutato dallo schema restituisce un `*settings.InvalidSettingError` che incapsula `settings.ErrInvalidSetting`; il suo campo `Key` indica l'impostazione.
- Le credenziali (i segreti dei provider edge) vengono salvate solo come credenziali sigillate da un `settings.SecretBox`. `settings.NewAESGCMBox` le sigilla con AES-256-GCM usando una chiave di 32 byte che conservi fuori dal database, e `Settings.Secret` le apre. Un valore sigillato con un'altra chiave viene letto come `settings.ErrUnreadableSecret`, mai come dati privi di senso.
- Un servizio PHP e uno Go che condividono la tabella delle impostazioni non possono aprire le credenziali l'uno dell'altro. Il progetto PHP le sigilla con l'encrypter di Laravel, mentre `AESGCMBox` usa `aesgcm1:` + AES-256-GCM. Fornisci a entrambi un `SecretBox` che entrambi possano aprire (per esempio uno che richiami lo stesso KMS), oppure tieni le credenziali nella configurazione statica. Le impostazioni non cifrate vengono condivise così come sono.
- `UpdateSettingsConfig.Check` esegue un tuo controllo sulle impostazioni prima che vengano salvate e può rifiutarle.
- Quando le impostazioni cambiano, ricostruisci le fasi a partire da quelle risolte: il firewall in sé non contiene impostazioni.

## Azioni {#actions}

Ogni azione riceve i propri store nel costruttore, emette il proprio evento (con un dispatcher nil non ne emette nessuno) e convalida il proprio input. Gli errori incapsulano `actions.ErrInvalidArgument`.

| Azione | Cosa fa | Evento |
|---|---|---|
| `NewBanIP(...).Ban(ctx, ip)`, `.BanFor(ctx, ip, seconds)` | Banna un indirizzo, definitivamente o per un certo tempo. | `IPBanned` |
| `NewUnbanIP(...).Unban(ctx, ip)` | Rimuove un ban. | `IPUnbanned` |
| `NewAllowIP(...).Allow(ctx, ip)`, `.AllowFor(...)` | Consente a un indirizzo di superare ogni fase. | `IPAllowed` |
| `NewRevokeAllow(...).Revoke(ctx, ip)` | Revoca un'autorizzazione. | `AllowRevoked` |
| `NewResetCounters(...).Reset(ctx, ip)` | Azzera i conteggi di un client. | `CountersReset` |
| `NewResolveChallenge(...).Resolve(...)` | Verifica la risposta a un CAPTCHA e rimuove il ban temporaneo. | `CaptchaPassed` |
| `NewPruneExpired(...).Prune(ctx, &days)` | Rimuove le regole scadute e i log vecchi. | `ExpiredPruned` |
| `NewUpdateSettings(...).Update(ctx, values, forget)` | Convalida e salva le impostazioni. | `SettingsUpdated` |
| `NewArrangePipeline(...).Arrange(...)` | Salva l'ordine delle fasi e la loro attivazione, dopo il controllo dell'ordine. | `SettingsUpdated` |
| `NewKeepOffEdge(...).Keep(ctx, ranges)` | Esclude degli intervalli dalle liste edge. | `SettingsUpdated` |
| `NewSyncEdge(...).Sync(ctx, dryRun)` | Esegue la sincronizzazione edge e la registra. | `EdgeSynced` |

Un ban manuale non viene mai rimosso da un CAPTCHA e, con o senza scadenza, viene inviato ai [firewall edge](edge-firewalls.md).

## Pagine e traduzioni {#pages-and-translations}

Il [middleware](middleware.md#the-pages) scrive la pagina di blocco (403, oppure 503 per una coda) e la pagina di sfida con `middleware.DefaultRender`, che produce semplici pagine in inglese. Per adattarle all'aspetto e alle lingue del tuo sito:

- `Options.Render` accetta una `middleware.RenderFunc` che scrive le pagine con i tuoi template, a partire da una `middleware.Page`.
- `Options.FormOptions` restituisce, per ogni richiesta, la lingua del CAPTCHA (`Locale`, come `zh_TW`), il nonce CSP della pagina e i testi del CAPTCHA per chiave (`image.label`, `pow.working`, `slider.hint`, ...). Per una chiave mancante viene usato il testo inglese del driver. La stessa lingua e lo stesso nonce vengono passati alla pagina.
- Gli [avvisi](alerts.md#wording) prendono i propri testi da `alerts.ComposerConfig.Messages` o da `MessagesFunc`.

## Vedi anche {#see-also}

- [Come funziona](how-it-works.md): cosa decide ciascuna fase.
- [Componenti delle regole](rule-components.md): l'ordine delle fasi a runtime.
- [Estensione](extending.md#your-own-settings): impostazioni personalizzate.
