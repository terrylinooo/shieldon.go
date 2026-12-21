# 多服务器部署 {#running-on-several-servers}

[全部文档](README.md)

无论是在单个进程中运行，还是部署在负载均衡器之后的多台应用服务器、虚拟机或容器上，只要共享下文所列的状态，Shieldon 的行为都完全一致。本页说明各类状态分别存放在哪里、哪些必须共享、不共享会出现什么问题，以及如何在多台服务器间运行定时任务和配置可信代理。

单进程部署无需关心这些：内存中存储即可满足需求（参见[存储](storage.md#in-memory)）。

## 概要 {#in-short}

部署在负载均衡器之后时，每台服务器都必须共享规则存储、计数器存储、验证码密钥和陷阱文件。否则每台服务器会各自独立计数，客户端只需把请求分散到多台服务器，就能绕过各项限制。定时任务（清理、边缘同步、告警汇总）只应在一台服务器上运行。

中间件不会启动任何 goroutine，自身也不保存任何状态；各阶段的状态则保存在你提供给它们的存储中，因此除上述内容外无需共享其他任何东西。

## 各类状态的存放位置 {#what-state-lives-where}

| 状态 | 存放位置 | 共享方式 |
|---|---|---|
| 规则（封禁、允许、临时封禁及其升级封禁计数） | 规则存储，`sqlstore.NewRuleRepository`（`<prefix>rules`） | 数据库 |
| 日志 | 日志存储，`sqlstore.NewLogRepository`（`<prefix>logs`），前提是你写入日志 | 数据库 |
| 运行时设置、阶段顺序与开关 | 设置存储，`sqlstore.NewSettingsRepository`（`<prefix>settings`） | 数据库；设置变更时，每台服务器都必须重建其阶段 |
| 边缘同步状态（上次运行时间、当前持有的条目） | `sqlstore.NewEdgeStateRepository`（`<prefix>edge_syncs`、`<prefix>edge_entries`） | 数据库 |
| 过滤器计数器（频率、Cookie、Referer、会话）、封禁前累计的探测次数、在线访客数、已使用的验证码令牌、滑块拼图的失败次数上限、可信爬虫的查询预算、告警防洪泛计数 | 计数器存储（`contracts.CounterStore`）：`sqlstore.NewCounterStore` 或 `cachestore.NewCounterStore` | 数据库或共享缓存 |
| 可信爬虫规则与反向 DNS 规则的 DNS 解析结果 | 基于任意 `contracts.Cache` 的 `dns.CachedResolver` | 无需共享：各服务器使用独立缓存，最多只是多查询一次 |
| 会话 ID（会话类过滤器按其计数） | 你的会话 Cookie；计数保存在计数器存储中 | 每台服务器都以相同方式读取的会话 ID |
| 验证码令牌 | 访客提交的表单中，使用驱动的密钥签名 | 每台服务器使用相同的密钥 |
| 滑块拼图背景图的缩放副本 | 进程内存中，以及各服务器本地磁盘上的 `SliderOptions.CacheDirectory` | 无需共享：每台服务器只需解码一次图片 |
| 蜜罐陷阱文件 | `honeypot.NewTrapFile` 读取的文件，随应用一同部署 | 部署流程：每台服务器获得同一份文件 |

图片验证码、工作量证明（PoW）验证码和滑块拼图验证码都不在会话中保存任何内容：它们的令牌针对访客 IP 签名，并在计数器存储中标记为已使用。因此，只有当所有服务器使用相同的密钥和同一个计数器存储时，一台服务器签发的令牌才能被另一台服务器接受。reCAPTCHA 和 Turnstile 则由服务商负责校验。

## 必须共享的内容 {#what-must-be-shared}

- **同一个数据库**，用于存放规则、设置和边缘状态。每次发布时在部署步骤中执行一次 `sqlstore.NewSchema(db).Create(ctx)`，而不要让每台服务器在启动时各自执行。
- **同一个计数器存储**。基于共享数据库的 `sqlstore.NewCounterStore` 计数精确；基于共享 Redis 或 Memcached（只需编写一个小型 `contracts.Cache` 适配器）的 `cachestore.NewCounterStore` 速度更快，但缓存不提供原子递增操作，因此两台服务器同时计数时偶尔会丢失一次计数。`storage/filecache` 只能在同一台机器的多个进程之间共享。
- **相同的验证码密钥**，所有服务器保持一致（`captcha.NewImageCaptcha(secret, ...)` 及其他自托管驱动），并且不要写在代码中。
- **相同的 `SecretBox` 密钥**（`settings.NewAESGCMBox`），适用于边缘服务商凭据保存在设置表中的情况。

## 不共享会出现的问题 {#what-breaks-when-it-is-not}

- **每台服务器各自维护计数器**（`storage.NewInMemoryCounterStore`，或每台服务器使用独立缓存）。每台服务器会各自独立计数。攻击者把请求分散到 N 台服务器上，就能在触发过滤器之前发送 N 倍于限制的请求；在一台服务器上已使用过的验证码令牌可以在另一台服务器上再次使用；每台服务器也会各自消耗自己的可信爬虫查询预算。
- **每台服务器各自维护规则**（`storage.NewInMemoryRuleRepository`）。在一台服务器上做出的封禁只在该服务器上生效，通过验证码解除封禁也只对一台服务器有效。
- **每台服务器使用不同的验证码密钥**。在一台服务器上签名的令牌会被另一台服务器拒绝，因此如果访客提交的答案被分发到另一台服务器，质询就会失败。
- **修改设置后未重建阶段**。防火墙本身不保存设置：如果某台服务器在设置变更后没有重建其阶段，就会继续沿用旧设置。请在发起变更的服务器上监听 `events.SettingsUpdated` 事件，并让其他服务器通过定时器或你自己的消息机制重新加载。

## 定时任务 {#scheduling}

每个定时任务只在一台服务器上运行，可以通过 cron、Kubernetes CronJob 或你自己实现的主节点选举来调度：

- 清理任务（`actions.PruneExpired`，以及 SQL 计数器存储的 `Prune`），例如每天执行一次；参见[存储](storage.md#scheduled-clean-up)。
- 边缘同步（`edge.Sync` 或 `actions.SyncEdge`），例如每五分钟执行一次。每个列表同一时间只能运行一个同步任务；参见[边缘防火墙](edge-firewalls.md#running-the-sync)。
- 告警汇总（`send.Flush(ctx)`），每个防洪泛时间窗口内至少执行一次，且其构建方式须与处理请求时的构建方式一致；参见[告警](alerts.md#the-throttle)。

## 负载均衡器与边缘网络之后的可信代理 {#trusted-proxies-behind-a-load-balancer-and-an-edge}

部署在负载均衡器之后时，所有请求看起来都来自负载均衡器：请在 `Options.Visitors` 中通过 `httpx.NewVisitorFactory` 信任它（填写其地址或子网）；如果负载均衡器前面还有 Cloudflare 等边缘网络，则改用 `httpx.ForEdge`，这样客户端地址会从边缘服务商的请求头中读取，并跳过负载均衡器。AWS Application Load Balancer 没有公开的 IP 段，请列出它所在的子网。详情请参阅[中间件](middleware.md#behind-a-cdn-or-a-load-balancer)。

## 延伸阅读 {#see-also}

- [存储](storage.md)：各类存储及其接口约定。
- [安装](installation.md#behind-a-cdn-or-a-load-balancer)。
