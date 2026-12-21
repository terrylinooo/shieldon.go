# 已知限制 {#known-limitations}

[全部文档](README.md)

本页列出 Shieldon for Go 不支持的功能，以及虽已支持、但存在取舍的地方。在依赖这些功能之前，请先了解这些限制。

- **封禁按地址生效，计数按网络统计**。临时封禁和升级封禁都以单个 IP 地址为单位，而过滤器对 IPv6 客户端按 `/64` 统计（见各过滤器配置中的 `IPv6Prefix`）。如果客户端在自己的 `/64` 内轮换地址，由于计数是共享的，它会立即再次触发过滤器，但每个新地址都会获得各自独立的封禁。如果按网络封禁，共享该网络的所有人都会被一并封禁；而对整个 `/64` 施加永久封禁过于粗暴，不适合作为默认行为。
- **防火墙采用故障关闭（fail-closed）策略**。如果某个存储不可用，经过中间件的请求会收到 503，而不会在未经检查的情况下放行。如需改变这一行为，请设置 `FailOpen`（参阅[中间件](middleware.md#when-the-firewall-cannot-decide)）。
- **DNS 查询会阻塞请求**。遇到新地址时，可信爬虫规则和反向 DNS 规则需要等待解析器返回结果。可信爬虫规则为查询设置了单客户端预算和全局预算，反向 DNS 规则则没有任何限制。建议用 `dns.CachedResolver` 包装解析器，并尽量缩短超时时间（例如在 `/etc/resolv.conf` 中设置 `options timeout:1 attempts:1`，或使用本地缓存解析器），同时为请求设置截止时间：context 一旦结束，查询就会中止。
- **缓存计数不够精确**。`cachestore.NewCounterStore` 不支持原子递增，因此两台服务器同时计数时，偶尔可能丢失一次计数；SQL 计数器存储则能精确计数。
- **MySQL 的 upsert 使用 `VALUES(column)`**，该语法自 MySQL 8.0.20 起已被弃用，但目前仍受支持。采用它是为了让 MariaDB 和 MySQL 5.7 继续正常工作。
- **组件**无法读取查询字符串或请求体（`Visitor` 不包含这两项数据）。如需基于它们进行判断，请编写[自定义阶段](extending.md#your-own-stage)。
- **不提供管理面板、REST API 或 MCP 服务器**。这些功能属于 PHP 版项目的 Laravel 集成部分。不过，它们所调用的运行时操作和运行时设置都已移植（参阅[配置](configuration.md#actions)），你可以在此基础上自行构建所需的页面，也可以让 PHP 版面板直接使用同一组数据表。
- **不提供 fail2ban 日志**。PHP 版项目可以将永久封禁写入供 fail2ban 读取的日志，本移植版则不支持。请改用[边缘防火墙](edge-firewalls.md)，或在 `events.IPBanned` 和 `events.BanEscalated` 的监听器中自行写入此类日志。
- **Shieldon 绝不会修改服务器自身的防火墙**。按照设计，Shieldon 不会触碰 nftables 和 iptables，因为应用程序不应以 root 身份运行。

## 延伸阅读 {#see-also}

- [CHANGELOG.md](../../../CHANGELOG.md)。
- [PORTING.md](../../../PORTING.md)：与 PHP 版之间所有有意为之的差异。
