# Storage

[All documentation](README.md)

Shieldon keeps four kinds of state: rules (bans and allows), counters
(the filters' counts, used CAPTCHA tokens, the alert throttle), logs and
settings. Each has a contract and several stores.

| State | Contract | Stores |
|---|---|---|
| Rules | `rules.RuleRepository` | `sqlstore.NewRuleRepository`, `storage.NewInMemoryRuleRepository` |
| Counters | `contracts.CounterStore` | `sqlstore.NewCounterStore`, `cachestore.NewCounterStore` over any `contracts.Cache`, `storage.NewInMemoryCounterStore` |
| Logs | `logs.Repository` | `sqlstore.NewLogRepository`, `storage.NewInMemoryLogRepository` |
| Settings | `contracts.SettingsRepository` | `sqlstore.NewSettingsRepository`, `storage.NewInMemorySettingsRepository` |
| Edge sync state | `edge.StateRepository` | `sqlstore.NewEdgeStateRepository`, `storage.NewInMemoryEdgeStateRepository` |

## SQL

Package `storage/sqlstore` works with MySQL (and MariaDB), PostgreSQL and
SQLite through `database/sql`. Import a driver of your choice; this
module imports none:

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

The tables are the PHP project's, with the same names and columns, so a
PHP and a Go service can share them. One exception: the credentials in
the settings table are sealed by each side's `SecretBox` (Laravel's
encrypter in PHP, usually `settings.AESGCMBox` in Go), and only the side
that sealed one can open it; the other gets
`settings.ErrUnreadableSecret`. When both share a settings table, give
them a box both can open, or keep the credentials in static
configuration ([Configuration](configuration.md#run-time-settings)). `Schema.Statements()` returns
the SQL, for a migration tool of your own.

## Caches

`storage/cachestore` keeps the counters in any cache that implements
`contracts.Cache` (`Get`, `Set` with a TTL, `Delete`): a small adapter
over Redis or Memcached is enough. A cache has no atomic increment, so
two servers counting at once can lose a count now and then; the SQL
counter store is exact. `storage/filecache` is a `contracts.Cache` in a
local directory, shared by the processes of one machine.

## In memory

The `storage.NewInMemory*` stores live in the process: good for tests and
for a single process. Rules and logs are lost when it ends.

## Several servers

Behind a load balancer, every server must share the rule store, the
counter store and the CAPTCHA secrets; otherwise each server counts on
its own and a client spreading its requests over them slips under the
limits. [Running on several servers](several-servers.md) lists what state
lives where and what breaks when it is not shared.

## Scheduled clean-up

Expired rules, old logs and expired counters are removed by a scheduled
job, never on requests:
`actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &days)`
for the rules and logs, and the SQL counter store's `Prune(ctx)` for the
counters (the in-memory store sweeps itself; a cache expires its
entries). See [Without the middleware](without-middleware.md#scheduled-clean-up).

## See also

- [Running on several servers](several-servers.md).
- [Configuration](configuration.md#run-time-settings): the settings store.
- [Extending](extending.md#other-stores-and-channels): stores of your own.
