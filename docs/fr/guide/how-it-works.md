# Comment ça fonctionne {#how-it-works}

[Toute la documentation](README.md)

Cette page explique ce que Shieldon fait d'une requête : la terminologie qu'il emploie, les couches, le pipeline d'inspection que traverse chaque requête, les verdicts qu'il peut rendre, les règles et filtres qui y conduisent, ainsi que les bannissements qui s'ensuivent.

## Terminologie {#terms}

| Terme | Signification |
|---|---|
| Étape (*Stage*) | Une marche du pipeline d'inspection : une règle ou un filtre (`inspection.Stage`). |
| Règle (*Rule*) | Une étape qui décide d'après l'apparence de la requête (son adresse, son agent utilisateur, ses en-têtes, son chemin). Paquet `inspection/checks`. |
| Filtre (*Filter*) | Une étape qui décide d'après le comportement du client dans le temps (ses compteurs). Paquet `inspection/filters`. |
| Verdict | Ce qu'une étape décide : autoriser, refuser, soumettre un défi ou mettre en file d'attente (`inspection.Verdict`). |
| Bloquée (*Blocked*) | Une requête ayant reçu tout verdict autre qu'autoriser. |
| Robot de confiance (*Trusted crawler*) | Un robot de moteur de recherche (Google, Bing et autres) vérifié par DNS. |
| Bannissement temporaire | Un bannissement qui débute lorsqu'une étape (généralement un filtre) soumet un défi au visiteur ; il prend fin après un certain délai, ou lorsque le visiteur résout le CAPTCHA. |
| Bannissement permanent | Un bannissement qui n'expire jamais de lui-même et qu'un CAPTCHA ne peut pas lever : un bannissement issu d'une escalade, un bannissement manuel sans expiration, ou un bannissement demandé par une étape sans expiration. Ceux-ci, ainsi que les bannissements manuels assortis d'une expiration, sont transmis aux [pare-feux en périphérie](edge-firewalls.md). |
| Bannissement manuel | Un bannissement créé avec `actions.BanIP`, avec ou sans date d'expiration. Un CAPTCHA ne peut pas le lever. |
| Bannissement demandé par une étape | Un bannissement qu'une étape demande lorsqu'elle refuse une requête, comme celui du pot de miel : d'une durée d'un jour par défaut, ou sans expiration. |

## Couches {#the-layers}

![Les couches de Shieldon : les requêtes traversent d'abord la liste de blocage en périphérie (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) qui rejette les clients bannis, puis le middleware pare-feu de votre application Go et le pipeline d'inspection renvoyant allow, deny 403, challenge CAPTCHA ou queue 503 ; les bannissements qui expirent restent dans l'application tandis que les bannissements permanents (par escalade, désactivée par défaut) et les bannissements manuels sont envoyés vers la périphérie.](../../images/layers.svg)

Shieldon s'exécute au sein de votre application, devant vos handlers (gestionnaires). Un client suspect reçoit un CAPTCHA et un bannissement temporaire ; celui qui insiste peut être banni définitivement, et les bannissements permanents peuvent être poussés vers votre [pare-feu en périphérie](edge-firewalls.md), de sorte que le client est rejeté avant même d'atteindre vos serveurs.

## Le pipeline d'inspection {#the-inspection-pipeline}

![Comment une requête traverse le pipeline d'inspection : les étapes s'exécutent dans l'ordre, la règle IP et les règles stockées d'abord, puis les robots de confiance, le pot de miel, les sondes de scanners et les autres règles, puis les filtres ; la première étape qui rend un verdict décide ; allow laisse passer la requête vers l'application, deny répond 403, challenge affiche un CAPTCHA et déclenche un bannissement temporaire, queue répond 503 ; une requête qu'aucune étape ne tranche est autorisée.](../../images/pipeline.svg)

Chaque requête devient un `inspection.Visitor` (adresse, agent utilisateur, en-têtes, session, méthode, chemin), construit par `httpx.VisitorFactory`. Le `shieldon.Firewall` lui fait traverser l'`inspection.InspectionPipeline` : les étapes que vous avez construites, dans l'ordre où vous les avez fournies. La première étape qui rend un verdict tranche ; un visiteur qui franchit toutes les étapes est autorisé (`Verdict.Undecided()` signale ce cas).

L'ordre livré par le projet PHP, qui constitue un bon point de départ :

| Étape | Constructeur | Ce sur quoi elle décide |
|---|---|---|
| Règle IP | `checks.NewIPRule` | Les listes d'autorisation et de refus IP (adresses et plages CIDR). |
| Liste de règles | `checks.NewRuleListRule` | Les autorisations et bannissements conservés dans le dépôt de règles. |
| Robots de confiance | `checks.NewTrustedBotRule` | Les moteurs de recherche, vérifiés par DNS inverse puis direct. |
| Pot de miel | `checks.NewHoneypotRule` | Une requête vers une [URL leurre](honeypot.md). |
| Sondes de scanners | `checks.NewProbeRule` | Un chemin testé par les [scanners de vulnérabilités](scanner-probes.md). |
| Agent utilisateur | `checks.NewUserAgentRule` | Des fragments d'agents utilisateurs à refuser. |
| En-têtes | `checks.NewHeaderRule` | Des valeurs d'en-têtes à refuser, des en-têtes qu'une requête doit posséder. |
| DNS inverse | `checks.NewRDNSRule` | Le nom DNS inverse du client. Désactivée dans la configuration par défaut du projet PHP. |
| Fréquence | `filters.NewFrequencyFilter` | Les requêtes par seconde, minute, heure et jour. |
| Cookie | `filters.NewCookieFilter` | Le fait que le client ait exécuté ou non un script qui définit un cookie. |
| Referer | `filters.NewRefererFilter` | Les requêtes dépourvues de `Referer`. |
| Sessions par client | `filters.NewMultiSessionFilter` | Le nombre de sessions distinctes par client. |
| Visiteurs en ligne | `filters.NewSessionLimitFilter` | Le nombre de visiteurs en ligne simultanément. |

Conservez les règles avant les filtres : une IP autorisée ou un robot de confiance contourne toutes les étapes situées après sa règle. Une étape que vous ne construisez pas ne coûte rien. `pipeline.Judge` vérifie une disposition et signale les mêmes erreurs que le panneau du projet PHP (par exemple, une étape qui bannit placée avant une étape qui autorise) ; voir [Composants de règles](rule-components.md).

## Verdicts {#verdicts}

| Verdict | Constructeur | Ce que reçoit le visiteur de la part du [middleware](middleware.md) |
|---|---|---|
| allow | `inspection.Allow` | Votre handler. |
| deny | `inspection.Deny` | Une page 403. |
| challenge | `inspection.Challenge` | Une page 403 accompagnée d'un [CAPTCHA](captcha.md). Le résoudre lève le bannissement temporaire du visiteur, remet ses compteurs à zéro et le renvoie vers la page demandée. |
| queue | `inspection.Queue` | Une page 503 indiquant que le site est saturé (la limite de visiteurs en ligne). |

`Verdict.VisibleContext()` contient ce qu'un visiteur peut voir (`retry_after`, une `position` dans la file d'attente) ; `Context()` et `Detail()` peuvent décrire vos règles et sont réservés à vos journaux. Testez un verdict avec `IsAllowed()`, et non en le comparant à une valeur de votre cru : une requête qu'aucune étape ne tranche est une autorisation dont le motif est vide.

## Règles {#rules}

- **Règle IP** : adresses IPv4 et IPv6 et plages CIDR. La liste d'autorisation l'emporte ; `denyAll` refuse toute personne non autorisée.
- **Liste de règles** : les autorisations et bannissements du dépôt de règles (autorisations et bannissements manuels, bannissements temporaires, bannissements demandés par les étapes).
- **Robots de confiance** : Google, Bing, Yahoo, Yandex, Facebook et Twitter (`checks.DefaultTrustedBots()`), ainsi que tout robot que vous ajoutez, vérifiés par DNS inverse puis direct. Un robot de confiance est autorisé ; les usurpateurs qui utilisent son agent utilisateur sont refusés. Chaque résultat est mémorisé par adresse, et les nouvelles adresses sont vérifiées dans la limite d'un budget de requêtes DNS par client et au total, afin qu'une avalanche de faux robots ne puisse pas bloquer toutes les requêtes dans des résolutions DNS. Fournissez-lui un `dns.CachedResolver` reposant sur `dns.SystemResolver`.
- **Pot de miel** : bannit un client qui sollicite une URL leurre ; voir [Pot de miel](honeypot.md).
- **Sondes de scanners** : refuse les chemins testés par les scanners, tels que `/.env` ou `/wp-login.php`, et bannit un client qui insiste ; voir [Sondes de scanners](scanner-probes.md).
- **Agent utilisateur** : fragments d'agents utilisateurs à refuser (par exemple, robots SEO et archiveurs), et éventuellement un agent utilisateur vide.
- **En-têtes** : valeurs d'en-têtes à refuser, et en-têtes que tout navigateur envoie et qu'une requête doit posséder.
- **DNS inverse** : refuse les noms d'hôtes relevant des domaines que vous listez, et éventuellement les clients sans nom d'hôte ou dont le nom d'hôte ne renvoie pas vers son adresse IP. Elle effectue une résolution DNS pour chaque nouvelle adresse sans budget de requêtes ; ne l'utilisez donc que derrière un mécanisme qui limite ce débit, tel qu'un CDN ou une limitation de débit sur un proxy.

## Filtres {#filters}

Les filtres comptent ce que fait chaque client et soumettent un défi au client qui dépasse une limite :

- **Fréquence** : requêtes par seconde, minute, heure et jour. Chaque limite est un `*int` dans `filters.FrequencyConfig` ; nil la désactive, et `DefaultFrequencyConfig()` n'en définit aucune, définissez donc celles que vous souhaitez. Les valeurs par défaut du projet PHP sont 5, 60, 1 000 et 5 000.
- **Cookie** : un cookie défini par JavaScript. Insérez `CookieFilter.Script(nonce)` dans la balise `<head>` de vos pages ; un client qui ne l'exécute jamais se voit soumettre un défi. Voir [Le cookie JavaScript](javascript-cookie.md).
- **Referer** : requêtes dépourvues de `Referer`.
- **Sessions par client** : sessions distinctes par client (l'option `SessionID` du middleware).
- **Visiteurs en ligne** : visiteurs en ligne simultanément. Au lieu d'un défi, un visiteur dépassant la limite est mis en file d'attente (une réponse 503). Les visiteurs sont comptés par session, si bien qu'un robot qui ignore son cookie de session occupe une nouvelle place à chaque requête : laissez le filtre de fréquence devant lui.

Un client correspond à une adresse IPv4 ou à un réseau IPv6 (`/64` par défaut, `IPv6Prefix` dans la configuration de chaque filtre). Les compteurs sont conservés dans le dépôt de compteurs, que tous les serveurs doivent partager ([Stockage](storage.md)).

## Bannissements {#bans}

- **Bannissements temporaires** (`rules.NewTemporaryBans`, transmis avec `shieldon.WithTemporaryBans`). Un visiteur auquel une étape soumet un défi est banni pendant le nombre de secondes que vous indiquez (une heure dans la configuration par défaut du projet PHP) et voit le CAPTCHA à chaque requête jusqu'à ce qu'il le résolve ou que le bannissement expire. Sans cela, le défi ne dure que le temps de la fenêtre qui l'a déclenché.
- **Escalade** (désactivée par défaut, comme dans le projet PHP). Passez `rules.DefaultEscalation()` (ou `rules.NewEscalation`) à `checks.NewRuleListRule` : un visiteur banni qui continue d'envoyer des requêtes à un rythme rapproché (10 requêtes, chacune espacée d'au plus 5 secondes par rapport à la précédente ; une pause de 1 800 secondes remet le compteur à zéro) est banni définitivement. Cela coûte une écriture par requête provenant d'un visiteur banni. Activez cette option avec prudence : des humains peuvent aussi la déclencher (une personne qui recharge la page de défi, une application monopage qui émet plusieurs requêtes par vue, de nombreux utilisateurs derrière une même adresse).
- **Bannissements manuels** : ils sont créés avec `actions.BanIP` ; un CAPTCHA ne peut pas les lever. `actions.UnbanIP` en lève un, `actions.AllowIP` autorise une adresse.
- **Bannissements demandés par une étape.** Le [pot de miel](honeypot.md) et les [sondes de scanners](scanner-probes.md) bannissent eux-mêmes le client ; une étape de votre cru peut le faire également, en renvoyant `inspection.Deny(reason, detail, ctx, inspection.BanFor(3600))` (ou `inspection.BanForGood()`). Ces bannissements sont enregistrés par le `rules.RequestedBans` que vous transmettez avec `shieldon.WithRequestedBans`.

Les bannissements sont lus par l'étape de liste de règles. Sans elle, les bannissements temporaires continuent d'être enregistrés mais rien n'agit dessus. Les bannissements permanents peuvent être poussés vers les [pare-feux en périphérie](edge-firewalls.md).

## Événements {#events}

Le pare-feu et les actions émettent des événements (paquet `events`) : `VisitorBlocked`, `IPBanned`, `BanEscalated`, `CaptchaPassed`, `IPUnbanned`, `IPAllowed`, `AllowRevoked`, `CountersReset`, `ExpiredPruned`, `SettingsUpdated` et `EdgeSynced`. Transmettez un `dispatch.EventDispatcher` avec `shieldon.WithEvents`, et mettez-vous à l'écoute avec `dispatch.On` :

```go
logBlocked := dispatch.On(func(ctx context.Context, e *events.VisitorBlocked) error {
	slog.InfoContext(ctx, "blocked", "ip", e.Visitor.IP(), "reason", e.Verdict.Reason())
	return nil
})
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatch.New(logBlocked)))
```

Pour conserver un journal des requêtes bloquées comme le fait le panneau du projet PHP, enregistrez-les depuis un tel écouteur au moyen d'un `logs.Repository` (l'implémentation SQL est `sqlstore.NewLogRepository`).

## Voir aussi {#see-also}

- [Le middleware](middleware.md) et [Frameworks](frameworks.md).
- [Configuration](configuration.md) : paramètres d'exécution et actions.
