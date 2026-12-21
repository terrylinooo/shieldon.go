<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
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

若位於 CDN 或負載平衡器後方，請傳入以 `httpx.NewVisitorFactory`（指定您的代理伺服器）或 `httpx.ForEdge`（Cloudflare、AWS、Google、Azure）建立的 `Options.Visitors`。否則每位訪客看起來都會是代理伺服器的位址，最後連代理伺服器本身都會遭到封鎖。詳見[安裝](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/installation.html#behind-a-cdn-or-a-load-balancer)。請透過排程工作定期清理已到期的封鎖與計數器，詳見[儲存機制](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/storage.html#scheduled-clean-up)。

## 文件

[文件索引](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/)介紹了每一份指南。API 參考文件請見 [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go)。

- **入門**：[安裝](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/installation.html)、[運作原理](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/how-it-works.html)、[設定](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/configuration.html)、[中介軟體](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/middleware.html)、[框架](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/frameworks.html)。
- **防護**：[規則元件](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/rule-components.html)、[誘捕陷阱](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/honeypot.html)、[掃描器探測](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/scanner-probes.html)、[封鎖針對其他網站的請求](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/cross-site-bans.html)、[JavaScript Cookie](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/javascript-cookie.html)、[驗證碼驅動程式](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/captcha.html)。
- **維運**：[警報](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/alerts.html)、[邊緣防火牆](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/edge-firewalls.html)、[儲存機制](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/storage.html)、[在多台伺服器上執行](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/several-servers.html)、[已知限制](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/known-limitations.html)。
- **中介軟體以外**：[擴充功能](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/extending.html)、[不使用中介軟體](https://terrylinooo.github.io/shieldon.go/zh-tw/guide/without-middleware.html)。
- **移植說明**：[PORTING.md](../PORTING.md) 列出每個 PHP 檔案所對應的 Go 檔案，並記載所有刻意與 PHP 版本不同之處。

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
