# 在多台伺服器上執行 {#running-on-several-servers}

[所有文件](README.md)

無論是在單一行程中，或是在負載平衡器後方的多台應用程式伺服器、VM 或容器上，Shieldon 的運作方式都相同，前提是它們共用下列狀態。本頁列出各項狀態存放於何處、哪些必須共用、未共用時會出什麼問題，以及如何跨伺服器執行排程工作並信任代理伺服器。

單一行程則完全不需要這些：記憶體內的儲存區在該情境下即可運作（[儲存機制](storage.md#in-memory)）。

## 重點摘要 {#in-short}

位於負載平衡器後方時，每台伺服器都必須共用規則儲存區、計數器儲存區、驗證碼密鑰與陷阱檔案。否則每台伺服器會各自計數，把請求分散到各台伺服器的用戶端便能避開限制。排程工作（清理、邊緣同步、警報摘要）只能在一台伺服器上執行。

中介軟體不會啟動任何 goroutine，本身也不保存任何狀態，而各階段則將狀態存放在您提供的儲存區中，因此不需要共用其他任何東西。

## 各項狀態存放於何處 {#what-state-lives-where}

| 狀態 | 存放位置 | 共用方式 |
|---|---|---|
| 規則（封鎖、允許、暫時封鎖及其升級封鎖的嘗試次數） | 規則儲存區，`sqlstore.NewRuleRepository`（`<prefix>rules`） | 資料庫 |
| 日誌 | 日誌儲存區，`sqlstore.NewLogRepository`（`<prefix>logs`），若您有寫入日誌 | 資料庫 |
| 執行時設定、階段順序與開關 | 設定儲存區，`sqlstore.NewSettingsRepository`（`<prefix>settings`） | 資料庫；設定變更時，每台伺服器都必須重新建構其階段 |
| 邊緣同步狀態（上次執行時間、目前持有的項目） | `sqlstore.NewEdgeStateRepository`（`<prefix>edge_syncs`、`<prefix>edge_entries`） | 資料庫 |
| 過濾器計數器（頻率、Cookie、Referer、Session）、封鎖前累計的探測次數、線上訪客、已使用的驗證碼權杖、滑塊拼圖的失誤上限、受信任爬蟲的查詢預算、警報防洗版 | 計數器儲存區（`contracts.CounterStore`）：`sqlstore.NewCounterStore` 或 `cachestore.NewCounterStore` | 資料庫或共用快取 |
| 受信任爬蟲與 rDNS 規則的 DNS 查詢結果 | 建立於任一 `contracts.Cache` 之上的 `dns.CachedResolver` | 不需要共用：每台伺服器各自的快取頂多只是重新查詢一次 |
| Session ID（Session 相關過濾器以此計數） | 您的 Session Cookie；計數則存放於計數器儲存區 | 每台伺服器都以相同方式讀取的 Session ID |
| 驗證碼權杖 | 訪客的表單，並以驅動程式的密鑰簽署 | 每台伺服器使用相同的密鑰 |
| 滑塊拼圖背景圖的縮放副本 | 行程內，以及各伺服器本機磁碟上的 `SliderOptions.CacheDirectory` | 不需要共用：每台伺服器只會將每張圖片解碼一次 |
| 誘捕陷阱檔案 | `honeypot.NewTrapFile` 所讀取的檔案，隨應用程式一併部署 | 透過部署流程：每台伺服器都取得相同的檔案 |

圖片、工作量證明（Proof of Work）與滑塊拼圖驗證碼不會在 Session 中保存任何資料：其權杖會綁定訪客的 IP 進行簽署，並在計數器儲存區中標記為已使用，因此只有當每台伺服器都使用相同的密鑰與相同的計數器儲存區時，由某台伺服器發出的權杖才會被另一台接受。reCAPTCHA 與 Turnstile 則交由供應商進行驗證。

## 必須共用的項目 {#what-must-be-shared}

- **單一資料庫**，用來存放規則、設定與邊緣同步狀態。請在每次發布時於部署步驟中執行一次 `sqlstore.NewSchema(db).Create(ctx)`，而不是讓每台伺服器在啟動時各自執行。
- **單一計數器儲存區。** 建立於共用資料庫上的 `sqlstore.NewCounterStore` 計數精確；建立於共用 Redis 或 Memcached（透過一個小型的 `contracts.Cache` 轉接器）之上的 `cachestore.NewCounterStore` 速度較快，但快取沒有原子性的遞增操作，因此兩台伺服器同時計數時，偶爾可能會漏算一次。`storage/filecache` 只能由同一台機器上的行程共用。
- **每台伺服器使用相同的驗證碼密鑰**（`captcha.NewImageCaptcha(secret, ...)` 及其他自行託管的驅動程式），且密鑰不應寫在程式碼中。
- **相同的 `SecretBox` 金鑰**（`settings.NewAESGCMBox`）：適用於邊緣防火牆憑證儲存在設定資料表中的情況。

## 未共用時會出什麼問題 {#what-breaks-when-it-is-not}

- **每台伺服器各自的計數器**（`storage.NewInMemoryCounterStore`，或每台伺服器各自的快取）。每台伺服器會各自計數。將請求分散至 N 台伺服器的攻擊者，在觸發過濾器之前可以送出 N 倍於限制的請求；已在某台伺服器上使用過的驗證碼權杖，在另一台伺服器上會再次被接受，而且每台伺服器都會各自消耗自己的受信任爬蟲查詢預算。
- **每台伺服器各自的規則**（`storage.NewInMemoryRuleRepository`）。在某台伺服器上建立的封鎖只在該伺服器生效，而通過驗證碼也只會解除該台伺服器上的封鎖。
- **每台伺服器使用不同的驗證碼密鑰。** 在某台伺服器上簽署的權杖會被另一台拒絕，因此若訪客提交的答案被送到另一台伺服器，就無法通過驗證挑戰。
- **設定變更後未重新建構。** 防火牆本身不保存設定：設定變更時沒有重新建構階段的伺服器，會繼續沿用舊的設定。請在進行變更的伺服器上監聽 `events.SettingsUpdated`，並讓其他伺服器依計時器或您自訂的訊息重新載入。

## 排程 {#scheduling}

每項排程工作只在一台伺服器上執行，可透過 cron、Kubernetes CronJob 或您自行實作的 leader 機制來執行：

- 清理（`actions.PruneExpired`、SQL 計數器儲存區的 `Prune`），例如每天執行一次；詳見[儲存機制](storage.md#scheduled-clean-up)。
- 邊緣同步（`edge.Sync` 或 `actions.SyncEdge`），例如每五分鐘執行一次。每份清單同一時間只能執行一個同步；詳見[邊緣防火牆](edge-firewalls.md#running-the-sync)。
- 警報摘要（`send.Flush(ctx)`），每個防洗版時間窗至少執行一次，其建構方式須與處理請求時相同；詳見[警報](alerts.md#the-throttle)。

## 位於負載平衡器與邊緣防火牆後方時的受信任代理伺服器 {#trusted-proxies-behind-a-load-balancer-and-an-edge}

位於負載平衡器後方時，每筆請求看起來都來自負載平衡器：請在 `Options.Visitors` 中透過 `httpx.NewVisitorFactory`（指定其位址或子網段）信任它；若其前方還有 Cloudflare 等邊緣防火牆，則改用 `httpx.ForEdge`，如此便會從邊緣節點的標頭讀取用戶端，並略過負載平衡器。AWS Application Load Balancer 沒有公開的 IP 範圍：請列出其子網段。詳情請參閱[中介軟體](middleware.md#behind-a-cdn-or-a-load-balancer)。

## 延伸閱讀 {#see-also}

- [儲存機制](storage.md)：各儲存區及其介面規範。
- [安裝](installation.md#behind-a-cdn-or-a-load-balancer)。
