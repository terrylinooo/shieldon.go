# Scanner-Probes {#scanner-probes}

[Gesamte Dokumentation](README.md)

Schwachstellen-Scanner probieren auf jeder Website dieselben Pfade aus: `/.env`, `/.git/config`, `/wp-login.php`, `/phpmyadmin/`, `/backup.sql` oder den Namen einer Web-Shell. `checks.ProbeRule` lehnt solche Anfragen ab und sperrt Clients, die es weiter versuchen.

## Einrichtung {#setting-it-up}

```go
// The shipped groups without those you switch off, your own first.
groups := append([]probes.ProbeGroup{{Name: "custom", Patterns: []string{"/old-admin/"}}},
	probes.Groups([]string{probes.PHPFilesGroup, "devices"})...)
catalogue, err := probes.NewProbeCatalogue(groups, []string{"/blog/wp-content/"}) // exceptions
if err != nil {
	log.Fatal(err)
}
routes, err := probes.NewStaticAppRoutes([]string{"/info.php", "/admin/"}) // paths your app serves
if err != nil {
	log.Fatal(err)
}
config := checks.DefaultProbeConfig() // a day's ban at the third probe within 10 minutes
config.Routes = routes
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), probeRule /* ... */)
// The counter store counts the probes before the ban, an IPv6 client by its /64.
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)))
```

![Wie eine Scanner-Probe die Firewall erreicht: Die Middleware umschließt den gesamten Router, sodass jede Anfrage, ob geroutet oder nicht, vor dem Routing inspiziert wird; die Stufe der Scanner-Probes lehnt einen Pfad aus dem Katalog mit 403 ab und sperrt bei der dritten Probe innerhalb von 10 Minuten, während ein in ProbeConfig.Routes aufgeführter Pfad immer Ihren Handler erreicht.](../../images/probes.svg)

Die Stufe sieht nur die Anfragen, die bei ihr ankommen, und die meisten Probes zielen auf Pfade, die keine Route bedient: Umschließen Sie daher Ihren gesamten Router mit der [Middleware](middleware.md), nicht einzelne Routen.

## Was sie tut {#what-it-does}

Eine Anfrage an einen Probe-Pfad wird unabhängig von der Methode abgelehnt (Grund `scan_probe`). Hat der Client innerhalb von `BanWindow` Sekunden `BanAfter` solcher Anfragen gestellt (standardmäßig 3 innerhalb von 10 Minuten), wird er für `BanSeconds` gesperrt (einen Tag; nil sperrt dauerhaft und gibt die Sperre damit auch an die [Edge-Firewalls](edge-firewalls.md) weiter). Die Zählung verschont lediglich jemanden, der einem einzelnen veralteten Link gefolgt ist, während ein Scanner Dutzende Pfade ausprobiert.

- Gezählt wird im Zähler-Store, der an `RequestedBans` übergeben wird; teilen sich Ihre Server diesen Store, teilen sie sich also auch die Zählung. Ohne Zähler-Store wird die Sperre bereits bei der ersten Probe gespeichert.
- Das aktuelle und das vorherige Zeitfenster werden zusammengezählt, sodass auch ein Scanner erfasst wird, der seine Probes genau an die Grenze des Zeitfensters taktet.
- Ein IPv6-Client wird wie beim Frequenzfilter anhand seines Netzes gezählt.
- Die Sperre löst eine [Benachrichtigung](alerts.md) vom Typ `probe_ban` aus.

## Der Katalog {#the-catalogue}

`probes.DefaultGroups()` enthält die Gruppen, die mit dem Modul aktualisiert werden:

| Gruppe | Beispiele |
|---|---|
| `dotfiles` | `.env`, `.env.*`, `.git/`, `.svn/`, `.aws/`, `.ssh/`, `.htpasswd`, `.DS_Store`, `.idea/`, jeweils in beliebiger Tiefe |
| `wordpress` | `wp-login.php`, `xmlrpc.php`, `wp-config.php*`, `wp-admin/`, `wp-includes/`, `wp-content/plugins/` |
| `db_admin` | `phpmyadmin*/`, `adminer*.php` in beliebiger Tiefe; `/pma/`, `/adminer/` ab dem Wurzelverzeichnis |
| `server_info` | `phpinfo.php`, `info.php`, `server-status` |
| `cms` | Pfade von Drupal, Joomla, Magento, TYPO3 und anderen CMS |
| `frameworks` | `_ignition/`, `telescope/`, `horizon/`, `_debugbar/`, `vendor/phpunit/`; `/actuator/` ab dem Wurzelverzeichnis |
| `config_files` | `config.json`, `config.php.bak`, `web.config`, `docker-compose.yml`, `composer.json` |
| `backups` | `*.sql` und zugehörige Archive, `backup.zip`, `site.tar.gz`, Editor-Kopien; `/backup/`, `/backups/` ab dem Wurzelverzeichnis |
| `webshells` | `shell*.php`, `c99.php`, `wso*.php`, `alfa*.php` |
| `devices` | Pfade von Routern, VPN-Gateways, Exchange, Tomcat, WebLogic und Solr |
| `php_files` | jede URL auf `.php`, `.asp`, `.aspx` oder `.jsp`; standardmäßig deaktiviert (`probes.DefaultOff()`) |

`probes.Groups(off)` liefert die Gruppen ohne die von Ihnen genannten. Eine Go-Website liefert keine `.php`-Dateien aus und kann `php_files` daher in der Regel aktivieren: Übergeben Sie `probes.DefaultGroups()` einfach vollständig.

## Ein Muster schreiben {#writing-a-pattern}

| Muster | Trifft auf |
|---|---|
| `/wp-login.php` | Genau diesen Pfad, ab dem Wurzelverzeichnis. |
| `/wp-admin/` | Ein abschließender `/`: den Pfad und alles darunter. |
| `/*.sql` | `*` steht für beliebige Zeichen innerhalb eines Segments. |
| `**/.env` | Ein erstes Segment `**` trifft in beliebiger Tiefe: `/.env` ebenso wie `/api/.env`. |

Groß- und Kleinschreibung wird ignoriert. Ein Muster braucht neben `*` und `/` mindestens 3 Zeichen und darf höchstens 8 Sternchen enthalten, damit keines auf jeden Pfad zutreffen kann. Pfade werden dekodiert und aufgelöst verglichen, sodass `/%2eenv`, `//.env`, `/x/../.env`, `/.ENV` und `/.env.` allesamt als `/.env` gelten. `probes.NewProbeCatalogue` gibt einen `*probes.InvalidProbePatternError` für ein Muster zurück, das es ablehnt.

## Eine Route Ihrer App hat immer Vorrang {#a-route-of-your-app-always-wins}

Ein Pfad, den Ihre App bedient, ist nie eine Probe, ganz gleich, was die Muster sagen. Übergeben Sie die Routen als `ProbeConfig.Routes`, ein `probes.AppRoutes` (mit einer einzigen Methode: der Route, die einen Pfad beantwortet, falls es eine gibt). `probes.NewStaticAppRoutes` nimmt eine Liste von Pfaden entgegen, die als Muster geschrieben werden. Eine Route, die alles beantwortet (das Catch-all einer Single-Page-App), darf nicht aufgeführt werden: Sonst wäre jeder Probe-Pfad „Ihrer“. Pfade, die zu Ihnen gehören, aber von keiner Route der App beantwortet werden (eine Seite, die ein vorgeschalteter Webserver ausliefert, ein alter Link, den Sie am Leben erhalten), gehören in die Ausnahmen des Katalogs.

## Treffer, die keine Sperre auslösen {#hits-that-do-not-ban}

Wie beim [Honeypot](honeypot.md#hits-that-do-not-ban) gilt: Eine interne Adresse wird abgelehnt, aber nie gesperrt; eine manuelle Sperre bleibt unverändert; ein Client, der den User-Agent eines vertrauenswürdigen Crawlers vorgibt, ohne verifiziert zu sein, wird höchstens für 10 Minuten gesperrt; und die Anfrage eines Browsers, die für eine andere Website abgesetzt wurde (ein `<img>` auf einer fremden Seite, das auf `/.env` verweist), wird abgelehnt, aber nicht gesperrt, sofern `BanCrossSite` nicht auf true gesetzt ist ([Anfragen für andere Websites sperren](cross-site-bans.md)).

Belassen Sie die Stufe hinter der IP-Regel, den gespeicherten Regeln und den vertrauenswürdigen Crawlern; lassen Sie Ihre eigenen Sicherheitsscanner zu, bevor Sie sie auf die Website loslassen.
