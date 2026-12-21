# 規則元件 {#rule-components}

[所有文件](README.md)

PHP 專案的管理面板有一個**規則元件**頁面：可以安排檢測階段的順序、開啟或關閉階段、在儲存前檢查每一種順序、無需撰寫程式碼即可建立元件，並試跑範例請求。Go 移植版沒有移植這個面板，但面板用到的所有功能都已移植，分別位於 `pipeline` 套件（排列配置、順序檢查、dry run（模擬執行））與 `components` 套件（元件）。本頁說明如何在您自己的管理頁面、CLI 或部署檢查中使用它們。各階段本身的說明請參閱[運作原理](how-it-works.md)。

## 順序從何而來 {#where-the-order-comes-from}

各個階段由您的程式碼建構，預設就是您想要的順序。`pipeline.Layout` 會在執行時把儲存的內容套用在這個順序上。相關設定共有三項，只記錄與您程式碼不同的部分：

- `pipeline.order`（`pipeline.SettingOrder`）：順序，只有在與預設不同時才會儲存。
- `pipeline.enabled` 與 `pipeline.disabled`（`SettingEnabled`、`SettingDisabled`）：與預設狀態相反、被改為開啟或關閉的階段。從未切換過的階段會一直依照您的程式碼運作。

```go
// The stages your code builds, in the order you want by default.
configured := []inspection.Stage{ipRule, ruleList, userAgents, frequency}

entryOf := func(s inspection.Stage, enabled bool) pipeline.Entry {
	name := inspection.TypeName(s)
	source := enums.StageSourceApp
	if pipeline.IsBuiltin(name) {
		source = enums.StageSourceBuiltin
	}
	return pipeline.Entry{Stage: inspection.Describe(s), Source: source, Enabled: enabled, TypeName: name}
}
var entries, builtins []pipeline.Entry
for _, s := range configured {
	entries = append(entries, entryOf(s, true))
}
for _, s := range pipeline.BuiltinStages() {
	builtins = append(builtins, entryOf(s, false))
}
// What your admin page stored over it (pipeline.SettingOrder,
// SettingEnabled and SettingDisabled); the zero Stored is nothing.
layout, err := pipeline.Arrange(entries, builtins, nil, pipeline.Stored{})
if err != nil {
	log.Fatal(err)
}
fmt.Println(layout.IDs())
```

這會列出所有階段。您的程式碼沒有納入的階段會顯示為關閉，並排在預設順序中位於它前面的那個內建階段之後：

```text
[ip rule_list trusted_bots honeypot probes user_agent header rdns frequency cookie referer multi_session session_limit]
```

- 若沒有儲存任何內容，已設定的階段會依程式碼中的順序執行。
- 已儲存的順序會被保留。之後才新增的階段，會放在預設順序中位於它前面的那個階段之後；已不存在的階段則會被略去，並列在 `layout.Unknown()` 中。
- 列在 `pipeline.disabled` 的階段為關閉，列在 `pipeline.enabled` 的階段為開啟；其餘階段則在您的程式碼有設定它時才開啟。

請用您設定的 `Strings` getter 將儲存的值讀入 `pipeline.Stored`，再以已開啟的階段建構管線：

```go
// Build the pipeline from the stages switched on, in their order.
byID := map[string]inspection.Stage{}
for _, s := range configured {
	byID[inspection.Describe(s).ID] = s
}
var stages []inspection.Stage
for _, entry := range layout.Enabled() {
	if stage, ok := byID[entry.ID()]; ok {
		stages = append(stages, stage)
	}
}
p := inspection.NewInspectionPipeline(stages...)
```

如果某個已開啟的階段不是由您的程式碼建構（也就是沒有列在 `configured` 中的內建階段），也必須在這裡一併建構；`entry.TypeName` 會指出是哪一個。`layout.Reset()` 會傳回單純由您的程式碼產生的排列配置，`layout.ToSettings()` 則會傳回儲存某個排列配置所需的設定。

## 順序檢查 {#the-order-check}

`pipeline.Judge(layout, temporaryBans)` 會在儲存前檢查某個順序。含有錯誤的順序應予以拒絕；警告則會顯示出來，但仍允許儲存。只有會說明自身行為的階段（[`inspection.DescribedStage`](extending.md#describing-your-stage)）才會納入檢查。

```go
// Move the frequency filter above the IP rule: refused.
order := []string{"frequency", "ip", "rule_list", "user_agent"}
for _, id := range layout.IDs() {
	if !layout.IsEnabled(id) {
		order = append(order, id)
	}
}
next, err := layout.Rearranged(order, []string{"trusted_bots", "honeypot", "probes", "header", "rdns", "cookie", "referer", "multi_session", "session_limit"})
if err != nil {
	log.Fatal(err)
}
for _, finding := range pipeline.Judge(next, true) {
	fmt.Println(finding.Severity(), finding.Problem, finding.Stage, finding.Other)
}
```

```text
error allow_after_filter ip frequency
error allow_after_filter rule_list frequency
warning deny_after_filter user_agent frequency
```

有些規則適用於任何階段，依據的是階段自述的行為：

| 檢查結果 | 類型 | 原因 |
|---|---|---|
| `allow_after_filter`、`custom_allow_after_filter`：可允許請求的階段排在過濾器之後執行 | 對 Shieldon 內建的階段為錯誤；對元件或您自己的階段為警告 | 它放行的訪客會先被計數，甚至可能先收到驗證挑戰。 |
| `deny_after_filter`：會拒絕請求或發出驗證挑戰的階段（不是過濾器，且無法允許請求）排在過濾器之後執行 | 警告 | 請求會先被計數，過濾器可能搶先對它發出驗證挑戰或加以封鎖。 |
| `costly_before_cheap`：無法允許請求的 DNS 查詢，排在成本較低、會拒絕請求的階段之前執行 | 警告 | 原本會被低成本階段拒絕的請求，會白白多耗一次查詢。 |
| `nothing_enabled`：所有階段皆為關閉 | 警告 | 所有請求都會被放行。 |

另一些規則則依階段 id，確保 Shieldon 內建的階段符合管理員的預期：

| 檢查結果 | 類型 | 原因 |
|---|---|---|
| `manual_rules_shadowed`：儲存的規則（`rule_list`）排在 IP 規則以外的某個會攔截請求的階段（不是過濾器）之後執行 | 錯誤 | 已允許的位址仍可能遭到攔截。 |
| `bans_skipped`、`custom_bans_skipped`：IP 規則以外、可允許請求的階段排在儲存的規則之前執行 | 對受信任爬蟲為錯誤；對元件或您自己的階段為警告 | 被它放行的對象會略過手動封鎖與暫時封鎖。 |
| `allow_list_shadowed`：IP 規則（`ip`）排在儲存的規則以外的某個會攔截請求的階段之後執行 | 錯誤 | 它的允許清單不再具有優先權。 |
| `bans_over_allow_list`：儲存的規則排在 IP 規則之前執行 | 警告 | 封鎖會優先於 IP 允許清單。 |
| `custom_allow_before_ip`：可允許請求的元件或您自己的階段排在 IP 規則之前執行 | 警告 | 被它放行的對象會略過 IP 拒絕清單。 |
| `crawlers_blocked`：除了 IP 規則、儲存的規則與會要求封鎖的階段之外，某個會攔截請求的階段（不是過濾器）排在受信任爬蟲之前執行 | 警告 | 符合條件的真正搜尋引擎，會在通過驗證前就遭到攔截。 |
| `ban_before_allow`：會要求封鎖的階段（誘捕陷阱、掃描器探測）排在 IP 規則與儲存的規則以外、可允許請求的階段之前執行 | 警告 | 原本會被該階段放行的對象（例如受信任爬蟲）反而會遭到封鎖。 |
| `session_limit_unguarded`：線上人數限制執行時，前面沒有頻率過濾器 | 警告 | 捨棄 Cookie 的機器人每發出一次請求就會佔用一個名額。 |
| `stored_rules_off`：已開啟暫時封鎖，但儲存的規則為關閉 | 警告 | 封鎖會被儲存，卻沒有任何階段依此採取行動。 |

會放寬防火牆防護的警告（`custom_bans_skipped`、`custom_allow_before_ip`、`stored_rules_off`、`nothing_enabled`），其 `enums.OrderProblem` 的 `NeedsConfirmation()` 會回報需要確認：PHP 面板會在儲存前要求再次輸入密碼，您自己的管理頁面也應該要求使用者確認。

因此，請維持預設的安排，將[誘捕陷阱](honeypot.md)與[掃描器探測](scanner-probes.md#hits-that-do-not-ban)放在 IP 規則、儲存的規則與受信任爬蟲之後。

## 儲存順序 {#saving-an-order}

`actions.NewArrangePipeline(update).Arrange(ctx, layout, order, disabled, temporaryBans)` 會檢查新的順序，透過 `actions.UpdateSettings`（[設定](configuration.md#run-time-settings)）加以儲存，再傳回目前生效的排列配置及警告。含有錯誤的順序會傳回一個列出所有檢查結果的 `*pipeline.RefusedError`；若順序沒有將每個階段恰好列出一次，則會傳回一個包裝了 `pipeline.ErrInvalidArgument` 的錯誤。此動作會發送 `events.SettingsUpdated` 事件，讓您的監聽器可以重新建構管線。

兩個人同時儲存時，各自都通過檢查，合起來卻可能存入任一次檢查都不會允許的結果：若有多位管理員或多台伺服器可能同時儲存，請在您自己的鎖（資料庫鎖或 Redis 鎖）之下執行 `Arrange`。

## 無需撰寫程式碼的元件 {#components-built-without-code}

元件是由資料建構而成的階段，內容包括：名稱、用途、1 到 20 個條件、請求必須符合全部條件或任一條件，以及要採取的動作（允許、拒絕或驗證挑戰）。條件可以讀取路徑、HTTP 方法、標頭（有送出、等於、包含）、User-Agent（包含、等於）或位址（位於某個 IPv4 或 IPv6 範圍內），並且可以設為反向條件。

```go
condition, err := components.NewCondition(enums.ConditionFieldPath, enums.ConditionOperatorPrefix, "/admin", "", false)
if err != nil {
	log.Fatal(err)
}
office, err := components.NewCondition(enums.ConditionFieldIP, enums.ConditionOperatorInRange, "198.51.100.0/24", "", true)
if err != nil {
	log.Fatal(err)
}
component, err := components.NewComponent("Admin from the office only", "Denies /admin to everyone outside the office.",
	enums.ComponentMatchAll, enums.ComponentActionDeny, []*components.Condition{condition, office})
if err != nil {
	log.Fatal(err)
}
component, err = component.WithID(1) // the id your store gave it
if err != nil {
	log.Fatal(err)
}
adminOnly := components.NewStage(component) // stage id "component:1"
```

- `components.FromValues` 會從解碼後的 JSON（也就是管理表單送出的格式）讀取元件，若有問題則傳回 `*components.InvalidComponentError`，並指出出錯的欄位（`conditions.2.value`）。
- 請將元件保存在您自己實作 `components.Repository` 的儲存區中；本模組並未提供存放元件的資料表。將元件以 `Source: enums.StageSourcePanel` 並附上其 `Component` 的項目形式，作為第三個引數傳給 `pipeline.Arrange`，元件就能像其他階段一樣調整順序與開關。新建立的元件預設為關閉。
- 被元件攔截的請求，會以原因 `custom_rule` 記錄，並以元件名稱作為詳細資訊。

### 路徑如何比對 {#how-a-path-is-matched}

- 請求的路徑會以兩種形式讀取：路由器比對時的形式（`Visitor.RouterPath`），以及解析後將 `//`、`.` 與 `..` 收合的形式（`Visitor.NormalizedPath`）。會拒絕請求或發出驗證挑戰的元件，只要條件在任一種形式下成立即算符合，因此 `/x/../admin` 仍會被針對 `/admin` 的拒絕條件攔截；會允許請求的元件，則必須在兩種形式下都成立才算符合，因此 `/x/../webhooks` 無法借用為 `/webhooks` 撰寫的允許條件。反向的路徑條件也遵循相同規則。
- 條件中的路徑必須以解析後的形式撰寫（含有 `%` 跳脫字元、`//`、`.`、`..` 或結尾 `/` 的路徑會被拒絕）。
- 「等於」會比對整個路徑；「開頭為」則以路徑區段為界，因此 `/webhooks` 會符合 `/webhooks` 與 `/webhooks/github`，但不會符合 `/webhooksevil`；模式中的 `*` 代表任意長度的字元序列，也包含 `/`。
- 方法設為 `GET` 時，也會符合 `HEAD`。

元件不支援正規表示式，因此任何條件都不會拖慢執行速度；每個模式最多可包含 8 個 `*`。

元件無法讀取查詢字串或請求本文（`Visitor` 兩者都不保存）。條件無法表達的需求，請撰寫[您自己的階段](extending.md#your-own-stage)。

## 試跑請求 {#try-a-request}

`pipeline.NewTrial` 會讓範例請求通過某個排列配置，並指出會由哪個階段做出判定以及原因：

```go
trial := pipeline.NewTrial(func(entry pipeline.Entry) (inspection.Stage, error) {
	if entry.Component != nil {
		return components.NewStage(entry.Component), nil
	}
	return byID[entry.ID()], nil
})
sample, err := inspection.NewVisitor(inspection.VisitorParams{IP: "192.0.2.10", Method: "GET", Path: "/", UserAgent: "curl/8.5"})
if err != nil {
	log.Fatal(err)
}
result, err := trial.Run(ctx, layout, sample)
if err != nil {
	log.Fatal(err)
}
fmt.Println(result.Stage, result.Verdict.Action(), result.Skipped)
```

假設有一條拒絕 `curl` 的 User-Agent 規則，這段程式會輸出 `user_agent deny [rule_list]`。只有在記憶體內檢查的階段會執行（IP、User-Agent 與標頭規則、誘捕陷阱、探測陷阱以及元件）：儲存的規則、受信任爬蟲、反向 DNS 規則與過濾器都會略過，因此試跑不會計數、不會儲存任何資料，也不會進行任何查詢。`result.Skipped` 會列出在做出判定前被略過的階段，因為實際的請求有可能在那些階段就已被判定。

## 延伸閱讀 {#see-also}

- [運作原理](how-it-works.md)：各個階段及其判定。
- [擴充功能](extending.md)：您自己的階段；只要這些階段會說明自身行為，順序檢查就會將其納入檢查。
