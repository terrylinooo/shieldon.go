# 擴充功能 {#extending}

[所有文件](README.md)

Shieldon 在幾個明確的擴充點上設計為可供擴充。本頁說明如何撰寫自己的階段並為順序檢查提供描述、如何從階段要求封鎖、新增驗證碼驅動程式、新增設定，以及替換儲存區與警報通知管道。

## 自訂階段 {#your-own-stage}

實作 `inspection.Stage`（只有一個方法 `Inspect`），並將它與其他階段一起傳給 `inspection.NewInspectionPipeline`。若該階段會針對每位訪客計數，也請一併實作 `inspection.Resettable`，讓訪客通過驗證碼後能重新開始計數。請為其判定使用 `enums.ReasonCustomRule`，並在詳細資訊（detail）中註明是哪一條規則符合：如此日誌會同時記錄這兩項資訊，而內建的原因代碼則保留給內建階段使用。

```go
// BlockWpLoginProbes denies requests for WordPress's login page on a site
// that runs no WordPress.
type BlockWpLoginProbes struct{}

func (BlockWpLoginProbes) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	if strings.HasPrefix(visitor.NormalizedPath(), "/wp-login.php") {
		return inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, nil), nil
	}
	return nil, nil
}
```

回傳 `nil, nil` 表示交由下一個階段判定；只有在確實發生失敗時（例如儲存區錯誤、查詢失敗、context 已結束）才回傳錯誤：錯誤會中止檢測管線，中介軟體則回應 503。若沒有任何階段做出判定，檢測管線的判定為 `inspection.Undecided()`，其動作為允許：請以 `IsAllowed()` 或其 `Action()` 檢查判定，切勿拿它與您自行建立的判定比較。請以 `NormalizedPath()` 讀取路徑（已解碼，並已處理 `//`、`.` 與 `..`），讓 `/x/../wp-login.php` 這類路徑無法蒙混過關。

一般的階段會以其型別名稱（`inspection.TypeName`）顯示在[排列配置](rule-components.md)中，可在其中調整順序與關閉，且永遠不會受到順序檢查的評判。

### 描述您的階段 {#describing-your-stage}

若要為階段提供 id、名稱、說明、選項以及它會做出的判定，請改為實作 `inspection.DescribedStage`：`Describe` 不得讀取其接收者（receiver），如此即使階段已關閉，也能在不建構它的情況下取得描述。id 是儲存的順序中用來指稱該階段的名稱（以一個小寫字母開頭，後接小寫字母、數字、`_`、`.` 與 `-`，最長 64 個字元），因此一經發布就請保持不變；[順序檢查](rule-components.md#the-order-check)會依據階段的類型、判定與成本來評判它。

```go
// BlockCountries denies the countries Cloudflare names in CF-IPCountry.
// Trust that header only behind Cloudflare (httpx.ForEdge).
type BlockCountries struct {
	Blocked []string // ISO codes, such as "XX"
}

func (*BlockCountries) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:           "app.countries",
		Name:         "Countries",
		Description:  "Denies requests from the blocked countries, by Cloudflare's CF-IPCountry header.",
		Kind:         enums.StageKindRule,
		Verdicts:     []enums.Action{enums.ActionDeny},
		Cost:         enums.StageCostMemory,
		Settings:     []string{"app.countries."},
		Translations: map[string]inspection.Translation{"zh_TW": {Name: "國家"}},
	}
}

func (s *BlockCountries) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	country, _ := visitor.Header("CF-IPCountry")
	if slices.Contains(s.Blocked, strings.ToUpper(country)) {
		return inspection.Deny(enums.ReasonCustomRule, "country "+country, nil, nil), nil
	}
	return nil, nil
}
```

描述中的承諾會被實際依賴：`Verdicts` 必須列出 `Inspect` 可能回傳的所有動作；而 `enums.StageCostMemory` 則承諾 `Inspect` 只讀取請求且沒有任何副作用（不使用儲存區、計數器或網路），因為 [dry run（模擬執行）](rule-components.md#try-a-request)會以虛構的請求執行它。`Settings` 列出作為其選項的設定鍵前綴（請將這些設定加入[您的設定結構定義](#your-own-settings)）。`inspection.NewStageDescription` 會檢查描述，並回傳不正確的描述所會造成的錯誤。

### 要求封鎖 {#asking-for-a-ban}

階段可以要求防火牆封鎖訪客，就如同誘捕陷阱與掃描器探測的做法：回傳附帶 `inspection.BanRequest` 的拒絕判定，並以 `Bans: true` 描述該階段，如此當它排在會放行訪客的階段之前時，順序檢查就會發出警告。

```go
ban, err := inspection.BanFor(3600)
if err != nil {
	log.Fatal(err)
}
ban, err = ban.WaitingFor(3, 600) // the third such request within 600 seconds
if err != nil {
	log.Fatal(err)
}
verdict := inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, &ban)
```

`inspection.BanForGood()` 會施以永久封鎖。防火牆會透過您以 `shieldon.WithRequestedBans` 傳入的 `rules.RequestedBans` 儲存封鎖；若有計數器儲存區，它會計算封鎖所等待的請求次數。內部位址永遠不會被封鎖。封鎖會以 `stage_ban` 發出[警報](alerts.md)；永久封鎖則會推送至[邊緣防火牆](edge-firewalls.md)。

## 自訂驗證碼 {#your-own-captcha}

實作 `captcha.Captcha`：`Form(ctx, visitor, options)` 回傳放在驗證挑戰表單中的欄位與指令碼，所有值皆須經過跳脫處理；`Verify(ctx, visitor, input)` 則回報送出的欄位是否通過驗證，任何錯誤都視為失敗，絕不會視為通過。兩次呼叫之間請勿保留任何狀態，因為表單與答案可能會送達不同的伺服器。請將驅動程式以 `Options.Captcha` 傳給中介軟體。

若驅動程式的表單需要樣式，也請實作 `captcha.HasStyles`；中介軟體會將樣式連同 CSP nonce 放入頁面的 `<head>` 中（請參閱[中介軟體](middleware.md#the-pages)）。其文字請使用 `options.TextOr(key, def)`，並將鍵值放在專屬的前綴之下，讓頁面可以翻譯這些文字。

## 自訂設定 {#your-own-settings}

將您自己的設定加入設定結構定義（schema），即可在執行時編輯這些設定，並以與 Shieldon 設定相同的方式進行驗證：

```go
blocked, err := settings.NewSetting("app.countries.blocked", enums.SettingTypeStrings, settings.Bounds{})
if err != nil {
	log.Fatal(err)
}
schema := settings.DefaultSchema().With(blocked)
```

`settings.Bounds` 可接受整數的最小值與最大值、字串的格式樣式（pattern），或一組可選值清單。

## 其他儲存區與通知管道 {#other-stores-and-channels}

- 每個儲存區都是一個介面：`rules.RuleRepository`、`contracts.CounterStore`、`logs.Repository`、`contracts.SettingsRepository`、`edge.StateRepository` 與 `components.Repository`。實作其中之一，即可將該狀態保存在其他地方；[儲存機制](storage.md)列出了內建提供的實作。`cachestore.NewCounterStore` 接受任何 `contracts.Cache`（`Get`、具 TTL 的 `Set`、`Delete`），這通常比自行撰寫計數器儲存區省事得多。
- 若要新增其他警報通知管道，請實作 `alerts.Sender`，並以 `alerts.Channel{Name: "...", Sender: ...}` 的形式傳給 `alerts.NewChannels`；若要透過其他 HTTP 用戶端發送，請實作 `alerts.WebhookPoster`。請參閱[警報](alerts.md#channels)。
- 事件（`events` 套件）會送往任何 `contracts.EventDispatcher`；`dispatch.New` 是內建提供的實作。請參閱[運作原理](how-it-works.md#events)。

## 延伸閱讀 {#see-also}

- [運作原理](how-it-works.md)：您的階段所加入的檢測管線。
- [規則元件](rule-components.md)：順序檢查與 dry run（模擬執行）。
- [不使用中介軟體](without-middleware.md)：自行依據判定採取動作。
