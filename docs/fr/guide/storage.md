# Stockage {#storage}

[Toute la documentation](README.md)

Shieldon conserve quatre types d'état : les règles (bannissements et autorisations), les compteurs (les décomptes des filtres, les jetons CAPTCHA déjà utilisés, la protection contre la saturation des alertes), les journaux et les paramètres. Chacun possède un contrat et plusieurs dépôts.

| État | Contrat | Dépôts |
|---|---|---|
| Règles | `rules.RuleRepository` | `sqlstore.NewRuleRepository`, `storage.NewInMemoryRuleRepository` |
| Compteurs | `contracts.CounterStore` | `sqlstore.NewCounterStore`, `cachestore.NewCounterStore` au-dessus de n'importe quel `contracts.Cache`, `storage.NewInMemoryCounterStore` |
| Journaux | `logs.Repository` | `sqlstore.NewLogRepository`, `storage.NewInMemoryLogRepository` |
| Paramètres | `contracts.SettingsRepository` | `sqlstore.NewSettingsRepository`, `storage.NewInMemorySettingsRepository` |
| État de la synchronisation avec la périphérie | `edge.StateRepository` | `sqlstore.NewEdgeStateRepository`, `storage.NewInMemoryEdgeStateRepository` |

## SQL {#sql}

Le package `storage/sqlstore` fonctionne avec MySQL (et MariaDB), PostgreSQL et SQLite via `database/sql`. Importez le pilote de votre choix ; ce module n'en importe aucun :

```go
conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL")) // github.com/jackc/pgx/v5/stdlib
if err != nil {
	log.Fatal(err)
}
db, err := sqlstore.NewDatabase(conn, enums.DialectPostgreSQL, "shieldon_")
if err != nil {
	log.Fatal(err)
}
if err := sqlstore.NewSchema(db).Create(ctx); err != nil { // once, and after an upgrade
	log.Fatal(err)
}
```

Les tables sont celles du projet PHP, avec les mêmes noms et les mêmes colonnes, si bien qu'un service PHP et un service Go peuvent les partager. Une exception : les identifiants de la table des paramètres sont scellés par la `SecretBox` de chaque côté (le chiffreur de Laravel en PHP, généralement `settings.AESGCMBox` en Go), et seul le côté qui a scellé un identifiant peut l'ouvrir ; l'autre obtient `settings.ErrUnreadableSecret`. Lorsque les deux partagent une table des paramètres, fournissez-leur une secret box que tous deux peuvent ouvrir, ou conservez les identifiants dans la configuration statique ([Configuration](configuration.md#run-time-settings)). `Schema.Statements()` renvoie le SQL, à destination de votre propre outil de migration.

## Caches {#caches}

`storage/cachestore` conserve les compteurs dans n'importe quel cache qui implémente `contracts.Cache` (`Get`, `Set` avec une durée de vie, `Delete`) : un petit adaptateur au-dessus de Redis ou de Memcached suffit. Un cache ne dispose pas d'incrément atomique ; deux serveurs qui comptent simultanément peuvent donc perdre un décompte de temps à autre, tandis que le dépôt de compteurs SQL est exact. `storage/filecache` est un `contracts.Cache` stocké dans un répertoire local, partagé par les processus d'une même machine.

## En mémoire {#in-memory}

Les dépôts `storage.NewInMemory*` vivent dans le processus : ils conviennent aux tests et à un processus unique. Les règles et les journaux sont perdus lorsque celui-ci se termine.

## Plusieurs serveurs {#several-servers}

Derrière un répartiteur de charge, chaque serveur doit partager le dépôt de règles, le dépôt de compteurs et les secrets du CAPTCHA ; sinon, chaque serveur compte de son côté et un client qui répartit ses requêtes entre eux passe sous les limites. [Exécution sur plusieurs serveurs](several-servers.md) indique où réside chaque état et ce qui cesse de fonctionner lorsqu'il n'est pas partagé.

## Nettoyage planifié {#scheduled-clean-up}

Les règles expirées, les anciens journaux et les compteurs expirés sont supprimés par une tâche planifiée, jamais lors des requêtes : `actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &days)` pour les règles et les journaux, et la méthode `Prune(ctx)` du dépôt de compteurs SQL pour les compteurs (le dépôt en mémoire se nettoie de lui-même ; un cache fait expirer ses entrées). Voir [Sans le middleware](without-middleware.md#scheduled-clean-up).

## Voir aussi {#see-also}

- [Exécution sur plusieurs serveurs](several-servers.md).
- [Configuration](configuration.md#run-time-settings) : le dépôt des paramètres.
- [Extension](extending.md#other-stores-and-channels) : vos propres dépôts.
