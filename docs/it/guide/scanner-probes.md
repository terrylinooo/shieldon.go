# Sonde degli scanner {#scanner-probes}

[Tutta la documentazione](README.md)

Gli scanner di vulnerabilità provano gli stessi percorsi su ogni sito: `/.env`, `/.git/config`, `/wp-login.php`, `/phpmyadmin/`, `/backup.sql`, il nome di una web shell. `checks.ProbeRule` nega queste richieste e banna un client che continua a provarci.

## Configurazione {#setting-it-up}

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

![Come una sonda degli scanner raggiunge il firewall: il middleware avvolge l'intero router, quindi ogni richiesta, instradata o meno, viene ispezionata prima dell'instradamento; la fase delle sonde degli scanner nega un percorso presente nel catalogo con un 403 e banna alla terza sonda entro 10 minuti, mentre un percorso elencato in ProbeConfig.Routes raggiunge sempre il tuo handler.](../../images/probes.svg)

La fase vede soltanto le richieste che la raggiungono, e la maggior parte delle sonde riguarda percorsi che nessuna route serve: avvolgi l'intero router con il [middleware](middleware.md), non singole route.

## Cosa fa {#what-it-does}

Una richiesta verso un percorso del catalogo delle sonde, con qualsiasi metodo, viene negata (motivo `scan_probe`), e il client viene bannato non appena ha effettuato `BanAfter` richieste di questo tipo entro `BanWindow` secondi (3 entro 10 minuti per impostazione predefinita) per `BanSeconds` (un giorno; nil per un ban definitivo, che viene inoltre inviato ai [firewall edge](edge-firewalls.md)). Il conteggio serve solo a risparmiare una persona che ha seguito un link obsoleto, mentre uno scanner ne prova decine.

- Il conteggio viene mantenuto nello store dei contatori passato a `RequestedBans`, quindi è condiviso tra i tuoi server se lo è lo store. Senza uno store dei contatori, il ban viene salvato alla prima sonda.
- Somma la finestra corrente e quella precedente, così uno scanner che cadenza le sonde sul limite della finestra viene comunque conteggiato.
- Conta un client IPv6 in base alla sua rete, come fa il filtro di frequenza.
- Il ban genera un [avviso](alerts.md) come `probe_ban`.

## Il catalogo {#the-catalogue}

`probes.DefaultGroups()` contiene i gruppi, aggiornati insieme al modulo:

| Gruppo | Esempi |
|---|---|
| `dotfiles` | `.env`, `.env.*`, `.git/`, `.svn/`, `.aws/`, `.ssh/`, `.htpasswd`, `.DS_Store`, `.idea/`, a qualsiasi profondità |
| `wordpress` | `wp-login.php`, `xmlrpc.php`, `wp-config.php*`, `wp-admin/`, `wp-includes/`, `wp-content/plugins/` |
| `db_admin` | `phpmyadmin*/`, `adminer*.php` a qualsiasi profondità; `/pma/`, `/adminer/` dalla radice |
| `server_info` | `phpinfo.php`, `info.php`, `server-status` |
| `cms` | Percorsi di Drupal, Joomla, Magento, TYPO3 e di altri CMS |
| `frameworks` | `_ignition/`, `telescope/`, `horizon/`, `_debugbar/`, `vendor/phpunit/`; `/actuator/` dalla radice |
| `config_files` | `config.json`, `config.php.bak`, `web.config`, `docker-compose.yml`, `composer.json` |
| `backups` | `*.sql` e i relativi archivi, `backup.zip`, `site.tar.gz`, copie degli editor; `/backup/`, `/backups/` dalla radice |
| `webshells` | `shell*.php`, `c99.php`, `wso*.php`, `alfa*.php` |
| `devices` | Percorsi di router, gateway VPN, Exchange, Tomcat, WebLogic e Solr |
| `php_files` | Qualsiasi URL `.php`, `.asp`, `.aspx` o `.jsp`; disattivato per impostazione predefinita (`probes.DefaultOff()`) |

`probes.Groups(off)` li restituisce senza i gruppi che indichi. Un sito in Go non serve file `.php`, quindi di solito può attivare `php_files`: passa `probes.DefaultGroups()` per intero.

## Scrivere un pattern {#writing-a-pattern}

| Pattern | Corrisponde a |
|---|---|
| `/wp-login.php` | Quel percorso, a partire dalla radice. |
| `/wp-admin/` | Una `/` finale: il percorso e tutto ciò che si trova sotto. |
| `/*.sql` | `*` sta per qualsiasi carattere all'interno di un singolo segmento. |
| `**/.env` | Un primo segmento `**` corrisponde a qualsiasi profondità: `/.env` e `/api/.env` allo stesso modo. |

Maiuscole e minuscole vengono ignorate. Un pattern richiede almeno 3 caratteri oltre a `*` e `/`, e al massimo 8 asterischi, così nessuno può catturare ogni percorso. I percorsi vengono confrontati dopo la decodifica e la risoluzione, quindi `/%2eenv`, `//.env`, `/x/../.env`, `/.ENV` e `/.env.` equivalgono tutti a `/.env`. `probes.NewProbeCatalogue` restituisce un `*probes.InvalidProbePatternError` per un pattern che rifiuta.

## Una route della tua app vince sempre {#a-route-of-your-app-always-wins}

Un percorso servito dalla tua app non è mai una sonda, qualunque cosa dicano i pattern. Passa le route come `ProbeConfig.Routes`, un `probes.AppRoutes` (un solo metodo: la route che risponde a un percorso, se esiste). `probes.NewStaticAppRoutes` accetta un elenco di percorsi, scritti come pattern. Una route che risponde a qualsiasi cosa (il catch-all di una single-page app) non deve essere elencata: altrimenti nessun percorso sonda risulterebbe «estraneo». I percorsi che ti appartengono ma a cui nessuna route dell'app risponde (una pagina servita da un web server posto davanti, un vecchio link mantenuto attivo) vanno inseriti nelle eccezioni del catalogo.

## Richieste che non portano a un ban {#hits-that-do-not-ban}

Come per l'[honeypot](honeypot.md#hits-that-do-not-ban): un indirizzo interno viene negato ma mai bannato; un ban manuale resta invariato; un client che dichiara lo user agent di un crawler attendibile senza essere verificato viene bannato al massimo per 10 minuti; e una richiesta del browser effettuata per un altro sito (un `<img>` sulla pagina di qualcuno che punta a `/.env`) viene negata ma non bannata, a meno che `BanCrossSite` non sia true ([Bannare le richieste effettuate per altri siti](cross-site-bans.md)).

Mantieni la fase dopo la regola IP, le regole salvate e i crawler attendibili; consenti i tuoi scanner di sicurezza prima di puntarli verso il sito.
