# Funktionsweise {#how-it-works}

[Gesamte Dokumentation](README.md)

Diese Seite erklärt, was Shieldon mit einer Anfrage macht: die verwendeten Begriffe, die Schutzebenen, die Inspektions-Pipeline, die jede Anfrage durchläuft, die möglichen Entscheidungen, die Regeln und Filter, die zu diesen Entscheidungen führen, sowie die daraus folgenden Sperren.

## Begriffe {#terms}

| Begriff | Bedeutung |
|---|---|
| Stufe | Ein Schritt in der Inspektions-Pipeline: eine Regel oder ein Filter (`inspection.Stage`). |
| Regel | Eine Stufe, die anhand der Eigenschaften der Anfrage entscheidet (Adresse, User-Agent, Header, Pfad). Paket `inspection/checks`. |
| Filter | Eine Stufe, die anhand des Client-Verhaltens über die Zeit entscheidet (Zähler). Paket `inspection/filters`. |
| Entscheidung | Das Ergebnis einer Stufe: zulassen, ablehnen, Herausforderung oder Warteschlange (`inspection.Verdict`). |
| Blockiert | Eine Anfrage, die eine andere Entscheidung als „zulassen“ erhalten hat. |
| Vertrauenswürdiger Crawler | Ein Suchmaschinen-Crawler (Google, Bing und andere), der per DNS verifiziert wurde. |
| Temporäre Sperre | Eine Sperre, die beginnt, wenn eine Stufe (meist ein Filter) einen Besucher herausfordert; sie endet nach einer gewissen Zeit oder sobald der Besucher das CAPTCHA löst. |
| Dauerhafte Sperre | Eine Sperre, die nie von selbst abläuft und durch kein CAPTCHA aufgehoben werden kann: eine eskalierte Sperre, eine manuelle Sperre ohne Ablaufzeit oder eine von einer Stufe angeforderte Sperre ohne Ablaufzeit. Diese sowie manuelle Sperren mit Ablaufzeit werden an die [Edge-Firewalls](edge-firewalls.md) weitergegeben. |
| Manuelle Sperre | Eine mit `actions.BanIP` angelegte Sperre, mit oder ohne Ablaufzeit. Ein CAPTCHA kann sie nicht aufheben. |
| Von einer Stufe angeforderte Sperre | Eine Sperre, die eine Stufe beim Ablehnen anfordert, etwa beim Honeypot: standardmäßig für einen Tag oder ohne Ablaufzeit. |

## Schutzebenen {#the-layers}

![Die Schutzebenen von Shieldon: Anfragen passieren zunächst die Edge-Sperrliste (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF), die gesperrte Clients verwirft, danach die Firewall-Middleware und die Inspektions-Pipeline Ihrer Go-Anwendung mit den Ergebnissen allow, deny 403, challenge CAPTCHA oder queue 503; ablaufende Sperren bleiben in der Anwendung, während dauerhafte Sperren (durch Eskalation, standardmäßig deaktiviert) und manuelle Sperren an den Edge weitergegeben werden.](../../images/layers.svg)

Shieldon läuft innerhalb Ihrer Anwendung, vor Ihren Handlern. Ein verdächtiger Client erhält ein CAPTCHA und eine temporäre Sperre; wer weitermacht, kann dauerhaft gesperrt werden, und dauerhafte Sperren lassen sich an Ihre [Edge-Firewall](edge-firewalls.md) weitergeben, sodass der Client verworfen wird, bevor er Ihre Server erreicht.

## Die Inspektions-Pipeline {#the-inspection-pipeline}

![Wie eine Anfrage die Inspektions-Pipeline durchläuft: Die Stufen laufen der Reihe nach, zuerst die IP-Regel und die gespeicherten Regeln, dann die vertrauenswürdigen Crawler, der Honeypot, die Scanner-Probes und die übrigen Regeln, danach die Filter; die erste Stufe, die eine Entscheidung zurückgibt, bestimmt das Ergebnis; allow lässt die Anfrage zur Anwendung durch, deny antwortet mit 403, challenge zeigt ein CAPTCHA und startet eine temporäre Sperre, queue antwortet mit 503; eine Anfrage, über die keine Stufe entscheidet, wird durchgelassen.](../../images/pipeline.svg)

Jede Anfrage wird zu einem `inspection.Visitor` (Adresse, User-Agent, Header, Session, Methode, Pfad), erzeugt von `httpx.VisitorFactory`. Die `shieldon.Firewall` führt ihn durch die `inspection.InspectionPipeline`: die Stufen, die Sie erstellt haben, in der Reihenfolge, in der Sie sie übergeben haben. Die erste Stufe, die eine Entscheidung liefert, gibt den Ausschlag; ein Besucher, der alle Stufen passiert, wird zugelassen (`Verdict.Undecided()` kennzeichnet diesen Fall).

Die Reihenfolge, die das PHP-Projekt mitliefert, ist ein guter Ausgangspunkt:

| Stufe | Konstruktor | Entscheidungsgrundlage |
|---|---|---|
| IP-Regel | `checks.NewIPRule` | IP-Zulassungs- und Ablehnungslisten (Adressen und CIDR-Bereiche). |
| Regelliste | `checks.NewRuleListRule` | Die im Regel-Store gespeicherten Freigaben und Sperren. |
| Vertrauenswürdige Crawler | `checks.NewTrustedBotRule` | Suchmaschinen, verifiziert per Reverse- und Vorwärts-DNS. |
| Honeypot | `checks.NewHoneypotRule` | Eine Anfrage an eine [Köder-URL](honeypot.md). |
| Scanner-Probes | `checks.NewProbeRule` | Ein Pfad, den [Schwachstellen-Scanner](scanner-probes.md) testen. |
| User-Agent | `checks.NewUserAgentRule` | Teilzeichenketten abzulehnender User-Agents. |
| Header | `checks.NewHeaderRule` | Abzulehnende Header-Werte sowie Header, die eine Anfrage enthalten muss. |
| Reverse-DNS | `checks.NewRDNSRule` | Der Reverse-DNS-Name des Clients. In den PHP-Standardeinstellungen deaktiviert. |
| Frequenz | `filters.NewFrequencyFilter` | Anfragen pro Sekunde, Minute, Stunde und Tag. |
| Cookie | `filters.NewCookieFilter` | Ob der Client ein Skript ausgeführt hat, das einen Cookie setzt. |
| Referer | `filters.NewRefererFilter` | Anfragen ohne `Referer`. |
| Sessions pro Client | `filters.NewMultiSessionFilter` | Unterschiedliche Sessions pro Client. |
| Gleichzeitig aktive Besucher | `filters.NewSessionLimitFilter` | Gleichzeitig aktive Besucher. |

Belassen Sie die Regeln vor den Filtern: Eine zugelassene IP oder ein vertrauenswürdiger Crawler überspringt jede Stufe nach seiner Regel. Eine Stufe, die Sie nicht erstellen, verursacht keinerlei Kosten. `pipeline.Judge` prüft eine Anordnung und warnt vor denselben Fehlern, vor denen das Panel des PHP-Projekts warnt (etwa eine sperrende Stufe vor einer zulassenden); siehe [Regelkomponenten](rule-components.md).

## Entscheidungen {#verdicts}

| Entscheidung | Konstruktor | Was der Besucher von der [Middleware](middleware.md) erhält |
|---|---|---|
| zulassen | `inspection.Allow` | Ihren Handler. |
| ablehnen | `inspection.Deny` | Eine 403-Seite. |
| Herausforderung | `inspection.Challenge` | Eine 403-Seite mit einem [CAPTCHA](captcha.md). Das Lösen hebt die temporäre Sperre des Besuchers auf, setzt seine Zähler zurück und leitet ihn zur ursprünglich angeforderten Seite weiter. |
| Warteschlange | `inspection.Queue` | Eine 503-Seite mit dem Hinweis, dass die Website ausgelastet ist (Limit für gleichzeitig aktive Besucher). |

`Verdict.VisibleContext()` enthält, was ein Besucher sehen darf (`retry_after`, eine `position` in der Warteschlange); `Context()` und `Detail()` können Ihre Regeln beschreiben und sind ausschließlich für Ihre Protokolle bestimmt. Prüfen Sie eine Entscheidung mit `IsAllowed()`, nicht durch Vergleich mit einem eigenen Wert: Eine Anfrage, über die keine Stufe entscheidet, ist eine Zulassung mit leerem Grund.

## Regeln {#rules}

- **IP-Regel**: IPv4- und IPv6-Adressen sowie CIDR-Bereiche. Die Zulassungsliste gewinnt; `denyAll` lehnt jeden ab, der nicht zugelassen ist.
- **Regelliste**: die im Regel-Store gespeicherten Freigaben und Sperren (manuelle Freigaben und Sperren, temporäre Sperren, von Stufen angeforderte Sperren).
- **Vertrauenswürdige Crawler**: Google, Bing, Yahoo, Yandex, Facebook und Twitter (`checks.DefaultTrustedBots()`) sowie beliebige weitere von Ihnen ergänzte Crawler, verifiziert per Reverse- und Vorwärts-DNS. Ein vertrauenswürdiger Crawler wird zugelassen; Nachahmer, die seinen User-Agent verwenden, werden abgelehnt. Jedes Ergebnis wird pro Adresse gespeichert, und neue Adressen werden innerhalb eines Lookup-Budgets pro Client und insgesamt geprüft, sodass eine Flut gefälschter Crawler nicht sämtliche Anfragen in DNS-Abfragen festhalten kann. Übergeben Sie ihr einen `dns.CachedResolver` über `dns.SystemResolver`.
- **Honeypot**: sperrt einen Client, der eine Köder-URL aufruft; siehe [Honeypot](honeypot.md).
- **Scanner-Probes**: lehnt Pfade ab, die Scanner testen, wie `/.env` oder `/wp-login.php`, und sperrt einen Client, der es weiter versucht; siehe [Scanner-Probes](scanner-probes.md).
- **User-Agent**: Teilzeichenketten abzulehnender User-Agents (etwa SEO-Crawler und Archivierer) sowie optional ein leerer User-Agent.
- **Header**: abzulehnende Header-Werte sowie Header, die jeder Browser sendet und die eine Anfrage enthalten muss.
- **Reverse-DNS**: lehnt Hostnamen unter den von Ihnen angegebenen Domains ab sowie optional Clients ohne Hostnamen oder mit einem Hostnamen, der nicht zurückauflöst. Die Regel führt für jede neue Adresse einen DNS-Lookup ohne Lookup-Budget durch; setzen Sie sie daher nur hinter etwas ein, das dies begrenzt, etwa einem CDN oder dem Rate-Limit eines Proxys.

## Filter {#filters}

Filter zählen, was jeder Client tut, und fordern einen Client heraus, sobald er ein Limit überschreitet:

- **Frequenz**: Anfragen pro Sekunde, Minute, Stunde und Tag. Jedes Limit ist ein `*int` in `filters.FrequencyConfig`; nil deaktiviert es, und `DefaultFrequencyConfig()` setzt keines davon, legen Sie also die gewünschten selbst fest. Die Standardwerte des PHP-Projekts sind 5, 60, 1.000 und 5.000.
- **Cookie**: ein per JavaScript gesetzter Cookie. Geben Sie `CookieFilter.Script(nonce)` im `<head>` Ihrer Seiten aus; ein Client, der das Skript nie ausführt, wird herausgefordert. Siehe [Der JavaScript-Cookie](javascript-cookie.md).
- **Referer**: Anfragen ohne `Referer`.
- **Sessions pro Client**: unterschiedliche Sessions pro Client (Option `SessionID` der Middleware).
- **Gleichzeitig aktive Besucher**: gleichzeitig aktive Besucher. Statt einer Herausforderung wird ein Besucher oberhalb des Limits in die Warteschlange gestellt (503). Besucher werden anhand der Session gezählt, sodass ein Bot, der seinen Session-Cookie verwirft, bei jeder Anfrage einen neuen Platz belegt: Belassen Sie den Frequenzfilter davor.

Ein Client ist eine IPv4-Adresse oder ein IPv6-Netz (standardmäßig `/64`, `IPv6Prefix` in der Konfiguration jedes Filters). Die Zähler werden im Zähler-Store gehalten, den sich alle Server teilen müssen ([Speicher](storage.md)).

## Sperren {#bans}

- **Temporäre Sperren** (`rules.NewTemporaryBans`, übergeben mit `shieldon.WithTemporaryBans`). Ein Besucher, den eine Stufe herausfordert, wird für die von Ihnen angegebene Anzahl Sekunden gesperrt (in den PHP-Standardeinstellungen eine Stunde) und sieht bei jeder Anfrage das CAPTCHA, bis er es löst oder die Sperre endet. Ohne diese Option gilt die Herausforderung nur so lange wie das ausgelöste Zeitfenster.
- **Eskalation** (standardmäßig deaktiviert, wie in PHP). Übergeben Sie `rules.DefaultEscalation()` (oder `rules.NewEscalation`) an `checks.NewRuleListRule`: Ein gesperrter Besucher, der weiterhin in schneller Folge Anfragen sendet (10 Anfragen, jeweils höchstens 5 Sekunden nach der vorherigen; eine Pause von 1.800 Sekunden setzt den Zähler zurück), wird dauerhaft gesperrt. Dies kostet einen Schreibvorgang pro Anfrage eines gesperrten Besuchers. Aktivieren Sie dies mit Bedacht: Auch Menschen lösen sie aus (jemand, der die Herausforderungsseite neu lädt, eine Single-Page-App, die pro Ansicht mehrere Anfragen absetzt, viele Nutzer hinter derselben Adresse).
- **Manuelle Sperren** werden mit `actions.BanIP` angelegt; ein CAPTCHA kann sie nicht aufheben. `actions.UnbanIP` hebt eine auf, `actions.AllowIP` lässt eine Adresse zu.
- **Von einer Stufe angeforderte Sperren.** Der [Honeypot](honeypot.md) und die [Scanner-Probes](scanner-probes.md) sperren den Client selbst; auch eine eigene Stufe kann dies, indem sie `inspection.Deny(reason, detail, ctx, inspection.BanFor(3600))` (oder `inspection.BanForGood()`) zurückgibt. Gespeichert werden diese Sperren von den `rules.RequestedBans`, die Sie mit `shieldon.WithRequestedBans` übergeben.

Sperren werden von der Stufe Regelliste ausgewertet. Ohne sie werden temporäre Sperren zwar noch gespeichert, aber nichts reagiert auf sie. Dauerhafte Sperren lassen sich an die [Edge-Firewalls](edge-firewalls.md) weitergeben.

## Events {#events}

Die Firewall und die Aktionen lösen Events aus (Paket `events`): `VisitorBlocked`, `IPBanned`, `BanEscalated`, `CaptchaPassed`, `IPUnbanned`, `IPAllowed`, `AllowRevoked`, `CountersReset`, `ExpiredPruned`, `SettingsUpdated` und `EdgeSynced`. Übergeben Sie einen `dispatch.EventDispatcher` mit `shieldon.WithEvents` und registrieren Sie Listener mit `dispatch.On`:

```go
logBlocked := dispatch.On(func(ctx context.Context, e *events.VisitorBlocked) error {
	slog.InfoContext(ctx, "blocked", "ip", e.Visitor.IP(), "reason", e.Verdict.Reason())
	return nil
})
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatch.New(logBlocked)))
```

Um wie das Panel des PHP-Projekts ein Protokoll blockierter Anfragen zu führen, schreiben Sie diese aus einem solchen Listener mit einem `logs.Repository` (die SQL-Variante ist `sqlstore.NewLogRepository`).

## Siehe auch {#see-also}

- [Die Middleware](middleware.md) und [Frameworks](frameworks.md).
- [Konfiguration](configuration.md): Laufzeiteinstellungen und Aktionen.
