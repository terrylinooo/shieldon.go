# JavaScript Cookie {#the-javascript-cookie}

[所有文件](README.md)

`filters.CookieFilter` 會對不執行 JavaScript 的用戶端發出驗證挑戰。本頁說明如何開啟此過濾器、設定 Cookie 的指令碼、哪些請求會帶上這個 Cookie（AJAX、單頁應用程式、其他主機、API 用戶端），以及此過濾器無法阻擋的情況。在 PHP 專案的預設設定中，此過濾器為關閉狀態。

## 開啟方式 {#turning-it-on}

1. 建立此過濾器並將它加入管線，與其他過濾器一樣置於規則之後：

   ```go
   cookieFilter, err := filters.NewCookieFilter(counters, clk, filters.DefaultCookieConfig())
   if err != nil {
   	log.Fatal(err)
   }
   pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), frequency, cookieFilter)
   ```

2. 在受此過濾器保護的每個頁面的 `<head>` 中輸出 `cookieFilter.Script(nonce)`，並放在您自己的指令碼之前。若使用 `html/template`，請以 `template.HTML` 型別傳入：

   ```go
   var page = template.Must(template.New("page").Parse(
   	`<!doctype html><html><head>{{.Cookie}}<script src="/app.js"></script></head><body>Hello</body></html>`))

   mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
   	// Pass your Content-Security-Policy nonce instead of "", if you have one.
   	page.Execute(w, map[string]any{"Cookie": template.HTML(cookieFilter.Script(""))})
   })
   ```

   它會輸出一段內嵌指令碼，設定一個有效期 30 天的 Cookie：

   ```html
   <script>document.cookie="ssjd=1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>
   ```

之後瀏覽器對同一主機發出的每筆請求都會帶上這個 Cookie，包括頁面中的 `fetch` 與 XHR 呼叫，因此都能通過檢查。未帶 Cookie 的請求會以用戶端為單位計數：由於首次造訪時尚未取得 Cookie，在 `Window` 秒（一小時）內允許 `Limit` 筆（5 筆）此類請求通過；下一筆則會收到驗證挑戰，而該用戶端也會像其他收到驗證挑戰的訪客一樣遭到封鎖。`CookieConfig.Name` 與 `Value` 可變更 Cookie 的名稱與值（僅限由英文字母、數字、`_` 與 `-` 組成的單純字串）。

## AJAX 與 API {#ajax-and-apis}

關鍵在於用戶端是否執行了該指令碼，而非請求是否為 AJAX：

| 請求 | 是否帶有 Cookie？ |
|---|---|
| 從已輸出該指令碼的頁面發出的 `fetch` / XHR | 是，限同一主機。 |
| 位於同一主機、但 HTML 並非由您的 Go 程式碼產生的單頁應用程式 | 僅在該應用程式自行設定 Cookie 時才有（見下文）。 |
| 位於其他主機的前端（`app.example.com` 呼叫 `api.example.com`） | 否：Cookie 只會設定在該頁面所屬的主機。 |
| curl、行動應用程式、webhook、其他伺服器、API 用戶端 | 否。 |

沒有 Cookie 的用戶端在發出 `Limit` 筆請求後就會收到驗證挑戰，並看到驗證挑戰頁面，而 API 用戶端無法完成驗證。各階段會套用到中介軟體所處理的每一筆請求，因此請為這類用戶端使用的路由另外建立一個專屬的防火牆，其管線中不包含 Cookie 過濾器：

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

## 非由 Go 產生的前端 {#a-front-end-not-rendered-by-go}

若前端的 HTML 並非由您的 Go 程式碼產生，請讓它在發出第一筆請求前，以 `CookieConfig` 的名稱與值自行設定相同的 Cookie：

```js
document.cookie = 'ssjd=1; path=/; max-age=2592000; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');
```

## 無法阻擋的情況 {#what-it-does-not-stop}

這個 Cookie 不含任何機密，而且由於是由 JavaScript 寫入，因此無法設為 `HttpOnly`。自行手動設定此 Cookie 的機器人可以順利通過：此過濾器只會篩除完全不執行指令碼的用戶端，而頻率過濾器仍會對所有人計數。

## 延伸閱讀 {#see-also}

- [運作原理](how-it-works.md#filters)：其他過濾器。
- [驗證碼驅動程式](captcha.md)：收到驗證挑戰的用戶端會看到的畫面。
