# 設定 {#configuration}

[所有文件](README.md)

Shieldon for Go 沒有設定檔：每個階段、儲存區與選項都是建構函式的引數或設定結構（config struct），因此由編譯器負責檢查。本頁列出各階段的選項與預設值。接著說明您自行打造的管理頁面可在網站運作期間變更的執行時設定，以及封鎖與允許位址的動作。最後介紹呈現給訪客的頁面及其翻譯。

## 各個階段 {#the-stages}

每個階段都透過建構函式接收選項；`Default...Config()` 函式會回傳 PHP 專案的預設值，您可以再逐一修改各欄位。未建構的階段不會造成任何負擔。

| 階段 | 建構函式 | 選項與預設值 |
|---|---|---|
| IP 規則 | `checks.NewIPRule(allow, deny, denyAll)` | 位址與 CIDR 網段，支援 IPv4 與 IPv6。允許清單優先；`denyAll` 會拒絕所有未獲允許的來源。 |
| 規則清單 | `checks.NewRuleListRule(ruleStore, clk, escalation)` | `escalation` 為 nil 時永不升級封鎖。傳入指向 `rules.DefaultEscalation()` 的指標時，若連續 10 次請求、每次與前一次間隔不超過 5 秒，即予以永久封鎖；暫停 1,800 秒後重新計算。 |
| 受信任爬蟲 | `checks.NewTrustedBotRule(resolver, counters, clk, cfg)` | `checks.DefaultTrustedBotConfig()`：涵蓋 Google、Bing、Yahoo、Yandex、Facebook 與 Twitter，並拒絕冒充者。每分鐘每個用戶端最多查詢 10 次、總計最多 100 次。已驗證的用戶端會記住一小時，冒充者則記住 5 分鐘。 |
| 誘捕陷阱 | `checks.NewHoneypotRule(traps, cfg)` | `checks.DefaultHoneypotConfig()`：封鎖一天，跨站請求不予封鎖。詳見[誘捕陷阱](honeypot.md)。 |
| 掃描器探測 | `checks.NewProbeRule(catalogue, cfg)` | `checks.DefaultProbeConfig()`：10 分鐘內出現第三次探測時封鎖一天，跨站請求不予封鎖。詳見[掃描器探測](scanner-probes.md)。 |
| User-Agent | `checks.NewUserAgentRule(deny, denyEmpty)` | 要拒絕的 User-Agent 片段，以及是否拒絕空白的 User-Agent。 |
| 標頭 | `checks.NewHeaderRule(deny, require)` | 要拒絕的 `[]checks.HeaderFragments`，以及請求必須具備的標頭名稱。 |
| 反向 DNS | `checks.NewRDNSRule(resolver, deny, requireHostname, requireForwardMatch)` | 要拒絕的網域，以及用戶端是否必須具備能正向解析回原位址的主機名稱。PHP 的預設值為關閉。 |
| 請求頻率 | `filters.NewFrequencyFilter(counters, clk, cfg)` | `filters.DefaultFrequencyConfig()` 會關閉所有限制，請自行設定 `PerSecond`、`PerMinute`、`PerHour` 與 `PerDay`（`*int`）。PHP 版的預設值為 5、60、1,000 與 5,000。 |
| Cookie | `filters.NewCookieFilter(counters, clk, cfg)` | `filters.DefaultCookieConfig()`：Cookie 為 `ssjd=1`，每小時最多允許 5 次未帶此 Cookie 的請求。詳見 [JavaScript Cookie](javascript-cookie.md)。 |
| Referer | `filters.NewRefererFilter(counters, clk, cfg)` | `filters.DefaultRefererConfig()`：每小時最多允許 10 次未帶 `Referer` 的請求。 |
| 每個用戶端的 Session 數 | `filters.NewMultiSessionFilter(counters, cfg)` | `filters.DefaultMultiSessionConfig()`：每個用戶端每小時最多 5 個 Session。 |
| 線上訪客 | `filters.NewSessionLimitFilter(counters, cfg)` | `filters.DefaultSessionLimitConfig()`：上限 1,000 名訪客，每位訪客在最後一次請求後的 300 秒內視為在線。 |

所有過濾器、受信任爬蟲，以及需累積多次請求才會觸發的封鎖，都會以網路區段來計算 IPv6 用戶端。過濾器與受信任爬蟲是在各自設定中的 `IPv6Prefix` 指定。需累積請求的封鎖則由 `rules.NewRequestedBans` 的最後一個引數指定。預設皆為 `/64`。

防火牆透過選項設定判定之後隨之而來的封鎖：

```go
bans, err := rules.NewTemporaryBans(ruleStore, clk, rules.DefaultTemporaryBanSeconds) // an hour
if err != nil {
	log.Fatal(err)
}
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithTemporaryBans(bans),
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)),
)
```

`WithEvents` 會加入事件分派器（dispatcher）（[運作原理](how-it-works.md#events)），`WithClock` 則加入測試用的時鐘（`clock.NewFrozenAt`）。

## 執行時設定 {#run-time-settings}

PHP 專案的管理面板可在網站運作期間變更防火牆，包括封鎖、允許、限制與階段順序。該面板是 Laravel 的功能，但它呼叫的是 Core，而本模組已將這些功能全數移植過來。`settings` 套件保存「設定」頁面所編輯的內容，`actions` 套件則負責執行面板上各個按鈕的操作。您可以在此基礎上打造自己的管理頁面、CLI 或 API。

`settings.DefaultSchema()` 列出 PHP 面板所編輯的每一項設定（`filters.frequency.per_minute`、`bans.temporary_seconds`、`rules.ip.allow`、`captcha.driver`、各邊緣供應商的欄位等），每一項都有型別與範圍限制。`With` 可加入您自己的設定。`settings.Resolve` 會將已儲存的值疊加在您的靜態設定之上，結果再透過具型別的 getter 讀取：

```go
ctx := context.Background()
var db *sqlstore.Database // your database
store := sqlstore.NewSettingsRepository(db)
schema := settings.DefaultSchema()
static := map[string]any{"filters": map[string]any{"frequency": map[string]any{"per_minute": 60}}}

box, err := settings.NewAESGCMBox([]byte(os.Getenv("SHIELDON_SETTINGS_KEY"))) // 32 bytes
if err != nil {
	log.Fatal(err)
}
update := actions.NewUpdateSettings(store, schema, actions.UpdateSettingsConfig{Static: static, Secrets: box})
current, err := update.Update(ctx, map[string]any{"filters.frequency.per_minute": 30}, nil)
if err != nil {
	log.Fatal(err) // an *settings.InvalidSettingError names the setting
}
perMinute, err := current.NullableInt("filters.frequency.per_minute", nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(*perMinute)
```

- 若某個值不符合結構定義（schema），會回傳 `*settings.InvalidSettingError`。其 `Key` 會指出是哪一項設定，並包裝 `settings.ErrInvalidSetting`。
- 憑證（各邊緣供應商的密鑰）一律先經 `settings.SecretBox` 密封後才儲存。`settings.NewAESGCMBox` 以 AES-256-GCM 進行密封，使用一把 32 位元組的金鑰，請將這把金鑰存放在資料庫之外。`Settings.Secret` 則用來開啟密封的值。以其他金鑰密封的值會讀取為 `settings.ErrUnreadableSecret`，絕不會變成亂碼。
- 共用設定資料表的 PHP 與 Go 服務無法開啟彼此的憑證：PHP 以 Laravel 的 encrypter 密封，`AESGCMBox` 則以 `aesgcm1:` 加上 AES-256-GCM 密封。請為兩者提供雙方都能開啟的 `SecretBox`（例如呼叫同一個 KMS 的實作），或將憑證保存在靜態設定中。一般設定則可直接共用。
- `UpdateSettingsConfig.Check` 會對即將儲存的設定執行您自訂的檢查，並可拒絕儲存。
- 設定變更時，請依解析後的設定重新建構各階段；防火牆本身不保存任何設定。

## 動作 {#actions}

每個動作都透過建構函式接收所需的儲存區，並會分派對應的事件（傳入 nil 分派器即不分派）。每個動作也會驗證輸入，錯誤會包裝 `actions.ErrInvalidArgument`：

| 動作 | 功能 | 事件 |
|---|---|---|
| `NewBanIP(...).Ban(ctx, ip)`、`.BanFor(ctx, ip, seconds)` | 封鎖位址，可永久封鎖或封鎖一段時間。 | `IPBanned` |
| `NewUnbanIP(...).Unban(ctx, ip)` | 解除封鎖。 | `IPUnbanned` |
| `NewAllowIP(...).Allow(ctx, ip)`、`.AllowFor(...)` | 允許位址略過所有階段。 | `IPAllowed` |
| `NewRevokeAllow(...).Revoke(ctx, ip)` | 撤銷允許。 | `AllowRevoked` |
| `NewResetCounters(...).Reset(ctx, ip)` | 將用戶端的計數歸零重新計算。 | `CountersReset` |
| `NewResolveChallenge(...).Resolve(...)` | 檢查驗證碼答案並解除暫時封鎖。 | `CaptchaPassed` |
| `NewPruneExpired(...).Prune(ctx, &days)` | 清理已過期的規則與舊日誌。 | `ExpiredPruned` |
| `NewUpdateSettings(...).Update(ctx, values, forget)` | 驗證並儲存設定。 | `SettingsUpdated` |
| `NewArrangePipeline(...).Arrange(...)` | 通過順序檢查後，儲存階段順序與開關。 | `SettingsUpdated` |
| `NewKeepOffEdge(...).Keep(ctx, ranges)` | 將指定網段排除在邊緣封鎖清單之外。 | `SettingsUpdated` |
| `NewSyncEdge(...).Sync(ctx, dryRun)` | 執行邊緣同步並加以記錄。 | `EdgeSynced` |

手動封鎖絕不會因通過驗證碼而解除。無論是否設有到期時間，手動封鎖都會推送至[邊緣防火牆](edge-firewalls.md)。

## 頁面與翻譯 {#pages-and-translations}

[中介軟體](middleware.md#the-pages)會以 `middleware.DefaultRender` 輸出封鎖頁面（403，排隊等候時為 503）與驗證挑戰頁面，兩者皆為簡單的英文頁面。若要配合網站的外觀與語言：

- `Options.Render` 接收一個 `middleware.RenderFunc`，依據 `middleware.Page` 以您自己的範本輸出頁面。
- `Options.FormOptions` 會針對每個請求回傳三項內容：驗證碼的語言（`Locale`，例如 `zh_TW`）、頁面的 CSP nonce，以及依鍵值指定的驗證碼文字（`image.label`、`pow.working`、`slider.hint` 等）。缺少的鍵會退回驅動程式內建的英文文字。相同的語言與 nonce 也會傳給頁面。
- [警報](alerts.md#wording)的文字取自 `alerts.ComposerConfig.Messages` 或 `MessagesFunc`。

## 延伸閱讀 {#see-also}

- [運作原理](how-it-works.md)：各階段的判定依據。
- [規則元件](rule-components.md)：執行時的階段順序。
- [擴充功能](extending.md#your-own-settings)：加入自訂設定。
