<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=alert_status" alt="Quality Gate Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=security_rating" alt="Security Rating"></a>
  <a href="https://pkg.go.dev/github.com/terrylinooo/shieldon.go"><img src="https://pkg.go.dev/badge/github.com/terrylinooo/shieldon.go.svg" alt="Go Reference"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/terrylinooo/shieldon.go" alt="Go Version"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License"></a>
</p>

<p>
  <a href="../README.md">English</a> ·
  <a href="README.zh-tw.md">繁體中文</a> ·
  <a href="README.zh-cn.md">简体中文</a> ·
  <a href="README.ja.md">日本語</a> ·
  <a href="README.ko.md">한국어</a> ·
  <strong>Français</strong> ·
  <a href="README.de.md">Deutsch</a> ·
  <a href="README.es.md">Español</a> ·
  <a href="README.pt.md">Português</a> ·
  <a href="README.it.md">Italiano</a> ·
  <a href="README.ru.md">Русский</a> ·
  <a href="README.tr.md">Türkçe</a> ·
  <a href="README.vi.md">Tiếng Việt</a> ·
  <a href="README.id.md">Bahasa Indonesia</a> ·
  <a href="README.ar.md">العربية</a>
</p>

Un pare-feu d'application web (WAF) pour Go : un middleware `net/http` sans aucune dépendance en dehors de la bibliothèque standard.

Shieldon examine chaque requête avant votre handler (gestionnaire). Il refuse les adresses et les robots dont vous ne voulez pas, vérifie les moteurs de recherche par DNS, mesure la fréquence et l'étrangeté de la navigation de chaque client, et présente un CAPTCHA à ceux qui ressemblent à des scripts. Un visiteur qui le résout poursuit sa navigation ; un script qui continue de marteler le site peut être banni définitivement, et les bannissements permanents peuvent être poussés vers votre pare-feu en périphérie.

Ce module est le portage Go du Core de [Shieldon](https://github.com/terrylinooo/shieldon) 3.x, la partie indépendante de tout framework du projet PHP : mêmes règles de détection, mêmes valeurs par défaut et mêmes seuils, et mêmes tables de base de données, si bien qu'un service PHP et un service Go peuvent les partager. Le middleware fonctionne tel quel avec `net/http`, Chi et Gorilla, et avec Gin, Echo et Fiber par l'intermédiaire de leurs adaptateurs.

## Comment il défend

![Les couches de Shieldon : les requêtes traversent d'abord la liste de blocage en périphérie (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) qui rejette les clients bannis, puis le middleware pare-feu de votre application Go et son pipeline d'inspection, qui renvoie allow, deny 403, challenge CAPTCHA ou queue 503 ; les bannissements qui expirent restent dans l'application, tandis que les bannissements permanents (par escalade, désactivée par défaut) et les bannissements manuels sont poussés vers la périphérie.](../docs/images/layers.svg)

Chaque requête traverse un pipeline d'étapes au sein de votre application. Les règles décident d'après l'apparence de la requête, les filtres d'après le comportement du client. Un client suspect reçoit un CAPTCHA et un bannissement temporaire ; celui qui insiste peut être banni définitivement, et les bannissements permanents sont poussés vers votre pare-feu en périphérie, de sorte que le client est rejeté avant d'atteindre vos serveurs. Voir [Comment ça fonctionne](https://terrylinooo.github.io/shieldon.go/fr/guide/how-it-works.html).

## Fonctionnalités

- **[Règles](https://terrylinooo.github.io/shieldon.go/fr/guide/how-it-works.html#rules)** : listes d'autorisation et de refus IP, bannissements stockés, agents utilisateurs, en-têtes et DNS inverse.
- **[Robots de confiance](https://terrylinooo.github.io/shieldon.go/fr/guide/how-it-works.html#rules)** : Google, Bing et d'autres, vérifiés par DNS ; les usurpateurs sont refusés.
- **[Filtres comportementaux](https://terrylinooo.github.io/shieldon.go/fr/guide/how-it-works.html#filters)** : fréquence des requêtes, cookie JavaScript, référent, sessions par client et visiteurs en ligne.
- **[CAPTCHA](https://terrylinooo.github.io/shieldon.go/fr/guide/captcha.html)** : une image, une preuve de travail ou un puzzle à glissière sans aucun tiers, ou bien reCAPTCHA et Turnstile.
- **[Pot de miel](https://terrylinooo.github.io/shieldon.go/fr/guide/honeypot.html)** : des URL leurres dissimulées dans votre JavaScript bannissent les scanners qui les sollicitent.
- **[Sondes de scanners](https://terrylinooo.github.io/shieldon.go/fr/guide/scanner-probes.html)** : `/.env`, `/wp-login.php` et les autres chemins que testent les scanners sont refusés, et un scanner qui insiste est banni.
- **[Composants de règles](https://terrylinooo.github.io/shieldon.go/fr/guide/rule-components.html)** : réordonnez et activez ou désactivez les étapes à l'exécution, avec une vérification de l'ordre, et créez des règles sans écrire de code.
- **[Pare-feux en périphérie](https://terrylinooo.github.io/shieldon.go/fr/guide/edge-firewalls.html)** : bannissements permanents poussés vers Cloudflare, AWS WAF, Google Cloud Armor ou Azure WAF, sans aucun SDK cloud.
- **[Alertes](https://terrylinooo.github.io/shieldon.go/fr/guide/alerts.html)** : Slack, Discord et Telegram, avec protection contre la saturation, envoyées après la réponse.
- **[Paramètres d'exécution et actions](https://terrylinooo.github.io/shieldon.go/fr/guide/configuration.html)** : bannissez, autorisez et débannissez des adresses, modifiez les limites et réordonnez les étapes pendant que le site tourne.
- **[Stockage](https://terrylinooo.github.io/shieldon.go/fr/guide/storage.html)** : MySQL, PostgreSQL ou SQLite via `database/sql`, n'importe quel cache pour les compteurs, ou la mémoire pour un processus unique ; [plusieurs serveurs](https://terrylinooo.github.io/shieldon.go/fr/guide/several-servers.html) peuvent les partager.
- **[Frameworks](https://terrylinooo.github.io/shieldon.go/fr/guide/frameworks.html)** : `net/http`, Chi, Gorilla, Echo, Gin et Fiber.

## Prérequis

- Go 1.24 ou version ultérieure.
- Aucun module tiers. Les dépôts SQL nécessitent un pilote `database/sql` que vous importez vous-même (par exemple `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` ou `github.com/jackc/pgx/v5/stdlib`).

La page [Installation](https://terrylinooo.github.io/shieldon.go/fr/guide/installation.html#requirements) donne tous les détails.

## Démarrage rapide

Installez le module :

```sh
go get github.com/terrylinooo/shieldon.go
```

Construisez les étapes et le pare-feu une seule fois, au démarrage, puis enveloppez l'ensemble de votre routeur avec le middleware :

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/captcha"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

func main() {
	ctx := context.Background()
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	db, err := sqlstore.NewDatabase(conn, enums.DialectSQLite, "shieldon_")
	if err != nil {
		log.Fatal(err)
	}
	// Once, when installing, and again after an update (it adds what is
	// missing).
	if err := sqlstore.NewSchema(db).Create(ctx); err != nil {
		log.Fatal(err)
	}

	clk := clock.System{}
	ruleStore := sqlstore.NewRuleRepository(db, clk)
	counters := sqlstore.NewCounterStore(db, clk)

	ipRule, err := checks.NewIPRule([]string{"127.0.0.1"}, nil, false)
	if err != nil {
		log.Fatal(err)
	}
	userAgents, err := checks.NewUserAgentRule([]string{"Ahrefs", "MJ12bot"}, false)
	if err != nil {
		log.Fatal(err)
	}
	perSecond, perMinute := 5, 60
	limits := filters.DefaultFrequencyConfig()
	limits.PerSecond, limits.PerMinute = &perSecond, &perMinute
	frequency, err := filters.NewFrequencyFilter(counters, clk, limits)
	if err != nil {
		log.Fatal(err)
	}
	pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), userAgents, frequency)

	bans, err := rules.NewTemporaryBans(ruleStore, clk, 3600)
	if err != nil {
		log.Fatal(err)
	}
	firewall := shieldon.NewFirewall(pipeline, shieldon.WithTemporaryBans(bans))

	// A random secret of at least 16 bytes, kept out of your code.
	image, err := captcha.NewImageCaptcha(os.Getenv("SHIELDON_CAPTCHA_SECRET"), counters, clk, captcha.DefaultImageOptions())
	if err != nil {
		log.Fatal(err)
	}
	shield, err := middleware.New(firewall, middleware.Options{
		Captcha:    image,
		Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
	})
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })
	log.Fatal(http.ListenAndServe(":8080", shield(mux)))
}
```

Derrière un CDN ou un répartiteur de charge, passez un `Options.Visitors` construit avec `httpx.NewVisitorFactory` (vos propres proxys) ou `httpx.ForEdge` (Cloudflare, AWS, Google, Azure), ou bien, avec `setup`, le `Shieldon.Visitors` que construit `trusted_proxies` ; sinon, tous les visiteurs apparaissent avec l'adresse du proxy et c'est le proxy lui-même qui finit banni. Voir [Installation](https://terrylinooo.github.io/shieldon.go/fr/guide/installation.html#behind-a-cdn-or-a-load-balancer). Planifiez le nettoyage des bannissements et compteurs expirés au moyen d'une tâche ; voir [Stockage](https://terrylinooo.github.io/shieldon.go/fr/guide/storage.html#scheduled-clean-up).

## Choisir le stockage

Le Démarrage rapide instancie chaque dépôt et le branche à la main, ce qui reste la bonne approche pour tout cas inhabituel. Le package `setup` construit plutôt les mêmes objets à partir d'une seule configuration, comme le fait `config/shieldon.php` dans le package PHP (`database.connection`, `counters.cache_store`) : où se trouvent les tables, où se trouvent les compteurs et où le panneau d'administration conserve ses sessions.

| Clé | Valeurs | Ce qu'elle contient |
| --- | --- | --- |
| `database.driver` | `memory`, `sqlite`, `mysql`, `pgsql`, `file` | les règles, journaux, paramètres et l'état de périphérie du pare-feu, ainsi que les comptes et la politique d'authentification à deux facteurs du panneau |
| `database.path` | un répertoire | les fichiers du pilote `file` |
| `database.connection` | le `*sql.DB` de l'application (code uniquement) | requis pour `sqlite`, `mysql` et `pgsql` : le module n'embarque aucun pilote SQL, l'application ouvre donc la base avec celui qu'elle importe |
| `database.prefix` | `shieldon_` par défaut | le préfixe des tables SQL |
| `counters.driver` | `database` (par défaut), `cache`, `memory` | les compteurs des filtres, du CAPTCHA et des connexions au panneau ; `cache` prend `counters.cache`, un `contracts.Cache` (code uniquement) |
| `panel.sessions.driver` | `database` (par défaut), `cache`, `memory` | les sessions du panneau ; `cache` prend `panel.sessions.cache` |
| `panel.*` | `path`, `secret_key`, `session_minutes`, `secure_cookie`, `cookie_name`, `app_name`, `locale` | les options du panneau |

`memory` garde tout dans le processus : à réserver aux tests et aux démos, car un redémarrage oublie chaque bannissement, journal et compte (avec lui, les compteurs et les sessions passent aussi par défaut à `memory`). `file` ne nécessite aucun pilote : les comptes et la politique d'authentification à deux facteurs du panneau sont des fichiers JSON dans le répertoire, les compteurs et les sessions un cache fichier dans ce même répertoire ; les règles, journaux, paramètres et l'état de périphérie du pare-feu n'ont pas de stockage fichier et restent en mémoire, confiez-les donc à une base SQL dès que les bannissements doivent survivre à un redémarrage.

Quel pilote convient à quel déploiement :

| Déploiement | `database.driver` | Compteurs et sessions |
| --- | --- | --- |
| tests, démos | `memory` | `memory` (la valeur par défaut avec lui) |
| un seul serveur | `file` (bannissements et journaux en mémoire) ou `sqlite` | `database` (par défaut) |
| plusieurs serveurs derrière un répartiteur de charge | `mysql` ou `pgsql`, joignable par chaque serveur | `database`, ou `cache` sur un Redis partagé par tous les serveurs |

`file` et `sqlite` sont propres à un seul hôte : avec plusieurs serveurs, chacun conserverait ses propres bannissements, journaux, paramètres, compteurs et sessions (et, avec `file`, ses propres comptes). [Exécution sur plusieurs serveurs](https://terrylinooo.github.io/shieldon.go/fr/guide/several-servers.html) indique ce qui doit en outre être partagé.

La configuration provient de JSON (`setup.LoadConfig`, clés en snake_case), du code (`setup.Config`, seul moyen de fournir une connexion ou un cache) ou de l'environnement : `SHIELDON_DB_DRIVER`, `SHIELDON_DB_PATH`, `SHIELDON_DB_PREFIX`, `SHIELDON_COUNTERS_DRIVER`, `SHIELDON_PANEL_SESSIONS_DRIVER`, `SHIELDON_PANEL_PATH`, `SHIELDON_PANEL_SECRET_KEY` et `SHIELDON_PANEL_SESSION_MINUTES`. Une clé définie par la configuration l'emporte sur sa variable, et la variable sur la valeur par défaut (`cfg.WithEnv(os.Getenv)`) : le code dit ce qu'il dit, le déploiement dit le reste. `setup.Build` la vérifie en nommant la clé fautive (`database.connection is required for driver mysql: ...`), puis renvoie les dépôts, le Firewall et le panneau construits par-dessus ; rien n'est global. `Migrate` crée toutes les tables dont ils ont besoin, y compris celles du panneau, et peut s'exécuter à chaque déploiement. `database.prefix` ne nomme que les tables SQL ; il est donc refusé avec `memory` et `file`. Un `SHIELDON_DB_PREFIX` vide compte comme non défini : l'absence totale de préfixe se donne donc en JSON (`"prefix": ""`) ou dans le code. `panel.session_minutes` à 0 (ou non défini) correspond à la valeur par défaut, 30.

Un fichier SQLite, ouvert avec le pilote de l'application :

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/setup"
)

func main() {
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := setup.Config{
		Database: setup.DatabaseConfig{Driver: "sqlite", Connection: conn},
		Panel:    setup.PanelConfig{SecureCookie: true},
	}.WithEnv(os.Getenv) // SHIELDON_PANEL_SECRET_KEY
	if err != nil {
		log.Fatal(err)
	}
	s, err := setup.Build(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if err := s.Migrate(context.Background()); err != nil {
		log.Fatal(err)
	}

	// The stages of the PHP package's config/shieldon.php (cfg.Firewall.Stages
	// nil), as the panel's Rule components page orders and switches them:
	// read for every request, so a change there is in force at once.
	shield, err := middleware.New(s.Firewall(), middleware.Options{})
	if err != nil {
		log.Fatal(err)
	}
	admin, err := s.Panel() // the configured accounts, sessions, policy and counters
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(admin.Path()+"/", admin)
	mux.Handle(admin.Path(), admin)
	mux.Handle("/", shield(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })))
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

### Les étapes qu'exécute le pare-feu

`Shieldon.Firewall()` exécute les étapes de `Config.Firewall.Stages` (code uniquement), comme le package PHP exécute `shieldon.stages` : dans leur ordre et activées, toutes les autres étapes intégrées étant proposées désactivées, de même que les composants créés dans le panneau, l'ordre et les interrupteurs enregistrés par la page Composants de règles du panneau s'appliquant par-dessus. Rien n'est construit à l'avance :

- `pipeline.Builtin(pipeline.IDIP)` et les autres identifiants intégrés sont construits par Shieldon à partir des paramètres en vigueur (`rules.ip.deny`, `filters.frequency.per_minute`, ...) et des dépôts configurés ; une étape intégrée activée dans le panneau fonctionne donc sans aucun code de l'application. Des étapes `nil` correspondent à `pipeline.DefaultStages()`, celles du package PHP : la règle IP, les règles stockées, les robots de confiance, le pot de miel, les sondes de scanners, les règles d'agent utilisateur et d'en-têtes, et le filtre de fréquence.
- `pipeline.Instance(stage)` est une étape construite par l'application ; `pipeline.Lazy((*GeoRule)(nil), factory)` en est une que `factory` ne construit que tant qu'elle est activée, et qui est décrite entre-temps par son type. `Overrides` (par identifiant) construit une étape intégrée à la manière de l'application.
- `Traps` (le fichier de pièges du pot de miel), `Routes`, `ProbeGroups`, `TrustedBots`, `TrustedBotLimits` (le nombre de requêtes DNS par minute des robots de confiance et la durée pendant laquelle un résultat est mémorisé), `HeaderDeny` et `Resolver` sont ce dont les étapes intégrées ont besoin en plus des paramètres.

Le pare-feu lit la disposition et les paramètres stockés à chaque requête (une lecture de la table des paramètres ; les paramètres ne sont pas mis en cache), et ne reconstruit les étapes activées que lorsqu'un paramètre ou un composant activé a changé : un interrupteur basculé dans le panneau est en vigueur dès la requête suivante, dans chaque processus qui partage la base, sans redémarrage, et une étape désactivée n'est jamais construite. Chaque requête coûte cette lecture, une lecture des composants activés (s'il y en a) et un SHA-256 des paramètres servant de marqueur de version ; une requête qui trouve les étapes en vigueur ne prend aucun verrou, et les requêtes qui rencontrent une nouvelle version attendent son unique construction (une factory lente de l'application les retient pendant qu'elle s'exécute). L'essai à blanc de la page Composants de règles construit les étapes qu'il teste comme le fait le pare-feu ; il appelle donc une factory `pipeline.Lazy` à chaque essai : une factory ne doit avoir aucun effet sur le monde extérieur.

Le panneau et le pare-feu partagent leurs dépôts : les `Rules`, `Logs`, `Settings` et `EdgeState` de `Config.Panel.Firewall`, lorsqu'ils sont fournis, remplacent partout ceux qui sont configurés (les champs de `Shieldon`, le catalogue, le pare-feu), et `setup.Build` refuse un `Panel.Firewall.Catalog` ou un `Panel.Firewall.Pipeline` (fournissez les étapes propres à l'application dans `Config.Firewall.Stages`, avec `pipeline.Instance` pour une étape déjà construite). De même, `panel.New` lit les paramètres via le chargeur de son `Firewall.Catalog`, et refuse un `Firewall.Settings`, `Firewall.Rules`, `Firewall.Defaults` ou `Firewall.Schema` autre que celui du catalogue. (Dans cette préversion, la page Composants de règles affiche, vérifie et teste la disposition ; son enregistrement arrivera avec les modifications depuis le panneau, et d'ici là `actions.ArrangePipeline` enregistre une disposition comme le fera la page.) Les composants créés dans le panneau sont pour l'instant conservés en mémoire (`Config.Firewall.Components`, n'importe quel `components.Repository`) : le dépôt partagé par tous les serveurs arrivera avec l'éditeur de composants du panneau.

Un pipeline construit à la main (`inspection.NewInspectionPipeline`, le Démarrage rapide) fonctionne toujours, tel qu'il a été construit (avec `shieldon.NewFirewall`, et non `Shieldon.Firewall`) : l'ordre et les interrupteurs du panneau ne l'atteignent pas, et la page Système le signale lorsqu'on le passe à `panel.New` (`panel.Firewall.Pipeline`, sans les `PanelOptions` de `setup`, qui le refusent). Le pipeline d'un catalogue (`Shieldon.Pipeline()`) n'est pas dans ce cas : donnez au panneau son catalogue (`panel.Firewall.Catalog`), ce que fait `Shieldon.PanelOptions`.

MySQL avec la connexion de l'application, le reste dans un fichier JSON (`{"database": {"driver": "mysql"}, "panel": {"secure_cookie": true}}`) :

```go
conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN")) // go-sql-driver/mysql
data, err := os.ReadFile("/etc/myapp/shieldon.json")
cfg, err := setup.LoadConfig(data)
cfg.Database.Connection = conn
cfg, err = cfg.WithEnv(os.Getenv)
s, err := setup.Build(cfg)
```

Les compteurs et les sessions du panneau dans un Redis partagé par tous les serveurs (n'importe quel `contracts.Cache` : Get, Set avec un TTL, Delete), les tables dans PostgreSQL :

```go
s, err := setup.Build(setup.Config{
	Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn},
	Counters: setup.StoreConfig{Driver: "cache", Cache: redisCache},
	Panel: setup.PanelConfig{
		SecretKey: os.Getenv("SHIELDON_PANEL_SECRET_KEY"),
		Sessions:  setup.StoreConfig{Driver: "cache", Cache: redisCache},
	},
})
```

Sans aucun pilote SQL, le pilote `file` à partir de l'environnement seul : `SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon`.

La ligne de commande lit la même configuration (`--config <file.json>` et les variables) : `shieldon migrate` crée les tables, `shieldon admin` gère les comptes du panneau là où la configuration les conserve. Elle ne lie aucun pilote SQL et n'ouvre donc que les pilotes `memory` et `file` ; pour une base SQL, exécutez `setup.Command` depuis un petit programme de l'application, qui lie son pilote et fournit la connexion :

```go
func main() { // myapp-shieldon migrate; myapp-shieldon admin create alice
	conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	// The configuration the app's server builds, the same variables
	// included (SHIELDON_DB_PREFIX names the same tables).
	cfg, err := setup.Config{Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn}}.WithEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	command := &setup.Command{Config: &cfg, Name: "myapp-shieldon", Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	os.Exit(command.Run(context.Background(), os.Args[1:]))
}
```

Avec `Config`, la commande ne lit elle-même aucune variable d'environnement : donnez-lui ce à partir de quoi le serveur se construit. Sur un terminal (`os.Stdin`), le mot de passe est demandé deux fois sans écho, comme avec `shieldon admin` ; transmis par un tube, c'est la première ligne.

## Panneau d'administration (préversion)

Le package `panel` sert le panneau d'administration du package PHP : le même frontend React (construit et compilé dans le package, vous n'avez donc jamais besoin de Node) et, étape par étape, la même API, telle que la décrit [contracts/panel](../contracts/panel/README.md). Cette préversion sert les pages, la connexion (un mot de passe, puis un code TOTP ou un code de récupération lorsque l'authentification à deux facteurs est active, avec la limitation des tentatives de connexion prévue par le contrat), le mode sudo, la page Compte (le mot de passe, la configuration de l'authentification à deux facteurs et les codes de récupération) et, en lecture, les pages Tableau de bord, Règles, Journaux, Journal d'audit, Utilisateurs, Paramètres, Système, Pare-feux en périphérie (avec la liste de blocage de chaque fournisseur, son test de connexion et les plages d'adresses des réseaux en périphérie) et Composants de règles (le pipeline, la vérification de l'ordre, un essai à blanc sur une requête type, les sondes de scanners et leur testeur). La modification des règles, des paramètres, des composants et des comptes depuis le panneau, ainsi que les autres pages, arriveront dans les étapes suivantes. Les pages parlent de ce portage, et non du package PHP : sa configuration et son code, ses variables `SHIELDON_*` et `shieldon migrate`, dans les 15 langues ([PANEL.md](../PANEL.md), « The frontend's own words ») ; le serveur MCP et l'API REST ne font pas encore partie de ce portage, et les pages le signalent.

La page de connexion, tant que le premier Owner n'existe pas, affiche encore la commande du package PHP (`php artisan shieldon:admin create`), que le frontend écrit lui-même ; celle de ce portage est `shieldon admin create`, ci-dessous.

Le panneau possède ses propres comptes, conservés dans un fichier (`panel.FileAccountStore`), dans la base SQL de l'application (`panel.SQLAccountStore`, la table `shieldon_panel_users`) ou dans n'importe quel `panel.AccountStore`. Créez le premier Owner en ligne de commande, jamais depuis le web :

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --config /etc/myapp/shieldon.json # where the configuration keeps them
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

(`shieldon admin password alice` définit un nouveau mot de passe, `reset-2fa` désactive l'authentification à deux facteurs, `list` affiche les comptes ; les comptes se trouvent là où la configuration les conserve (« Choisir le stockage »), ou dans le fichier de `--accounts`, qui vaut par défaut `$SHIELDON_PANEL_ACCOUNTS`.) La méthode `Panel` de ce que renvoie `setup.Build` construit le panneau sur les dépôts configurés ; à la main :

```go
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/terrylinooo/shieldon.go/panel"
)

func main() {
	p, err := panel.New(panel.Options{
		SecretKey:    []byte(os.Getenv("SHIELDON_PANEL_KEY")), // 32 random bytes or more
		Accounts:     panel.NewFileAccountStore("/var/lib/myapp/panel-accounts.json"),
		CookieSecure: true, // served over HTTPS
	})
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(p.Path()+"/", p) // /shieldon/...
	mux.Handle(p.Path(), p)     // /shieldon
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

Les pages lisent le pare-feu depuis `panel.Options.Firewall` : fournissez-lui les mêmes `Rules`, `Logs`, `Settings` et `EdgeState` que ceux qu'utilise le middleware, ainsi que le `Catalog` des étapes qu'exécute le pare-feu, afin que le panneau montre ce que fait le pare-feu et que son ordre et ses interrupteurs soient en vigueur. Les `PanelOptions` de `setup.Build` remplissent à partir de la configuration les quatre dépôts, le `Catalog` (`Shieldon.Catalog`, celui qu'exécute `Shieldon.Firewall`) et l'`Environment` (chaque champ que l'application laisse vide ; les `Environment.Checks` propres à l'application s'exécutent après ceux de la configuration). `TrustedEdge` et les plages d'adresses de la périphérie proviennent de la fabrique de visiteurs (`trusted_proxies`, `Shieldon.Visitors`), et `TrustedBots` de l'étape des robots de confiance qu'exécute le catalogue. Le reste revient à l'application, car elle seule les connaît : `Disabled`, `LogsDisabled`, `CaptchaDrivers`, `EdgeHTTP` :

```go
cfg.TrustedProxies.Preset = enums.TrustedEdgeCloudflare // or SHIELDON_TRUSTED_PROXY_PRESET
s, err := setup.Build(cfg) // cfg.Firewall.Stages: the stages, see "The stages the firewall runs"
shield, err := middleware.New(s.Firewall(), middleware.Options{Visitors: s.Visitors})
admin, err := s.Panel() // the same visitor factory: the Edge firewalls page shows its preset

// The edge sync: soon after each ban while edge.sync_on_change is on
// (give events to the actions and the firewall), and from the app's
// scheduled job.
onChange := admin.EdgeSyncOnChange(0) // panel.DefaultEdgeSyncDelay
events := dispatch.New(dispatch.On(onChange.Handle))
onChange.Events = events
results, err := admin.SyncEdge(ctx, events)
```

La page Système décrit l'installation dans les termes de Go : la version de Go et la plateforme, les variables d'environnement `SHIELDON_*`, l'endroit où chaque type de données est conservé, et des contrôles de santé (la base de données répond, chaque dépôt est lisible, les identifiants stockés s'ouvrent, l'ordre du pipeline, les pare-feux en périphérie, un Owner peut se connecter). Le journal d'audit enregistre chaque connexion et chaque modification de compte, en mémoire (les 10 000 entrées les plus récentes) ou dans la table `shieldon_panel_audit` (`panel.SQLAuditStore`, pour un panneau accessible depuis Internet) ; `Prune(ctx, before)` supprime les entrées plus anciennes.

Derrière un proxy ou un répartiteur de charge, donnez au panneau la fabrique de visiteurs du middleware (`Options.Visitors`), afin que la limitation des connexions et la dernière connexion voient l'adresse du client. Avec plusieurs serveurs, conservez les comptes et les sessions là où chaque serveur les voit, dans la base de données de l'application, et partagez les compteurs (`Options.Counters`) :

```go
d, err := sqlstore.NewDatabase(db, enums.DialectMySQL, sqlstore.DefaultPrefix) // db: your *sql.DB and driver
err = panel.SQLSchema(d).Create(ctx) // shieldon_panel_users, _sessions, _files, _audit
p, err := panel.New(panel.Options{
	SecretKey:       key, // the same on every server
	Accounts:        panel.NewSQLAccountStore(d),
	Sessions:        panel.NewSQLSessionStore(d, nil), // or panel.NewCacheSessionStore over a shared cache
	TwoFactorPolicy: panel.NewSQLTwoFactorPolicy(d),
	Audit:           panel.NewSQLAuditStore(d),
})
```

`shieldon admin` ouvre les pilotes `file` et `memory` ainsi que les fichiers de comptes ; pour des comptes en SQL, exécutez `setup.Command` (ci-dessus) ou `panel.AdminCommand` sur `SQLAccountStore` depuis un programme qui lie votre pilote. [PANEL.md](../PANEL.md) explique comment le frontend est copié depuis le dépôt PHP, construit et vérifié, ce qui diffère de PHP, et comment les cas et les captures d'écran du contrat sont rejoués.

## Documentation

L'[index de la documentation](https://terrylinooo.github.io/shieldon.go/fr/guide/) présente chaque guide. La référence de l'API se trouve sur [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Premiers pas** : [Installation](https://terrylinooo.github.io/shieldon.go/fr/guide/installation.html), [Comment ça fonctionne](https://terrylinooo.github.io/shieldon.go/fr/guide/how-it-works.html), [Configuration](https://terrylinooo.github.io/shieldon.go/fr/guide/configuration.html), [Le middleware](https://terrylinooo.github.io/shieldon.go/fr/guide/middleware.html), [Frameworks](https://terrylinooo.github.io/shieldon.go/fr/guide/frameworks.html).
- **Protection** : [Composants de règles](https://terrylinooo.github.io/shieldon.go/fr/guide/rule-components.html), [Pot de miel](https://terrylinooo.github.io/shieldon.go/fr/guide/honeypot.html), [Sondes de scanners](https://terrylinooo.github.io/shieldon.go/fr/guide/scanner-probes.html), [Bannir les requêtes destinées à d'autres sites](https://terrylinooo.github.io/shieldon.go/fr/guide/cross-site-bans.html), [Le cookie JavaScript](https://terrylinooo.github.io/shieldon.go/fr/guide/javascript-cookie.html), [Pilotes CAPTCHA](https://terrylinooo.github.io/shieldon.go/fr/guide/captcha.html).
- **Exploitation** : [Alertes](https://terrylinooo.github.io/shieldon.go/fr/guide/alerts.html), [Pare-feux en périphérie](https://terrylinooo.github.io/shieldon.go/fr/guide/edge-firewalls.html), [Stockage](https://terrylinooo.github.io/shieldon.go/fr/guide/storage.html), [Exécution sur plusieurs serveurs](https://terrylinooo.github.io/shieldon.go/fr/guide/several-servers.html), [Limitations connues](https://terrylinooo.github.io/shieldon.go/fr/guide/known-limitations.html).
- **Au-delà du middleware** : [Extension](https://terrylinooo.github.io/shieldon.go/fr/guide/extending.html), [Sans le middleware](https://terrylinooo.github.io/shieldon.go/fr/guide/without-middleware.html).
- **Le portage** : [PORTING.md](../PORTING.md) fait correspondre chaque fichier PHP à son équivalent Go et recense chaque différence volontaire par rapport à PHP ; [PANEL.md](../PANEL.md) fait de même pour le panneau d'administration.

## Également disponible pour

- **PHP** : [Shieldon](https://github.com/terrylinooo/shieldon), l'original, avec une intégration Laravel et un panneau d'administration ([documentation](https://terrylinooo.github.io/shieldon/)).
- **JavaScript** : [shieldon.js](https://github.com/terrylinooo/shieldon.js).
- **Python** : [shieldon.py](https://github.com/terrylinooo/shieldon.py).

## Développement

```sh
scripts/check.sh
```

exécute toutes les vérifications : gofmt, go vet, staticcheck, le test d'architecture, la suite de tests avec `-race` et un contrôle de couverture des instructions à 100,0 %. Cette commande doit réussir avant l'intégration de toute modification. La version de la chaîne d'outils est figée dans `mise.toml`. [CHANGELOG.md](../CHANGELOG.md) répertorie les modifications de chaque version.

## Auteur

Créé par **Terry Lin** — [terryl.in](https://terryl.in) · [Blog (Français)](https://terryl.in/fr/blog) · [X (@terrylinooo)](https://x.com/terrylinooo) · [PCDIY](https://pcdiy.com)

## Licence

MIT
