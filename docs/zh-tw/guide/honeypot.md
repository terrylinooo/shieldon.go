# 誘捕陷阱 {#honeypot}

[所有文件](README.md)

掃描器會從網站的指令碼中擷取 API 端點，再逐一嘗試。誘捕陷阱就是刻意提供一些端點讓它們找到：這些誘餌 URL 看起來像付款、訂單與帳號相關的端點，藏在您建置後的 JavaScript 中，一般使用者永遠不會請求它們。

![誘捕陷阱：TrapGenerator 將誘餌路徑寫入 shieldon-honeypot.json；您的建置流程把指名這些路徑的誘餌程式碼放進建置後的 JavaScript；請求誘餌的掃描器會遭到拒絕並被封鎖，而跨站的瀏覽器請求預設只會被拒絕並記錄，不會被封鎖。](../../images/honeypot.svg)

## 設定方式 {#setting-it-up}

使用 `honeypot.TrapGenerator` 產生一次陷阱檔案，並以 `honeypot.TrapFile` 儲存。將 `checks.HoneypotRule` 放入檢測管線，位置在 IP 規則、已儲存的規則與受信任爬蟲之後，並為防火牆提供一個 `rules.RequestedBans`，用來儲存該階段要求的封鎖：

```go
traps := honeypot.NewTrapFile("/var/lib/myapp/shieldon-honeypot.json")
if !traps.Exists() {
	// 12 traps from the default keywords, drawn with crypto/rand.
	set, err := honeypot.NewTrapGenerator(nil).Generate(12, honeypot.DefaultKeywords(), nil, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	if err := traps.Write(set); err != nil {
		log.Fatal(err)
	}
}

day := int64(86400) // nil bans for good
trapRule, err := checks.NewHoneypotRule(traps, checks.HoneypotConfig{BanSeconds: &day})
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), trapRule /* ... */)
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, nil, 64)))
```

您的建置流程必須把這些路徑放進指令碼中：`traps.Load().Traps()` 會列出這些路徑（檔案不存在或無法使用時，`Load` 會回傳 nil，`Problem()` 則會說明原因）。產生器的第三個參數可用來排除您的應用程式實際提供服務的路徑。每筆請求無論是否有對應的路由，都必須送達防火牆，因此請用[中介軟體](middleware.md)包住整個路由器。

## 陷阱的作用 {#what-a-trap-does}

對陷阱發出的請求，無論使用何種 HTTP 方法，都會遭到拒絕，且該位址會被封鎖 `BanSeconds`（預設為一天；設為 nil 則為永久封鎖，同時也會推送至[邊緣防火牆](edge-firewalls.md)）。此請求會以原因 `honeypot` 記錄至日誌，並以 `honeypot_ban` 發出[警報](alerts.md)。

## 不會觸發封鎖的命中 {#hits-that-do-not-ban}

有些命中只會被拒絕而不會遭到封鎖，因此沒有人能利用誘捕陷阱來對付您自己的訪客：

- 並非網站自身指令碼所發出的瀏覽器請求：只有 `Sec-Fetch-Site` 為 `same-origin`（或 `none`）、`Sec-Fetch-Dest` 為 `empty`、`Sec-Fetch-Mode` 為 `cors`（或 `same-origin`），且未帶 `Sec-Purpose` 的請求才會被封鎖。其他網站上指向陷阱的 `<img>`、指向陷阱的連結，以及使用者所張貼 HTML 中的 `<a ping>` 或 `<link rel=prefetch>`，都不會讓任何人遭到封鎖。完全不帶這些標頭的請求（掃描器、指令碼、命令列用戶端）會被封鎖，除非它送出了 `Sec-Purpose`。

  這些標頭只是用戶端的片面說詞：每次請求都送出 `Sec-Fetch-Site: cross-site` 的掃描器能逃過封鎖（不過每次對陷阱的請求仍會被拒絕）。設定 `BanCrossSite: true` 也會封鎖這類請求，但代價是重新暴露於預設行為所防範的攻擊：您的訪客開啟的任何頁面，都可能在 `<img>` 中放入陷阱，讓他們遭到封鎖。請參閱[封鎖為其他網站發出的請求](cross-site-bans.md)。
- 內部位址（loopback、私有網段、CGNAT）。若位於您尚未告知中介軟體的代理伺服器後方，每個用戶端看起來都會是該代理伺服器；封鎖它就等於封鎖所有人。請先設定受信任的代理伺服器。
- 用戶端若宣稱使用爬蟲的 User-Agent，但受信任爬蟲階段無法驗證其身分，最多只會被封鎖 10 分鐘（請在 `Crawlers` 中傳入這些爬蟲，並將受信任爬蟲階段置於誘捕陷阱之前）。

## 管理陷阱 {#managing-the-traps}

若要輪替陷阱，請寫入新的檔案、重新建置前端，並將兩者一起部署。該階段會在下一筆請求時讀取新的或經過修改的陷阱檔案。請將陷阱檔案隨部署一併發布，讓每台伺服器都擁有相同的陷阱。

## 延伸閱讀 {#see-also}

- [掃描器探測](scanner-probes.md)：另一個會封鎖掃描器的階段。
- [運作原理](how-it-works.md#bans)。
