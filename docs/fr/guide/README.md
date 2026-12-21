# Documentation de Shieldon for Go {#shieldon-for-go-documentation}

Les guides pour installer, configurer et exploiter Shieldon for Go, un pare-feu d'application web pour les applications Go : un middleware `net/http` sans aucune dépendance en dehors de la bibliothèque standard. Commencez par [Installation](installation.md) et [Comment ça fonctionne](how-it-works.md) ; le reste peut se lire dans n'importe quel ordre. La page d'accueil du projet est le [README](../../../readmes/README.fr.md), et la référence de l'API se trouve sur [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

Ce module est le portage Go du Core du projet PHP, la partie de Shieldon 3.x indépendante de tout framework. Le panneau d'administration, l'API REST, le serveur MCP et les commandes Artisan du projet PHP relèvent de son intégration Laravel et ne sont pas portés ; les actions et paramètres qu'ils appellent le sont.

## Premiers pas {#getting-started}

| Document | Contenu |
|---|---|
| [Installation](installation.md) | Prérequis, le module, les tables, l'encapsulation de votre routeur, l'adresse du client derrière un CDN ou un répartiteur de charge, le nettoyage planifié, la mise à jour. |
| [Comment ça fonctionne](how-it-works.md) | La terminologie, le pipeline d'inspection, les verdicts, les règles, les filtres, les bannissements et les événements. |
| [Configuration](configuration.md) | Les options et valeurs par défaut de chaque étape, les paramètres d'exécution, les actions, ainsi que les pages et leurs traductions. |
| [Le middleware](middleware.md) | Ses options, les sessions, les pages, l'échec en mode fermé ou ouvert, les alertes après la réponse. |
| [Frameworks](frameworks.md) | `net/http`, Chi, Gorilla, Echo, Gin et Fiber. |

## Protection {#protection}

| Document | Contenu |
|---|---|
| [Composants de règles](rule-components.md) | Réordonner et activer ou désactiver les étapes à l'exécution, la vérification de l'ordre, les composants créés sans code, le test d'une requête. |
| [Pot de miel](honeypot.md) | Des URL leurres dissimulées dans votre JavaScript, qui bannissent quiconque en sollicite une. |
| [Sondes de scanners](scanner-probes.md) | Refuser les chemins testés par les scanners de vulnérabilités et bannir ceux qui insistent. |
| [Bannir les requêtes émises pour d'autres sites](cross-site-bans.md) | Pourquoi une requête qu'un navigateur a émise pour un autre site n'est pas bannie par défaut, et l'option qui permet de la bannir. |
| [Le cookie JavaScript](javascript-cookie.md) | Soumettre un défi aux clients qui n'exécutent pas JavaScript, tout en préservant le fonctionnement des clients AJAX et API. |
| [Pilotes CAPTCHA](captcha.md) | Image, preuve de travail, puzzle à glissière, reCAPTCHA et Turnstile : ce que chacun prouve et ce qu'il coûte. |

## Exploitation {#operations}

| Document | Contenu |
|---|---|
| [Alertes](alerts.md) | Les alertes de bannissement vers Slack, Discord et Telegram, la protection contre la saturation, l'envoi après la réponse. |
| [Pare-feux en périphérie](edge-firewalls.md) | Pousser les bannissements permanents vers Cloudflare, AWS WAF, Google Cloud Armor ou Azure WAF, et lire l'adresse du client derrière une périphérie. |
| [Stockage](storage.md) | Les dépôts SQL, en cache et en mémoire, et le nettoyage planifié. |
| [Exécution sur plusieurs serveurs](several-servers.md) | Où réside chaque état et ce que chaque serveur doit partager. |
| [Limitations connues](known-limitations.md) | Les compromis à connaître. |

## Au-delà du middleware {#beyond-the-middleware}

| Document | Contenu |
|---|---|
| [Extension](extending.md) | Vos propres étapes, pilotes CAPTCHA, paramètres et dépôts. |
| [Sans le middleware](without-middleware.md) | Agir vous-même sur le verdict, dans votre propre handler (gestionnaire), en câblant à la main les alertes, la synchronisation avec la périphérie et le nettoyage. |

## Le portage {#the-port}

[PORTING.md](../../../PORTING.md) fait correspondre chaque fichier du Core du projet PHP à son équivalent Go et recense toutes les différences volontaires par rapport à PHP ; [CHANGELOG.md](../../../CHANGELOG.md) liste les modifications de chaque version. La documentation propre au projet PHP, pour l'intégration Laravel et son panneau d'administration, se trouve à l'adresse <https://terrylinooo.github.io/shieldon/fr/3.x/>.
