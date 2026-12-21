# Betrieb auf mehreren Servern {#running-on-several-servers}

[Gesamte Dokumentation](README.md)

Shieldon verhält sich in einem einzelnen Prozess genauso wie auf mehreren App-Servern, VMs oder Containern hinter einem Load Balancer, sofern diese den unten beschriebenen Zustand teilen. Diese Seite zeigt, welcher Zustand wo liegt und was geteilt werden muss. Sie beschreibt auch, was ohne gemeinsamen Zustand nicht mehr funktioniert und wie Sie die zeitgesteuerten Jobs ausführen und den Proxys über mehrere Server hinweg vertrauen.

Ein einzelner Prozess braucht nichts davon: Dort genügen die Stores im Arbeitsspeicher ([Speicher](storage.md#in-memory)).

## Kurz gesagt {#in-short}

Hinter einem Load Balancer müssen alle Server den Regel-Store, den Zähler-Store, die CAPTCHA-Secrets und die Fallen-Datei teilen. Andernfalls zählt jeder Server für sich, und ein Client, der seine Anfragen auf die Server verteilt, bleibt unter den Limits. Führen Sie die zeitgesteuerten Jobs (Bereinigung, Edge-Synchronisation, Zusammenfassungen der Benachrichtigungen) nur auf einem Server aus.

Die Middleware startet keine Goroutinen und hält keinen eigenen Zustand. Die Stufen legen ihren Zustand in den Stores ab, die Sie ihnen übergeben. Darüber hinaus muss also nichts geteilt werden.

## Welcher Zustand wo liegt {#what-state-lives-where}

| Zustand | Ort | Geteilt über |
|---|---|---|
| Regeln (Sperren, Freigaben, temporäre Sperren und ihre Eskalationsversuche) | der Regel-Store, `sqlstore.NewRuleRepository` (`<prefix>rules`) | die Datenbank |
| Protokolle | der Log-Store, `sqlstore.NewLogRepository` (`<prefix>logs`), sofern Sie Protokolle schreiben | die Datenbank |
| Laufzeiteinstellungen, Reihenfolge und Schalter der Stufen | der Einstellungs-Store, `sqlstore.NewSettingsRepository` (`<prefix>settings`) | die Datenbank; jeder Server muss seine Stufen neu aufbauen, wenn sich die Einstellungen ändern |
| Zustand der Edge-Synchronisation (letzter Lauf, gehaltene Einträge) | `sqlstore.NewEdgeStateRepository` (`<prefix>edge_syncs`, `<prefix>edge_entries`) | die Datenbank |
| Filterzähler (Frequenz, Cookie, Referer, Sessions), die vor einer Sperre gezählten Probes, die gleichzeitig aktiven Besucher, verwendete CAPTCHA-Tokens, die Fehlversuchsgrenze des Sliders, die Lookup-Budgets der vertrauenswürdigen Crawler, die Drosselung der Benachrichtigungen | der Zähler-Store (`contracts.CounterStore`): `sqlstore.NewCounterStore` oder `cachestore.NewCounterStore` | die Datenbank oder ein gemeinsamer Cache |
| DNS-Antworten für die Regeln zu vertrauenswürdigen Crawlern und Reverse-DNS | `dns.CachedResolver` über einen beliebigen `contracts.Cache` | nichts nötig: Bei einem Cache pro Server wird der Lookup lediglich erneut ausgeführt |
| Session-ID (die Session-Filter zählen anhand dieser) | Ihr Session-Cookie; die Zählerstände liegen im Zähler-Store | eine Session-ID, die jeder Server auf dieselbe Weise ausliest |
| CAPTCHA-Tokens | das Formular des Besuchers, signiert mit dem Secret des Treibers | dasselbe Secret auf jedem Server |
| Skalierte Kopien der Slider-Hintergründe | im Prozess sowie in `SliderOptions.CacheDirectory` auf der lokalen Festplatte jedes Servers | nichts nötig: Jeder Server dekodiert ein Bild nur einmal |
| Fallen-Datei des Honeypots | die Datei, die `honeypot.NewTrapFile` liest und die mit der Anwendung ausgeliefert wird | das Deployment: Jeder Server erhält dieselbe Datei |

Die Bild-, Proof-of-Work- und Slider-CAPTCHAs speichern nichts in einer Session. Ihre Tokens werden für die IP des Besuchers signiert und im Zähler-Store als verwendet markiert. Ein von einem Server ausgestelltes Token wird auf einem anderen Server daher nur akzeptiert, wenn alle Server dasselbe Secret und denselben Zähler-Store verwenden. reCAPTCHA und Turnstile werden beim Anbieter verifiziert.

## Was geteilt werden muss {#what-must-be-shared}

- **Eine Datenbank** für die Regeln, die Einstellungen und den Edge-Zustand. Führen Sie `sqlstore.NewSchema(db).Create(ctx)` einmal pro Release in einem Deployment-Schritt aus, statt beim Start jedes einzelnen Servers.
- **Ein Zähler-Store.** `sqlstore.NewCounterStore` auf der gemeinsamen Datenbank zählt exakt. `cachestore.NewCounterStore` über ein gemeinsames Redis oder Memcached (mit einem kleinen `contracts.Cache`-Adapter) ist schneller. Ein Cache bietet jedoch kein atomares Inkrementieren, sodass bei zwei gleichzeitig zählenden Servern hin und wieder ein Zählschritt verloren gehen kann. `storage/filecache` wird nur von den Prozessen auf demselben Rechner geteilt.
- **Dasselbe CAPTCHA-Secret** auf jedem Server (`captcha.NewImageCaptcha(secret, ...)` und die anderen selbst gehosteten Treiber), außerhalb Ihres Codes aufbewahrt.
- **Derselbe `SecretBox`-Schlüssel** (`settings.NewAESGCMBox`), wenn die Edge-Zugangsdaten in der Einstellungstabelle gespeichert sind.

## Was ohne gemeinsamen Zustand nicht funktioniert {#what-breaks-when-it-is-not}

- **Zähler pro Server** (`storage.NewInMemoryCounterStore` oder ein Cache pro Server). Jeder Server zählt für sich. Ein Angreifer, der seine Anfragen auf N Server verteilt, sendet das N-Fache des Limits, bevor ein Filter anschlägt. Ein CAPTCHA-Token, das auf einem Server bereits verwendet wurde, wird auf einem anderen erneut akzeptiert. Zudem verbraucht jeder Server sein eigenes Lookup-Budget für vertrauenswürdige Crawler.
- **Regeln pro Server** (`storage.NewInMemoryRuleRepository`). Eine auf einem Server angelegte Sperre gilt nur dort, und ein gelöstes CAPTCHA hebt die Sperre nur auf einem Server auf.
- **Ein anderes CAPTCHA-Secret auf jedem Server.** Ein auf einem Server signiertes Token wird auf einem anderen abgewiesen. Ein Besucher, dessen Antwort bei einem anderen Server ankommt, scheitert daher an der Herausforderung.
- **Geänderte Einstellungen ohne Neuaufbau.** Die Firewall hält selbst keine Einstellungen: Ein Server, der seine Stufen bei einer Änderung der Einstellungen nicht neu aufbaut, arbeitet mit den alten weiter. Reagieren Sie auf dem Server, der die Änderung vorgenommen hat, auf `events.SettingsUpdated`. Lassen Sie die anderen Server per Timer oder über eine eigene Nachricht neu laden.

## Zeitplanung {#scheduling}

Führen Sie jeden zeitgesteuerten Job auf einem einzigen Server aus, per cron, als Kubernetes-CronJob oder über einen eigenen Leader:

- Die Bereinigung (`actions.PruneExpired`, `Prune` des SQL-Zähler-Stores), zum Beispiel täglich; siehe [Speicher](storage.md#scheduled-clean-up).
- Die Edge-Synchronisation (`edge.Sync` oder `actions.SyncEdge`), zum Beispiel alle fünf Minuten. Pro Liste darf jeweils nur eine Synchronisation laufen; siehe [Edge-Firewalls](edge-firewalls.md#running-the-sync).
- Die Zusammenfassungen der Benachrichtigungen (`send.Flush(ctx)`), mindestens einmal pro Drosselungsfenster. Bauen Sie dabei alles genauso auf wie bei der Verarbeitung der Anfragen; siehe [Benachrichtigungen](alerts.md#the-throttle).

## Vertrauenswürdige Proxys hinter einem Load Balancer und einem Edge {#trusted-proxies-behind-a-load-balancer-and-an-edge}

Hinter einem Load Balancer kommt jede Anfrage vom Load Balancer. Vertrauen Sie ihm in `Options.Visitors` über `httpx.NewVisitorFactory`, indem Sie seine Adressen oder Subnetze angeben. Ist zusätzlich ein Edge wie Cloudflare vorgeschaltet, verwenden Sie stattdessen `httpx.ForEdge`. Dann wird der Client aus dem Header des Edge gelesen und der Load Balancer übersprungen. Ein AWS Application Load Balancer hat keine veröffentlichten Adressbereiche: Tragen Sie seine Subnetze ein. Details finden Sie unter [Die Middleware](middleware.md#behind-a-cdn-or-a-load-balancer).

## Siehe auch {#see-also}

- [Speicher](storage.md): die Stores und ihre Schnittstellen.
- [Installation](installation.md#behind-a-cdn-or-a-load-balancer).
