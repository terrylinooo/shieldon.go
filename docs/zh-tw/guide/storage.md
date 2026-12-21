# 儲存機制 {#storage}

[所有文件](README.md)

Shieldon 會保存四種狀態：規則（封鎖與允許）、計數器（過濾器的計數、已使用過的驗證碼權杖、警報節流狀態）、日誌以及設定。每一種狀態都有一份介面契約（contract）與多種儲存區實作。

| 狀態 | 介面契約 | 儲存區 |
|---|---|---|
| 規則 | `rules.RuleRepository` | `sqlstore.NewRuleRepository`、`storage.NewInMemoryRuleRepository` |
| 計數器 | `contracts.CounterStore` | `sqlstore.NewCounterStore`、建立於任一 `contracts.Cache` 之上的 `cachestore.NewCounterStore`、`storage.NewInMemoryCounterStore` |
| 日誌 | `logs.Repository` | `sqlstore.NewLogRepository`、`storage.NewInMemoryLogRepository` |
| 設定 | `contracts.SettingsRepository` | `sqlstore.NewSettingsRepository`、`storage.NewInMemorySettingsRepository` |
| 邊緣同步狀態 | `edge.StateRepository` | `sqlstore.NewEdgeStateRepository`、`storage.NewInMemoryEdgeStateRepository` |

## SQL {#sql}

`storage/sqlstore` 套件透過 `database/sql` 支援 MySQL（以及 MariaDB）、PostgreSQL 與 SQLite。請自行匯入您選用的驅動程式；本模組本身不會匯入任何驅動程式：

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

資料表沿用 PHP 專案的設計，名稱與欄位完全相同，因此 PHP 與 Go 服務可以共用這些資料表。唯一的例外是：設定資料表中的憑證會由各自一方的 `SecretBox` 密封（PHP 端使用 Laravel 的 encrypter，Go 端通常使用 `settings.AESGCMBox`），而且只有負責密封的那一方才能開啟；另一方讀取時會得到 `settings.ErrUnreadableSecret`。若兩者共用同一個設定資料表，請為它們提供一個雙方都能開啟的 secret box（加密封裝），或將憑證放在靜態設定中（[設定](configuration.md#run-time-settings)）。`Schema.Statements()` 會回傳對應的 SQL，方便您搭配自己的資料庫遷移工具使用。

## 快取 {#caches}

`storage/cachestore` 可將計數器存放在任何實作 `contracts.Cache`（`Get`、帶有 TTL 的 `Set`、`Delete`）的快取中：只需為 Redis 或 Memcached 撰寫一個小型轉接器即可。快取沒有原子性的遞增操作，因此兩台伺服器同時計數時，偶爾可能會遺失一次計數；SQL 計數器儲存區則是精確的。`storage/filecache` 是一個存放於本機目錄的 `contracts.Cache`，可由同一台機器上的多個行程共用。

## 記憶體內 {#in-memory}

`storage.NewInMemory*` 系列儲存區存在於行程之中：適合用於測試及單一行程的情境。行程結束時，規則與日誌都會遺失。

## 多台伺服器 {#several-servers}

位於負載平衡器後方時，每台伺服器都必須共用規則儲存區、計數器儲存區以及驗證碼密鑰；否則每台伺服器會各自計數，而將請求分散到各台伺服器的用戶端就能規避限制。[在多台伺服器上執行](several-servers.md)列出了各項狀態存放的位置，以及未共用時會發生哪些問題。

## 排程清理 {#scheduled-clean-up}

過期的規則、舊日誌與過期的計數器都由排程工作負責清除，絕不會在處理請求時進行：規則與日誌使用 `actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &days)`，計數器則使用 SQL 計數器儲存區的 `Prune(ctx)`（記憶體內儲存區會自行清理；快取則會讓其項目自動過期）。詳見[不使用中介軟體](without-middleware.md#scheduled-clean-up)。

## 延伸閱讀 {#see-also}

- [在多台伺服器上執行](several-servers.md)。
- [設定](configuration.md#run-time-settings)：設定儲存區。
- [擴充功能](extending.md#other-stores-and-channels)：自訂儲存區。
