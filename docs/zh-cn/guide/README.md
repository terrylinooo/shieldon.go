# Shieldon for Go 文档 {#shieldon-for-go-documentation}

本文档介绍如何安装、配置和运行 Shieldon for Go。Shieldon for Go 是一款面向 Go 应用的 Web 应用防火墙（WAF），以 `net/http` 中间件的形式提供，除标准库外零依赖。建议先阅读[安装](installation.md)和[工作原理](how-it-works.md)，其余内容可按任意顺序阅读。项目首页见 [README](../../../readmes/README.zh-cn.md)，API 参考文档见 [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go)。

本模块是 PHP 版项目 Core 的 Go 移植版，即 Shieldon 3.x 中与框架无关的部分。PHP 版项目的管理面板、REST API、MCP 服务器和 Artisan 命令属于其 Laravel 集成，未作移植；但它们所调用的运行时操作和设置均已移植。

## 快速上手 {#getting-started}

| 文档 | 内容 |
|---|---|
| [安装](installation.md) | 环境要求、模块、数据表、包装路由器、部署在 CDN 或负载均衡器之后时获取客户端地址、定时清理以及升级。 |
| [工作原理](how-it-works.md) | 术语、检查管道、裁决、规则、过滤器、封禁与事件。 |
| [配置](configuration.md) | 各阶段的选项与默认值、运行时设置、运行时操作，以及提示页面及其翻译。 |
| [中间件](middleware.md) | 中间件选项、会话、提示页面、故障关闭（fail-closed）或故障开放（fail-open），以及在响应之后发送告警。 |
| [框架](frameworks.md) | `net/http`、Chi、Gorilla、Echo、Gin 和 Fiber。 |

## 防护 {#protection}

| 文档 | 内容 |
|---|---|
| [规则组件](rule-components.md) | 在运行时调整阶段顺序与开关、顺序检查、无需代码构建的组件，以及请求试运行。 |
| [蜜罐](honeypot.md) | 隐藏在 JavaScript 中的诱饵 URL，任何请求诱饵 URL 的客户端都会被封禁。 |
| [扫描器探测](scanner-probes.md) | 拒绝漏洞扫描器常试探的路径，并封禁持续试探的客户端。 |
| [封禁为其他站点发出的请求](cross-site-bans.md) | 为什么浏览器为其他站点发出的请求默认不会被封禁，以及开启封禁的开关。 |
| [JavaScript Cookie](javascript-cookie.md) | 质询不运行 JavaScript 的客户端，同时确保 AJAX 和 API 客户端正常工作。 |
| [验证码驱动](captcha.md) | 图片验证码、工作量证明（PoW）、滑块拼图、reCAPTCHA 和 Turnstile：各自能证明什么、代价如何。 |

## 运维 {#operations}

| 文档 | 内容 |
|---|---|
| [告警](alerts.md) | 向 Slack、Discord 和 Telegram 发送封禁告警、防洪泛机制，以及在响应之后发送。 |
| [边缘防火墙](edge-firewalls.md) | 将永久封禁推送至 Cloudflare、AWS WAF、Google Cloud Armor 或 Azure WAF，以及在边缘网络之后读取客户端地址。 |
| [存储](storage.md) | SQL 存储、缓存存储和内存存储，以及定时清理。 |
| [多服务器部署](several-servers.md) | 各类状态保存在何处，以及所有服务器必须共享哪些内容。 |
| [已知限制](known-limitations.md) | 需要了解的取舍。 |

## 中间件之外 {#beyond-the-middleware}

| 文档 | 内容 |
|---|---|
| [扩展开发](extending.md) | 自定义阶段、验证码驱动、设置与存储。 |
| [不使用中间件](without-middleware.md) | 在自己的处理器中自行处理裁决，并手动接入告警、边缘同步和清理。 |

## 移植说明 {#the-port}

[PORTING.md](../../../PORTING.md) 列出了 PHP 版项目 Core 中每个文件对应的 Go 实现，以及与 PHP 版的所有有意差异；[CHANGELOG.md](../../../CHANGELOG.md) 列出了每个版本的变更。PHP 版项目自身的文档（涵盖 Laravel 集成及其管理面板）位于 <https://terrylinooo.github.io/shieldon/3.x/>。
