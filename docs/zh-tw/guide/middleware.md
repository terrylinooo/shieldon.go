# 中介軟體 {#the-middleware}

[所有文件](README.md)

`github.com/terrylinooo/shieldon.go/middleware` 套件會讓防火牆在任何 `net/http` handler（處理器）之前執行。`middleware.New` 回傳 `func(http.Handler) http.Handler`，這正是所有 Go 路由器都接受的形式；詳見[框架](frameworks.md)。本頁說明中介軟體如何處理各種判定、有哪些選項、如何在代理伺服器後方取得用戶端位址、Session、各個頁面及其外觀，以及儲存區無法使用時會發生什麼事。

- [運作方式](#what-it-does)
- [選項](#options)
- [位於 CDN 或負載平衡器後方](#behind-a-cdn-or-a-load-balancer)
- [Session](#sessions)
- [頁面](#the-pages)
- [防火牆無法做出判定時](#when-the-firewall-cannot-decide)
- [回應送出後的警報](#alerts-after-the-response)

## 運作方式 {#what-it-does}

在程式啟動時建立一次防火牆（[安裝](installation.md#protect-your-routes)中有完整的程式範例），接著包裝您的 handler：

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

對於每一筆請求，中介軟體會建立 `Visitor`，讓它通過防火牆，再依據判定採取對應動作：

| 判定 | 回應 |
|---|---|
| allow（允許） | 由您的 handler 處理該請求。 |
| challenge（驗證挑戰） | 回應 403 以及含有驗證碼表單的頁面。表單會送回同一個 URL；答對即解除訪客的暫時封鎖、重新開始計數，並以 303 重新導向至訪客原本請求的 URL。答錯則再次顯示表單，並告知答案錯誤。 |
| deny（拒絕） | 回應 403 以及封鎖頁面；若封鎖有結束時間，會附上 `Retry-After`。 |
| queue（排隊等候） | 回應 503 以及封鎖頁面（「網站忙碌中」）。 |

若未設定驗證碼（`Options.Captcha` 為 nil），收到驗證挑戰的訪客會看到封鎖頁面。所有頁面都會附帶 `Cache-Control: no-store` 與 `X-Content-Type-Options: nosniff` 標頭送出。

只要判定的可見內容中有 `retry_after`（`inspection.ContextRetryAfter`，任何整數型別皆可），就會送出 `Retry-After`：有期限的封鎖會提供這個值，因此 403 頁面同樣會刻意附上它，因為暫時封鎖終究會結束，而這正是用戶端早已用來辨識「稍後再試」的標頭。內建的線上人數限制（`filters.SessionLimitFilter`）在排隊時只提供訪客的排隊位置，因此它的 503 不含 `Retry-After`；您自行撰寫的排隊階段則可以加上。內部原因代碼（例如 `minutely_limit`）絕不會顯示，否則會讓爬蟲知道自己觸發了哪一項限制。

## 選項 {#options}

唯一必要的是防火牆。若防火牆為 nil，或提供了驗證碼卻未設定 `Challenges`，`New` 會回傳包裝了 `middleware.ErrInvalidOptions` 的錯誤。

| 選項 | 預設值 | 作用 |
|---|---|---|
| `Visitors` | 無受信任的代理伺服器 | 建立訪客；詳見[下文](#behind-a-cdn-or-a-load-balancer)。 |
| `SessionID` | 無 Session | 回傳請求的 Session ID，供 Session 過濾器使用。 |
| `Captcha` | 無 | 收到驗證挑戰的訪客需解答的驗證碼；詳見[驗證碼驅動程式](captcha.md)。 |
| `Challenges` | 無 | 負責檢查答案的 `middleware.ChallengeResolver`：可使用 `actions.NewResolveChallenge(...)`，或您自行包裝它的實作。設定 `Captcha` 時為必要選項。 |
| `FormOptions` | 英文，無 nonce | 每筆請求的驗證碼語言、頁面的 CSP nonce 與翻譯文字。 |
| `Render` | `middleware.DefaultRender` | 輸出封鎖頁面與驗證挑戰頁面。 |
| `Alerts` | 無 | `alerts.DeferredAlerts`：在您的 handler 返回且回應已送出（flush）後，才發送該請求的封鎖警報。 |
| `Skip` | 無 | 回傳 true 時讓請求不經檢測直接通過（例如健康檢查或您自己的管理頁面）。 |
| `FailOpen` | false | 請求無法檢測時仍予以放行；詳見[下文](#when-the-firewall-cannot-decide)。 |
| `MaxFormBytes` | 64 KiB | 讀取答案內容的最大大小。 |
| `Logger` | `slog.Default()` | 接收所有出錯的狀況：儲存區、驗證碼、頁面。 |

中介軟體不會啟動任何 goroutine，本身也不保存任何狀態：計數、封鎖與已使用過的驗證碼 token 都存放在您交給各階段的儲存區中，因此可安全地並行使用，並且在共用這些儲存區的多台伺服器上運作方式完全相同（[儲存機制](storage.md)）。

## 位於 CDN 或負載平衡器後方 {#behind-a-cdn-or-a-load-balancer}

預設情況下，用戶端即為 `r.RemoteAddr`。位於代理伺服器後方時，每筆請求看起來都來自代理伺服器：所有封鎖都會落在它身上，等同封鎖了所有人。請告訴中介軟體要信任哪些代理伺服器：

```go
// Your own load balancers (addresses or CIDR ranges): the client is read
// from X-Forwarded-For, walking from the right past the trusted hops.
visitors, err := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})

// Behind an edge: its published ranges (shipped with the module) and your
// own proxies are trusted, and the client is read from the edge's header.
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})

shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

| 邊緣 | 讀取的標頭 |
|---|---|
| `TrustedEdgeCloudflare` | `CF-Connecting-IP` |
| `TrustedEdgeAWS` | `X-Forwarded-For`（CloudFront 面向源站的 IP 範圍） |
| `TrustedEdgeGoogle` | `X-Forwarded-For`，扣除負載平衡器本身的位址 |
| `TrustedEdgeAzure` | `X-Azure-SocketIP`（絕不使用用戶端可寫入的 `X-Azure-ClientIP`） |

只有在連線來自受信任的位址時才會讀取標頭，因此直接連到伺服器的用戶端無法自行指定位址。若要使用比內建版本更新的邊緣 IP 範圍，請透過排程工作以 `httpx.WriteEdgeRanges` 寫入，再以 `ranges := httpx.LoadEdgeRanges(edge, directory)` 讀取，並將 `&ranges` 作為 `ForEdge` 的第二個參數傳入。詳細說明請見[邊緣防火牆](edge-firewalls.md#the-real-client-ip-behind-an-edge)。

請勿在 Shieldon 之前放置路由器的「真實 IP」中介軟體（例如 Chi 的 `middleware.RealIP`）：它會根據任何用戶端都能送出的標頭改寫 `r.RemoteAddr`。

## Session {#sessions}

Session 過濾器（`filters.MultiSessionFilter`、`filters.SessionLimitFilter`）是依 Session ID 計數。請提供中介軟體一個函式，從您的 Session 函式庫或 Cookie 讀取 Session ID：

```go
SessionID: func(r *http.Request) string {
	if c, err := r.Cookie("session_id"); err == nil {
		return c.Value
	}
	return ""
},
```

如果 Session 中介軟體會設定 Cookie，它必須在 Shieldon 的中介軟體之前執行。沒有 Session 的請求每次都會被當成新的 Session 計算，因此請將頻率過濾器放在 Session 過濾器之前。

## 頁面 {#the-pages}

`DefaultRender` 會以 `html/template` 輸出簡單的英文頁面。若要符合您網站的外觀與語言，請傳入 `RenderFunc`：

```go
var pages = template.Must(template.ParseFS(templates, "shieldon/*.html"))

Render: func(w io.Writer, page middleware.Page) error {
	if page.Challenge {
		return pages.ExecuteTemplate(w, "challenge.html", page)
	}
	return pages.ExecuteTemplate(w, "blocked.html", page)
},
```

`Page` 包含狀態碼、判定、訪客、`Retry`（上一次的答案錯誤）、`RetryAfter`（秒數，或 0）、`Lang`、`Nonce`，在驗證挑戰頁面中還包含驗證碼的 `Form` 與 `Styles`：

- `Form` 放在 `<form method="post">` 內，並搭配一個隱藏的 `middleware.ChallengeField`（`shieldon_challenge`）input 與一個送出按鈕。它是驗證碼已經跳脫處理過的 HTML；在 `html/template` 中請以 `template.HTML(page.Form)` 轉換。
- `Styles`（滑塊拼圖的樣式）放在頁面 `<head>` 中的 `<style>` 內，若有 nonce 則一併附上（`template.CSS(page.Styles)`）。
- 只向訪客顯示 `page.Verdict.VisibleContext()`（需等候的時間、排隊位置），絕不要顯示 `Context()` 或 `Detail()`，因為它們可能透露您的規則內容。

`FormOptions` 可針對每筆請求設定驗證碼的語言（`Locale`，例如 `zh_TW`）、頁面的 CSP nonce 以及驗證碼的文字；相同的語言與 nonce 也會傳給頁面。輸出失敗的頁面會記錄至日誌，並改以狀態碼相同的純文字頁面取代。

## 防火牆無法做出判定時 {#when-the-firewall-cannot-decide}

當請求無法檢測時（資料庫無法連線、無法建立訪客），錯誤會記錄至日誌，訪客則收到 503：防火牆採取安全失敗（fail-closed），如同 PHP 版本會讓錯誤中止請求。設定 `FailOpen: true` 則會改為讓這類請求進入您的 handler；這能在儲存區中斷期間維持網站運作，代價是中斷期間完全沒有防護。

`FailOpen` 不適用於驗證挑戰。無法產生表單的驗證碼，或在檢查答案時發生錯誤的規則儲存區，都會記錄至日誌並回應 503，不論 `FailOpen` 如何設定：在這裡採取失敗放行（fail-open），等於讓收到驗證挑戰的訪客繞過驗證挑戰。檢查答案時無法連線的驗證碼供應商（reCAPTCHA、Turnstile）會被視為答錯，因此訪客會再次看到表單，並收到 403。

## 回應送出後的警報 {#alerts-after-the-response}

將 `Options.Alerts` 設為一個 `alerts.DeferredAlerts`，且其監聽器已掛在防火牆的 dispatcher 上時，一筆請求所產生的封鎖警報會先暫存，待您的 handler 返回後才發送。當請求有警報要發送時，中介軟體會先送出（flush）回應，讓觸發封鎖的訪客在呼叫 Slack 或 Telegram 之前就收到頁面（PHP 基於相同理由會呼叫 `fastcgi_finish_request()`）。若位於無法 flush 的 `ResponseWriter` 後方（隱藏了 `http.Flusher` 且沒有 `Unwrap` 的包裝器），用戶端就必須等待各通道發送完畢。詳見[警報](alerts.md)。

## 延伸閱讀 {#see-also}

- [框架](frameworks.md)：在 Gin、Echo、Chi 等框架中使用中介軟體。
- [不使用中介軟體](without-middleware.md)：自行撰寫 handler。
- [運作原理](how-it-works.md)：各階段與判定。
