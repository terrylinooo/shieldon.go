# 中间件 {#the-middleware}

[全部文档](README.md)

`github.com/terrylinooo/shieldon.go/middleware` 包让防火墙运行在任意 `net/http` 处理器之前。`middleware.New` 返回一个 `func(http.Handler) http.Handler`，这是所有 Go 路由器都接受的形式，请参阅[框架集成](frameworks.md)。本页介绍中间件如何处理各种裁决、它的选项、部署在代理之后时如何获取客户端地址、会话、提示页面及其外观，以及存储不可用时的行为。

- [工作内容](#what-it-does)
- [选项](#options)
- [部署在 CDN 或负载均衡器之后](#behind-a-cdn-or-a-load-balancer)
- [会话](#sessions)
- [提示页面](#the-pages)
- [防火墙无法裁决时](#when-the-firewall-cannot-decide)
- [响应之后发送告警](#alerts-after-the-response)

## 工作内容 {#what-it-does}

在程序启动时创建一次防火墙（[安装](installation.md#protect-your-routes)中给出了完整的示例程序），然后用它包装你的处理器：

```go
shield, err := middleware.New(firewall, middleware.Options{
	Captcha:    image,
	Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
})
if err != nil {
	log.Fatal(err)
}
http.ListenAndServe(":8080", shield(mux))
```

对于每个请求，中间件都会构建 `Visitor`，将其交给防火墙检查，并根据裁决做出处理：

| 裁决 | 响应 |
|---|---|
| allow（允许） | 由你的处理器处理该请求。 |
| challenge（质询） | 返回 403 及包含验证码表单的页面。表单会提交回同一 URL；回答正确即可解除该访客的临时封禁、重置其计数，并重定向（303）到其原本请求的 URL。回答错误则再次显示表单，并提示回答有误。 |
| deny（拒绝） | 返回 403 及拦截页面；若拦截有结束时间，则附带 `Retry-After`。 |
| queue（排队） | 返回 503 及拦截页面（“站点繁忙”）。 |

未配置验证码（`Options.Captcha` 为 nil）时，被质询的访客会看到拦截页面。所有提示页面在发送时都会附带 `Cache-Control: no-store` 和 `X-Content-Type-Options: nosniff`。

只要裁决的可见上下文中包含 `retry_after`（`inspection.ContextRetryAfter`，可为任意整数类型），就会发送 `Retry-After`。有时限的封禁会提供该值，因此 403 页面同样会附带这个响应头，这是刻意设计的：临时封禁终会结束，而这正是客户端用来识别“稍后再来”的标准响应头。内置的在线人数限制（`filters.SessionLimitFilter`）在排队时只提供访客的队列位置，因此其 503 响应不带 `Retry-After`；你自己编写的排队阶段可以自行添加。内部原因代码（例如 `minutely_limit`）绝不会展示给访客，因为这会让爬虫知道自己触碰了哪一项限制。

## 选项 {#options}

只有防火墙是必填项。当防火墙为 nil，或提供了验证码却未提供 `Challenges` 时，`New` 会返回一个包装了 `middleware.ErrInvalidOptions` 的错误。

| 选项 | 默认值 | 作用 |
|---|---|---|
| `Visitors` | 不信任任何代理 | 构建访客；请参阅[下文](#behind-a-cdn-or-a-load-balancer)。 |
| `SessionID` | 无会话 | 返回请求的会话 ID，供会话相关的过滤器使用。 |
| `Captcha` | 无 | 被质询的访客需要完成的验证码；请参阅[验证码驱动](captcha.md)。 |
| `Challenges` | 无 | 用于校验答案的 `middleware.ChallengeResolver`：可使用 `actions.NewResolveChallenge(...)`，或在其外层包装你自己的实现。配置 `Captcha` 时必填。 |
| `FormOptions` | 英文，无 nonce | 按请求设置验证码的语言、页面的 CSP nonce 及翻译文本。 |
| `Render` | `middleware.DefaultRender` | 输出拦截页面与质询页面。 |
| `Alerts` | 无 | `alerts.DeferredAlerts`：请求产生的封禁告警会在你的处理器返回、响应已刷新输出之后再发送。 |
| `Skip` | 无 | 返回 true 时让请求不经检查直接通过（例如健康检查、你自己的管理页面）。 |
| `FailOpen` | false | 请求无法被检查时让其通过；请参阅[下文](#when-the-firewall-cannot-decide)。 |
| `MaxFormBytes` | 64 KiB | 读取答案请求体的最大字节数。 |
| `Logger` | `slog.Default()` | 接收运行中出现的错误：存储、验证码、页面等。 |

中间件不会启动任何 goroutine，自身也不保存任何状态：计数、封禁以及已使用的验证码令牌都保存在你提供给各阶段的存储中。因此它可以安全地并发使用，并且在共享这些存储的多台服务器上表现完全一致（参阅[存储](storage.md)）。

## 部署在 CDN 或负载均衡器之后 {#behind-a-cdn-or-a-load-balancer}

默认情况下，客户端地址取自 `r.RemoteAddr`。部署在代理之后时，所有请求看起来都来自代理：每次封禁都会落在代理身上，也就等于封禁了所有人。因此需要告诉中间件应当信任哪些代理：

```go
// Your own load balancers (addresses or CIDR ranges): the client is read
// from X-Forwarded-For, walking from the right past the trusted hops.
visitors, err := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})

// Behind an edge: its published ranges (shipped with the module) and your
// own proxies are trusted, and the client is read from the edge's header.
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})

shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

| 边缘服务 | 读取的请求头 |
|---|---|
| `TrustedEdgeCloudflare` | `CF-Connecting-IP` |
| `TrustedEdgeAWS` | `X-Forwarded-For`（CloudFront 面向源站的地址段） |
| `TrustedEdgeGoogle` | `X-Forwarded-For`，去除负载均衡器自身的地址 |
| `TrustedEdgeAzure` | `X-Azure-SocketIP`（绝不读取客户端可写入的 `X-Azure-ClientIP`） |

只有当连接来自可信地址时才会读取请求头，因此直接访问服务器的客户端无法自行声明自己的地址。如果想使用比内置版本更新的边缘地址段，可以通过定时任务用 `httpx.WriteEdgeRanges` 写入，再用 `ranges := httpx.LoadEdgeRanges(edge, directory)` 读取，并将 `&ranges` 作为 `ForEdge` 的第二个参数传入。详情请参阅[边缘防火墙](edge-firewalls.md#the-real-client-ip-behind-an-edge)。

不要在 Shieldon 之前放置路由器自带的“真实 IP”中间件（例如 Chi 的 `middleware.RealIP`）：它会根据任何客户端都能伪造的请求头改写 `r.RemoteAddr`。

## 会话 {#sessions}

会话相关的过滤器（`filters.MultiSessionFilter`、`filters.SessionLimitFilter`）按会话 ID 计数。请为中间件提供一个读取会话 ID 的函数，可从你使用的会话库或某个 Cookie 中读取：

```go
SessionID: func(r *http.Request) string {
	if c, err := r.Cookie("session_id"); err == nil {
		return c.Value
	}
	return ""
},
```

如果由会话中间件设置该 Cookie，则它必须在 Shieldon 中间件之前运行。没有会话的请求每次都会被当作一个新会话计数，因此请将频率过滤器放在会话过滤器之前。

## 提示页面 {#the-pages}

`DefaultRender` 使用 `html/template` 输出简单的英文页面。如需匹配你网站的外观与语言，请传入一个 `RenderFunc`：

```go
var pages = template.Must(template.ParseFS(templates, "shieldon/*.html"))

Render: func(w io.Writer, page middleware.Page) error {
	if page.Challenge {
		return pages.ExecuteTemplate(w, "challenge.html", page)
	}
	return pages.ExecuteTemplate(w, "blocked.html", page)
},
```

`Page` 包含状态码、裁决、访客、`Retry`（上一次回答错误）、`RetryAfter`（秒数，或 0）、`Lang`、`Nonce`，质询页面还包含验证码的 `Form` 与 `Styles`：

- `Form` 应放在 `<form method="post">` 中，并配合一个隐藏的 `middleware.ChallengeField`（`shieldon_challenge`）输入框和一个提交按钮。它是已由验证码转义过的 HTML；在 `html/template` 中请用 `template.HTML(page.Form)` 进行转换。
- `Styles`（滑块的样式）应放在页面 `<head>` 中的 `<style>` 里，若有 nonce 则一并带上（`template.CSS(page.Styles)`）。
- 只向访客展示 `page.Verdict.VisibleContext()`（需等待的时间、队列位置），绝不要展示 `Context()` 或 `Detail()`，它们可能暴露你的规则细节。

`FormOptions` 按请求设置验证码的语言（`Locale`，例如 `zh_TW`）、页面的 CSP nonce 以及验证码的文本；同样的语言和 nonce 也会传给页面。渲染失败时会记录日志，并改为输出一个状态码相同的纯文本页面。

## 防火墙无法裁决时 {#when-the-firewall-cannot-decide}

当请求无法被检查时（例如数据库宕机、无法构建访客），错误会被记录到日志，访客收到 503：防火墙采用故障关闭（fail-closed），正如 PHP 版会让错误中断请求一样。设置 `FailOpen: true` 则会让这类请求直接进入你的处理器；这样可以在存储故障期间保持站点可用，代价是故障持续期间没有任何防护。

`FailOpen` 不适用于质询。验证码无法生成表单，或校验答案时规则存储出错，都会记录日志并返回 503，无论 `FailOpen` 如何设置：此时若故障开放（fail-open），被质询的访客就能绕过质询。校验答案时无法连接验证码服务商（reCAPTCHA、Turnstile）则视为回答错误，访客会再次看到表单，并收到 403。

## 响应之后发送告警 {#alerts-after-the-response}

当 `Options.Alerts` 设置为一个 `alerts.DeferredAlerts`，且其监听器已注册在防火墙的分发器上时，请求产生的封禁告警会被暂存，待你的处理器返回后再发送。当请求有告警需要发送时，中间件会先刷新输出响应，这样触发封禁的访客会先收到页面，然后才去调用 Slack 或 Telegram（PHP 版出于同样原因调用 `fastcgi_finish_request()`）。如果 `ResponseWriter` 无法刷新（例如某个包装器隐藏了 `http.Flusher` 且没有 `Unwrap`），客户端就要等待各告警渠道发送完毕。请参阅[告警](alerts.md)。

## 延伸阅读 {#see-also}

- [框架集成](frameworks.md)：在 Gin、Echo、Chi 等框架中使用中间件。
- [不使用中间件](without-middleware.md)：编写你自己的处理器。
- [工作原理](how-it-works.md)：各阶段与裁决。
