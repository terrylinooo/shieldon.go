<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=alert_status" alt="Quality Gate Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=security_rating" alt="Security Rating"></a>
  <a href="https://pkg.go.dev/github.com/terrylinooo/shieldon.go"><img src="https://pkg.go.dev/badge/github.com/terrylinooo/shieldon.go.svg" alt="Go Reference"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/terrylinooo/shieldon.go" alt="Go Version"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License"></a>
</p>

<p>
  <a href="../README.md">English</a> ·
  <strong>繁體中文</strong> ·
  <a href="README.zh-cn.md">简体中文</a> ·
  <a href="README.ja.md">日本語</a> ·
  <a href="README.ko.md">한국어</a> ·
  <a href="README.fr.md">Français</a> ·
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

一款專為 Go 打造的網頁應用程式防火牆（WAF）：以 `net/http` 中介軟體的形式提供，除標準函式庫外零相依套件。

Shieldon 會在您的 handler（處理器）之前先檢視每一筆請求。它會拒絕您不想放行的位址與爬蟲，透過 DNS 驗證搜尋引擎的身分，統計每個用戶端的瀏覽速度與行為是否異常，並對看起來像自動化指令碼的用戶端顯示驗證碼。通過驗證碼的訪客可以繼續瀏覽；持續猛烈發送請求的指令碼則可能遭到永久封鎖，而永久封鎖還能推送至您的邊緣防火牆。

本模組是 [Shieldon](https://github.com/terrylinooo/shieldon) 3.x Core 的 Go 移植版。Core 是 PHP 專案中不依附任何框架的部分。兩者採用相同的偵測規則、預設值與門檻，資料表也完全相同，因此 PHP 與 Go 服務可以共用同一份資料。此中介軟體可直接搭配 `net/http`、Chi 與 Gorilla 使用，Gin、Echo 與 Fiber 則需透過各自的轉接器。

## 防禦方式

![Shieldon 的防禦層：請求先經過邊緣封鎖清單（Cloudflare、AWS WAF、Google Cloud Armor、Azure WAF），已遭封鎖的用戶端在此即被丟棄；接著進入 Go 應用程式的防火牆中介軟體與檢測管線，回傳允許、拒絕 403、驗證挑戰驗證碼或排隊等候 503；會到期的封鎖保留在應用程式中，而永久封鎖（透過升級封鎖觸發，預設關閉）與手動封鎖則會推送至邊緣。](../docs/images/layers.svg)

每一筆請求都會在您的應用程式中通過由多個階段組成的檢測管線。規則根據請求的外觀特徵做出判定，過濾器則根據用戶端的行為做出判定。可疑的用戶端會收到驗證碼並遭到暫時封鎖；若仍持續異常，則可能遭到永久封鎖。永久封鎖會推送至您的邊緣防火牆，讓該用戶端在抵達您的伺服器之前就被丟棄。詳見[運作原理](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/how-it-works.html)。

## 功能特色

- **[規則](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/how-it-works.html#rules)**：IP 允許清單與拒絕清單、已儲存的封鎖、User-Agent、標頭及反向 DNS。
- **[受信任爬蟲](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/how-it-works.html#rules)**：透過 DNS 驗證 Google、Bing 等搜尋引擎的身分，冒名者一律拒絕。
- **[行為過濾器](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/how-it-works.html#filters)**：涵蓋請求頻率、JavaScript Cookie、Referer、每個用戶端的 Session 數量，以及線上訪客人數。
- **[驗證碼](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/captcha.html)**：提供不需第三方服務的圖片驗證、工作量證明（Proof of Work）或滑塊拼圖，也支援 reCAPTCHA 與 Turnstile。
- **[誘捕陷阱](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/honeypot.html)**：將誘餌 URL 藏在您的 JavaScript 中，封鎖請求這些 URL 的掃描器。
- **[掃描器探測](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/scanner-probes.html)**：拒絕 `/.env`、`/wp-login.php` 等掃描器常嘗試的路徑，並封鎖持續嘗試的掃描器。
- **[規則元件](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/rule-components.html)**：在執行時重新排序與開關各個階段，並提供順序檢查；不必撰寫程式碼也能建立規則。
- **[邊緣防火牆](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/edge-firewalls.html)**：將永久封鎖推送至 Cloudflare、AWS WAF、Google Cloud Armor 或 Azure WAF，無需任何雲端 SDK。
- **[警報](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/alerts.html)**：支援 Slack、Discord 與 Telegram，具備防洗版機制，並在送出回應後才發送。
- **[執行時設定與動作](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/configuration.html)**：在網站運作期間封鎖、允許或解除封鎖位址，調整各項限制，並重新排列階段順序。
- **[儲存機制](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/storage.html)**：透過 `database/sql` 使用 MySQL、PostgreSQL 或 SQLite；計數器可搭配任何快取；單一程序則可使用記憶體內儲存。[多台伺服器](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/several-servers.html)可共用這些儲存區。
- **[框架](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/frameworks.html)**：支援 `net/http`、Chi、Gorilla、Echo、Gin 與 Fiber。

## 系統需求

- Go 1.24 或更新版本。
- 不需任何第三方模組。SQL 儲存區需要您自行匯入 `database/sql` 驅動程式（例如 `modernc.org/sqlite`、`github.com/go-sql-driver/mysql` 或 `github.com/jackc/pgx/v5/stdlib`）。

詳細內容請參閱[安裝](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/installation.html#requirements)。

## 快速開始

安裝模組：

```sh
go get github.com/terrylinooo/shieldon.go
```

在程式啟動時一次建立所有階段與防火牆，再用中介軟體包覆整個路由器：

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

若位於 CDN 或負載平衡器後方，請傳入以 `httpx.NewVisitorFactory`（指定您的代理伺服器）或 `httpx.ForEdge`（Cloudflare、AWS、Google、Azure）建立的 `Options.Visitors`，或在使用 `setup` 時傳入由 `trusted_proxies` 建立的 `Shieldon.Visitors`。否則每位訪客看起來都會是代理伺服器的位址，最後連代理伺服器本身都會遭到封鎖。詳見[安裝](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/installation.html#behind-a-cdn-or-a-load-balancer)。請透過排程工作定期清理已到期的封鎖與計數器，詳見[儲存機制](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/storage.html#scheduled-clean-up)。

## 選擇儲存方式

「快速開始」逐一建立每個儲存區並手動串接，遇到特殊需求時仍可沿用這種做法。`setup` 套件則改由單一份設定建立同樣的物件，就像 PHP 套件的 `config/shieldon.php`（`database.connection`、`counters.cache_store`）一樣：資料表放在哪裡、計數器放在哪裡，以及管理面板的 Session 存放在哪裡。

| 鍵 | 值 | 存放內容 |
| --- | --- | --- |
| `database.driver` | `memory`、`sqlite`、`mysql`、`pgsql`、`file` | 防火牆的規則、日誌、設定與邊緣狀態，以及面板的帳號與雙因素驗證政策 |
| `database.path` | 一個目錄 | `file` 驅動程式的檔案 |
| `database.connection` | 應用程式的 `*sql.DB`（僅限程式碼） | `sqlite`、`mysql` 與 `pgsql` 必填：本模組不附帶任何 SQL 驅動程式，因此由應用程式以自己匯入的驅動程式開啟資料庫 |
| `database.prefix` | 預設為 `shieldon_` | SQL 資料表的前綴 |
| `counters.driver` | `database`（預設）、`cache`、`memory` | 過濾器、驗證碼與面板登入的計數器；`cache` 需搭配 `counters.cache`，即一個 `contracts.Cache`（僅限程式碼） |
| `panel.sessions.driver` | `database`（預設）、`cache`、`memory` | 面板的 Session；`cache` 需搭配 `panel.sessions.cache` |
| `panel.*` | `path`、`secret_key`、`session_minutes`、`secure_cookie`、`cookie_name`、`app_name`、`locale` | 面板的選項 |

`memory` 把所有資料都保留在程序內，只適合測試與示範：一旦重新啟動，所有封鎖、日誌與帳號都會遺失（選用它時，計數器與 Session 也預設為 `memory`）。`file` 不需要任何驅動程式：面板的帳號與雙因素驗證政策以 JSON 檔案存放在該目錄中，計數器與 Session 則存放在其中的檔案快取；防火牆的規則、日誌、設定與邊緣狀態沒有檔案儲存區，會留在記憶體中，因此若封鎖必須在重新啟動後保留，請為它們準備 SQL 資料庫。

各種部署方式適合的驅動程式：

| 部署方式 | `database.driver` | 計數器與 Session |
| --- | --- | --- |
| 測試、示範 | `memory` | `memory`（搭配它時的預設值） |
| 單台伺服器 | `file`（封鎖與日誌存於記憶體）或 `sqlite` | `database`（預設） |
| 負載平衡器後方的多台伺服器 | 每台伺服器都連得到的 `mysql` 或 `pgsql` | `database`，或建立在所有伺服器共用之 Redis 上的 `cache` |

`file` 與 `sqlite` 只屬於單一主機：若有多台伺服器，每台都會各自保有一份封鎖、日誌、設定、計數器與 Session（使用 `file` 時連帳號也各自一份）。[在多台伺服器上執行](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/several-servers.html)說明了還有哪些東西必須共用。

設定可以來自 JSON（`setup.LoadConfig`，鍵名採 snake_case）、程式碼（`setup.Config`，這是提供連線或快取的唯一方式），或環境變數：`SHIELDON_DB_DRIVER`、`SHIELDON_DB_PATH`、`SHIELDON_DB_PREFIX`、`SHIELDON_COUNTERS_DRIVER`、`SHIELDON_PANEL_SESSIONS_DRIVER`、`SHIELDON_PANEL_PATH`、`SHIELDON_PANEL_SECRET_KEY` 與 `SHIELDON_PANEL_SESSION_MINUTES`。設定中明確指定的鍵優先於對應的環境變數，環境變數又優先於預設值（`cfg.WithEnv(os.Getenv)`）：程式碼寫了什麼就是什麼，其餘交給部署環境決定。`setup.Build` 會檢查設定並指出出錯的鍵（`database.connection is required for driver mysql: ...`），然後回傳各儲存區，以及建立在它們之上的 Firewall 與面板；沒有任何全域狀態。`Migrate` 會建立它們所需的全部資料表（包括面板的資料表），可以在每次部署時執行。`database.prefix` 只用來命名 SQL 資料表，因此搭配 `memory` 與 `file` 時會被拒絕；空的 `SHIELDON_DB_PREFIX` 視同未設定，所以若完全不要前綴，請在 JSON（`"prefix": ""`）或程式碼中指定。`panel.session_minutes` 為 0（或未設定）時採用預設值 30。

以應用程式的驅動程式開啟一個 SQLite 檔案：

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/setup"
)

func main() {
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := setup.Config{
		Database: setup.DatabaseConfig{Driver: "sqlite", Connection: conn},
		Panel:    setup.PanelConfig{SecureCookie: true},
	}.WithEnv(os.Getenv) // SHIELDON_PANEL_SECRET_KEY
	if err != nil {
		log.Fatal(err)
	}
	s, err := setup.Build(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if err := s.Migrate(context.Background()); err != nil {
		log.Fatal(err)
	}

	// The stages of the PHP package's config/shieldon.php (cfg.Firewall.Stages
	// nil), as the panel's Rule components page orders and switches them:
	// read for every request, so a change there is in force at once.
	shield, err := middleware.New(s.Firewall(), middleware.Options{})
	if err != nil {
		log.Fatal(err)
	}
	admin, err := s.Panel() // the configured accounts, sessions, policy and counters
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(admin.Path()+"/", admin)
	mux.Handle(admin.Path(), admin)
	mux.Handle("/", shield(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })))
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

### 防火牆執行的階段

`Shieldon.Firewall()` 會執行 `Config.Firewall.Stages`（僅限程式碼）中的階段，就像 PHP 套件執行 `shieldon.stages` 一樣：依其順序執行且設為開啟；其他內建階段也都會列出，但設為關閉，在面板中建立的元件同樣設為關閉；面板「規則元件」頁面所儲存的順序與開關再套用於其上。不會預先建立任何東西：

- `pipeline.Builtin(pipeline.IDIP)` 與其他內建 ID 由 Shieldon 依照目前生效的設定（`rules.ip.deny`、`filters.frequency.per_minute`……）與設定好的儲存區建立，因此在面板中開啟某個內建階段，應用程式不必撰寫任何程式碼就能運作。stages 為 `nil` 時即為 `pipeline.DefaultStages()`，也就是 PHP 套件的預設：IP 規則、已儲存的規則、受信任爬蟲、誘捕陷阱、掃描器探測、User-Agent 與標頭規則，以及頻率過濾器。
- `pipeline.Instance(stage)` 是應用程式自行建立的階段；`pipeline.Lazy((*GeoRule)(nil), factory)` 則只在開啟期間才由 `factory` 建立，在那之前以其型別描述。`Overrides`（依 ID 指定）讓應用程式以自己的方式建立某個內建階段。
- `Traps`（誘捕陷阱的陷阱檔案）、`Routes`、`ProbeGroups`、`TrustedBots`、`TrustedBotLimits`（受信任爬蟲每分鐘可進行的 DNS 查詢次數，以及查詢結果保留多久）、`HeaderDeny` 與 `Resolver`，是內建階段在設定之外還需要的資料。

防火牆會在每一筆請求時讀取已儲存的配置與設定（讀取一次設定資料表；設定不會被快取），並且只在某項設定或某個已開啟的元件有所變更時，才重新建立已開啟的階段：在面板中切換開關，從下一筆請求起就會在所有共用該資料庫的程序中生效，不必重新啟動；而關閉的階段永遠不會被建立。每筆請求的成本是這一次讀取、一次讀取已開啟的元件（若有的話），以及以設定計算的 SHA-256 作為版本戳記；遇到現行階段的請求不需取得任何鎖，遇到新版本的請求則會等待該版本唯一的一次建立（應用程式的 factory 若執行緩慢，執行期間會讓這些請求一直等待）。「規則元件」頁面的試跑會以和防火牆相同的方式建立它所嘗試的階段，因此每次試跑都會呼叫 `pipeline.Lazy` 的 factory：factory 不得對外界產生任何作用。

面板與防火牆共用它們的儲存區：若提供了 `Config.Panel.Firewall` 的 `Rules`、`Logs`、`Settings` 與 `EdgeState`，它們會在所有地方取代設定中的儲存區（`Shieldon` 的欄位、catalog、防火牆），而 `setup.Build` 會拒絕 `Panel.Firewall.Catalog` 或 `Panel.Firewall.Pipeline`（請把應用程式自己的階段放在 `Config.Firewall.Stages`，已經建立好的階段則用 `pipeline.Instance`）。`panel.New` 同樣透過其 `Firewall.Catalog` 的載入器讀取設定，並拒絕與 catalog 不同的 `Firewall.Settings`、`Firewall.Rules`、`Firewall.Defaults` 或 `Firewall.Schema`。（此預覽版的「規則元件」頁面可以顯示、檢查並試跑配置；儲存功能會隨面板的變更功能一起推出，在那之前，`actions.ArrangePipeline` 會以該頁面日後的方式儲存配置。）在面板中建立的元件目前保存在記憶體中（`Config.Firewall.Components`，任何 `components.Repository`）：所有伺服器共用的儲存區會隨面板的元件編輯器一起推出。

手動建立的管線（`inspection.NewInspectionPipeline`，即「快速開始」的做法）仍會照建立時的樣子執行（搭配 `shieldon.NewFirewall`，而非 `Shieldon.Firewall`）：面板的順序與開關影響不到它；當 `panel.New` 收到這樣的管線時（`panel.Firewall.Pipeline`，不經 `setup` 的 `PanelOptions`，後者會拒絕它），「系統」頁面會註明這一點。catalog 的管線（`Shieldon.Pipeline()`）不屬於這種情況：請把 catalog 交給面板（`panel.Firewall.Catalog`），`Shieldon.PanelOptions` 就是這麼做的。

以應用程式的連線使用 MySQL，其餘設定放在 JSON 檔案中（`{"database": {"driver": "mysql"}, "panel": {"secure_cookie": true}}`）：

```go
conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN")) // go-sql-driver/mysql
data, err := os.ReadFile("/etc/myapp/shieldon.json")
cfg, err := setup.LoadConfig(data)
cfg.Database.Connection = conn
cfg, err = cfg.WithEnv(os.Getenv)
s, err := setup.Build(cfg)
```

計數器與面板的 Session 放在所有伺服器共用的 Redis 中（任何 `contracts.Cache` 皆可：Get、帶 TTL 的 Set、Delete），資料表放在 PostgreSQL：

```go
s, err := setup.Build(setup.Config{
	Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn},
	Counters: setup.StoreConfig{Driver: "cache", Cache: redisCache},
	Panel: setup.PanelConfig{
		SecretKey: os.Getenv("SHIELDON_PANEL_SECRET_KEY"),
		Sessions:  setup.StoreConfig{Driver: "cache", Cache: redisCache},
	},
})
```

完全不使用 SQL 驅動程式，只靠環境變數使用 `file` 驅動程式：`SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon`。

命令列工具讀取同一份設定（`--config <file.json>` 與環境變數）：`shieldon migrate` 建立資料表，`shieldon admin` 在設定所指定的位置管理面板帳號。它沒有連結任何 SQL 驅動程式，因此只能開啟 `memory` 與 `file` 驅動程式；若使用 SQL 資料庫，請在應用程式的一支小程式中執行 `setup.Command`，由這支程式連結驅動程式並提供連線：

```go
func main() { // myapp-shieldon migrate; myapp-shieldon admin create alice
	conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	// The configuration the app's server builds, the same variables
	// included (SHIELDON_DB_PREFIX names the same tables).
	cfg, err := setup.Config{Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn}}.WithEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	command := &setup.Command{Config: &cfg, Name: "myapp-shieldon", Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	os.Exit(command.Run(context.Background(), os.Args[1:]))
}
```

使用 `Config` 時，該命令本身不會讀取任何環境變數：請提供伺服器建立時所依據的設定。在終端機上（`os.Stdin`），會像 `shieldon admin` 一樣關閉回顯並要求輸入兩次密碼；若以管線輸入，則以第一行作為密碼。

## 管理面板（預覽版）

`panel` 套件提供 PHP 套件的管理面板：相同的 React 前端（已建置並編譯進套件中，因此完全不需要 Node），以及逐階段補齊的相同 API，內容如 [contracts/panel](../contracts/panel/README.md) 所述。此預覽版提供各頁面、登入（先輸入密碼，啟用雙因素驗證時再輸入 TOTP 驗證碼或復原碼，並套用合約規定的登入節流）、sudo 模式、「帳號」頁面（密碼、雙因素驗證設定與復原碼），以及唯讀的「儀表板」、「規則」、「日誌」、「稽核日誌」、「使用者」、「設定」、「系統」、「邊緣防火牆」（包含各供應商的封鎖清單、連線測試，以及邊緣網路的 IP 範圍）與「規則元件」頁面（管線、順序檢查、範例請求的試跑、掃描器探測及其測試工具）。從面板變更規則、設定、元件與帳號，以及其他頁面，將在後續階段推出。頁面上描述的是這個移植版，而不是 PHP 套件：包括它的設定與程式碼、它的 `SHIELDON_*` 環境變數與 `shieldon migrate`，15 種語言皆然（見 [PANEL.md](../PANEL.md) 的〈The frontend's own words〉）；MCP 伺服器與 REST API 尚未移植到這個版本，頁面上也會註明。

在第一個 Owner 建立之前，登入頁面仍會顯示 PHP 套件的指令（`php artisan shieldon:admin create`），這段文字是前端自己寫的；這個移植版對應的指令是 `shieldon admin create`，見下文。

面板有自己的帳號，可存放在檔案中（`panel.FileAccountStore`）、應用程式的 SQL 資料庫中（`panel.SQLAccountStore`，即 `shieldon_panel_users` 資料表），或任何 `panel.AccountStore`。請用命令列建立第一個 Owner，絕不要從網頁建立：

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --config /etc/myapp/shieldon.json # where the configuration keeps them
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

（`shieldon admin password alice` 設定新密碼，`reset-2fa` 關閉雙因素驗證，`list` 列出所有帳號；帳號位於設定所指定之處（見「選擇儲存方式」），或位於 `--accounts` 指定的檔案，預設為 `$SHIELDON_PANEL_ACCOUNTS`。）`setup.Build` 回傳值的 `Panel` 方法會在設定好的儲存區之上建立面板；手動建立的方式如下：

```go
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/terrylinooo/shieldon.go/panel"
)

func main() {
	p, err := panel.New(panel.Options{
		SecretKey:    []byte(os.Getenv("SHIELDON_PANEL_KEY")), // 32 random bytes or more
		Accounts:     panel.NewFileAccountStore("/var/lib/myapp/panel-accounts.json"),
		CookieSecure: true, // served over HTTPS
	})
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(p.Path()+"/", p) // /shieldon/...
	mux.Handle(p.Path(), p)     // /shieldon
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

各頁面從 `panel.Options.Firewall` 讀取防火牆的資料：請傳入中介軟體所用的同一組 `Rules`、`Logs`、`Settings` 與 `EdgeState`，以及防火牆所執行階段的 `Catalog`，面板才會顯示防火牆實際的行為，面板上的順序與開關也才會生效。`setup.Build` 的 `PanelOptions` 會依照設定填入這四個儲存區、`Catalog`（`Shieldon.Catalog`，也就是 `Shieldon.Firewall` 所執行的那一個）與 `Environment`（只填應用程式留空的欄位；應用程式自己的 `Environment.Checks` 會在設定的檢查之後執行）。`TrustedEdge` 與邊緣網路的 IP 範圍來自訪客工廠（`trusted_proxies`、`Shieldon.Visitors`），`TrustedBots` 則來自 catalog 所執行的受信任爬蟲階段。其餘項目只有應用程式自己知道，須由應用程式設定：`Disabled`、`LogsDisabled`、`CaptchaDrivers`、`EdgeHTTP`：

```go
cfg.TrustedProxies.Preset = enums.TrustedEdgeCloudflare // or SHIELDON_TRUSTED_PROXY_PRESET
s, err := setup.Build(cfg) // cfg.Firewall.Stages: the stages, see "The stages the firewall runs"
shield, err := middleware.New(s.Firewall(), middleware.Options{Visitors: s.Visitors})
admin, err := s.Panel() // the same visitor factory: the Edge firewalls page shows its preset

// The edge sync: soon after each ban while edge.sync_on_change is on
// (give events to the actions and the firewall), and from the app's
// scheduled job.
onChange := admin.EdgeSyncOnChange(0) // panel.DefaultEdgeSyncDelay
events := dispatch.New(dispatch.On(onChange.Handle))
onChange.Events = events
results, err := admin.SyncEdge(ctx, events)
```

「系統」頁面以 Go 的角度描述安裝環境：Go 版本與平台、`SHIELDON_*` 環境變數、各類資料存放的位置，以及健康檢查（資料庫是否回應、各儲存區能否讀取、已儲存的憑證能否開啟、管線的順序、邊緣防火牆、是否有 Owner 能夠登入）。稽核日誌會記錄每一次登入與帳號變更，存放在記憶體中（最新的 10000 筆）或 `shieldon_panel_audit` 資料表中（`panel.SQLAuditStore`，適用於可從網際網路存取的面板）；`Prune(ctx, before)` 會刪除較舊的紀錄。

若位於代理伺服器或負載平衡器後方，請把中介軟體的訪客工廠交給面板（`Options.Visitors`），登入節流與「上次登入」才看得到用戶端的真實位址。若有多台伺服器，請把帳號與 Session 放在每台伺服器都看得到的地方，也就是應用程式的資料庫，並共用計數器（`Options.Counters`）：

```go
d, err := sqlstore.NewDatabase(db, enums.DialectMySQL, sqlstore.DefaultPrefix) // db: your *sql.DB and driver
err = panel.SQLSchema(d).Create(ctx) // shieldon_panel_users, _sessions, _files, _audit
p, err := panel.New(panel.Options{
	SecretKey:       key, // the same on every server
	Accounts:        panel.NewSQLAccountStore(d),
	Sessions:        panel.NewSQLSessionStore(d, nil), // or panel.NewCacheSessionStore over a shared cache
	TwoFactorPolicy: panel.NewSQLTwoFactorPolicy(d),
	Audit:           panel.NewSQLAuditStore(d),
})
```

`shieldon admin` 可開啟 `file` 與 `memory` 驅動程式以及帳號檔案；若帳號存放在 SQL 中，請從連結了您的驅動程式的程式中執行 `setup.Command`（見上文），或執行建立在 `SQLAccountStore` 之上的 `panel.AdminCommand`。[PANEL.md](../PANEL.md) 說明前端如何從 PHP 儲存庫複製、建置與檢查，與 PHP 版有哪些差異，以及如何重播合約的測試案例與螢幕截圖。

## 文件

[文件索引](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/)介紹了每一份指南。API 參考文件請見 [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go)。

- **入門**：[安裝](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/installation.html)、[運作原理](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/how-it-works.html)、[設定](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/configuration.html)、[中介軟體](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/middleware.html)、[框架](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/frameworks.html)。
- **防護**：[規則元件](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/rule-components.html)、[誘捕陷阱](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/honeypot.html)、[掃描器探測](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/scanner-probes.html)、[封鎖針對其他網站的請求](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/cross-site-bans.html)、[JavaScript Cookie](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/javascript-cookie.html)、[驗證碼驅動程式](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/captcha.html)。
- **維運**：[警報](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/alerts.html)、[邊緣防火牆](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/edge-firewalls.html)、[儲存機制](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/storage.html)、[在多台伺服器上執行](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/several-servers.html)、[已知限制](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/known-limitations.html)。
- **中介軟體以外**：[擴充功能](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/extending.html)、[不使用中介軟體](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/without-middleware.html)。
- **移植說明**：[PORTING.md](../PORTING.md) 列出每個 PHP 檔案所對應的 Go 檔案，並記載所有刻意與 PHP 版本不同之處；[PANEL.md](../PANEL.md) 則針對管理面板做同樣的說明。

## 其他語言版本

- **PHP**：[Shieldon](https://github.com/terrylinooo/shieldon)，即原始版本，提供 Laravel 整合與管理面板（[文件](https://terrylinooo.github.io/shieldon/)）。
- **JavaScript**：[shieldon.js](https://github.com/terrylinooo/shieldon.js)。
- **Python**：[shieldon.py](https://github.com/terrylinooo/shieldon.py)。

## 開發

```sh
scripts/check.sh
```

上述指令會執行所有檢查關卡，包括 gofmt、go vet、staticcheck、架構測試、搭配 `-race` 的測試套件，以及 100.0% 陳述式覆蓋率檢查。任何變更都必須全數通過才能合併。工具鏈版本固定記載於 `mise.toml`。[CHANGELOG.md](../CHANGELOG.md) 列出各版本的變更內容。

## 作者

由 **Terry Lin** 開發 — [terryl.in](https://terryl.in) · [Blog (繁體中文)](https://terryl.in/zh-tw/blog) · [X (@terrylinooo)](https://x.com/terrylinooo) · [PCDIY](https://pcdiy.com/zh-tw/)

## 授權條款

MIT
