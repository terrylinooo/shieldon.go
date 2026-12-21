# 存储 {#storage}

[全部文档](README.md)

Shieldon 保存四类状态：规则（封禁与允许）、计数器（过滤器的计数、已使用的验证码令牌以及告警防洪泛）、日志和设置。每类状态都有一个契约接口和若干种存储实现。

| 状态 | 契约 | 存储 |
|---|---|---|
| 规则 | `rules.RuleRepository` | `sqlstore.NewRuleRepository`、`storage.NewInMemoryRuleRepository` |
| 计数器 | `contracts.CounterStore` | `sqlstore.NewCounterStore`、基于任意 `contracts.Cache` 的 `cachestore.NewCounterStore`、`storage.NewInMemoryCounterStore` |
| 日志 | `logs.Repository` | `sqlstore.NewLogRepository`、`storage.NewInMemoryLogRepository` |
| 设置 | `contracts.SettingsRepository` | `sqlstore.NewSettingsRepository`、`storage.NewInMemorySettingsRepository` |
| 边缘同步状态 | `edge.StateRepository` | `sqlstore.NewEdgeStateRepository`、`storage.NewInMemoryEdgeStateRepository` |

## SQL {#sql}

`storage/sqlstore` 包通过 `database/sql` 支持 MySQL（及 MariaDB）、PostgreSQL 和 SQLite。请自行导入所需的驱动，本模块不导入任何驱动：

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

数据表沿用 PHP 版项目的表，表名和字段完全相同，因此 PHP 服务和 Go 服务可以共用这些表。唯一的例外是：设置表中的凭据由各自一方的 `SecretBox` 密封（PHP 中为 Laravel 的加密器，Go 中通常为 `settings.AESGCMBox`），只有密封该凭据的一方才能将其解开，另一方读取时会得到 `settings.ErrUnreadableSecret`。当两者共用一张设置表时，请为它们配置一个双方都能解开的 secret box（加密容器），或者将凭据保存在静态配置中（参见[配置](configuration.md#run-time-settings)）。`Schema.Statements()` 会返回相应的 SQL 语句，供你自己的迁移工具使用。

## 缓存 {#caches}

`storage/cachestore` 可将计数器保存在任何实现了 `contracts.Cache`（`Get`、带 TTL 的 `Set`、`Delete`）的缓存中：只需为 Redis 或 Memcached 编写一个小型适配器即可。缓存不支持原子递增，因此两台服务器同时计数时偶尔可能丢失计数；SQL 计数器存储则是精确的。`storage/filecache` 是一个基于本地目录的 `contracts.Cache`，可供同一台机器上的多个进程共享。

## 内存中 {#in-memory}

`storage.NewInMemory*` 系列存储驻留在进程内存中，适用于测试和单进程场景。进程结束后，规则和日志都会丢失。

## 多台服务器 {#several-servers}

部署在负载均衡器之后时，每台服务器都必须共享规则存储、计数器存储和验证码密钥；否则每台服务器只会各自计数，客户端只要将请求分散到多台服务器上，就能绕过限制。[在多台服务器上运行](several-servers.md)列出了各类状态分别保存在哪里，以及未共享时会出现哪些问题。

## 定时清理 {#scheduled-clean-up}

过期的规则、旧日志和过期的计数器由定时任务清理，绝不会在处理请求时执行：规则和日志通过 `actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &days)` 清理，计数器则通过 SQL 计数器存储的 `Prune(ctx)` 清理（内存存储会自行清理，缓存则会让其条目自动过期）。请参阅[不使用中间件](without-middleware.md#scheduled-clean-up)。

## 延伸阅读 {#see-also}

- [在多台服务器上运行](several-servers.md)。
- [配置](configuration.md#run-time-settings)：设置存储。
- [扩展开发](extending.md#other-stores-and-channels)：自定义存储。
