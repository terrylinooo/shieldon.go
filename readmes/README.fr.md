<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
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

Derrière un CDN ou un répartiteur de charge, passez un `Options.Visitors` construit avec `httpx.NewVisitorFactory` (vos propres proxys) ou `httpx.ForEdge` (Cloudflare, AWS, Google, Azure) ; sinon, tous les visiteurs apparaissent avec l'adresse du proxy et c'est le proxy lui-même qui finit banni. Voir [Installation](https://terrylinooo.github.io/shieldon.go/fr/guide/installation.html#behind-a-cdn-or-a-load-balancer). Planifiez le nettoyage des bannissements et compteurs expirés au moyen d'une tâche ; voir [Stockage](https://terrylinooo.github.io/shieldon.go/fr/guide/storage.html#scheduled-clean-up).

## Documentation

L'[index de la documentation](https://terrylinooo.github.io/shieldon.go/fr/guide/) présente chaque guide. La référence de l'API se trouve sur [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Premiers pas** : [Installation](https://terrylinooo.github.io/shieldon.go/fr/guide/installation.html), [Comment ça fonctionne](https://terrylinooo.github.io/shieldon.go/fr/guide/how-it-works.html), [Configuration](https://terrylinooo.github.io/shieldon.go/fr/guide/configuration.html), [Le middleware](https://terrylinooo.github.io/shieldon.go/fr/guide/middleware.html), [Frameworks](https://terrylinooo.github.io/shieldon.go/fr/guide/frameworks.html).
- **Protection** : [Composants de règles](https://terrylinooo.github.io/shieldon.go/fr/guide/rule-components.html), [Pot de miel](https://terrylinooo.github.io/shieldon.go/fr/guide/honeypot.html), [Sondes de scanners](https://terrylinooo.github.io/shieldon.go/fr/guide/scanner-probes.html), [Bannir les requêtes destinées à d'autres sites](https://terrylinooo.github.io/shieldon.go/fr/guide/cross-site-bans.html), [Le cookie JavaScript](https://terrylinooo.github.io/shieldon.go/fr/guide/javascript-cookie.html), [Pilotes CAPTCHA](https://terrylinooo.github.io/shieldon.go/fr/guide/captcha.html).
- **Exploitation** : [Alertes](https://terrylinooo.github.io/shieldon.go/fr/guide/alerts.html), [Pare-feux en périphérie](https://terrylinooo.github.io/shieldon.go/fr/guide/edge-firewalls.html), [Stockage](https://terrylinooo.github.io/shieldon.go/fr/guide/storage.html), [Exécution sur plusieurs serveurs](https://terrylinooo.github.io/shieldon.go/fr/guide/several-servers.html), [Limitations connues](https://terrylinooo.github.io/shieldon.go/fr/guide/known-limitations.html).
- **Au-delà du middleware** : [Extension](https://terrylinooo.github.io/shieldon.go/fr/guide/extending.html), [Sans le middleware](https://terrylinooo.github.io/shieldon.go/fr/guide/without-middleware.html).
- **Le portage** : [PORTING.md](../PORTING.md) fait correspondre chaque fichier PHP à son équivalent Go et recense chaque différence volontaire par rapport à PHP.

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
