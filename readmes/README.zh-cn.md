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

如果部署在 CDN 或负载均衡器之后，请传入 `Options.Visitors`，可以用 `httpx.NewVisitorFactory` 构建（指定你自己的代理），也可以用 `httpx.ForEdge` 构建（适用于 Cloudflare、AWS、Google、Azure）；使用 `setup` 时，也可以传入由 `trusted_proxies` 构建的 `Shieldon.Visitors`。否则所有访客看起来都来自代理的地址，代理本身反而会被封禁。请参阅[安装](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/installation.html#behind-a-cdn-or-a-load-balancer)。另外，请通过定时任务清理已过期的封禁和计数器，请参阅[存储](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/storage.html#scheduled-clean-up)。

## 选择存储方式

“快速开始”逐个创建每个存储并手动连接，遇到特殊需求时仍然可以这样做。`setup` 包则改为从一份配置创建同样的对象，就像 PHP 包的 `config/shieldon.php`（`database.connection`、`counters.cache_store`）那样：数据表放在哪里、计数器放在哪里，以及管理面板的会话保存在哪里。

| 键 | 取值 | 存放的内容 |
| --- | --- | --- |
| `database.driver` | `memory`、`sqlite`、`mysql`、`pgsql`、`file` | 防火墙的规则、日志、设置和边缘状态，以及面板的账号和双因素认证策略 |
| `database.path` | 一个目录 | `file` 驱动的文件 |
| `database.connection` | 应用的 `*sql.DB`（仅限代码） | `sqlite`、`mysql` 和 `pgsql` 必填：本模块不附带任何 SQL 驱动，因此由应用用自己导入的驱动打开数据库 |
| `database.prefix` | 默认为 `shieldon_` | SQL 表的前缀 |
| `counters.driver` | `database`（默认）、`cache`、`memory` | 过滤器、验证码和面板登录的计数器；`cache` 需要配合 `counters.cache`，即一个 `contracts.Cache`（仅限代码） |
| `panel.sessions.driver` | `database`（默认）、`cache`、`memory` | 面板的会话；`cache` 需要配合 `panel.sessions.cache` |
| `panel.*` | `path`、`secret_key`、`session_minutes`、`secure_cookie`、`cookie_name`、`app_name`、`locale` | 面板的选项 |

`memory` 把所有数据都保存在进程内，只适合测试和演示：一旦重启，所有封禁、日志和账号都会丢失（使用它时，计数器和会话也默认使用 `memory`）。`file` 不需要任何驱动：面板的账号和双因素认证策略以 JSON 文件保存在该目录中，计数器和会话则保存在其中的文件缓存里；防火墙的规则、日志、设置和边缘状态没有文件存储，会留在内存中，因此如果封禁必须在重启后保留，请为它们准备 SQL 数据库。

不同部署方式适合的驱动：

| 部署方式 | `database.driver` | 计数器和会话 |
| --- | --- | --- |
| 测试、演示 | `memory` | `memory`（使用它时的默认值） |
| 单台服务器 | `file`（封禁和日志保存在内存中）或 `sqlite` | `database`（默认） |
| 负载均衡器后面的多台服务器 | 每台服务器都能访问的 `mysql` 或 `pgsql` | `database`，或基于所有服务器共享的 Redis 的 `cache` |

`file` 和 `sqlite` 只属于单台主机：如果有多台服务器，每台都会各自保留一份封禁、日志、设置、计数器和会话（使用 `file` 时连账号也是各自一份）。[在多台服务器上运行](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/several-servers.html)说明了还有哪些内容必须共享。

配置可以来自 JSON（`setup.LoadConfig`，键名采用 snake_case）、代码（`setup.Config`，这是传入连接或缓存的唯一方式），或环境变量：`SHIELDON_DB_DRIVER`、`SHIELDON_DB_PATH`、`SHIELDON_DB_PREFIX`、`SHIELDON_COUNTERS_DRIVER`、`SHIELDON_PANEL_SESSIONS_DRIVER`、`SHIELDON_PANEL_PATH`、`SHIELDON_PANEL_SECRET_KEY` 和 `SHIELDON_PANEL_SESSION_MINUTES`。配置中明确设置的键优先于对应的环境变量，环境变量又优先于默认值（`cfg.WithEnv(os.Getenv)`）：代码写了什么就是什么，其余的交给部署环境决定。`setup.Build` 会检查配置并指出出错的键（`database.connection is required for driver mysql: ...`），然后返回各个存储，以及基于它们构建的 Firewall 和面板；没有任何全局状态。`Migrate` 会创建它们需要的全部数据表（包括面板的表），可以在每次部署时运行。`database.prefix` 只用于命名 SQL 表，因此与 `memory` 和 `file` 一起使用时会被拒绝；空的 `SHIELDON_DB_PREFIX` 视为未设置，所以如果完全不要前缀，请在 JSON（`"prefix": ""`）或代码中指定。`panel.session_minutes` 为 0（或未设置）时使用默认值 30。

用应用的驱动打开一个 SQLite 文件：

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

### 防火墙运行的阶段

`Shieldon.Firewall()` 运行 `Config.Firewall.Stages`（仅限代码）中的阶段，就像 PHP 包运行 `shieldon.stages` 一样：按其顺序运行并处于开启状态；其他内置阶段也都会列出，但处于关闭状态，在面板中创建的组件同样处于关闭状态；面板“规则组件”页面保存的顺序和开关再叠加在这之上。不会预先构建任何东西：

- `pipeline.Builtin(pipeline.IDIP)` 及其他内置 ID 由 Shieldon 根据当前生效的设置（`rules.ip.deny`、`filters.frequency.per_minute`……）和配置好的存储来构建，因此在面板中开启某个内置阶段后，应用无需编写任何代码它就能工作。stages 为 `nil` 时即为 `pipeline.DefaultStages()`，也就是 PHP 包的默认阶段：IP 规则、已存储的规则、可信爬虫、蜜罐、扫描器探测、User-Agent 和请求头规则，以及频率过滤器。
- `pipeline.Instance(stage)` 是应用自己构建的阶段；`pipeline.Lazy((*GeoRule)(nil), factory)` 则只在开启期间才由 `factory` 构建，在此之前用它的类型来描述。`Overrides`（按 ID 指定）让应用按自己的方式构建某个内置阶段。
- `Traps`（蜜罐的陷阱文件）、`Routes`、`ProbeGroups`、`TrustedBots`、`TrustedBotLimits`（可信爬虫每分钟的 DNS 查询次数，以及查询结果保留多久）、`HeaderDeny` 和 `Resolver`，是内置阶段在设置之外还需要的内容。

防火墙在每个请求时都会读取已存储的布局和设置（读取一次设置表；设置不做缓存），并且只有在某项设置或某个已开启的组件发生变化时，才重新构建已开启的阶段：在面板中切换开关，从下一个请求起就会在所有共享该数据库的进程中生效，无需重启；关闭的阶段永远不会被构建。每个请求的开销是这一次读取、一次对已开启组件的读取（如果有的话），以及把设置的 SHA-256 作为版本戳；遇到当前阶段的请求不需要获取任何锁，遇到新版本的请求则会等待该版本唯一的一次构建（应用的 factory 如果很慢，运行期间会让这些请求一直等待）。“规则组件”页面的试运行会像防火墙一样构建它所尝试的阶段，因此每次试运行都会调用 `pipeline.Lazy` 的 factory：factory 不得对外部产生任何影响。

面板和防火墙共享它们的存储：如果传入了 `Config.Panel.Firewall` 的 `Rules`、`Logs`、`Settings` 和 `EdgeState`，它们会在所有地方替换配置中的存储（`Shieldon` 的字段、catalog、防火墙），而 `setup.Build` 会拒绝 `Panel.Firewall.Catalog` 或 `Panel.Firewall.Pipeline`（请把应用自己的阶段放到 `Config.Firewall.Stages` 中，已经构建好的阶段用 `pipeline.Instance`）。`panel.New` 同样通过其 `Firewall.Catalog` 的加载器读取设置，并拒绝与 catalog 不一致的 `Firewall.Settings`、`Firewall.Rules`、`Firewall.Defaults` 或 `Firewall.Schema`。（本预览版的“规则组件”页面可以展示、检查和试运行布局；保存功能会随面板的修改功能一起推出，在此之前，`actions.ArrangePipeline` 会按该页面将来的方式保存布局。）在面板中创建的组件目前保存在内存中（`Config.Firewall.Components`，任意 `components.Repository`）：所有服务器共享的存储会随面板的组件编辑器一起推出。

手动构建的管道（`inspection.NewInspectionPipeline`，即“快速开始”中的做法）仍会按构建时的样子运行（配合 `shieldon.NewFirewall`，而不是 `Shieldon.Firewall`）：面板的顺序和开关影响不到它；当 `panel.New` 收到这样的管道时（`panel.Firewall.Pipeline`，不经过 `setup` 的 `PanelOptions`，后者会拒绝它），“系统”页面会注明这一点。catalog 的管道（`Shieldon.Pipeline()`）不属于这种情况：请把 catalog 交给面板（`panel.Firewall.Catalog`），`Shieldon.PanelOptions` 就是这样做的。

使用应用的连接连接 MySQL，其余配置放在 JSON 文件中（`{"database": {"driver": "mysql"}, "panel": {"secure_cookie": true}}`）：

```go
conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN")) // go-sql-driver/mysql
data, err := os.ReadFile("/etc/myapp/shieldon.json")
cfg, err := setup.LoadConfig(data)
cfg.Database.Connection = conn
cfg, err = cfg.WithEnv(os.Getenv)
s, err := setup.Build(cfg)
```

计数器和面板的会话放在所有服务器共享的 Redis 中（任意 `contracts.Cache` 均可：Get、带 TTL 的 Set、Delete），数据表放在 PostgreSQL 中：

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

完全不使用 SQL 驱动，只靠环境变量使用 `file` 驱动：`SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon`。

命令行工具读取同一份配置（`--config <file.json>` 和环境变量）：`shieldon migrate` 创建数据表，`shieldon admin` 在配置指定的位置管理面板账号。它没有链接任何 SQL 驱动，因此只能打开 `memory` 和 `file` 驱动；如果使用 SQL 数据库，请在应用的一个小程序中运行 `setup.Command`，由这个程序链接驱动并传入连接：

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

使用 `Config` 时，该命令本身不会读取任何环境变量：请传入服务器构建时所用的配置。在终端上（`os.Stdin`），会像 `shieldon admin` 一样关闭回显并要求输入两次密码；如果通过管道输入，则取第一行作为密码。

## 管理面板（预览版）

`panel` 包提供 PHP 包的管理面板：相同的 React 前端（已构建并编译进包中，因此完全不需要 Node），以及逐阶段补齐的相同 API，具体见 [contracts/panel](../contracts/panel/README.md) 的描述。本预览版提供各个页面、登录（先输入密码，开启双因素认证时再输入 TOTP 验证码或恢复码，并应用契约规定的登录限流）、sudo 模式、“账号”页面（密码、双因素认证设置和恢复码），以及只读的“仪表盘”“规则”“日志”“审计日志”“用户”“设置”“系统”“边缘防火墙”（包含各服务商的封禁列表、连接测试，以及边缘网络的 IP 范围）和“规则组件”页面（管道、顺序检查、示例请求的试运行、扫描器探测及其测试工具）。在面板中修改规则、设置、组件和账号，以及其他页面，将在后续阶段推出。页面讲的是这个移植版，而不是 PHP 包：包括它的配置和代码、它的 `SHIELDON_*` 环境变量和 `shieldon migrate`，15 种语言都是如此（见 [PANEL.md](../PANEL.md) 中的 “The frontend's own words”）；MCP 服务器和 REST API 尚未移植到这个版本，页面上也会说明。

在第一个 Owner 创建之前，登录页面仍会显示 PHP 包的命令（`php artisan shieldon:admin create`），这段文字是前端自己写的；这个移植版对应的命令是 `shieldon admin create`，见下文。

面板有自己的账号，可以保存在文件中（`panel.FileAccountStore`）、应用的 SQL 数据库中（`panel.SQLAccountStore`，即 `shieldon_panel_users` 表），或任意 `panel.AccountStore` 中。请用命令行创建第一个 Owner，绝不要通过网页创建：

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --config /etc/myapp/shieldon.json # where the configuration keeps them
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

（`shieldon admin password alice` 设置新密码，`reset-2fa` 关闭双因素认证，`list` 列出所有账号；账号位于配置指定的位置（见“选择存储方式”），或位于 `--accounts` 指定的文件中，默认为 `$SHIELDON_PANEL_ACCOUNTS`。）`setup.Build` 返回值的 `Panel` 方法会基于配置好的存储构建面板；手动构建的方式如下：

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

各页面从 `panel.Options.Firewall` 读取防火墙的数据：请传入中间件所用的同一组 `Rules`、`Logs`、`Settings` 和 `EdgeState`，以及防火墙所运行阶段的 `Catalog`，这样面板才会显示防火墙实际的行为，面板上的顺序和开关也才会生效。`setup.Build` 的 `PanelOptions` 会根据配置填入这四个存储、`Catalog`（`Shieldon.Catalog`，也就是 `Shieldon.Firewall` 运行的那一个）和 `Environment`（只填应用留空的字段；应用自己的 `Environment.Checks` 在配置的检查之后运行）。`TrustedEdge` 和边缘网络的 IP 范围来自访客工厂（`trusted_proxies`、`Shieldon.Visitors`），`TrustedBots` 则来自 catalog 所运行的可信爬虫阶段。其余项只有应用自己清楚，需要由应用设置：`Disabled`、`LogsDisabled`、`CaptchaDrivers`、`EdgeHTTP`：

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

“系统”页面用 Go 的视角描述安装环境：Go 版本和平台、`SHIELDON_*` 环境变量、各类数据的存放位置，以及健康检查（数据库是否响应、各存储能否读取、已存储的凭据能否打开、管道的顺序、边缘防火墙、是否有 Owner 能够登录）。审计日志会记录每一次登录和账号变更，保存在内存中（最新的 10000 条）或 `shieldon_panel_audit` 表中（`panel.SQLAuditStore`，适用于可从互联网访问的面板）；`Prune(ctx, before)` 会删除较早的记录。

如果部署在代理或负载均衡器之后，请把中间件的访客工厂交给面板（`Options.Visitors`），这样登录限流和“上次登录”才能看到客户端的真实地址。如果有多台服务器，请把账号和会话放在每台服务器都能访问的地方，也就是应用的数据库中，并共享计数器（`Options.Counters`）：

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

`shieldon admin` 可以打开 `file` 和 `memory` 驱动以及账号文件；如果账号保存在 SQL 中，请在链接了你的驱动的程序中运行 `setup.Command`（见上文），或运行基于 `SQLAccountStore` 的 `panel.AdminCommand`。[PANEL.md](../PANEL.md) 介绍了前端如何从 PHP 仓库复制、构建和检查，与 PHP 版有哪些差异，以及如何回放契约的测试用例和截图。

## 文档

[文档索引](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/)介绍了每一篇指南。API 参考文档位于 [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go)。

- **入门**：[安装](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/installation.html)、[工作原理](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/how-it-works.html)、[配置](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/configuration.html)、[中间件](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/middleware.html)、[框架](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/frameworks.html)。
- **防护**：[规则组件](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/rule-components.html)、[蜜罐](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/honeypot.html)、[扫描器探测](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/scanner-probes.html)、[封禁针对其他站点的请求](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/cross-site-bans.html)、[JavaScript Cookie](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/javascript-cookie.html)、[验证码驱动](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/captcha.html)。
- **运维**：[告警](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/alerts.html)、[边缘防火墙](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/edge-firewalls.html)、[存储](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/storage.html)、[在多台服务器上运行](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/several-servers.html)、[已知限制](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/known-limitations.html)。
- **中间件之外**：[扩展开发](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/extending.html)、[不使用中间件](https://terrylinooo.github.io/shieldon.go/zh-cn/guide/without-middleware.html)。
- **移植说明**：[PORTING.md](../PORTING.md) 列出了每个 PHP 文件对应的 Go 文件，以及与 PHP 版的所有有意差异；[PANEL.md](../PANEL.md) 则针对管理面板做了同样的说明。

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
