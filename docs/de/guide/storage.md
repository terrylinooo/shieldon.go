# Speicher {#storage}

[Gesamte Dokumentation](README.md)

Shieldon verwaltet vier Arten von Zustand: Regeln (Sperren und Freigaben), Zähler (die Zählungen der Filter, bereits verwendete CAPTCHA-Tokens, die Drosselung der Benachrichtigungen), Protokolle und Einstellungen. Für jede gibt es eine Schnittstelle und mehrere Stores.

| Zustand | Schnittstelle | Stores |
|---|---|---|
| Regeln | `rules.RuleRepository` | `sqlstore.NewRuleRepository`, `storage.NewInMemoryRuleRepository` |
| Zähler | `contracts.CounterStore` | `sqlstore.NewCounterStore`, `cachestore.NewCounterStore` auf Basis eines beliebigen `contracts.Cache`, `storage.NewInMemoryCounterStore` |
| Protokolle | `logs.Repository` | `sqlstore.NewLogRepository`, `storage.NewInMemoryLogRepository` |
| Einstellungen | `contracts.SettingsRepository` | `sqlstore.NewSettingsRepository`, `storage.NewInMemorySettingsRepository` |
| Zustand der Edge-Synchronisation | `edge.StateRepository` | `sqlstore.NewEdgeStateRepository`, `storage.NewInMemoryEdgeStateRepository` |

## SQL {#sql}

Das Paket `storage/sqlstore` arbeitet über `database/sql` mit MySQL (und MariaDB), PostgreSQL und SQLite. Importieren Sie einen Treiber Ihrer Wahl; dieses Modul selbst importiert keinen:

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

Die Tabellen sind die des PHP-Projekts, mit denselben Namen und Spalten, sodass sich ein PHP- und ein Go-Dienst diese teilen können. Eine Ausnahme gibt es: Die Zugangsdaten in der Einstellungstabelle werden von der `SecretBox` der jeweiligen Seite versiegelt (in PHP der Encrypter von Laravel, in Go meist `settings.AESGCMBox`), und nur die Seite, die einen Wert versiegelt hat, kann ihn wieder öffnen; die andere erhält `settings.ErrUnreadableSecret`. Wenn sich beide eine Einstellungstabelle teilen, geben Sie ihnen eine Secret Box, die beide öffnen können, oder halten Sie die Zugangsdaten in der statischen Konfiguration ([Konfiguration](configuration.md#run-time-settings)). `Schema.Statements()` liefert das SQL für ein eigenes Migrationswerkzeug.

## Caches {#caches}

`storage/cachestore` hält die Zähler in jedem Cache, der `contracts.Cache` implementiert (`Get`, `Set` mit einer TTL, `Delete`): Ein kleiner Adapter für Redis oder Memcached genügt. Ein Cache bietet kein atomares Inkrement, daher können zwei Server, die gleichzeitig zählen, hin und wieder eine Zählung verlieren; der SQL-Zähler-Store zählt exakt. `storage/filecache` ist ein `contracts.Cache` in einem lokalen Verzeichnis, den sich die Prozesse eines Rechners teilen.

## Im Arbeitsspeicher {#in-memory}

Die Stores `storage.NewInMemory*` leben im Prozess: gut geeignet für Tests und für einen einzelnen Prozess. Regeln und Protokolle gehen verloren, sobald der Prozess endet.

## Mehrere Server {#several-servers}

Hinter einem Load Balancer müssen sich alle Server den Regel-Store, den Zähler-Store und die CAPTCHA-Secrets teilen; andernfalls zählt jeder Server für sich, und ein Client, der seine Anfragen auf sie verteilt, bleibt unter den Limits. [Betrieb auf mehreren Servern](several-servers.md) listet auf, welcher Zustand wo liegt und was nicht mehr funktioniert, wenn er nicht geteilt wird.

## Geplante Bereinigung {#scheduled-clean-up}

Abgelaufene Regeln, alte Protokolle und abgelaufene Zähler werden von einem geplanten Job entfernt, niemals während einer Anfrage: `actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &days)` für die Regeln und Protokolle sowie `Prune(ctx)` des SQL-Zähler-Stores für die Zähler (der Store im Arbeitsspeicher räumt sich selbst auf; ein Cache lässt seine Einträge ablaufen). Siehe [Ohne die Middleware](without-middleware.md#scheduled-clean-up).

## Siehe auch {#see-also}

- [Betrieb auf mehreren Servern](several-servers.md).
- [Konfiguration](configuration.md#run-time-settings): der Store für Einstellungen.
- [Erweiterung](extending.md#other-stores-and-channels): eigene Stores.
