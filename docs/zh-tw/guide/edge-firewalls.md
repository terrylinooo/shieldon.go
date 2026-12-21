# 邊緣防火牆 {#edge-firewalls}

[所有文件](README.md)

Shieldon 負責判斷誰該被封鎖，而邊緣防火牆（Cloudflare、AWS WAF、Google Cloud Armor、Azure WAF）則能在這些用戶端抵達您的伺服器之前就將其丟棄。`edge` 套件會將永久封鎖推送至邊緣防火牆。整個過程不需要任何雲端 SDK：各驅動程式透過任意 `*http.Client` 直接呼叫供應商的 REST API，並自行簽署請求（AWS SigV4、Google 服務帳戶 JWT、Azure 用戶端憑證）。

- [推送的內容](#what-is-pushed)
- [執行同步](#running-the-sync)
- [供應商](#providers)
- [位於邊緣層後方時的用戶端真實 IP](#the-real-client-ip-behind-an-edge)

## 推送的內容 {#what-is-pushed}

- **永久封鎖與手動封鎖**：包括所有手動封鎖（無論是否設有到期時間）、升級為永久封鎖的暫時封鎖，以及由階段要求的永久封鎖。由階段要求但設有到期時間的封鎖不會被推送。
- **暫時封鎖保留在應用程式中**。防火牆會對這些訪客發出驗證挑戰，訪客通過驗證碼後即可解除封鎖；若用戶端在邊緣層就被丟棄，便永遠沒有機會完成驗證。
- **先推送手動封鎖，再依序推送最新的封鎖，直到達到上限為止**（即 `NewDesiredBlocklist` 的 `maxEntries`），因此自動封鎖絕不會擠掉手動封鎖的位置。請將此上限維持在供應商的限制之內。

只要某筆項目與下列任一者有任何位址重疊，就絕不會被推送：特殊用途網段（私有、loopback、link-local、CGNAT、文件用、多點傳播、保留位址）、您傳給 `edge.NewSafety` 的 `neverBlock` 清單（您的伺服器、負載平衡器、辦公室）、IP 允許清單（`allowed`），或經受信任爬蟲階段驗證過的爬蟲（將 `trustedBotRule.IsVerified` 作為 `NewSafety` 的第三個引數傳入）。

## 執行同步 {#running-the-sync}

每次執行時，系統會讀取供應商端的清單，與應存在的封鎖項目比對後套用差異，因此已解除或已到期的封鎖會從清單中移除；某次執行失敗、服務中斷或有人手動編輯清單，也都會在下一次執行時自動修正。Shieldon 會移除所有不是由它放入的項目，因此**請為 Shieldon 準備一份專屬清單**，並以一條 WAF 規則封鎖該清單。請透過 cron 執行同步，例如每五分鐘一次，絕不要放在請求路徑上執行：

```go
ctx := context.Background()
var ruleStore rules.RuleRepository // your rule store

safety, err := edge.NewSafety([]string{"198.51.100.10", "2001:db8::10"}, []string{"127.0.0.1"}, nil)
if err != nil {
	log.Fatal(err)
}
desired, err := edge.NewDesiredBlocklist(ruleStore, safety, 5000)
if err != nil {
	log.Fatal(err)
}
providers := edge.FromSettings(edge.NewHTTPSender(nil), map[string]any{
	"cloudflare_api_token":  os.Getenv("SHIELDON_CLOUDFLARE_API_TOKEN"),
	"cloudflare_account_id": os.Getenv("SHIELDON_CLOUDFLARE_ACCOUNT_ID"),
	"cloudflare_list_id":    os.Getenv("SHIELDON_CLOUDFLARE_LIST_ID"),
}, nil, nil)
sync, err := edge.NewSync(desired, providers)
if err != nil {
	log.Fatal(err)
}
dryRun := len(os.Args) > 1 && os.Args[1] == "--dry-run"
for _, result := range sync.Run(ctx, dryRun) {
	fmt.Println(result.Summary())
}
```

- `Run` 永遠不會整體失敗：每個供應商的 `edge.SyncResult` 會說明有哪些變更，失敗時也會說明原因，且憑證內容會被遮蔽。`dryRun` 只會計算差異，不會做任何變更。
- 每份清單同一時間只能執行一個同步作業。
- `actions.SyncEdge` 會執行相同的同步，將每次的結果記錄到邊緣狀態儲存區（`sqlstore.NewEdgeStateRepository`），並派送 `events.EdgeSynced` 事件。`actions.KeepOffEdge` 則會將網段加入已儲存的 `edge.never_block` 設定中。

## 供應商 {#providers}

`edge.FromSettings` 會根據扁平格式的設定值（即從環境變數取得的形式）建立驅動程式；所有設定皆為空白的供應商會被略過，已設定但格式錯誤的供應商同樣會被略過，並會回報錯誤。以下的設定步驟與限制皆依各供應商而定；相關連結請參閱 PHP 專案的[邊緣防火牆指南](https://terrylinooo.github.io/shieldon/3.x/edge-firewalls.html#providers)。

### Cloudflare {#cloudflare}

使用一份帳戶層級的 **IP 清單**，並由每個 zone 上的一條 **WAF 自訂規則**引用。

1. 在帳戶中建立一份類型為 IP 的自訂清單，例如 `shieldon_bans`。此清單請勿另作他用。
2. 在 zone 中新增一條 WAF 自訂規則，運算式為 `ip.src in $shieldon_bans`，動作設為 Block。
3. 為該帳戶建立一個 API 權杖，僅授予 **Account Filter Lists Edit** 這一項權限。
4. 設定 `cloudflare_api_token`、`cloudflare_account_id` 與 `cloudflare_list_id`。

IP 清單可接受 /8 至 /32 的 IPv4 網段，以及 /12 至 /128 的 IPv6 網段。所有自訂清單合計的項目上限：Free、Pro 與 Business 方案為 10,000 筆，Enterprise 方案為 500,000 筆。

### AWS WAF {#aws-waf}

使用兩個 **IP 集合**（IP set），一個為 `IPV4`、一個為 `IPV6`，各自由 web ACL 中的一條 Block 規則引用。

1. 在 web ACL 所在的區域（Region）建立這兩個 IP 集合（若搭配 CloudFront，範圍請選 `CLOUDFRONT`，並建立於 `us-east-1`）。這些集合請勿另作他用。
2. 在 web ACL 中新增一條規則：針對每個集合設定「IP set」比對，動作設為 Block。
3. 為同步作業建立一個 IAM 身分，僅允許其對這兩個集合的 ARN 執行 `wafv2:GetIPSet` 與 `wafv2:UpdateIPSet`。
4. 設定 `aws_access_key_id`、`aws_secret_access_key`、`aws_region`、`aws_ipv4_set_name` 搭配 `aws_ipv4_set_id`、`aws_ipv6_set_name` 搭配 `aws_ipv6_set_id`，以及 `aws_scope`（`REGIONAL`（預設值）或 `CLOUDFRONT`）。若使用臨時憑證，也請一併設定 `aws_session_token`。

每個 IP 集合最多可容納 10,000 個位址：請將每個 IP 版本的上限維持在 10,000 以內。中國區域與隔離區域不受支援，會被拒絕。

### Google Cloud Armor {#google-cloud-armor}

使用 Network Security 的**位址群組**（address group，一個 IPv4、一個 IPv6），並由全域後端安全性政策中的一條拒絕規則引用。此功能需要 Cloud Armor Enterprise。

1. 啟用 Network Security API。
2. 使用 `gcloud network-security address-groups create` 建立群組（指定 `--type IPv4` 或 `IPv6`、`--purpose CLOUD_ARMOR`，以及 `--capacity`）。
3. 新增一條拒絕規則：`evaluateAddressGroup('shieldon-v4', origin.ip) || evaluateAddressGroup('shieldon-v6', origin.ip)`。
4. 建立服務帳戶與 JSON 金鑰，並指派一個僅包含 `networksecurity.addressGroups.get`、`networksecurity.addressGroups.update` 與 `networksecurity.operations.get` 權限的自訂角色。
5. 設定 `google_credentials`（JSON 金鑰本身，或存放金鑰的檔案路徑）、`google_ipv4_group` 和／或 `google_ipv6_group`，並可視需要設定 `google_project_id` 與 `google_location`（`global`）。

### Azure WAF {#azure-waf}

在 **Front Door** 或 **Application Gateway** 的 WAF 政策中，使用帶有 `IPMatch` 條件的自訂規則。驅動程式會管理名為 `ShieldonBans1`、`ShieldonBans2`……的規則，優先順序從 90 起算，政策中的其他規則則一律依讀取時的原樣保留。

1. 請在政策中保留 `azure_first_priority` 至 `azure_first_priority + azure_max_rules - 1` 的優先順序，不要另作他用。
2. 在 Entra ID 中註冊一個應用程式並建立用戶端密碼，然後僅針對該政策，授予其服務主體該政策類型的 `read` 與 `write` 權限。
3. 設定 `azure_tenant_id`、`azure_client_id`、`azure_client_secret`、`azure_subscription_id`、`azure_resource_group`、`azure_policy_name` 與 `azure_policy_type`（`front_door`（預設值）或 `application_gateway`）。

在 Front Door 上，驅動程式比對的是 `SocketAddr`，也就是用戶端無法偽造的位址；請使用 `httpx.ForEdge(enums.TrustedEdgeAzure, ...)` 讀取用戶端，它會讀取 `X-Azure-SocketIP`，讓規則與防火牆的判斷保持一致。Application Gateway 的 `IPMatch` 僅接受 IPv4。

## 位於邊緣層後方時的用戶端真實 IP {#the-real-client-ip-behind-an-edge}

位於邊緣層後方時，連線都來自邊緣節點：每一筆封鎖都會落在邊緣節點的位址上。請使用 `httpx.ForEdge` 建立訪客（請參閱[中介軟體](middleware.md#behind-a-cdn-or-a-load-balancer)）：只有當連線來自邊緣供應商公布的網段或您列出的代理伺服器時，才會讀取邊緣節點的標頭，並從右側開始逐一檢視 `X-Forwarded-For`。

這些網段隨模組一併提供，並附有公布日期。若要使用更新的網段，請透過排程作業抓取（Cloudflare 與 AWS 皆有公開發布；`httpx.EdgeSource` 提供 URL，`httpx.ParseEdgeRanges` 負責解析回應內容），以 `httpx.WriteEdgeRanges` 寫入每台伺服器都能讀取的目錄，再以 `httpx.LoadEdgeRanges` 載入。AWS Application Load Balancer 沒有公布的網段：請將其子網路加入代理伺服器清單中。
