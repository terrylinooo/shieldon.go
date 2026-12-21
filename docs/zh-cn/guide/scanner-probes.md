# 扫描器探测 {#scanner-probes}

[全部文档](README.md)

漏洞扫描器会在每个站点上尝试相同的路径：`/.env`、`/.git/config`、`/wp-login.php`、`/phpmyadmin/`、`/backup.sql`，或者某个 Web Shell 的文件名。`checks.ProbeRule` 会拒绝这些请求，并封禁反复试探的客户端。

## 配置方法 {#setting-it-up}

```go
// The shipped groups without those you switch off, your own first.
groups := append([]probes.ProbeGroup{{Name: "custom", Patterns: []string{"/old-admin/"}}},
	probes.Groups([]string{probes.PHPFilesGroup, "devices"})...)
catalogue, err := probes.NewProbeCatalogue(groups, []string{"/blog/wp-content/"}) // exceptions
if err != nil {
	log.Fatal(err)
}
routes, err := probes.NewStaticAppRoutes([]string{"/info.php", "/admin/"}) // paths your app serves
if err != nil {
	log.Fatal(err)
}
config := checks.DefaultProbeConfig() // a day's ban at the third probe within 10 minutes
config.Routes = routes
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), probeRule /* ... */)
// The counter store counts the probes before the ban, an IPv6 client by its /64.
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)))
```

![扫描器探测如何到达防火墙：中间件包裹整个路由器，因此每个请求，无论是否匹配到路由，都会在路由之前接受检查；扫描器探测阶段以 403 拒绝目录中的路径，并在客户端 10 分钟内第三次探测时将其封禁，而 ProbeConfig.Routes 中列出的路径始终会到达你的处理器。](../../images/probes.svg)

该阶段只能看到到达它的请求，而大多数探测针对的都是没有任何路由处理的路径。因此请用[中间件](middleware.md)包裹整个路由器，而不是只包裹单个路由。

## 工作机制 {#what-it-does}

对探测路径的请求，无论使用哪种请求方法，都会被拒绝（原因代码为 `scan_probe`）。客户端在 `BanWindow` 秒内发出 `BanAfter` 次此类请求后（默认为 10 分钟内 3 次），将被封禁 `BanSeconds`。封禁时长默认为一天；设为 nil 则永久封禁，同时推送至[边缘防火墙](edge-firewalls.md)。设置计数只是为了放过点开某个过期链接的普通用户，而扫描器往往会尝试几十个路径。

- 计数保存在传给 `RequestedBans` 的计数器存储中，因此只要该存储由各台服务器共享，计数也会在各台服务器之间共享。若未提供计数器存储，客户端第一次探测时就会被写入封禁。
- 计数会累加当前时间窗口与上一个时间窗口，因此即使扫描器把探测节奏卡在窗口边界上，这些探测依然会被计入。
- 与频率过滤器一样，IPv6 客户端按其所在网段计数。
- 该封禁会以 `probe_ban` 触发[告警](alerts.md)。

## 路径目录 {#the-catalogue}

`probes.DefaultGroups()` 包含以下分组，并随模块版本一同更新：

| 分组 | 示例 |
|---|---|
| `dotfiles` | `.env`、`.env.*`、`.git/`、`.svn/`、`.aws/`、`.ssh/`、`.htpasswd`、`.DS_Store`、`.idea/`，匹配任意层级 |
| `wordpress` | `wp-login.php`、`xmlrpc.php`、`wp-config.php*`、`wp-admin/`、`wp-includes/`、`wp-content/plugins/` |
| `db_admin` | 任意层级的 `phpmyadmin*/`、`adminer*.php`；从根路径开始的 `/pma/`、`/adminer/` |
| `server_info` | `phpinfo.php`、`info.php`、`server-status` |
| `cms` | Drupal、Joomla、Magento、TYPO3 及其他 CMS 的路径 |
| `frameworks` | `_ignition/`、`telescope/`、`horizon/`、`_debugbar/`、`vendor/phpunit/`；从根路径开始的 `/actuator/` |
| `config_files` | `config.json`、`config.php.bak`、`web.config`、`docker-compose.yml`、`composer.json` |
| `backups` | `*.sql` 及其压缩包、`backup.zip`、`site.tar.gz`、编辑器生成的副本文件；从根路径开始的 `/backup/`、`/backups/` |
| `webshells` | `shell*.php`、`c99.php`、`wso*.php`、`alfa*.php` |
| `devices` | 路由器、VPN 网关、Exchange、Tomcat、WebLogic 和 Solr 的路径 |
| `php_files` | 任何 `.php`、`.asp`、`.aspx` 或 `.jsp` URL；默认关闭（`probes.DefaultOff()`） |

`probes.Groups(off)` 返回排除指定分组之后的其余分组。Go 站点不会提供任何 `.php` 文件，因此通常可以开启 `php_files`，直接传入完整的 `probes.DefaultGroups()` 即可。

## 编写匹配模式 {#writing-a-pattern}

| 模式 | 匹配内容 |
|---|---|
| `/wp-login.php` | 从根路径开始的该路径。 |
| `/wp-admin/` | 末尾带 `/`：匹配该路径及其下的所有路径。 |
| `/*.sql` | `*` 代表单个路径段内的任意字符。 |
| `**/.env` | 首段为 `**` 时可匹配任意层级：`/.env` 和 `/api/.env` 都会匹配。 |

匹配时不区分大小写。除去 `*` 和 `/`，一个模式至少要有 3 个字符，并且最多只能包含 8 个星号，这样任何模式都不可能匹配所有路径。路径会先解码并规范化再进行比较，因此 `/%2eenv`、`//.env`、`/x/../.env`、`/.ENV` 和 `/.env.` 都等同于 `/.env`。遇到不接受的模式时，`probes.NewProbeCatalogue` 会返回 `*probes.InvalidProbePatternError`。

## 应用自身的路由始终优先 {#a-route-of-your-app-always-wins}

无论模式如何定义，应用自身提供的路径永远不会被视为探测。请通过 `ProbeConfig.Routes` 传入这些路由，其类型为 `probes.AppRoutes`。该接口只有一个方法，用于返回响应某个路径的路由（如果存在）。`probes.NewStaticAppRoutes` 接受一组路径，写法与匹配模式相同。能响应任意路径的路由（例如单页应用的兜底路由）不能列入其中，否则所有探测路径都会被当成“你的”路径。有些路径确实属于你，但应用中没有路由负责响应，例如由前置 Web 服务器提供的页面，或为了保持可用而保留的旧链接。这类路径应放入目录的例外列表中。

## 不会触发封禁的命中 {#hits-that-do-not-ban}

与[蜜罐](honeypot.md#hits-that-do-not-ban)相同，以下几种情况不会按常规封禁：内部地址会被拒绝，但绝不会被封禁；已有的手动封禁保持不变；冒用可信爬虫 User-Agent 但未通过验证的客户端最多只会被封禁 10 分钟；浏览器为其他站点发出的请求（例如他人页面上指向 `/.env` 的 `<img>`）会被拒绝，但不会被封禁，除非将 `BanCrossSite` 设为 true（参阅[封禁为其他站点发出的请求](cross-site-bans.md)）。

请将该阶段放在 IP 规则、存储规则和可信爬虫之后。在用你自己的安全扫描器扫描站点之前，请先将这些扫描器加入允许列表。
