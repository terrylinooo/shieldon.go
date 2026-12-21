# Documentazione di Shieldon for Go {#shieldon-for-go-documentation}

Le guide per installare, configurare ed eseguire Shieldon for Go, un firewall per applicazioni web (WAF) per applicazioni Go: un middleware `net/http` con zero dipendenze al di fuori della libreria standard. Inizia da [Installazione](installation.md) e [Come funziona](how-it-works.md); il resto può essere letto in qualsiasi ordine. La pagina principale del progetto è il [README](../../../readmes/README.it.md) e il riferimento dell'API si trova su [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

Questo modulo è il port in Go del Core del progetto PHP, la parte di Shieldon 3.x indipendente dal framework. Il pannello di amministrazione, l'API REST, il server MCP e i comandi Artisan del progetto PHP appartengono alla sua integrazione con Laravel e non sono stati portati; le azioni e le impostazioni che richiamano, invece, sì.

## Per iniziare {#getting-started}

| Documento | Cosa tratta |
|---|---|
| [Installazione](installation.md) | Requisiti, il modulo, le tabelle, come avvolgere il tuo router, l'indirizzo del client dietro una CDN o un load balancer, la pulizia pianificata, gli aggiornamenti. |
| [Come funziona](how-it-works.md) | I termini, la pipeline di ispezione, i verdetti, le regole, i filtri, i ban e gli eventi. |
| [Configurazione](configuration.md) | Le opzioni e i valori predefiniti di ogni fase, le impostazioni di runtime, le azioni, le pagine e le loro traduzioni. |
| [Il middleware](middleware.md) | Le sue opzioni, le sessioni, le pagine, il comportamento fail-closed o fail-open, gli avvisi inviati dopo la risposta. |
| [Framework](frameworks.md) | `net/http`, Chi, Gorilla, Echo, Gin e Fiber. |

## Protezione {#protection}

| Documento | Cosa tratta |
|---|---|
| [Componenti delle regole](rule-components.md) | Ordinare le fasi e attivarle o disattivarle a runtime, il controllo dell'ordine, i componenti creati senza codice, la prova di una richiesta. |
| [Honeypot](honeypot.md) | URL esca nascosti nel tuo JavaScript che bannano chiunque ne richieda uno. |
| [Sonde degli scanner](scanner-probes.md) | Rifiutare i percorsi provati dagli scanner di vulnerabilità e bannare chi continua a provarli. |
| [Bannare le richieste effettuate per altri siti](cross-site-bans.md) | Perché una richiesta che un browser ha effettuato per un altro sito non viene bannata per impostazione predefinita, e l'opzione che la fa bannare. |
| [Il cookie JavaScript](javascript-cookie.md) | Sottoporre una sfida ai client che non eseguono JavaScript, senza compromettere il funzionamento dei client AJAX e API. |
| [Driver CAPTCHA](captcha.md) | Immagine, proof of work, puzzle a scorrimento, reCAPTCHA e Turnstile: cosa dimostra e quanto costa ciascuno. |

## Operatività {#operations}

| Documento | Cosa tratta |
|---|---|
| [Avvisi](alerts.md) | Avvisi di ban verso Slack, Discord e Telegram, la protezione dai flood, l'invio dopo la risposta. |
| [Firewall edge](edge-firewalls.md) | Inviare i ban permanenti a Cloudflare, AWS WAF, Google Cloud Armor o Azure WAF e leggere l'indirizzo del client dietro un edge. |
| [Archiviazione](storage.md) | Gli store SQL, in cache e in memoria, e la pulizia pianificata. |
| [Esecuzione su più server](several-servers.md) | Dove si trova ciascuno stato e cosa devono condividere tutti i server. |
| [Limitazioni note](known-limitations.md) | I compromessi da conoscere. |

## Oltre il middleware {#beyond-the-middleware}

| Documento | Cosa tratta |
|---|---|
| [Estensione](extending.md) | Fasi, driver CAPTCHA, impostazioni e store personalizzati. |
| [Senza il middleware](without-middleware.md) | Gestire tu stesso il verdetto, in un tuo handler, collegando a mano gli avvisi, la sincronizzazione edge e la pulizia. |

## Il port {#the-port}

[PORTING.md](../../../PORTING.md) associa ogni file del Core del progetto PHP alla sua controparte in Go ed elenca tutte le differenze intenzionali rispetto a PHP; [CHANGELOG.md](../../../CHANGELOG.md) elenca le modifiche di ogni release. La documentazione del progetto PHP, relativa all'integrazione con Laravel e al suo pannello di amministrazione, si trova su <https://terrylinooo.github.io/shieldon/3.x/>.
