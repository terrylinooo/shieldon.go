# Shieldon for Go 文件 {#shieldon-for-go-documentation}

本文件收錄 Shieldon for Go 的安裝、設定與執行指南。Shieldon for Go 是一套專為 Go 應用程式打造的網頁應用程式防火牆（WAF）：以 `net/http` 中介軟體的形式運作，除標準函式庫外不依賴任何套件。建議先閱讀[安裝](installation.md)與[運作原理](how-it-works.md)，其餘頁面可依任意順序閱讀。專案首頁為 [README](../../../readmes/README.zh-tw.md)，API 參考文件則位於 [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go)。

本模組是 PHP 專案 Core 的 Go 移植版，也就是 Shieldon 3.x 中與框架無關的部分。PHP 專案的管理面板、REST API、MCP 伺服器與 Artisan 指令屬於其 Laravel 整合，並未移植；不過它們所呼叫的動作與設定都已移植。

## 入門 {#getting-started}

| 文件 | 涵蓋內容 |
|---|---|
| [安裝](installation.md) | 系統需求、模組、資料表、包覆您的路由器、位於 CDN 或負載平衡器後方時的用戶端位址、排程清理，以及更新。 |
| [運作原理](how-it-works.md) | 專有名詞、檢測管線、判定、規則、過濾器、封鎖與事件。 |
| [設定](configuration.md) | 各階段的選項與預設值、執行時設定、動作，以及各個頁面與其翻譯。 |
| [中介軟體](middleware.md) | 中介軟體的選項、Session、頁面、失效封閉（fail-closed）或失效開放（fail-open），以及在回應後發送警報。 |
| [框架](frameworks.md) | `net/http`、Chi、Gorilla、Echo、Gin 與 Fiber。 |

## 防護 {#protection}

| 文件 | 涵蓋內容 |
|---|---|
| [規則元件](rule-components.md) | 在執行時調整階段順序與開關、順序檢查、無需撰寫程式碼即可建立的元件，以及試送請求。 |
| [誘捕陷阱](honeypot.md) | 藏在您 JavaScript 中的誘餌 URL，任何請求它的用戶端都會遭到封鎖。 |
| [掃描器探測](scanner-probes.md) | 拒絕弱點掃描器嘗試的路徑，並封鎖持續嘗試的用戶端。 |
| [封鎖為其他網站發出的請求](cross-site-bans.md) | 為何瀏覽器為其他網站發出的請求預設不會被封鎖，以及可啟用封鎖的開關。 |
| [JavaScript Cookie](javascript-cookie.md) | 對不執行 JavaScript 的用戶端發出驗證挑戰，同時確保 AJAX 與 API 用戶端仍能正常運作。 |
| [驗證碼驅動程式](captcha.md) | 圖片、工作量證明（Proof of Work）、滑塊拼圖、reCAPTCHA 與 Turnstile：各自能證明什麼，又有什麼代價。 |

## 維運 {#operations}

| 文件 | 涵蓋內容 |
|---|---|
| [警報](alerts.md) | 將封鎖警報傳送至 Slack、Discord 與 Telegram、防洗版機制，以及在回應後發送。 |
| [邊緣防火牆](edge-firewalls.md) | 將永久封鎖推送至 Cloudflare、AWS WAF、Google Cloud Armor 或 Azure WAF，以及位於邊緣後方時如何讀取用戶端位址。 |
| [儲存機制](storage.md) | SQL、快取與記憶體內儲存區，以及排程清理。 |
| [在多台伺服器上執行](several-servers.md) | 各項狀態存放在何處，以及所有伺服器必須共用哪些內容。 |
| [已知限制](known-limitations.md) | 需要了解的取捨。 |

## 中介軟體之外 {#beyond-the-middleware}

| 文件 | 涵蓋內容 |
|---|---|
| [擴充功能](extending.md) | 自訂階段、驗證碼驅動程式、設定與儲存區。 |
| [不使用中介軟體](without-middleware.md) | 在您自己的 handler（處理器）中自行處理判定，並手動串接警報、邊緣同步與清理。 |

## 移植版 {#the-port}

[PORTING.md](../../../PORTING.md) 逐一對照 PHP 專案 Core 的每個檔案與其 Go 對應檔案，並列出與 PHP 之間所有刻意的差異；[CHANGELOG.md](../../../CHANGELOG.md) 則列出各版本的變更內容。PHP 專案本身的文件（涵蓋 Laravel 整合及其管理面板）位於 <https://terrylinooo.github.io/shieldon/3.x/>。
