# 蜜罐 {#honeypot}

[全部文档](README.md)

扫描器会从网站的脚本中提取 API 端点并逐一尝试。蜜罐就是专门给它们准备的“猎物”：一批看起来像支付、订单和账户接口的诱饵 URL，隐藏在你构建好的 JavaScript 中，正常用户永远不会请求它们。

![蜜罐的工作方式：TrapGenerator 将诱饵路径写入 shieldon-honeypot.json；你的构建流程把引用这些路径的诱饵代码放进构建好的 JavaScript 中；请求诱饵的扫描器会被拒绝并封禁，而来自其他站点的浏览器请求默认只会被拒绝并记录日志，不会被封禁。](../../images/honeypot.svg)

## 配置方法 {#setting-it-up}

使用 `honeypot.TrapGenerator` 一次性生成陷阱文件，并通过 `honeypot.TrapFile` 保存。将 `checks.HoneypotRule` 放入检查管道，位置在 IP 规则、存储规则和可信爬虫之后，并为防火墙提供一个 `rules.RequestedBans`，用于存储该阶段请求的封禁：

```go
traps := honeypot.NewTrapFile("/var/lib/myapp/shieldon-honeypot.json")
if !traps.Exists() {
	// 12 traps from the default keywords, drawn with crypto/rand.
	set, err := honeypot.NewTrapGenerator(nil).Generate(12, honeypot.DefaultKeywords(), nil, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	if err := traps.Write(set); err != nil {
		log.Fatal(err)
	}
}

day := int64(86400) // nil bans for good
trapRule, err := checks.NewHoneypotRule(traps, checks.HoneypotConfig{BanSeconds: &day})
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), trapRule /* ... */)
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, nil, 64)))
```

你的构建流程必须把这些路径写入脚本中：`traps.Load().Traps()` 会列出所有路径（当文件缺失或不可用时，`Load` 返回 nil，`Problem()` 会说明原因）。生成器的第三个参数可用于排除你的应用实际提供服务的路径。每个请求都必须到达防火墙，无论是否命中路由，因此请用[中间件](middleware.md)包裹整个路由器。

## 陷阱的作用 {#what-a-trap-does}

任何方法对陷阱发起的请求都会被拒绝，并将该地址封禁 `BanSeconds`（默认为一天；设为 nil 则为永久封禁，同时会推送至[边缘防火墙](edge-firewalls.md)）。该请求会以原因 `honeypot` 记入日志，并以 `honeypot_ban` 发出[告警](alerts.md)。

## 不会触发封禁的命中 {#hits-that-do-not-ban}

有些命中只会被拒绝而不会触发封禁，以防有人利用蜜罐来封禁你自己的访客：

- 并非由站点自身脚本发起的浏览器请求：只有 `Sec-Fetch-Site` 为 `same-origin`（或 `none`）、`Sec-Fetch-Dest` 为 `empty`、`Sec-Fetch-Mode` 为 `cors`（或 `same-origin`）且不带 `Sec-Purpose` 的请求才会被封禁。其他网站上指向陷阱的 `<img>`、指向陷阱的链接，以及用户发布的 HTML 中的 `<a ping>` 或 `<link rel=prefetch>`，都不会导致任何人被封禁。完全不带这些请求头的请求（扫描器、脚本、命令行客户端）会被封禁，除非它发送了 `Sec-Purpose`。

  这些请求头只是客户端的一面之词：每次请求都发送 `Sec-Fetch-Site: cross-site` 的扫描器可以逃过封禁（但每次访问陷阱的请求仍会被拒绝）。设置 `BanCrossSite: true` 也会封禁这类请求，代价是重新暴露默认设置所防范的攻击：你的访客打开的任何页面都可以在 `<img>` 中嵌入陷阱，从而让他们被封禁。请参阅[封禁为其他站点发起的请求](cross-site-bans.md)。
- 内部地址（回环地址、私有地址、CGNAT）。如果你部署在代理之后却没有告知中间件，所有客户端看起来都会是这个代理；封禁它就等于封禁所有人。请先配置可信代理。
- 声称是爬虫 User-Agent、但未能通过可信爬虫阶段验证的客户端，最多只会被封禁 10 分钟（需在 `Crawlers` 中传入爬虫，并将该阶段置于蜜罐之前）。

## 管理陷阱 {#managing-the-traps}

要轮换陷阱，请写入新的陷阱文件、重新构建前端，并将两者一起部署。该阶段会在下一次请求时读取新的或修改后的陷阱文件。请将该文件随部署一同发布，确保每台服务器使用相同的陷阱。

## 延伸阅读 {#see-also}

- [扫描器探测](scanner-probes.md)：另一个封禁扫描器的阶段。
- [工作原理](how-it-works.md#bans)。
