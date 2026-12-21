# 封禁为其他站点发起的请求 {#ban-requests-made-for-other-sites}

[全部文档](README.md)

[蜜罐](honeypot.md)和[扫描器探测](scanner-probes.md)会封禁请求了你站点上任何访客都不会访问的 URL 的客户端。本页说明：为什么浏览器为其他站点发起的请求默认只会被拒绝而不会被封禁；用于同时封禁这类请求的开关能拦住什么；以及开启它要付出什么代价。

## 风险 {#the-risk}

这两类 URL 都是公开的，任何人都可以把它们放进网页：论坛上的一个 `<img src="https://your-site/.env">` 就会让每位读者的浏览器以读者自己的地址去请求它。如果封禁这类请求，任何网页都能让你的访客遭到封禁。

## 浏览器发送的内容 {#what-browsers-send}

浏览器会通过 `Sec-Fetch-Site` 表明请求的来源：

| 值 | 请求来源 |
|---|---|
| `same-origin` | 来自你自己的页面。 |
| `none` | 手动输入的地址或书签。 |
| `same-site` | 来自同一站点的另一个源（同级子域名）。 |
| `cross-site` | 来自任何其他站点。 |

默认情况下，为其他站点或其他源发起的请求（`cross-site` 或 `same-site`）会被拒绝并记录日志，但不会封禁任何人。每个阶段都有一个开关，可将这类请求也一并封禁：即 `checks.HoneypotConfig` 和 `checks.ProbeConfig` 中的 `BanCrossSite`（对应运行时设置 `honeypot.ban_cross_site` 和 `probes.ban_cross_site`），两者默认均为 false：

```go
config := checks.DefaultProbeConfig()
config.BanCrossSite = true
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
```

## 开关 {#the-switch}

- **关闭**（默认）：任何人都无法通过嵌入该 URL 让你的访客遭到封禁。不过，该请求头是由客户端自行声明的，因此每次请求都发送 `Sec-Fetch-Site: cross-site` 的扫描器每次都会被拒绝，却永远不会被封禁。
- **开启**：这类扫描器会被封禁；与此同时，只要某个页面诱使访客的浏览器请求了该 URL（通过图片、链接 ping、预取或被点击的链接），无论该页面位于哪个站点，只要它一直在线，该访客也会被封禁。

该开关只能拦住伪造 `cross-site` 的简单扫描器。如果扫描器发送的请求头与手动输入地址时相同（`Sec-Fetch-Site: none` 加 `Sec-Fetch-Dest: document`），那么无论开关如何设置，它每次都只会被拒绝并记录日志，而永远不会被封禁：因为用户粘贴该 URL 访问时发送的也是同样的请求头。

## 为什么有两个开关 {#why-there-are-two-switches}

之所以分成两个开关，是因为两者的风险不同。探测路径人尽皆知，任何页面都可以嵌入；而蜜罐陷阱隐藏在你的脚本中，页面必须先读取你的脚本包才能找到它，因此开启蜜罐的开关代价更小。除非这类扫描器给你带来的困扰超过上述风险，否则请保持探测的开关关闭。

过于老旧、不会发送 `Sec-Fetch-*` 的浏览器（2023 年之前的 Safari）无论开关如何设置都会像扫描器一样被封禁。

## 延伸阅读 {#see-also}

- [蜜罐](honeypot.md#hits-that-do-not-ban)：蜜罐只拒绝而不封禁的其他命中情形。
- [扫描器探测](scanner-probes.md#hits-that-do-not-ban)。
