# Honeypot {#honeypot}

[Tutta la documentazione](README.md)

Gli scanner estraggono gli endpoint API dagli script di un sito e li provano. L'honeypot gliene offre alcuni da trovare: URL esca che sembrano endpoint di pagamento, ordini e account, nascosti nel tuo JavaScript compilato, che nessuna persona richiede mai.

![L'honeypot: un TrapGenerator scrive i percorsi esca in shieldon-honeypot.json; la tua build inserisce nel JavaScript compilato codice esca che li nomina; uno scanner che richiede un percorso esca viene rifiutato e bannato, mentre una richiesta cross-site di un browser viene rifiutata e registrata nei log ma, per impostazione predefinita, non bannata.](../../images/honeypot.svg)

## Configurazione {#setting-it-up}

Crea il file trappola una sola volta con `honeypot.TrapGenerator` e salvalo con `honeypot.TrapFile`. Inserisci `checks.HoneypotRule` nella pipeline dopo la regola IP, le regole salvate e i crawler attendibili, e fornisci al firewall un `rules.RequestedBans` in cui salvare i ban richiesti dalla fase:

```go
traps := honeypot.NewTrapFile("/var/lib/myapp/shieldon-honeypot.json")
if !traps.Exists() {
	// 12 traps from the default keywords, drawn with crypto/rand.
	set, err := honeypot.NewTrapGenerator(nil).Generate(12, honeypot.DefaultKeywords(), nil, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	if err := traps.Write(set); err != nil {
		log.Fatal(err)
	}
}

day := int64(86400) // nil bans for good
trapRule, err := checks.NewHoneypotRule(traps, checks.HoneypotConfig{BanSeconds: &day})
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), trapRule /* ... */)
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, nil, 64)))
```

La tua build deve inserire i percorsi nei tuoi script: `traps.Load().Traps()` li elenca (`Load` restituisce nil quando il file manca o non è utilizzabile, e `Problem()` ne indica il motivo). Il terzo argomento del generatore permette di escludere i percorsi serviti dalla tua app. Ogni richiesta deve raggiungere il firewall, che corrisponda a una route o meno, quindi avvolgi l'intero router con il [middleware](middleware.md).

## Cosa fa una trappola {#what-a-trap-does}

Una richiesta a una trappola, con qualsiasi metodo, viene rifiutata e l'indirizzo viene bannato per `BanSeconds` (un giorno per impostazione predefinita; nil per un ban definitivo, che viene anche inviato ai [firewall edge](edge-firewalls.md)). La richiesta viene registrata nei log con la motivazione `honeypot` e genera un [avviso](alerts.md) `honeypot_ban`.

## Richieste che non comportano un ban {#hits-that-do-not-ban}

Alcune richieste vengono rifiutate senza ban, così nessuno può rivolgere l'honeypot contro i tuoi visitatori:

- Una richiesta del browser che non sia un fetch eseguito dagli script del sito stesso: vengono bannate solo le richieste con `Sec-Fetch-Site` `same-origin` (o `none`), `Sec-Fetch-Dest` `empty`, `Sec-Fetch-Mode` `cors` (o `same-origin`) e senza `Sec-Purpose`. Un `<img>` su un altro sito che punta a una trappola, un link a una trappola e un `<a ping>` o un `<link rel=prefetch>` nell'HTML pubblicato dai tuoi utenti non fanno bannare nessuno. Una richiesta senza nessuno di questi header (scanner, script, client da riga di comando) viene bannata, a meno che non invii `Sec-Purpose`.

  Gli header sono dichiarati dal client: uno scanner che invia `Sec-Fetch-Site: cross-site` con ogni richiesta sfugge al ban (ogni sua richiesta a una trappola viene comunque rifiutata). `BanCrossSite: true` banna anche queste richieste, al prezzo di esporsi all'attacco che il comportamento predefinito impedisce: qualsiasi pagina aperta dai tuoi visitatori potrebbe allora inserire una trappola in un `<img>` e farli bannare. Consulta [Bannare le richieste effettuate per altri siti](cross-site-bans.md).
- Un indirizzo interno (loopback, privato, CGNAT). Dietro un proxy che non hai comunicato al middleware, ogni client appare come il proxy; bannarlo significherebbe bannare tutti. Configura prima i proxy attendibili.
- Un client che dichiara lo user agent di un crawler che la fase dei crawler attendibili non è riuscita a verificare viene bannato per al massimo 10 minuti (passa i crawler in `Crawlers`, con quella fase prima dell'honeypot).

## Gestione delle trappole {#managing-the-traps}

Per ruotare le trappole, scrivi un nuovo file, ricompila il front end e distribuisci entrambi insieme. La fase legge un file trappola nuovo o modificato alla richiesta successiva. Includi il file nel deploy, così che ogni server abbia le stesse trappole.

## Vedi anche {#see-also}

- [Sonde degli scanner](scanner-probes.md): l'altra fase che banna gli scanner.
- [Come funziona](how-it-works.md#bans).
