# 運作原理 {#how-it-works}

[所有文件](README.md)

本頁說明 Shieldon 如何處理請求：包括所使用的專有名詞、防禦層、每筆請求都會經過的檢測管線、管線可做出的判定、做出判定的規則與過濾器，以及隨之而來的封鎖。

## 專有名詞 {#terms}

| 名詞 | 意義 |
|---|---|
| 階段（Stage） | 檢測管線中的一個步驟：可以是規則或過濾器（`inspection.Stage`）。 |
| 規則（Rule） | 根據請求的外觀特徵（位址、User-Agent、標頭、路徑）做出判定的階段。位於套件 `inspection/checks`。 |
| 過濾器（Filter） | 根據用戶端一段時間內的行為（其計數）做出判定的階段。位於套件 `inspection/filters`。 |
| 判定（Verdict） | 階段做出的決定：允許、拒絕、驗證挑戰或排隊等候（`inspection.Verdict`）。 |
| 遭攔截（Blocked） | 獲得「允許」以外任何判定的請求。 |
| 受信任爬蟲（Trusted crawler） | 透過 DNS 驗證身分的搜尋引擎爬蟲（如 Google、Bing 等）。 |
| 暫時封鎖（Temporary ban） | 當某個階段（通常是過濾器）對訪客發出驗證挑戰時啟動的封鎖；會在一段時間後結束，或在訪客通過驗證碼後解除。 |
| 永久封鎖（Permanent ban） | 不會自行結束、且無法透過驗證碼解除的封鎖：包括升級封鎖、未設到期時間的手動封鎖，或未設到期時間的階段請求封鎖。這類封鎖以及設有到期時間的手動封鎖，皆會推送至[邊緣防火牆](edge-firewalls.md)。 |
| 手動封鎖（Manual ban） | 透過 `actions.BanIP` 建立的封鎖，可設定或不設定到期時間。無法透過驗證碼解除。 |
| 階段請求的封鎖（Stage-requested ban） | 階段在拒絕請求時一併要求的封鎖，例如誘捕陷阱的封鎖：預設為期一天，或不設到期時間。 |

## 防禦層 {#the-layers}

![Shieldon 的防禦層：請求先經過邊緣封鎖清單（Cloudflare、AWS WAF、Google Cloud Armor、Azure WAF）丟棄已遭封鎖的用戶端，接著進入您 Go 應用程式的防火牆中介軟體與檢測管線，回傳允許、拒絕 403、驗證挑戰驗證碼或排隊等候 503；會到期的封鎖保留在應用程式中，而永久封鎖（透過升級封鎖觸發，預設關閉）與手動封鎖則會推送至邊緣。](../../images/layers.svg)

Shieldon 在您的應用程式內部運作，位於您的 handler（處理器）前方。可疑的用戶端會收到驗證碼並遭到暫時封鎖；持續異常者則可能被永久封鎖，而永久封鎖可推送至您的[邊緣防火牆](edge-firewalls.md)，讓該用戶端在抵達您的伺服器之前就被丟棄。

## 檢測管線 {#the-inspection-pipeline}

![請求在檢測管線中的流動方式：各階段依序執行，首先是 IP 規則與儲存的規則，接著是受信任爬蟲、誘捕陷阱、掃描器探測與其他規則，最後是過濾器；第一個回傳判定的階段即決定結果；允許會將請求放行至應用程式，拒絕會回應 403，驗證挑戰會顯示驗證碼並啟動暫時封鎖，排隊等候會回應 503；沒有任何階段做出判定的請求則予以允許。](../../images/pipeline.svg)

每一筆請求都會由 `httpx.VisitorFactory` 轉換為一個 `inspection.Visitor`（包含位址、User-Agent、標頭、Session、HTTP 方法、路徑）。`shieldon.Firewall` 會讓它通過 `inspection.InspectionPipeline`：也就是您所建構的各個階段，依您指定的順序執行。第一個回傳判定的階段即決定結果；通過所有階段的訪客則予以允許（由 `Verdict.Undecided()` 表示此情況）。

PHP 專案所附的預設順序如下，是個不錯的起點：

| 階段 | 建構函式 | 判定依據 |
|---|---|---|
| IP 規則 | `checks.NewIPRule` | IP 允許清單與拒絕清單（位址與 CIDR 網段）。 |
| 規則清單 | `checks.NewRuleListRule` | 儲存在規則儲存區中的允許與封鎖紀錄。 |
| 受信任爬蟲 | `checks.NewTrustedBotRule` | 透過反向與正向 DNS 驗證的搜尋引擎。 |
| 誘捕陷阱 | `checks.NewHoneypotRule` | 對[誘餌 URL](honeypot.md) 的請求。 |
| 掃描器探測 | `checks.NewProbeRule` | [弱點掃描器](scanner-probes.md)常嘗試的路徑。 |
| User-Agent | `checks.NewUserAgentRule` | 要拒絕的 User-Agent 片段。 |
| 標頭 | `checks.NewHeaderRule` | 要拒絕的標頭值，以及請求必須具備的標頭。 |
| 反向 DNS | `checks.NewRDNSRule` | 用戶端的反向 DNS 名稱。PHP 的預設設定中為關閉。 |
| 頻率 | `filters.NewFrequencyFilter` | 每秒、每分鐘、每小時與每天的請求數。 |
| Cookie | `filters.NewCookieFilter` | 用戶端是否執行了設定 Cookie 的指令碼。 |
| Referer | `filters.NewRefererFilter` | 缺少 `Referer` 的請求。 |
| 每個用戶端的 Session 數 | `filters.NewMultiSessionFilter` | 單一用戶端的不同 Session 數量。 |
| 線上訪客 | `filters.NewSessionLimitFilter` | 同時在線的訪客數。 |

請將規則置於過濾器之前：被允許的 IP 或受信任爬蟲會略過其規則之後的所有階段。您沒有建構的階段不會消耗任何資源。`pipeline.Judge` 會檢查階段的排列，並針對 PHP 管理面板所警告的錯誤發出警告（例如將會封鎖的階段放在會允許的階段之前）；詳見[規則元件](rule-components.md)。

## 判定 {#verdicts}

| 判定 | 建構函式 | 訪客從[中介軟體](middleware.md)收到的回應 |
|---|---|---|
| allow | `inspection.Allow` | 進入您的 handler。 |
| deny | `inspection.Deny` | 403 頁面。 |
| challenge | `inspection.Challenge` | 帶有[驗證碼](captcha.md)的 403 頁面。通過驗證後會解除訪客的暫時封鎖、重置其計數，並將其導回原本請求的頁面。 |
| queue | `inspection.Queue` | 表示網站忙碌中的 503 頁面（已達線上人數上限）。 |

`Verdict.VisibleContext()` 是訪客可以看到的內容（`retry_after`、排隊的 `position`）；`Context()` 與 `Detail()` 可能透露您的規則內容，僅供寫入日誌使用。請使用 `IsAllowed()` 檢驗判定，而不要拿它與您自己的值比較：沒有任何階段做出判定的請求，會是一個原因為空的允許判定。

## 規則 {#rules}

- **IP 規則**：IPv4 與 IPv6 位址及 CIDR 網段。允許清單優先；`denyAll` 會拒絕所有未被允許的來源。
- **規則清單**：規則儲存區中的允許與封鎖紀錄（手動允許與封鎖、暫時封鎖，以及由階段請求的封鎖）。
- **受信任爬蟲**：Google、Bing、Yahoo、Yandex、Facebook 與 Twitter（`checks.DefaultTrustedBots()`），以及您自行新增的爬蟲，皆透過反向與正向 DNS 查詢驗證。受信任爬蟲會被允許；冒用其 User-Agent 的偽裝者則會被拒絕。每個驗證結果都會以位址為單位記住，新位址則會在每個用戶端與整體的查詢預算內進行驗證，避免大量偽造爬蟲讓所有請求卡在 DNS 查詢上。請提供一個以 `dns.SystemResolver` 為基礎的 `dns.CachedResolver`。
- **誘捕陷阱**：封鎖請求誘餌 URL 的用戶端；詳見[誘捕陷阱](honeypot.md)。
- **掃描器探測**：拒絕掃描器常嘗試的路徑（例如 `/.env` 或 `/wp-login.php`），並封鎖持續嘗試的用戶端；詳見[掃描器探測](scanner-probes.md)。
- **User-Agent**：要拒絕的 User-Agent 片段（例如 SEO 爬蟲與網頁封存工具），並可選擇拒絕空白的 User-Agent。
- **標頭**：要拒絕的標頭值，以及所有瀏覽器都會送出、請求必須具備的標頭。
- **反向 DNS**：拒絕屬於您所列網域下的主機名稱，並可選擇拒絕沒有主機名稱或主機名稱無法反查回原位址的用戶端。它會對每個新位址進行 DNS 查詢且沒有查詢預算限制，因此請僅在前方已有限制機制時使用，例如 CDN 或代理伺服器的請求頻率限制。

## 過濾器 {#filters}

過濾器會統計每個用戶端的行為，並對超過限制的用戶端發出驗證挑戰：

- **頻率**：每秒、每分鐘、每小時與每天的請求數。每項限制都是 `filters.FrequencyConfig` 中的一個 `*int`；設為 nil 即關閉該項限制，而 `DefaultFrequencyConfig()` 不會設定任何限制，因此請自行設定需要的項目。PHP 專案的預設值分別為 5、60、1,000 與 5,000。
- **Cookie**：由 JavaScript 設定的 Cookie。請在頁面的 `<head>` 中輸出 `CookieFilter.Script(nonce)`；從未執行該指令碼的用戶端會收到驗證挑戰。詳見 [JavaScript Cookie](javascript-cookie.md)。
- **Referer**：缺少 `Referer` 的請求。
- **每個用戶端的 Session 數**：單一用戶端的不同 Session 數量（透過中介軟體的 `SessionID` 選項）。
- **線上訪客**：同時在線的訪客數。超過上限的訪客不會收到驗證挑戰，而是排隊等候（回應 503）。訪客以 Session 計算，因此丟棄 Session Cookie 的機器人每次請求都會佔用一個新名額：請將頻率過濾器放在它前方。

一個用戶端以一個 IPv4 位址或一個 IPv6 網段識別（預設為 `/64`，可透過各過濾器設定中的 `IPv6Prefix` 調整）。計數資料存放在計數器儲存區中，所有伺服器都必須共用此儲存區（詳見[儲存機制](storage.md)）。

## 封鎖 {#bans}

- **暫時封鎖**（`rules.NewTemporaryBans`，透過 `shieldon.WithTemporaryBans` 傳入）。遭某個階段發出驗證挑戰的訪客，會依您指定的秒數遭到封鎖（PHP 預設為一小時），期間每次請求都會看到驗證碼，直到通過驗證或封鎖結束為止。若未設定，驗證挑戰只會持續到觸發限制的時間窗結束為止。
- **升級封鎖**（預設關閉，與 PHP 相同）。將 `rules.DefaultEscalation()`（或 `rules.NewEscalation`）傳給 `checks.NewRuleListRule`：已遭封鎖的訪客若持續在短時間內連續發送請求（10 次請求，每次與前一次間隔不超過 5 秒；暫停 1,800 秒則重新計算），即會被永久封鎖。每筆來自已封鎖訪客的請求都會消耗一次寫入。請謹慎開啟：一般使用者也可能誤觸（例如不斷重新整理驗證挑戰頁面的人、每個畫面發出多個請求的單頁應用程式，或共用同一個位址的眾多使用者）。
- **手動封鎖**透過 `actions.BanIP` 建立；驗證碼無法解除。`actions.UnbanIP` 可解除封鎖，`actions.AllowIP` 可允許某個位址。
- **階段請求的封鎖**。[誘捕陷阱](honeypot.md)與[掃描器探測](scanner-probes.md)會自行封鎖用戶端；您自己的階段也可以這麼做，只要回傳 `inspection.Deny(reason, detail, ctx, inspection.BanFor(3600))`（或 `inspection.BanForGood()`）即可。這些封鎖由您透過 `shieldon.WithRequestedBans` 傳入的 `rules.RequestedBans` 儲存。

封鎖紀錄由規則清單階段讀取。若沒有該階段，暫時封鎖仍會被儲存，但不會有任何機制據以執行。永久封鎖可推送至[邊緣防火牆](edge-firewalls.md)。

## 事件 {#events}

防火牆與各項動作會發送事件（套件 `events`）：`VisitorBlocked`、`IPBanned`、`BanEscalated`、`CaptchaPassed`、`IPUnbanned`、`IPAllowed`、`AllowRevoked`、`CountersReset`、`ExpiredPruned`、`SettingsUpdated` 與 `EdgeSynced`。請透過 `shieldon.WithEvents` 傳入 `dispatch.EventDispatcher`，並以 `dispatch.On` 監聽：

```go
logBlocked := dispatch.On(func(ctx context.Context, e *events.VisitorBlocked) error {
	slog.InfoContext(ctx, "blocked", "ip", e.Visitor.IP(), "reason", e.Verdict.Reason())
	return nil
})
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatch.New(logBlocked)))
```

若要像 PHP 管理面板那樣保留遭攔截請求的日誌，請在這類監聽器中使用 `logs.Repository`（SQL 版本為 `sqlstore.NewLogRepository`）寫入紀錄。

## 延伸閱讀 {#see-also}

- [中介軟體](middleware.md)與[框架](frameworks.md)。
- [設定](configuration.md)：執行時設定與動作。
