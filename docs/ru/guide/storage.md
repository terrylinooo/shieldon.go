# Хранилище {#storage}

[Вся документация](README.md)

Shieldon хранит четыре вида состояния: правила (блокировки и разрешения), счётчики (значения счётчиков фильтров, использованные токены CAPTCHA, данные защиты от флуда для уведомлений), журналы и настройки. Для каждого из них есть контракт и несколько хранилищ.

| Состояние | Контракт | Хранилища |
|---|---|---|
| Правила | `rules.RuleRepository` | `sqlstore.NewRuleRepository`, `storage.NewInMemoryRuleRepository` |
| Счётчики | `contracts.CounterStore` | `sqlstore.NewCounterStore`, `cachestore.NewCounterStore` поверх любого `contracts.Cache`, `storage.NewInMemoryCounterStore` |
| Журналы | `logs.Repository` | `sqlstore.NewLogRepository`, `storage.NewInMemoryLogRepository` |
| Настройки | `contracts.SettingsRepository` | `sqlstore.NewSettingsRepository`, `storage.NewInMemorySettingsRepository` |
| Состояние синхронизации с пограничным файрволом | `edge.StateRepository` | `sqlstore.NewEdgeStateRepository`, `storage.NewInMemoryEdgeStateRepository` |

## SQL {#sql}

Пакет `storage/sqlstore` работает с MySQL (и MariaDB), PostgreSQL и SQLite через `database/sql`. Импортируйте драйвер на свой выбор: сам модуль никаких драйверов не импортирует:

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

Таблицы те же, что и в проекте на PHP, с теми же именами и столбцами, поэтому сервис на PHP и сервис на Go могут использовать их совместно. Есть одно исключение: учётные данные в таблице настроек шифруются с помощью `SecretBox` каждой из сторон (в PHP это шифратор Laravel, в Go обычно `settings.AESGCMBox`), и расшифровать их может только та сторона, которая их зашифровала; другая получит `settings.ErrUnreadableSecret`. Если обе стороны используют общую таблицу настроек, дайте им `SecretBox`, который могут открыть обе стороны, или храните учётные данные в статической конфигурации ([Конфигурация](configuration.md#run-time-settings)). `Schema.Statements()` возвращает SQL-код для вашего собственного инструмента миграций.

## Кэши {#caches}

`storage/cachestore` хранит счётчики в любом кэше, реализующем `contracts.Cache` (`Get`, `Set` с TTL, `Delete`): достаточно небольшого адаптера поверх Redis или Memcached. В кэше нет атомарного инкремента, поэтому, когда два сервера считают одновременно, отдельные отсчёты время от времени могут теряться; хранилище счётчиков на SQL считает точно. `storage/filecache` — это `contracts.Cache` в локальном каталоге, общий для процессов одной машины.

## В памяти {#in-memory}

Хранилища `storage.NewInMemory*` живут внутри процесса: они подходят для тестов и для работы в одном процессе. Правила и журналы теряются при его завершении.

## Несколько серверов {#several-servers}

За балансировщиком нагрузки все серверы должны использовать общее хранилище правил, общее хранилище счётчиков и общие секреты CAPTCHA; иначе каждый сервер ведёт подсчёт сам по себе, и клиент, распределяющий запросы между ними, остаётся ниже лимитов. На странице [Работа на нескольких серверах](several-servers.md) перечислено, какое состояние где хранится и что ломается, если оно не общее.

## Плановая очистка {#scheduled-clean-up}

Истёкшие правила, старые журналы и истёкшие счётчики удаляются плановым заданием, а не при обработке запросов: `actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &days)` для правил и журналов и `Prune(ctx)` хранилища счётчиков на SQL для счётчиков (хранилище в памяти очищает себя само, а кэш сам удаляет истёкшие записи). См. [Без middleware](without-middleware.md#scheduled-clean-up).

## См. также {#see-also}

- [Работа на нескольких серверах](several-servers.md).
- [Конфигурация](configuration.md#run-time-settings): хранилище настроек.
- [Расширение](extending.md#other-stores-and-channels): собственные хранилища.
