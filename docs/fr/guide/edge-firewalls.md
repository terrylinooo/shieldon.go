# Pare-feux en périphérie {#edge-firewalls}

[Toute la documentation](README.md)

Shieldon décide qui est banni ; un pare-feu en périphérie (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) peut écarter ces clients avant qu'ils n'atteignent votre serveur. Le paquet `edge` y pousse les bannissements permanents. Aucun SDK cloud n'est nécessaire : les pilotes dialoguent avec les API REST des fournisseurs au moyen de n'importe quel `*http.Client` et signent eux-mêmes leurs requêtes (AWS SigV4, JWT de compte de service pour Google, identifiants client pour Azure).

- [Ce qui est poussé](#what-is-pushed)
- [Exécuter la synchronisation](#running-the-sync)
- [Fournisseurs](#providers)
- [La véritable adresse IP du client derrière une périphérie](#the-real-client-ip-behind-an-edge)

## Ce qui est poussé {#what-is-pushed}

- **Bannissements permanents et bannissements manuels** : tous les bannissements manuels (avec ou sans expiration), les bannissements temporaires transformés en bannissements permanents par escalade, ainsi que les bannissements sans expiration demandés par une étape. Un bannissement demandé par une étape avec une expiration n'est pas poussé.
- **Les bannissements temporaires restent dans l'application**. Le pare-feu soumet un défi à ces visiteurs, et la résolution du CAPTCHA lève le bannissement, ce qu'un client écarté en périphérie ne pourrait jamais faire.
- **Les bannissements manuels d'abord, puis les plus récents, jusqu'à un plafond** (le paramètre `maxEntries` de `NewDesiredBlocklist`), afin que les bannissements automatiques ne prennent jamais la place d'un bannissement manuel. Maintenez ce plafond dans la limite fixée par le fournisseur.

Une entrée n'est jamais poussée lorsqu'elle partage la moindre adresse avec une plage à usage spécial (privée, boucle locale, lien local, CGNAT, documentation, multidiffusion, réservée), avec la liste `neverBlock` que vous fournissez à `edge.NewSafety` (vos serveurs, vos répartiteurs de charge, vos bureaux), avec la liste d'autorisation IP (`allowed`), ou avec un robot que l'étape des robots de confiance a vérifié (passez `trustedBotRule.IsVerified` comme troisième argument de `NewSafety`).

## Exécuter la synchronisation {#running-the-sync}

Chaque exécution lit la liste du fournisseur, la compare aux bannissements qui devraient y figurer et applique la différence : les bannissements levés ou expirés quittent ainsi la liste, et une exécution échouée, une panne ou une modification manuelle sont corrigées par l'exécution suivante. Shieldon supprime tout ce qu'il n'a pas placé lui-même ; **réservez donc à Shieldon une liste qui lui est propre**, bloquée par une seule règle WAF. Lancez la synchronisation depuis cron, par exemple toutes les cinq minutes, et jamais sur le chemin des requêtes :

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

- `Run` n'échoue jamais dans son ensemble : le `edge.SyncResult` de chaque fournisseur indique ce qui a changé et, en cas d'échec, pourquoi, avec les identifiants masqués. `dryRun` (simulation) calcule la différence sans rien modifier.
- N'exécutez qu'une seule synchronisation à la fois par liste.
- `actions.SyncEdge` exécute la même synchronisation, enregistre chaque résultat dans un dépôt d'état de la périphérie (`sqlstore.NewEdgeStateRepository`) et émet l'événement `events.EdgeSynced`. `actions.KeepOffEdge` ajoute des plages au paramètre stocké `edge.never_block`.

## Fournisseurs {#providers}

`edge.FromSettings` construit les pilotes à partir de paramètres à plat, tels qu'ils proviennent de l'environnement ; un fournisseur dont tous les paramètres sont vides est ignoré, et un fournisseur configuré mais mal formé est ignoré et signalé. Les procédures de configuration et les limites ci-dessous sont propres à chaque fournisseur ; les liens correspondants figurent dans le [guide des pare-feux en périphérie](https://terrylinooo.github.io/shieldon/fr/3.x/edge-firewalls.html#providers) du projet PHP.

### Cloudflare {#cloudflare}

Une **liste d'IP** au niveau du compte, utilisée par une **règle personnalisée WAF** sur chaque zone.

1. Créez dans le compte une liste personnalisée de type IP, par exemple `shieldon_bans`. Ne l'utilisez pour rien d'autre.
2. Ajoutez à la zone une règle personnalisée WAF avec l'expression `ip.src in $shieldon_bans` et l'action Block.
3. Créez un jeton d'API doté de la seule permission **Account Filter Lists Edit** pour ce compte.
4. Renseignez `cloudflare_api_token`, `cloudflare_account_id` et `cloudflare_list_id`.

Une liste d'IP accepte les plages IPv4 de /8 à /32 et les plages IPv6 de /12 à /128. Nombre d'éléments, toutes listes personnalisées confondues : 10 000 avec les offres Free, Pro et Business, 500 000 avec Enterprise.

### AWS WAF {#aws-waf}

Deux **ensembles d'IP** (*IP sets*), l'un `IPV4` et l'autre `IPV6`, chacun référencé par une règle Block du web ACL.

1. Créez les ensembles d'IP dans la région du web ACL (pour CloudFront, avec la portée `CLOUDFRONT` dans `us-east-1`). Ne les utilisez pour rien d'autre.
2. Ajoutez une règle au web ACL : une correspondance « IP set » sur chaque ensemble, avec l'action Block.
3. Créez pour la synchronisation une identité IAM autorisée uniquement à `wafv2:GetIPSet` et `wafv2:UpdateIPSet` sur les ARN des deux ensembles.
4. Renseignez `aws_access_key_id`, `aws_secret_access_key`, `aws_region`, `aws_ipv4_set_name` avec `aws_ipv4_set_id`, `aws_ipv6_set_name` avec `aws_ipv6_set_id`, ainsi que `aws_scope` (`REGIONAL`, la valeur par défaut, ou `CLOUDFRONT`). Avec des identifiants temporaires, renseignez également `aws_session_token`.

10 000 adresses par ensemble d'IP : maintenez le plafond à 10 000 au plus par version d'IP. Les régions de Chine et les régions isolées sont refusées.

### Google Cloud Armor {#google-cloud-armor}

Des **groupes d'adresses** Network Security (un pour IPv4, un pour IPv6), référencés par une règle de refus d'une stratégie de sécurité backend globale. Ils nécessitent Cloud Armor Enterprise.

1. Activez l'API Network Security.
2. Créez les groupes avec `gcloud network-security address-groups create` (`--type IPv4` ou `IPv6`, `--purpose CLOUD_ARMOR`, une `--capacity`).
3. Ajoutez une règle de refus : `evaluateAddressGroup('shieldon-v4', origin.ip) || evaluateAddressGroup('shieldon-v6', origin.ip)`.
4. Créez un compte de service et une clé JSON, avec un rôle personnalisé ne comportant que `networksecurity.addressGroups.get`, `networksecurity.addressGroups.update` et `networksecurity.operations.get`.
5. Renseignez `google_credentials` (la clé JSON, ou le chemin du fichier qui la contient), `google_ipv4_group` et/ou `google_ipv6_group`, et éventuellement `google_project_id` et `google_location` (`global`).

### Azure WAF {#azure-waf}

Des règles personnalisées dotées d'une condition `IPMatch` dans une stratégie WAF **Front Door** ou **Application Gateway**. Le pilote gère les règles nommées `ShieldonBans1`, `ShieldonBans2`, ..., avec des priorités à partir de 90, et laisse toutes les autres règles de la stratégie telles qu'il les lit.

1. Laissez libres dans la stratégie les priorités allant de `azure_first_priority` à `azure_first_priority + azure_max_rules - 1`.
2. Inscrivez une application dans Entra ID avec un secret client, et accordez à son principal de service, sur la seule stratégie, les permissions `read` et `write` du type de stratégie concerné.
3. Renseignez `azure_tenant_id`, `azure_client_id`, `azure_client_secret`, `azure_subscription_id`, `azure_resource_group`, `azure_policy_name` et `azure_policy_type` (`front_door`, la valeur par défaut, ou `application_gateway`).

Sur Front Door, le pilote effectue la correspondance sur `SocketAddr`, l'adresse qu'un client ne peut pas falsifier ; identifiez le client avec `httpx.ForEdge(enums.TrustedEdgeAzure, ...)`, qui lit `X-Azure-SocketIP`, afin que la règle et le pare-feu concordent. Le `IPMatch` d'Application Gateway n'accepte que l'IPv4.

## La véritable adresse IP du client derrière une périphérie {#the-real-client-ip-behind-an-edge}

Derrière une périphérie, la connexion provient de la périphérie elle-même : chaque bannissement frapperait alors l'adresse de celle-ci. Construisez les visiteurs avec `httpx.ForEdge` (voir [Le middleware](middleware.md#behind-a-cdn-or-a-load-balancer)) : l'en-tête de la périphérie n'est lu que lorsque la connexion provient des plages qu'elle publie ou des proxys que vous listez, en parcourant `X-Forwarded-For` depuis la droite.

Les plages sont livrées avec le module, accompagnées de leur date de publication. Pour en utiliser de plus récentes, récupérez-les depuis une tâche planifiée (celles de Cloudflare et d'AWS sont publiées ; `httpx.EdgeSource` fournit l'URL, `httpx.ParseEdgeRanges` lit la réponse), écrivez-les avec `httpx.WriteEdgeRanges` dans un répertoire que chaque serveur peut lire, puis chargez-les avec `httpx.LoadEdgeRanges`. Un Application Load Balancer d'AWS n'a pas de plages publiées : ajoutez ses sous-réseaux aux proxys.
