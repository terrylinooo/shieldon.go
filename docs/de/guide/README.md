# Dokumentation zu Shieldon for Go {#shieldon-for-go-documentation}

Die Anleitungen zum Installieren, Konfigurieren und Betreiben von Shieldon for Go, einer Web Application Firewall (WAF) für Go-Anwendungen: eine `net/http`-Middleware ohne Abhängigkeiten außerhalb der Standardbibliothek. Beginnen Sie mit [Installation](installation.md) und [Funktionsweise](how-it-works.md); die übrigen Seiten können Sie in beliebiger Reihenfolge lesen. Die Startseite des Projekts ist die [README](../../../readmes/README.de.md), die API-Referenz finden Sie auf [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

Dieses Modul ist die Go-Portierung des Cores des PHP-Projekts, also des Framework-unabhängigen Teils von Shieldon 3.x. Das Admin-Panel, die REST-API, der MCP-Server und die Artisan-Befehle des PHP-Projekts gehören zu dessen Laravel-Integration und wurden nicht portiert; die Aktionen und Einstellungen, die sie aufrufen, dagegen schon.

## Erste Schritte {#getting-started}

| Dokument | Inhalt |
|---|---|
| [Installation](installation.md) | Voraussetzungen, das Modul, die Tabellen, das Einbinden Ihres Routers, die Adresse des Clients hinter einem CDN oder Load Balancer, die geplante Bereinigung, Aktualisierungen. |
| [Funktionsweise](how-it-works.md) | Die Begriffe, die Inspektions-Pipeline, Entscheidungen, Regeln, Filter, Sperren und Events. |
| [Konfiguration](configuration.md) | Die Optionen und Standardwerte jeder Stufe, Laufzeiteinstellungen, die Aktionen sowie die Seiten und ihre Übersetzungen. |
| [Die Middleware](middleware.md) | Ihre Optionen, Sessions, die Seiten, Fail Closed (im Zweifel blockieren) oder Fail Open (im Zweifel durchlassen), Benachrichtigungen nach der Antwort. |
| [Frameworks](frameworks.md) | `net/http`, Chi, Gorilla, Echo, Gin und Fiber. |

## Schutz {#protection}

| Dokument | Inhalt |
|---|---|
| [Regelkomponenten](rule-components.md) | Stufen zur Laufzeit anordnen und umschalten, die Reihenfolgeprüfung, ohne Code erstellte Komponenten, eine Anfrage testen. |
| [Honeypot](honeypot.md) | In Ihrem JavaScript versteckte Köder-URLs, die jeden sperren, der eine davon aufruft. |
| [Scanner-Probes](scanner-probes.md) | Pfade ablehnen, die Schwachstellen-Scanner testen, und Clients sperren, die es weiter versuchen. |
| [Anfragen für andere Websites sperren](cross-site-bans.md) | Warum eine Anfrage, die ein Browser für eine andere Website gestellt hat, standardmäßig nicht gesperrt wird, und der Schalter, der sie sperrt. |
| [Der JavaScript-Cookie](javascript-cookie.md) | Clients herausfordern, die kein JavaScript ausführen, und dabei AJAX- und API-Clients funktionsfähig halten. |
| [CAPTCHA-Treiber](captcha.md) | Bild, Proof-of-Work, Slider-Puzzle, reCAPTCHA und Turnstile: was jeder Treiber nachweist und was er kostet. |

## Betrieb {#operations}

| Dokument | Inhalt |
|---|---|
| [Benachrichtigungen](alerts.md) | Sperr-Benachrichtigungen an Slack, Discord und Telegram, der Flood-Schutz, Versand nach der Antwort. |
| [Edge-Firewalls](edge-firewalls.md) | Dauerhafte Sperren an Cloudflare, AWS WAF, Google Cloud Armor oder Azure WAF übertragen und die Adresse des Clients hinter einem Edge auslesen. |
| [Speicher](storage.md) | Die SQL-, Cache- und Arbeitsspeicher-Stores sowie die geplante Bereinigung. |
| [Betrieb auf mehreren Servern](several-servers.md) | Welcher Zustand wo liegt und was alle Server gemeinsam nutzen müssen. |
| [Bekannte Einschränkungen](known-limitations.md) | Kompromisse, die Sie kennen sollten. |

## Über die Middleware hinaus {#beyond-the-middleware}

| Dokument | Inhalt |
|---|---|
| [Erweiterung](extending.md) | Eigene Stufen, CAPTCHA-Treiber, Einstellungen und Stores. |
| [Ohne die Middleware](without-middleware.md) | Selbst auf die Entscheidung reagieren, in einem eigenen Handler, mit von Hand eingebundenen Benachrichtigungen, Edge-Synchronisation und Bereinigung. |

## Die Portierung {#the-port}

[PORTING.md](../../../PORTING.md) ordnet jeder Datei des Cores des PHP-Projekts ihr Go-Gegenstück zu und listet jede beabsichtigte Abweichung von PHP auf; [CHANGELOG.md](../../../CHANGELOG.md) führt die Änderungen pro Release auf. Die Dokumentation des PHP-Projekts selbst, zur Laravel-Integration und deren Admin-Panel, finden Sie unter <https://terrylinooo.github.io/shieldon/3.x/>.
