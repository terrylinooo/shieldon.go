# The JavaScript cookie

[All documentation](README.md)

`filters.CookieFilter` challenges clients that run no JavaScript. This
page covers turning it on, the script that sets the cookie, which
requests carry it (AJAX, single-page apps, other hosts, API clients) and
what the filter does not stop. It is off in the PHP project's defaults.

## Turning it on

1. Build the filter and put it in the pipeline, with the other filters
   after the rules:

   ```go
   cookieFilter, err := filters.NewCookieFilter(counters, clk, filters.DefaultCookieConfig())
   if err != nil {
   	log.Fatal(err)
   }
   pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), frequency, cookieFilter)
   ```

2. Print `cookieFilter.Script(nonce)` in the `<head>` of every page the
   filter protects, before your own scripts. With `html/template`, pass
   it as `template.HTML`:

   ```go
   var page = template.Must(template.New("page").Parse(
   	`<!doctype html><html><head>{{.Cookie}}<script src="/app.js"></script></head><body>Hello</body></html>`))

   mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
   	// Pass your Content-Security-Policy nonce instead of "", if you have one.
   	page.Execute(w, map[string]any{"Cookie": template.HTML(cookieFilter.Script(""))})
   })
   ```

   It prints one inline script, which sets the cookie for 30 days:

   ```html
   <script>document.cookie="ssjd=1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>
   ```

The browser then sends the cookie with every request to the same host,
including `fetch` and XHR calls from the page, so they pass. A request
without it is counted per client: `Limit` of them (5) within `Window`
seconds (an hour) pass, since a first visit has no cookie yet; the next
one is challenged, and the client is banned like any other challenged
visitor. `CookieConfig.Name` and `Value` change the cookie (plain tokens
of letters, digits, `_` and `-`).

## AJAX and APIs

What matters is whether the client ran the script, not whether the
request is AJAX:

| Request | Has the cookie? |
|---|---|
| `fetch` / XHR from a page that printed the script | Yes, on the same host. |
| A single-page app whose HTML your Go code does not render, on the same host | Only if the app sets the cookie itself (below). |
| A front-end on another host (`app.example.com` calling `api.example.com`) | No: the cookie is set for the page's host only. |
| curl, mobile apps, webhooks, other servers, API clients | No. |

Clients without the cookie are challenged after `Limit` requests and get
the challenge page, which an API client cannot solve. The stages apply to
every request the middleware runs on, so give the routes for such clients
a firewall of their own, built from a pipeline without the cookie
filter:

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

## A front-end not rendered by Go

A front-end whose HTML your Go code does not render sets the same cookie
before its first request, with the name and value of `CookieConfig`:

```js
document.cookie = 'ssjd=1; path=/; max-age=2592000; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');
```

## What it does not stop

The cookie carries no secret and cannot be `HttpOnly`, since JavaScript
writes it. A bot that sets it by hand passes: the filter only weeds out
clients that run no script at all, and the frequency filter still counts
everyone.

## See also

- [How it works](how-it-works.md#filters): the other filters.
- [CAPTCHA drivers](captcha.md): what a challenged client sees.
