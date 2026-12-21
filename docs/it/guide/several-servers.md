# Esecuzione su più server {#running-on-several-servers}

[Tutta la documentazione](README.md)

Shieldon funziona allo stesso modo in un singolo processo e su più server applicativi, VM o container dietro un load balancer, a patto che condividano lo stato descritto di seguito. Questa pagina indica dove risiede ciascuno stato, cosa va condiviso, cosa smette di funzionare quando non lo è e come eseguire i job pianificati e considerare attendibili i proxy su più server.

Con un solo processo nulla di tutto questo è necessario: lì gli store in memoria funzionano ([Archiviazione](storage.md#in-memory)).

## In breve {#in-short}

Dietro un load balancer, tutti i server devono condividere lo store delle regole, lo store dei contatori, i segreti dei CAPTCHA e il file trappola. Altrimenti ogni server conta per conto proprio e un client che distribuisce le richieste tra di essi resta sotto i limiti. Esegui i job pianificati (pulizia, sincronizzazione edge, riepiloghi degli avvisi) su un solo server.

Il middleware non avvia goroutine e non mantiene alcuno stato proprio, e le fasi conservano il loro negli store che fornisci, quindi non serve condividere nient'altro.

## Dove risiede ciascuno stato {#what-state-lives-where}

| Stato | Dove | Condiviso tramite |
|---|---|---|
| Regole (ban, autorizzazioni, ban temporanei e i relativi tentativi di escalation) | lo store delle regole, `sqlstore.NewRuleRepository` (`<prefix>rules`) | il database |
| Log | lo store dei log, `sqlstore.NewLogRepository` (`<prefix>logs`), se li scrivi | il database |
| Impostazioni di runtime, ordine delle fasi e relative attivazioni | lo store delle impostazioni, `sqlstore.NewSettingsRepository` (`<prefix>settings`) | il database; ogni server deve ricostruire le proprie fasi quando cambiano |
| Stato della sincronizzazione edge (ultima esecuzione, voci presenti) | `sqlstore.NewEdgeStateRepository` (`<prefix>edge_syncs`, `<prefix>edge_entries`) | il database |
| Contatori dei filtri (frequenza, cookie, referer, sessioni), le sonde contate prima di un ban, i visitatori online, i token CAPTCHA già usati, il limite di errori del puzzle a scorrimento, i budget di lookup dei crawler attendibili, la protezione dai flood degli avvisi | lo store dei contatori (`contracts.CounterStore`): `sqlstore.NewCounterStore` o `cachestore.NewCounterStore` | il database oppure una cache condivisa |
| Risposte DNS per le regole dei crawler attendibili e del DNS inverso | `dns.CachedResolver` su qualsiasi `contracts.Cache` | nulla: una cache per server si limita a ripetere la ricerca |
| ID di sessione (i filtri di sessione contano in base a esso) | il tuo cookie di sessione; i conteggi sono nello store dei contatori | un ID di sessione che ogni server legge allo stesso modo |
| Token CAPTCHA | il modulo del visitatore, firmato con il segreto del driver | lo stesso segreto su ogni server |
| Copie ridimensionate degli sfondi del puzzle a scorrimento | nel processo e in `SliderOptions.CacheDirectory` sul disco locale di ciascun server | nulla: ogni server decodifica un'immagine una sola volta |
| File trappola dell'honeypot | il file letto da `honeypot.NewTrapFile`, distribuito insieme all'applicazione | il deploy: ogni server riceve lo stesso file |

I CAPTCHA a immagine, proof of work e puzzle a scorrimento non salvano nulla in sessione: i loro token sono firmati per l'IP del visitatore e contrassegnati come usati nello store dei contatori, quindi un token emesso da un server viene accettato da un altro solo se tutti i server hanno lo stesso segreto e lo stesso store dei contatori. reCAPTCHA e Turnstile vengono verificati presso il provider.

## Cosa va condiviso {#what-must-be-shared}

- **Un unico database** per le regole, le impostazioni e lo stato edge. Esegui `sqlstore.NewSchema(db).Create(ctx)` una volta per release, da un passaggio del deploy, anziché da ogni server all'avvio.
- **Un unico store dei contatori.** `sqlstore.NewCounterStore` sul database condiviso è esatto; `cachestore.NewCounterStore` su un Redis o un Memcached condiviso (con un piccolo adapter `contracts.Cache`) è più veloce, ma una cache non offre un incremento atomico, quindi due server che contano nello stesso momento possono occasionalmente perdere un conteggio. `storage/filecache` è condiviso solo dai processi di una stessa macchina.
- **Lo stesso segreto CAPTCHA** su ogni server (`captcha.NewImageCaptcha(secret, ...)` e gli altri driver self-hosted), tenuto fuori dal codice.
- **La stessa chiave `SecretBox`** (`settings.NewAESGCMBox`) quando le credenziali edge sono salvate nella tabella delle impostazioni.

## Cosa smette di funzionare se non sono condivisi {#what-breaks-when-it-is-not}

- **Contatori per server** (`storage.NewInMemoryCounterStore` oppure una cache per server). Ogni server conta per conto proprio. Un attaccante che distribuisce le richieste su N server invia N volte il limite prima che un filtro scatti; un token CAPTCHA già usato su un server viene accettato di nuovo su un altro e ogni server consuma il proprio budget di lookup per i crawler attendibili.
- **Regole per server** (`storage.NewInMemoryRuleRepository`). Un ban creato su un server vale solo lì, e un CAPTCHA risolto rimuove il ban su un solo server.
- **Un segreto CAPTCHA diverso su ogni server.** Un token firmato su un server viene rifiutato su un altro, quindi un visitatore la cui risposta arriva a un altro server non supera la sfida.
- **Impostazioni modificate senza ricostruzione.** Il firewall non conserva impostazioni: un server che non ricostruisce le proprie fasi quando le impostazioni cambiano continua a usare quelle vecchie. Ascolta `events.SettingsUpdated` sul server che ha effettuato la modifica e fai ricaricare gli altri tramite un timer o un tuo messaggio.

## Pianificazione {#scheduling}

Esegui ciascun job pianificato su un solo server, tramite cron, un CronJob di Kubernetes o un tuo meccanismo di elezione del leader:

- La pulizia (`actions.PruneExpired` e il `Prune` dello store dei contatori SQL), ad esempio una volta al giorno; consulta [Archiviazione](storage.md#scheduled-clean-up).
- La sincronizzazione edge (`edge.Sync` o `actions.SyncEdge`), ad esempio ogni cinque minuti. Esegui una sola sincronizzazione alla volta per ciascuna lista; consulta [Firewall edge](edge-firewalls.md#running-the-sync).
- I riepiloghi degli avvisi (`send.Flush(ctx)`), almeno una volta per finestra della protezione dai flood, costruiti come li costruiscono le richieste; consulta [Avvisi](alerts.md#the-throttle).

## Proxy attendibili dietro un load balancer e un edge {#trusted-proxies-behind-a-load-balancer-and-an-edge}

Dietro un load balancer, ogni richiesta proviene dal load balancer: consideralo attendibile in `Options.Visitors` con `httpx.NewVisitorFactory` (indicandone gli indirizzi o le subnet), oppure con `httpx.ForEdge` quando davanti c'è anche un edge come Cloudflare, così che il client venga letto dall'header dell'edge e il load balancer venga scavalcato. Un AWS Application Load Balancer non ha intervalli pubblicati: elencane le subnet. [Il middleware](middleware.md#behind-a-cdn-or-a-load-balancer) riporta i dettagli.

## Vedi anche {#see-also}

- [Archiviazione](storage.md): gli store e i relativi contratti.
- [Installazione](installation.md#behind-a-cdn-or-a-load-balancer).
