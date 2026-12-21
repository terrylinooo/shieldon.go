# 安装 {#installation}

[全部文档](README.md)

本页介绍如何在 Go 应用中安装 Shieldon，内容包括：环境要求、模块安装、数据表创建、为路由器包裹中间件、部署在 CDN 或负载均衡器之后时如何获取客户端地址、定时清理、快速验证安装是否生效，以及升级后需要执行的操作。

## 环境要求 {#requirements}

- Go 1.24 或更高版本。
- 无需任何第三方模块：Shieldon 仅依赖标准库。
- 一个用于存放规则（封禁与允许记录）、计数器和日志的数据库：MySQL（或 MariaDB）、PostgreSQL 或 SQLite，通过 `database/sql` 及你自行导入的驱动访问，例如 `modernc.org/sqlite`、`github.com/go-sql-driver/mysql` 或 `github.com/jackc/pgx/v5/stdlib`。单进程部署也可以将所有数据保存在内存中（[存储](storage.md#in-memory)）。
- 多台服务器部署时，需要使用所有服务器共享的存储；请参阅[多服务器部署](several-servers.md)。

## 安装模块 {#install-the-module}

```sh
go get github.com/terrylinooo/shieldon.go
```

导入路径为 `github.com/terrylinooo/shieldon.go`，其根包名为 `shieldon`。API 参考文档位于 [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go)。

## 创建数据表 {#create-the-tables}

`sqlstore.NewSchema(db).Create(ctx)` 会按照你传给 `sqlstore.NewDatabase` 的表前缀创建数据表。请在安装时运行它，并在每次升级后再次运行：它只会补充缺失的部分，其余内容保持不变。这些数据表与 PHP 版项目完全相同，表名和列名一致，因此 PHP 服务与 Go 服务可以共用。如果你使用自己的迁移工具，可通过 `Schema.Statements()` 获取对应的 SQL 语句。

## 保护你的路由 {#protect-your-routes}

在程序启动时一次性构建好存储、各阶段和防火墙，然后用中间件包裹整个路由器：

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

- 检查管道会按照你传入的顺序执行各阶段：先规则，后过滤器。[工作原理](how-it-works.md#the-inspection-pipeline)按 PHP 版项目的默认顺序列出了所有阶段，[配置](configuration.md)则介绍了每个阶段的选项。
- 此示例将 `127.0.0.1` 加入了 IP 允许列表，因此从本机发出的请求永远不会被进一步检查。如需在本地测试各项限制，请将其移除。
- 请包裹整个路由器，而不是单个路由：[扫描器探测](scanner-probes.md)和[蜜罐](honeypot.md)需要捕获那些没有任何路由处理的路径请求。[框架集成](frameworks.md)介绍了 Chi、Gorilla、Echo、Gin 和 Fiber 的用法。
- 防火墙采用故障关闭（fail-closed）策略：当某个存储不可用时，访客会收到 503（[中间件](middleware.md#when-the-firewall-cannot-decide)）。

## 部署在 CDN 或负载均衡器之后 {#behind-a-cdn-or-a-load-balancer}

默认情况下，客户端地址取自 `r.RemoteAddr`。在代理之后，所有请求看起来都来自代理，于是每次封禁都会落在代理身上，进而波及所有用户。因此在代理之后正式上线前，请传入 `Options.Visitors`，并使用 `httpx.NewVisitorFactory`（自建代理）或 `httpx.ForEdge`（Cloudflare、AWS、Google、Azure）来构建它：

```go
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
if err != nil {
	log.Fatal(err)
}
shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

[中间件](middleware.md#behind-a-cdn-or-a-load-balancer)列出了各边缘服务商及其读取的请求头。

## 设置定时清理 {#schedule-the-clean-up}

过期的封禁、旧日志和过期的计数器都不会在处理请求时删除。请在某一台服务器上通过定时任务执行清理，例如每天一次：

```go
retention := 30 // days of logs to keep; nil keeps them all
if _, err := actions.NewPruneExpired(ruleStore, logStore, clk, nil).Prune(ctx, &retention); err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
```

`logStore` 即 `sqlstore.NewLogRepository(db)`；请参阅[存储](storage.md#scheduled-clean-up)。

## 验证安装 {#check-the-setup}

启动程序时，不要将 `127.0.0.1` 加入允许列表，并在 `SHIELDON_CAPTCHA_SECRET` 中设置一个密钥，然后在一秒内发送六个请求：

```sh
for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/; done
```

前五个请求返回 `200`；第六个请求会收到 `403` 和验证码页面，此后一小时内的每个请求也都是如此，直到在浏览器中完成验证码为止。该地址会以临时封禁的形式记录在规则表中。

## 升级 Shieldon 之后 {#after-updating-shieldon}

先阅读 [CHANGELOG.md](../../../CHANGELOG.md) 中该版本的说明，然后再次运行 `sqlstore.NewSchema(db).Create(ctx)`（它会补充新版本所需的内容）。所有服务器必须运行相同的版本，因为它们共享数据表和计数器。

## 延伸阅读 {#see-also}

- [工作原理](how-it-works.md)：阶段、裁决与封禁机制。
- [中间件](middleware.md)：中间件选项、会话与提示页面。
- [配置](configuration.md)：各阶段的选项与运行时设置。
