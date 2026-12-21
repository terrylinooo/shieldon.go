# JavaScript Cookie {#the-javascript-cookie}

[全部文档](README.md)

`filters.CookieFilter` 会对不运行 JavaScript 的客户端发起质询。本页介绍如何开启该过滤器、设置 Cookie 的脚本、哪些请求会携带该 Cookie（AJAX、单页应用、其他主机、API 客户端），以及该过滤器无法防范的情况。在 PHP 版项目的默认配置中，它处于关闭状态。

## 开启方法 {#turning-it-on}

1. 创建该过滤器并将其加入检查管道，与其他过滤器一起放在规则之后：

   ```go
   cookieFilter, err := filters.NewCookieFilter(counters, clk, filters.DefaultCookieConfig())
   if err != nil {
   	log.Fatal(err)
   }
   pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), frequency, cookieFilter)
   ```

2. 在该过滤器保护的每个页面的 `<head>` 中输出 `cookieFilter.Script(nonce)`，并放在你自己的脚本之前。使用 `html/template` 时，请以 `template.HTML` 类型传入：

   ```go
   var page = template.Must(template.New("page").Parse(
   	`<!doctype html><html><head>{{.Cookie}}<script src="/app.js"></script></head><body>Hello</body></html>`))

   mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
   	// Pass your Content-Security-Policy nonce instead of "", if you have one.
   	page.Execute(w, map[string]any{"Cookie": template.HTML(cookieFilter.Script(""))})
   })
   ```

   它会输出一段内联脚本，设置一个有效期为 30 天的 Cookie：

   ```html
   <script>document.cookie="ssjd=1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>
   ```

此后，浏览器向同一主机发送的每个请求都会携带该 Cookie，包括页面发起的 `fetch` 和 XHR 调用，因此这些请求都能通过。未携带 Cookie 的请求会按客户端计数：由于首次访问时尚无 Cookie，在 `Window` 秒（一小时）内最多放行 `Limit` 次（5 次）此类请求；下一次请求将被质询，该客户端也会像其他被质询的访客一样遭到封禁。通过 `CookieConfig.Name` 和 `Value` 可以修改 Cookie 的名称和值（仅限由字母、数字、`_` 和 `-` 组成的简单字符串）。

## AJAX 与 API {#ajax-and-apis}

关键在于客户端是否运行了该脚本，而不在于请求是否为 AJAX：

| 请求 | 是否携带 Cookie？ |
|---|---|
| 来自已输出该脚本页面的 `fetch` / XHR 请求 | 是，限同一主机。 |
| 位于同一主机、HTML 并非由你的 Go 代码渲染的单页应用 | 仅当应用自行设置该 Cookie 时（见下文）。 |
| 位于其他主机的前端（`app.example.com` 调用 `api.example.com`） | 否：该 Cookie 仅针对页面所在主机设置。 |
| curl、移动应用、Webhook、其他服务器、API 客户端 | 否。 |

未携带 Cookie 的客户端在发出 `Limit` 次请求后会被质询，并收到 API 客户端无法完成的质询页面。中间件处理的每个请求都会经过所有阶段，因此请为这类客户端的路由单独配置一个防火墙，并使用不含 Cookie 过滤器的检查管道构建：

```go
apiShield, err := middleware.New(shieldon.NewFirewall(apiPipeline, shieldon.WithTemporaryBans(bans)), middleware.Options{})
if err != nil {
	log.Fatal(err)
}
root := http.NewServeMux()
root.Handle("/api/", apiShield(api))
root.Handle("/", shield(site))
log.Fatal(http.ListenAndServe(":8080", root))
```

## 非 Go 渲染的前端 {#a-front-end-not-rendered-by-go}

如果前端的 HTML 并非由你的 Go 代码渲染，应在发出第一个请求之前，按照 `CookieConfig` 中的名称和值自行设置同一个 Cookie：

```js
document.cookie = 'ssjd=1; path=/; max-age=2592000; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');
```

## 无法防范的情况 {#what-it-does-not-stop}

该 Cookie 不包含任何密钥，并且由于需要由 JavaScript 写入，无法设为 `HttpOnly`。手动设置该 Cookie 的机器人可以顺利通过：该过滤器只能筛除完全不运行脚本的客户端，而频率过滤器仍会对所有客户端进行计数。

## 延伸阅读 {#see-also}

- [工作原理](how-it-works.md#filters)：其他过滤器。
- [验证码驱动](captcha.md)：被质询的客户端看到的内容。
