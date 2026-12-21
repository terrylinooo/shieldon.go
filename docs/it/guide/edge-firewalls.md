# Firewall edge {#edge-firewalls}

[Tutta la documentazione](README.md)

Shieldon decide chi è bannato; un firewall edge (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) può scartare quei client prima che raggiungano il tuo server. Il package `edge` invia lì i ban permanenti. Non serve alcun SDK cloud: i driver comunicano con le API REST dei provider tramite qualsiasi `*http.Client` e firmano da sé le proprie richieste (AWS SigV4, il JWT dell'account di servizio di Google, le client credentials di Azure).

- [Cosa viene inviato](#what-is-pushed)
- [Eseguire la sincronizzazione](#running-the-sync)
- [Provider](#providers)
- [L'IP reale del client dietro un edge](#the-real-client-ip-behind-an-edge)

## Cosa viene inviato {#what-is-pushed}

- **Ban permanenti e ban manuali**: ogni ban manuale (con o senza scadenza), i ban temporanei diventati permanenti per escalation e i ban definitivi richiesti da una fase. Un ban richiesto da una fase con una scadenza non viene inviato.
- **I ban temporanei restano nell'applicazione**. Il firewall sottopone una sfida a quei visitatori e risolvere il CAPTCHA rimuove il ban, cosa che un client scartato all'edge non potrebbe mai fare.
- **Prima i ban manuali, poi i più recenti, fino a un limite massimo** (il `maxEntries` di `NewDesiredBlocklist`), così i ban automatici non prendono mai il posto di un ban manuale. Mantieni il limite entro quello consentito dal provider.

Una voce non viene mai inviata quando condivide anche un solo indirizzo con un intervallo per usi speciali (privato, loopback, link-local, CGNAT, documentazione, multicast, riservato), con la lista `neverBlock` che passi a `edge.NewSafety` (i tuoi server, i load balancer, l'ufficio), con la lista di autorizzazione IP (`allowed`) o con un crawler verificato dalla fase dei crawler attendibili (passa `trustedBotRule.IsVerified` come terzo argomento di `NewSafety`).

## Eseguire la sincronizzazione {#running-the-sync}

Ogni esecuzione legge la lista del provider, la confronta con i ban che dovrebbero esserci e applica la differenza: così i ban rimossi e scaduti escono dalla lista, e un'esecuzione fallita, un disservizio o una modifica manuale vengono corretti dall'esecuzione successiva. Shieldon rimuove tutto ciò che non ha inserito lui, quindi **dedica a Shieldon una lista tutta sua**, bloccata da un'unica regola WAF. Eseguila da cron, per esempio ogni cinque minuti, mai nel percorso delle richieste:

```go
ctx := context.Background()
var ruleStore rules.RuleRepository // your rule store

safety, err := edge.NewSafety([]string{"198.51.100.10", "2001:db8::10"}, []string{"127.0.0.1"}, nil)
if err != nil {
	log.Fatal(err)
}
desired, err := edge.NewDesiredBlocklist(ruleStore, safety, 5000)
if err != nil {
	log.Fatal(err)
}
providers := edge.FromSettings(edge.NewHTTPSender(nil), map[string]any{
	"cloudflare_api_token":  os.Getenv("SHIELDON_CLOUDFLARE_API_TOKEN"),
	"cloudflare_account_id": os.Getenv("SHIELDON_CLOUDFLARE_ACCOUNT_ID"),
	"cloudflare_list_id":    os.Getenv("SHIELDON_CLOUDFLARE_LIST_ID"),
}, nil, nil)
sync, err := edge.NewSync(desired, providers)
if err != nil {
	log.Fatal(err)
}
dryRun := len(os.Args) > 1 && os.Args[1] == "--dry-run"
for _, result := range sync.Run(ctx, dryRun) {
	fmt.Println(result.Summary())
}
```

- `Run` non fallisce mai nel suo complesso: l'`edge.SyncResult` di ciascun provider indica cosa è cambiato e, in caso di errore, perché, con le credenziali oscurate. `dryRun` calcola la differenza senza modificare nulla.
- Esegui una sola sincronizzazione alla volta per ciascuna lista.
- `actions.SyncEdge` esegue la stessa sincronizzazione, registra ogni risultato in uno store dello stato edge (`sqlstore.NewEdgeStateRepository`) ed emette `events.EdgeSynced`. `actions.KeepOffEdge` aggiunge intervalli all'impostazione salvata `edge.never_block`.

## Provider {#providers}

`edge.FromSettings` costruisce i driver a partire da impostazioni piatte, così come arrivano dall'ambiente; un provider con tutte le impostazioni vuote viene escluso, mentre uno configurato ma con impostazioni non valide viene escluso e segnalato. I passaggi di configurazione e i limiti riportati di seguito sono quelli di ciascun provider; i relativi link si trovano nella [guida ai firewall edge](https://terrylinooo.github.io/shieldon/3.x/edge-firewalls.html#providers) del progetto PHP.

### Cloudflare {#cloudflare}

Un'unica **lista IP** a livello di account, usata da un'unica **regola personalizzata WAF** su ogni zona.

1. Crea nell'account una lista personalizzata di tipo IP, per esempio `shieldon_bans`. Non usarla per nient'altro.
2. Aggiungi alla zona una regola personalizzata WAF con espressione `ip.src in $shieldon_bans` e azione Block.
3. Crea un token API con l'unico permesso **Account Filter Lists Edit** per quell'account.
4. Imposta `cloudflare_api_token`, `cloudflare_account_id` e `cloudflare_list_id`.

Una lista IP accetta intervalli IPv4 da /8 a /32 e IPv6 da /12 a /128. Elementi complessivi in tutte le liste personalizzate: 10.000 sui piani Free, Pro e Business, 500.000 su Enterprise.

### AWS WAF {#aws-waf}

Due **IP set**, uno `IPV4` e uno `IPV6`, ciascuno referenziato da una regola Block della web ACL.

1. Crea gli IP set nella Region della web ACL (per CloudFront, scope `CLOUDFRONT` in `us-east-1`). Non usarli per nient'altro.
2. Aggiungi alla web ACL una regola: corrispondenza "IP set" su ciascun set, azione Block.
3. Crea per la sincronizzazione un'identità IAM autorizzata soltanto a `wafv2:GetIPSet` e `wafv2:UpdateIPSet` sugli ARN dei due set.
4. Imposta `aws_access_key_id`, `aws_secret_access_key`, `aws_region`, `aws_ipv4_set_name` con `aws_ipv4_set_id`, `aws_ipv6_set_name` con `aws_ipv6_set_id` e `aws_scope` (`REGIONAL`, il valore predefinito, oppure `CLOUDFRONT`). Con credenziali temporanee, anche `aws_session_token`.

10.000 indirizzi per IP set: mantieni il limite massimo entro 10.000 per versione di IP. Le Region della Cina e quelle isolate vengono rifiutate.

### Google Cloud Armor {#google-cloud-armor}

I **gruppi di indirizzi** di Network Security (uno IPv4, uno IPv6), referenziati da un'unica regola deny di una policy di sicurezza backend globale. Richiedono Cloud Armor Enterprise.

1. Attiva la Network Security API.
2. Crea i gruppi con `gcloud network-security address-groups create` (`--type IPv4` o `IPv6`, `--purpose CLOUD_ARMOR`, una `--capacity`).
3. Aggiungi una regola deny: `evaluateAddressGroup('shieldon-v4', origin.ip) || evaluateAddressGroup('shieldon-v6', origin.ip)`.
4. Crea un account di servizio e una chiave JSON, con un ruolo personalizzato che contenga soltanto `networksecurity.addressGroups.get`, `networksecurity.addressGroups.update` e `networksecurity.operations.get`.
5. Imposta `google_credentials` (la chiave JSON oppure il percorso del file che la contiene), `google_ipv4_group` e/o `google_ipv6_group` e, facoltativamente, `google_project_id` e `google_location` (`global`).

### Azure WAF {#azure-waf}

Regole personalizzate con una condizione `IPMatch` in una policy WAF di **Front Door** o di **Application Gateway**. Il driver gestisce le regole denominate `ShieldonBans1`, `ShieldonBans2`, ... con priorità a partire da 90, e lascia ogni altra regola della policy esattamente come la legge.

1. Lascia libere nella policy le priorità da `azure_first_priority` a `azure_first_priority + azure_max_rules - 1`.
2. Registra un'app in Entra ID con un client secret e assegna al suo service principal, soltanto sulla policy, i permessi `read` e `write` del tipo di policy.
3. Imposta `azure_tenant_id`, `azure_client_id`, `azure_client_secret`, `azure_subscription_id`, `azure_resource_group`, `azure_policy_name` e `azure_policy_type` (`front_door`, il valore predefinito, oppure `application_gateway`).

Su Front Door il driver confronta `SocketAddr`, l'indirizzo che un client non può falsificare; leggi il client con `httpx.ForEdge(enums.TrustedEdgeAzure, ...)`, che legge `X-Azure-SocketIP`, così la regola e il firewall concordano. L'`IPMatch` di Application Gateway accetta solo IPv4.

## L'IP reale del client dietro un edge {#the-real-client-ip-behind-an-edge}

Dietro un edge, la connessione proviene dall'edge: ogni ban ricadrebbe sull'indirizzo dell'edge. Costruisci i visitatori con `httpx.ForEdge` (consulta [Il middleware](middleware.md#behind-a-cdn-or-a-load-balancer)): l'header dell'edge viene letto solo quando la connessione proviene dagli intervalli pubblicati dall'edge o dai proxy che elenchi, scorrendo `X-Forwarded-For` da destra.

Gli intervalli sono inclusi nel modulo, insieme alla loro data di pubblicazione. Per usarne di più aggiornati, scaricali da un job pianificato (quelli di Cloudflare e di AWS sono pubblicati; `httpx.EdgeSource` fornisce l'URL, `httpx.ParseEdgeRanges` legge la risposta), scrivili con `httpx.WriteEdgeRanges` in una directory letta da ogni server e caricali con `httpx.LoadEdgeRanges`. Un Application Load Balancer di AWS non ha intervalli pubblicati: aggiungi le sue subnet ai proxy.
