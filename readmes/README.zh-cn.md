<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://pkg.go.dev/github.com/terrylinooo/shieldon.go"><img src="https://pkg.go.dev/badge/github.com/terrylinooo/shieldon.go.svg" alt="Go Reference"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/terrylinooo/shieldon.go" alt="Go Version"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License"></a>
</p>

<p>
  <a href="../README.md">English</a> ·
  <a href="README.zh-tw.md">繁體中文</a> ·
  <strong>简体中文</strong> ·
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

一款面向 Go 的 Web 应用防火墙（WAF）：基于 `net/http` 的中间件，除标准库外零依赖。

Shieldon 会在你的处理器之前检查每一个请求。它会拒绝你不希望放行的地址和爬虫，通过 DNS 验证搜索引擎爬虫，统计每个客户端的访问速度和行为异常程度，并向疑似脚本的客户端展示验证码。完成验证的访客可以继续浏览；持续高频请求的脚本则可能被永久封禁，永久封禁还可以推送到你的边缘防火墙。

本模块是 [Shieldon](https://github.com/terrylinooo/shieldon) 3.x Core 的 Go 移植版。Core 是 PHP 版项目中与框架无关的部分。两者的检测规则、默认值、阈值以及数据库表完全相同，因此 PHP 服务和 Go 服务可以共用这些表。该中间件可直接用于 `net/http`、Chi 和 Gorilla，也可通过各自的适配器用于 Gin、Echo 和 Fiber。

## 防御方式

![Shieldon 的防御层：请求首先经过边缘封禁列表（Cloudflare、AWS WAF、Google Cloud Armor、Azure WAF），已封禁的客户端在此被丢弃；随后进入 Go 应用中的防火墙中间件与检查管道，返回 allow、deny 403、challenge 验证码或 queue 503；带过期时间的封禁保留在应用层，而永久封禁（来自升级封禁，默认关闭）与手动封禁会被推送至边缘节点。](../docs/images/layers.svg)

每个请求都会经过应用内由多个阶段组成的检查管道。规则根据请求本身的特征做出判断，过滤器则根据客户端的行为做出判断。可疑客户端会收到验证码并被临时封禁；仍不停止的客户端可能被永久封禁。永久封禁会被推送到你的边缘防火墙，使该客户端在到达服务器之前就被丢弃。请参阅[工作原理](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/how-it-works.html)。

## 功能特性

- **[规则](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/how-it-works.html#rules)**：IP 允许列表与拒绝列表、已存储的封禁、User-Agent、请求头以及反向 DNS。
- **[可信爬虫](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/how-it-works.html#rules)**：通过 DNS 验证 Google、Bing 等搜索引擎爬虫，冒充者会被拒绝。
- **[行为过滤器](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/how-it-works.html#filters)**：请求频率、JavaScript Cookie、Referer、单个客户端的会话数以及在线访客数。
- **[验证码](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/captcha.html)**：图片验证码、工作量证明（PoW）或滑块拼图，均无需依赖第三方服务；也可使用 reCAPTCHA 和 Turnstile。
- **[蜜罐](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/honeypot.html)**：在你的 JavaScript 中隐藏诱饵 URL，请求这些 URL 的扫描器会被封禁。
- **[扫描器探测](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/scanner-probes.html)**：拒绝 `/.env`、`/wp-login.php` 等扫描器常试探的路径，并封禁反复试探的扫描器。
- **[规则组件](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/rule-components.html)**：在运行时调整各阶段的顺序并开启或关闭阶段，附带顺序检查，还可无需编写代码即可创建规则。
- **[边缘防火墙](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/edge-firewalls.html)**：将永久封禁推送至 Cloudflare、AWS WAF、Google Cloud Armor 或 Azure WAF，无需任何云服务 SDK。
- **[告警](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/alerts.html)**：支持 Slack、Discord 和 Telegram，具备防洪泛机制，并在响应发出后再发送。
- **[运行时设置与运行时操作](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/configuration.html)**：在站点运行期间封禁、允许或解封地址，修改限制，以及调整各阶段的顺序。
- **[存储](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/storage.html)**：通过 `database/sql` 使用 MySQL、PostgreSQL 或 SQLite，计数器可使用任意缓存；单进程场景下也可存放在内存中。[多台服务器](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/several-servers.html)可以共享这些存储。
- **[框架](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/frameworks.html)**：`net/http`、Chi、Gorilla、Echo、Gin 和 Fiber。

## 环境要求

- Go 1.24 或更高版本。
- 不依赖任何第三方模块。SQL 存储需要你自行导入一个 `database/sql` 驱动（例如 `modernc.org/sqlite`、`github.com/go-sql-driver/mysql` 或 `github.com/jackc/pgx/v5/stdlib`）。

详细信息请参阅[安装](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/installation.html#requirements)。

## 快速开始

安装模块：

```sh
go get github.com/terrylinooo/shieldon.go
```

在启动时一次性构建各个阶段和防火墙，然后用中间件包裹整个路由器：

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

如果部署在 CDN 或负载均衡器之后，请传入 `Options.Visitors`，可以用 `httpx.NewVisitorFactory` 构建（指定你自己的代理），也可以用 `httpx.ForEdge` 构建（适用于 Cloudflare、AWS、Google、Azure）。否则所有访客看起来都来自代理的地址，代理本身反而会被封禁。请参阅[安装](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/installation.html#behind-a-cdn-or-a-load-balancer)。另外，请通过定时任务清理已过期的封禁和计数器，请参阅[存储](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/storage.html#scheduled-clean-up)。

## 文档

[文档索引](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/)介绍了每一篇指南。API 参考文档位于 [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go)。

- **入门**：[安装](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/installation.html)、[工作原理](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/how-it-works.html)、[配置](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/configuration.html)、[中间件](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/middleware.html)、[框架](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/frameworks.html)。
- **防护**：[规则组件](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/rule-components.html)、[蜜罐](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/honeypot.html)、[扫描器探测](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/scanner-probes.html)、[封禁针对其他站点的请求](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/cross-site-bans.html)、[JavaScript Cookie](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/javascript-cookie.html)、[验证码驱动](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/captcha.html)。
- **运维**：[告警](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/alerts.html)、[边缘防火墙](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/edge-firewalls.html)、[存储](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/storage.html)、[在多台服务器上运行](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/several-servers.html)、[已知限制](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/known-limitations.html)。
- **中间件之外**：[扩展开发](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/extending.html)、[不使用中间件](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/without-middleware.html)。
- **移植说明**：[PORTING.md](../PORTING.md) 列出了每个 PHP 文件对应的 Go 文件，以及与 PHP 版的所有有意差异。

## 其他语言版本

- **PHP**：[Shieldon](https://github.com/terrylinooo/shieldon)，即原版项目，提供 Laravel 集成和管理面板（[文档](https://terrylinooo.github.io/shieldon/)）。
- **JavaScript**：[shieldon.js](https://github.com/terrylinooo/shieldon.js)。
- **Python**：[shieldon.py](https://github.com/terrylinooo/shieldon.py)。

## 开发

```sh
scripts/check.sh
```

以上命令会运行全部检查：gofmt、go vet、staticcheck、架构测试、带 `-race` 的测试套件，以及 100.0% 语句覆盖率检查。任何改动在合入之前都必须通过这些检查。工具链版本固定在 `mise.toml` 中。[CHANGELOG.md](../CHANGELOG.md) 列出了每个版本的变更。

## 作者

由 **Terry Lin** 创建 — [terryl.in](https://terryl.in) · [Blog (简体中文)](https://terryl.in/zh-cn/blog) · [X (@terrylinooo)](https://x.com/terrylinooo) · [PCDIY](https://pcdiy.com)

## 许可证

MIT
