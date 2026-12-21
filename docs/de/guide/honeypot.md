# Honeypot {#honeypot}

[Gesamte Dokumentation](README.md)

Scanner lesen API-Endpunkte aus den Skripten einer Website aus und probieren sie durch. Der Honeypot gibt ihnen etwas zu finden: Köder-URLs, die wie Endpunkte für Zahlungen, Bestellungen und Konten aussehen. Sie stecken versteckt in Ihrem gebauten JavaScript, und kein Mensch ruft sie jemals auf.

![Der Honeypot: Ein TrapGenerator schreibt Köder-Pfade in shieldon-honeypot.json; Ihr Build fügt Köder-Code, der diese Pfade nennt, in Ihr gebautes JavaScript ein; ein Scanner, der eine Köder-URL aufruft, wird abgelehnt und gesperrt, während eine Cross-Site-Anfrage eines Browsers standardmäßig abgelehnt und protokolliert, aber nicht gesperrt wird.](../../images/honeypot.svg)

## Einrichtung {#setting-it-up}

Erzeugen Sie die Fallen-Datei einmalig mit `honeypot.TrapGenerator` und speichern Sie sie mit `honeypot.TrapFile`. Setzen Sie `checks.HoneypotRule` in der Pipeline unter die IP-Regel, die gespeicherten Regeln und die vertrauenswürdigen Crawler, und geben Sie der Firewall ein `rules.RequestedBans`, in dem die von der Stufe angeforderten Sperren gespeichert werden:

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

Ihr Build muss die Pfade in Ihre Skripte einfügen: `traps.Load().Traps()` listet sie auf (`Load` gibt nil zurück, wenn die Datei fehlt oder unbrauchbar ist, und `Problem()` nennt den Grund). Mit dem dritten Argument des Generators lassen sich Pfade ausschließen, die Ihre Anwendung selbst bedient. Jede Anfrage muss die Firewall erreichen, ob sie geroutet wird oder nicht; umschließen Sie daher Ihren gesamten Router mit der [Middleware](middleware.md).

## Was eine Falle bewirkt {#what-a-trap-does}

Eine Anfrage an eine Falle wird, unabhängig von der Methode, abgelehnt, und die Adresse wird für `BanSeconds` gesperrt (standardmäßig einen Tag; nil sperrt dauerhaft, wodurch die Sperre auch an die [Edge-Firewalls](edge-firewalls.md) weitergegeben wird). Die Anfrage wird mit dem Grund `honeypot` protokolliert und löst eine [Benachrichtigung](alerts.md) vom Typ `honeypot_ban` aus.

## Treffer ohne Sperre {#hits-that-do-not-ban}

Manche Treffer werden ohne Sperre abgelehnt, damit niemand den Honeypot gegen Ihre eigenen Besucher richten kann:

- Eine Browser-Anfrage, die kein Abruf durch das eigene Skript der Website ist: Gesperrt werden nur Anfragen mit `Sec-Fetch-Site` `same-origin` (oder `none`), `Sec-Fetch-Dest` `empty`, `Sec-Fetch-Mode` `cors` (oder `same-origin`) und ohne `Sec-Purpose`. Ein `<img>` auf einer anderen Website, das auf eine Falle zeigt, ein Link auf eine Falle sowie ein `<a ping>` oder `<link rel=prefetch>` in HTML, das Ihre Nutzer veröffentlichen, führen zu keiner Sperre. Eine Anfrage ganz ohne diese Header (Scanner, Skripte, Kommandozeilen-Clients) wird gesperrt, sofern sie kein `Sec-Purpose` sendet.

  Die Header beruhen allein auf den Angaben des Clients: Ein Scanner, der bei jeder Anfrage `Sec-Fetch-Site: cross-site` sendet, entgeht der Sperre (jede Anfrage an eine Falle wird trotzdem abgelehnt). `BanCrossSite: true` sperrt auch solche Anfragen, allerdings um den Preis genau des Angriffs, den die Standardeinstellung verhindert: Jede Seite, die Ihre Besucher öffnen, könnte dann eine Falle in ein `<img>` einbauen und sie so sperren lassen. Siehe [Für andere Websites gestellte Anfragen sperren](cross-site-bans.md).
- Eine interne Adresse (Loopback, privat, CGNAT). Hinter einem Proxy, den Sie der Middleware nicht bekannt gemacht haben, sieht jeder Client wie der Proxy aus; ihn zu sperren hieße, alle zu sperren. Tragen Sie daher zuerst Ihre vertrauenswürdigen Proxys ein.
- Ein Client, der den User-Agent eines Crawlers angibt, den die Stufe für vertrauenswürdige Crawler nicht verifizieren konnte, wird höchstens 10 Minuten lang gesperrt (übergeben Sie die Crawler in `Crawlers` und setzen Sie diese Stufe über den Honeypot).

## Fallen verwalten {#managing-the-traps}

Um die Fallen auszutauschen, schreiben Sie eine neue Datei, bauen Ihr Frontend neu und deployen beides gemeinsam. Die Stufe liest eine neue oder geänderte Fallen-Datei bei der nächsten Anfrage ein. Legen Sie die Datei mit in Ihr Deployment, damit jeder Server dieselben Fallen verwendet.

## Siehe auch {#see-also}

- [Scanner-Probes](scanner-probes.md): die andere Stufe, die Scanner sperrt.
- [Funktionsweise](how-it-works.md#bans).
