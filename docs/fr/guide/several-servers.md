# Exécution sur plusieurs serveurs {#running-on-several-servers}

[Toute la documentation](README.md)

Shieldon fonctionne de la même manière dans un seul processus et sur plusieurs serveurs d'application, machines virtuelles ou conteneurs derrière un répartiteur de charge, à condition qu'ils partagent l'état décrit ci-dessous. Cette page indique où réside chaque état, ce qui doit être partagé, ce qui ne fonctionne plus lorsqu'il ne l'est pas, et comment exécuter les tâches planifiées et faire confiance aux proxys sur plusieurs serveurs.

Un processus unique n'a besoin de rien de tout cela : les dépôts en mémoire y suffisent ([Stockage](storage.md#in-memory)).

## En bref {#in-short}

Derrière un répartiteur de charge, tous les serveurs doivent partager le dépôt de règles, le dépôt de compteurs, les secrets CAPTCHA et le fichier piège. Sinon, chaque serveur compte de son côté, et un client qui répartit ses requêtes entre eux passe sous les limites. Exécutez les tâches planifiées (nettoyage, synchronisation avec la périphérie, récapitulatifs d'alertes) sur un seul serveur.

Le middleware ne lance aucune goroutine et ne conserve aucun état qui lui soit propre, et les étapes conservent le leur dans les dépôts que vous leur fournissez : rien d'autre n'a donc besoin d'être partagé.

## Où réside chaque état {#what-state-lives-where}

| État | Emplacement | Partagé par |
|---|---|---|
| Règles (bannissements, autorisations, bannissements temporaires et leurs tentatives d'escalade) | le dépôt de règles, `sqlstore.NewRuleRepository` (`<prefix>rules`) | la base de données |
| Journaux | le dépôt de journaux, `sqlstore.NewLogRepository` (`<prefix>logs`), si vous les écrivez | la base de données |
| Paramètres d'exécution, ordre des étapes et activation de chacune | le dépôt de paramètres, `sqlstore.NewSettingsRepository` (`<prefix>settings`) | la base de données ; chaque serveur doit reconstruire ses étapes lorsqu'ils changent |
| État de la synchronisation avec la périphérie (dernière exécution, entrées détenues) | `sqlstore.NewEdgeStateRepository` (`<prefix>edge_syncs`, `<prefix>edge_entries`) | la base de données |
| Compteurs des filtres (fréquence, cookie, referer, sessions), sondes comptées avant un bannissement, visiteurs en ligne, jetons CAPTCHA utilisés, limite d'échecs du puzzle à glissière, budgets de requêtes DNS des robots de confiance, protection contre la saturation des alertes | le dépôt de compteurs (`contracts.CounterStore`) : `sqlstore.NewCounterStore` ou `cachestore.NewCounterStore` | la base de données, ou un cache partagé |
| Réponses DNS des règles de robots de confiance et de DNS inverse | `dns.CachedResolver` sur n'importe quel `contracts.Cache` | rien à prévoir : un cache propre à chaque serveur ne fait que relancer la résolution |
| Identifiant de session (les filtres de session comptent d'après lui) | votre cookie de session ; les décomptes se trouvent dans le dépôt de compteurs | un identifiant de session que chaque serveur lit de la même manière |
| Jetons CAPTCHA | le formulaire du visiteur, signé avec le secret du pilote | le même secret sur chaque serveur |
| Copies redimensionnées des arrière-plans du puzzle à glissière | dans le processus, et dans `SliderOptions.CacheDirectory` sur le disque propre à chaque serveur | rien à prévoir : chaque serveur ne décode une image qu'une seule fois |
| Fichier piège du pot de miel | le fichier que lit `honeypot.NewTrapFile`, déployé avec l'application | le déploiement : chaque serveur reçoit le même fichier |

Les CAPTCHA par image, par preuve de travail et par puzzle à glissière ne conservent rien en session : leurs jetons sont signés pour l'IP du visiteur et marqués comme utilisés dans le dépôt de compteurs, si bien qu'un jeton émis par un serveur n'est accepté par un autre que si tous les serveurs ont le même secret et le même dépôt de compteurs. reCAPTCHA et Turnstile sont vérifiés auprès du fournisseur.

## Ce qui doit être partagé {#what-must-be-shared}

- **Une seule base de données** pour les règles, les paramètres et l'état de la périphérie. Exécutez `sqlstore.NewSchema(db).Create(ctx)` une fois par version, lors d'une étape du déploiement, plutôt qu'au démarrage de chaque serveur.
- **Un seul dépôt de compteurs**. `sqlstore.NewCounterStore` sur la base de données partagée est exact ; `cachestore.NewCounterStore` sur un Redis ou un Memcached partagé (au moyen d'un petit adaptateur `contracts.Cache`) est plus rapide, mais un cache n'offre pas d'incrément atomique : deux serveurs qui comptent en même temps peuvent donc perdre un décompte de temps à autre. `storage/filecache` n'est partagé que par les processus d'une même machine.
- **Le même secret CAPTCHA** sur chaque serveur (`captcha.NewImageCaptcha(secret, ...)` et les autres pilotes auto-hébergés), conservé en dehors de votre code.
- **La même clé `SecretBox`** (`settings.NewAESGCMBox`) lorsque les identifiants de la périphérie sont stockés dans la table des paramètres.

## Ce qui ne fonctionne plus sinon {#what-breaks-when-it-is-not}

- **Compteurs par serveur** (`storage.NewInMemoryCounterStore`, ou un cache par serveur). Chaque serveur compte de son côté. Un attaquant qui répartit ses requêtes sur N serveurs envoie N fois la limite avant qu'un filtre ne se déclenche ; un jeton CAPTCHA déjà utilisé sur un serveur est accepté à nouveau sur un autre, et chaque serveur consomme son propre budget de requêtes DNS pour les robots de confiance.
- **Règles par serveur** (`storage.NewInMemoryRuleRepository`). Un bannissement prononcé sur un serveur ne s'applique que sur celui-ci, et un CAPTCHA résolu ne lève le bannissement que sur un seul serveur.
- **Un secret CAPTCHA différent sur chaque serveur**. Un jeton signé sur un serveur est refusé sur un autre ; un visiteur dont la réponse aboutit sur un autre serveur échoue donc au défi.
- **Paramètres modifiés sans reconstruction**. Le pare-feu ne conserve aucun paramètre : un serveur qui ne reconstruit pas ses étapes lorsque les paramètres changent garde les anciens. Écoutez `events.SettingsUpdated` sur le serveur qui a effectué la modification, et faites recharger les autres à intervalle régulier ou sur un message de votre choix.

## Planification {#scheduling}

Exécutez chaque tâche planifiée sur un seul serveur, depuis cron, un CronJob Kubernetes ou un leader de votre propre conception :

- Le nettoyage (`actions.PruneExpired`, la méthode `Prune` du dépôt de compteurs SQL), par exemple une fois par jour ; voir [Stockage](storage.md#scheduled-clean-up).
- La synchronisation avec la périphérie (`edge.Sync` ou `actions.SyncEdge`), par exemple toutes les cinq minutes. N'exécutez qu'une synchronisation à la fois par liste ; voir [Pare-feux en périphérie](edge-firewalls.md#running-the-sync).
- Les récapitulatifs d'alertes (`send.Flush(ctx)`), au moins une fois par fenêtre de protection contre la saturation, construits de la même manière que lors des requêtes ; voir [Alertes](alerts.md#the-throttle).

## Proxys de confiance derrière un répartiteur de charge et une périphérie {#trusted-proxies-behind-a-load-balancer-and-an-edge}

Derrière un répartiteur de charge, chaque requête provient du répartiteur : accordez-lui votre confiance dans `Options.Visitors` avec `httpx.NewVisitorFactory` (ses adresses ou ses sous-réseaux), ou avec `httpx.ForEdge` lorsqu'une périphérie telle que Cloudflare se trouve également devant lui, afin que le client soit lu dans l'en-tête de la périphérie et que le répartiteur de charge soit ignoré. Un AWS Application Load Balancer n'a pas de plages d'adresses publiées : listez ses sous-réseaux. [Le middleware](middleware.md#behind-a-cdn-or-a-load-balancer) donne tous les détails.

## Voir aussi {#see-also}

- [Stockage](storage.md) : les dépôts et leurs contrats.
- [Installation](installation.md#behind-a-cdn-or-a-load-balancer).
