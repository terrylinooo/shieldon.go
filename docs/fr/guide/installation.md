# Installation {#installation}

[Toute la documentation](README.md)

Cette page installe Shieldon dans une application Go : les prérequis, le module, ses tables, le middleware autour de votre routeur, l'adresse du client derrière un CDN ou un répartiteur de charge, le nettoyage planifié, une vérification rapide du bon fonctionnement, et ce qu'il faut faire après une mise à jour.

## Prérequis {#requirements}

- Go 1.24 ou plus récent.
- Aucun module tiers : Shieldon ne dépend que de la bibliothèque standard.
- Une base de données pour les règles (bannissements et autorisations), les compteurs et les journaux : MySQL (ou MariaDB), PostgreSQL ou SQLite, via `database/sql` et un pilote que vous importez vous-même, par exemple `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` ou `github.com/jackc/pgx/v5/stdlib`. Un processus unique peut à la place tout conserver en mémoire ([Stockage](storage.md#in-memory)).
- Sur plusieurs serveurs, des dépôts partagés par tous les serveurs ; voir [Exécution sur plusieurs serveurs](several-servers.md).

## Installer le module {#install-the-module}

```sh
go get github.com/terrylinooo/shieldon.go
```

Le chemin d'importation est `github.com/terrylinooo/shieldon.go` ; son paquet racine s'appelle `shieldon`. La référence de l'API se trouve sur [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

## Créer les tables {#create-the-tables}

`sqlstore.NewSchema(db).Create(ctx)` crée les tables, avec le préfixe de table que vous passez à `sqlstore.NewDatabase`. Exécutez-le lors de l'installation, puis de nouveau après chaque mise à jour : il ajoute ce qui manque et laisse le reste intact. Ces tables sont celles du projet PHP, avec les mêmes noms et les mêmes colonnes, si bien qu'un service PHP et un service Go peuvent les partager. `Schema.Statements()` renvoie le SQL, pour votre propre outil de migration.

## Protéger vos routes {#protect-your-routes}

Construisez les dépôts, les étapes et le pare-feu une seule fois, au démarrage, et enveloppez l'ensemble de votre routeur avec le middleware :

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

- Le pipeline exécute les étapes dans l'ordre où vous les fournissez : les règles d'abord, puis les filtres. [Comment ça fonctionne](how-it-works.md#the-inspection-pipeline) liste chaque étape dans l'ordre où le projet PHP les livre, et [Configuration](configuration.md) détaille les options de chacune.
- `127.0.0.1` figure ici dans la liste d'autorisation IP, si bien que les requêtes envoyées depuis la machine elle-même ne sont jamais inspectées plus avant. Retirez-le pour tester les limites en local.
- Enveloppez tout le routeur, et non des routes isolées : les [sondes de scanners](scanner-probes.md) et le [pot de miel](honeypot.md) interceptent des requêtes vers des chemins qu'aucune route ne sert. [Frameworks](frameworks.md) présente Chi, Gorilla, Echo, Gin et Fiber.
- Le pare-feu échoue en mode fermé : lorsqu'un dépôt est indisponible, le visiteur reçoit une 503 ([Le middleware](middleware.md#when-the-firewall-cannot-decide)).

## Derrière un CDN ou un répartiteur de charge {#behind-a-cdn-or-a-load-balancer}

Par défaut, le client est `r.RemoteAddr`. Derrière un proxy, chaque requête provient du proxy : chaque bannissement le frappe donc, lui, et tout le monde avec lui. Avant de passer en production derrière un proxy, passez `Options.Visitors` construit avec `httpx.NewVisitorFactory` (vos propres proxys) ou `httpx.ForEdge` (Cloudflare, AWS, Google, Azure) :

```go
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
if err != nil {
	log.Fatal(err)
}
shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

[Le middleware](middleware.md#behind-a-cdn-or-a-load-balancer) liste chaque périphérie et l'en-tête qu'elle lit.

## Planifier le nettoyage {#schedule-the-clean-up}

Les bannissements expirés, les anciens journaux et les compteurs expirés ne sont jamais supprimés lors des requêtes. Lancez le nettoyage depuis une tâche planifiée, sur un seul serveur, par exemple une fois par jour :

```go
retention := 30 // days of logs to keep; nil keeps them all
if _, err := actions.NewPruneExpired(ruleStore, logStore, clk, nil).Prune(ctx, &retention); err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
```

`logStore` correspond à `sqlstore.NewLogRepository(db)` ; voir [Stockage](storage.md#scheduled-clean-up).

## Vérifier l'installation {#check-the-setup}

Démarrez le programme sans `127.0.0.1` dans la liste d'autorisation et avec un secret dans `SHIELDON_CAPTCHA_SECRET`, puis envoyez six requêtes en moins d'une seconde :

```sh
for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/; done
```

Les cinq premières répondent `200` ; la sixième reçoit `403` et la page du CAPTCHA, de même que toutes les requêtes de l'heure suivante, jusqu'à ce que le CAPTCHA soit résolu dans un navigateur. L'adresse figure dans la table des règles en tant que bannissement temporaire.

## Après une mise à jour de Shieldon {#after-updating-shieldon}

Lisez [CHANGELOG.md](../../../CHANGELOG.md) pour la version concernée, puis exécutez de nouveau `sqlstore.NewSchema(db).Create(ctx)` (il ajoute ce dont la nouvelle version a besoin). Tous les serveurs doivent exécuter la même version : ils partagent les tables et les compteurs.

## Voir aussi {#see-also}

- [Comment ça fonctionne](how-it-works.md) : les étapes, les verdicts et les bannissements.
- [Le middleware](middleware.md) : ses options, les sessions et les pages.
- [Configuration](configuration.md) : les options de chaque étape et les paramètres d'exécution.
