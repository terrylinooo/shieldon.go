# 安裝 {#installation}

[所有文件](README.md)

本頁說明如何在 Go 應用程式中安裝 Shieldon：包括系統需求、模組、資料表、包覆路由器的中介軟體、位於 CDN 或負載平衡器後方時的用戶端位址、排程清理、確認運作是否正常的快速檢查，以及更新後需要進行的步驟。

## 系統需求 {#requirements}

- Go 1.24 或更新版本。
- 不需要任何第三方模組：Shieldon 僅相依於標準函式庫。
- 一個用於存放規則（封鎖與允許）、計數器與日誌的資料庫：MySQL（或 MariaDB）、PostgreSQL 或 SQLite，透過 `database/sql` 與您自行匯入的驅動程式連線，例如 `modernc.org/sqlite`、`github.com/go-sql-driver/mysql` 或 `github.com/jackc/pgx/v5/stdlib`。若只有單一行程，也可以改為將所有資料保存在記憶體內（[儲存機制](storage.md#in-memory)）。
- 若部署於多台伺服器，則需要所有伺服器共用的儲存區；詳見[在多台伺服器上執行](several-servers.md)。

## 安裝模組 {#install-the-module}

```sh
go get github.com/terrylinooo/shieldon.go
```

匯入路徑為 `github.com/terrylinooo/shieldon.go`，其根套件名稱為 `shieldon`。API 參考文件位於 [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go)。

## 建立資料表 {#create-the-tables}

`sqlstore.NewSchema(db).Create(ctx)` 會以您傳給 `sqlstore.NewDatabase` 的資料表前綴建立資料表。請在安裝時執行，並在每次更新後再執行一次：它只會補上缺少的部分，其餘一概不動。這些資料表與 PHP 專案的資料表完全相同，名稱與欄位皆一致，因此 PHP 服務與 Go 服務可以共用。若您使用自己的遷移工具，`Schema.Statements()` 會回傳對應的 SQL。

## 保護您的路由 {#protect-your-routes}

請在程式啟動時一次建立好儲存區、階段與防火牆，並以中介軟體包覆整個路由器：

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

- 檢測管線會依照您提供的順序執行各階段：先執行規則，再執行過濾器。[運作原理](how-it-works.md#the-inspection-pipeline)依 PHP 專案的預設順序列出了每個階段，[設定](configuration.md)則說明了各階段的選項。
- 此範例將 `127.0.0.1` 加入 IP 允許清單，因此從本機發出的請求不會再受到後續檢測。若要在本機測試各項限制，請將它移除。
- 請包覆整個路由器，而非個別路由：[掃描器探測](scanner-probes.md)與[誘捕陷阱](honeypot.md)需要攔截那些沒有任何路由處理的路徑請求。[框架](frameworks.md)頁面示範了 Chi、Gorilla、Echo、Gin 與 Fiber 的用法。
- 防火牆採取安全失敗（fail-closed）：當儲存區無法使用時，訪客會收到 503（[中介軟體](middleware.md#when-the-firewall-cannot-decide)）。

## 位於 CDN 或負載平衡器後方 {#behind-a-cdn-or-a-load-balancer}

預設情況下，用戶端位址取自 `r.RemoteAddr`。若位於代理伺服器後方，每筆請求看起來都來自代理伺服器，因此每一次封鎖都會落在代理伺服器上，也就等於封鎖了所有人。在代理伺服器後方正式上線之前，請傳入以 `httpx.NewVisitorFactory`（您自己的代理伺服器）或 `httpx.ForEdge`（Cloudflare、AWS、Google、Azure）建立的 `Options.Visitors`：

```go
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
if err != nil {
	log.Fatal(err)
}
shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

[中介軟體](middleware.md#behind-a-cdn-or-a-load-balancer)頁面列出了每種邊緣服務及其讀取的標頭。

## 排程清理 {#schedule-the-clean-up}

過期的封鎖、舊日誌與過期的計數器絕不會在處理請求時移除。請在一台伺服器上以排程工作執行清理，例如每天一次：

```go
retention := 30 // days of logs to keep; nil keeps them all
if _, err := actions.NewPruneExpired(ruleStore, logStore, clk, nil).Prune(ctx, &retention); err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
```

`logStore` 即為 `sqlstore.NewLogRepository(db)`；詳見[儲存機制](storage.md#scheduled-clean-up)。

## 檢查設定 {#check-the-setup}

將 `127.0.0.1` 從允許清單中移除，並在 `SHIELDON_CAPTCHA_SECRET` 中設定一組密鑰後啟動程式，接著在一秒內送出六筆請求：

```sh
for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/; done
```

前五筆請求會回應 `200`；第六筆會收到 `403` 與驗證碼頁面，且接下來一小時內的每筆請求也都一樣，直到在瀏覽器中通過驗證碼為止。該位址會以暫時封鎖的形式記錄在規則資料表中。

## 更新 Shieldon 之後 {#after-updating-shieldon}

請先閱讀該版本的 [CHANGELOG.md](../../../CHANGELOG.md)，再重新執行 `sqlstore.NewSchema(db).Create(ctx)`（它會補上新版本所需的部分）。所有伺服器都必須執行相同的版本，因為它們共用資料表與計數器。

## 延伸閱讀 {#see-also}

- [運作原理](how-it-works.md)：階段、判定與封鎖。
- [中介軟體](middleware.md)：選項、Session 與頁面。
- [設定](configuration.md)：各階段的選項與執行時設定。
