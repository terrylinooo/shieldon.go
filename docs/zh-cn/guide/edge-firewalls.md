# 边缘防火墙 {#edge-firewalls}

[全部文档](README.md)

Shieldon 负责决定封禁哪些客户端；边缘防火墙（Cloudflare、AWS WAF、Google Cloud Armor、Azure WAF）则能在这些客户端到达你的服务器之前就将其流量丢弃。`edge` 包负责把永久封禁推送到边缘防火墙。整个过程无需任何云 SDK：驱动程序通过任意 `*http.Client` 调用各服务商的 REST API，并自行完成请求签名（AWS SigV4、Google 服务账号 JWT、Azure 客户端凭据）。

- [推送哪些封禁](#what-is-pushed)
- [运行同步](#running-the-sync)
- [服务商](#providers)
- [边缘网络之后的客户端真实 IP](#the-real-client-ip-behind-an-edge)

## 推送哪些封禁 {#what-is-pushed}

- **永久封禁与手动封禁**：所有手动封禁（无论是否设置过期时间）、由临时封禁升级而来的永久封禁，以及阶段请求的无期限封禁。阶段请求的带过期时间的封禁不会被推送。
- **临时封禁保留在应用层**。防火墙会对这些访客发起质询，访客完成验证码即可解除封禁；而在边缘就被丢弃的客户端根本没有机会完成验证。
- **先推送手动封禁，再按时间从新到旧推送其余封禁，直至达到上限**（`NewDesiredBlocklist` 的 `maxEntries`），因此自动封禁永远不会挤占手动封禁的位置。请确保该上限不超过服务商的限制。

只要某个条目与以下任一范围存在地址重叠，就绝不会被推送：特殊用途地址段（私有地址、环回地址、链路本地地址、CGNAT、文档地址、组播地址、保留地址）、传给 `edge.NewSafety` 的 `neverBlock` 列表（你的服务器、负载均衡器、办公网络）、IP 允许列表（`allowed`），以及经可信爬虫阶段验证的爬虫（将 `trustedBotRule.IsVerified` 作为 `NewSafety` 的第三个参数传入）。

## 运行同步 {#running-the-sync}

每次运行都会读取服务商的列表，将其与应有的封禁进行比较，然后应用差异。因此，已解除和已过期的封禁会从列表中移除；某次运行失败、服务中断或手动修改造成的偏差，也会在下一次运行时得到纠正。Shieldon 会删除所有不是由它添加的条目，因此**请为 Shieldon 单独准备一个列表**，并用一条 WAF 规则拦截该列表中的地址。请通过 cron 运行同步（例如每五分钟一次），切勿在请求路径上运行：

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

- `Run` 从不会整体失败：每个服务商的 `edge.SyncResult` 会说明发生了哪些变更，失败时还会说明原因，其中的凭据均已脱敏。`dryRun`（试运行）只计算差异，不做任何更改。
- 同一个列表同一时间只能运行一个同步任务。
- `actions.SyncEdge` 执行相同的同步，将每个结果记录到边缘状态存储（`sqlstore.NewEdgeStateRepository`）中，并派发 `events.EdgeSynced` 事件。`actions.KeepOffEdge` 会将地址段添加到已保存的 `edge.never_block` 设置中。

## 服务商 {#providers}

`edge.FromSettings` 根据扁平化的设置（即来自环境变量的形式）构建驱动程序：所有设置均为空的服务商会被跳过；已设置但格式有误的服务商同样会被跳过，并报告错误。以下设置步骤和限制均以各服务商为准，相关链接见 PHP 版项目的[边缘防火墙指南](https://terrylinooo.github.io/shieldon/3.x/edge-firewalls.html#providers)。

### Cloudflare {#cloudflare}

使用一个账户级的 **IP 列表**，并由每个区域（zone）上的一条 **WAF 自定义规则**引用。

1. 在账户中创建一个 IP 类型的自定义列表，例如 `shieldon_bans`。该列表不要用于其他用途。
2. 在区域中添加一条 WAF 自定义规则，表达式为 `ip.src in $shieldon_bans`，操作为 Block。
3. 为该账户创建一个 API 令牌，仅授予 **Account Filter Lists Edit** 这一项权限。
4. 设置 `cloudflare_api_token`、`cloudflare_account_id` 和 `cloudflare_list_id`。

IP 列表支持 /8 至 /32 的 IPv4 地址段，以及 /12 至 /128 的 IPv6 地址段。所有自定义列表的条目总数上限：Free、Pro 和 Business 套餐为 10,000 条，Enterprise 套餐为 500,000 条。

### AWS WAF {#aws-waf}

使用两个 **IP 集**，一个为 `IPV4`，一个为 `IPV6`，各由 Web ACL 中的一条 Block 规则引用。

1. 在 Web ACL 所在的区域（Region）中创建这两个 IP 集（若用于 CloudFront，则在 `us-east-1` 中使用 `CLOUDFRONT` 范围）。不要将它们用于其他用途。
2. 在 Web ACL 中添加规则：对每个 IP 集使用“IP set”匹配，操作为 Block。
3. 为同步任务创建一个 IAM 身份，仅允许其对这两个 IP 集的 ARN 执行 `wafv2:GetIPSet` 和 `wafv2:UpdateIPSet`。
4. 设置 `aws_access_key_id`、`aws_secret_access_key`、`aws_region`、`aws_ipv4_set_name` 及 `aws_ipv4_set_id`、`aws_ipv6_set_name` 及 `aws_ipv6_set_id`，以及 `aws_scope`（`REGIONAL`（默认）或 `CLOUDFRONT`）。使用临时凭据时，还需设置 `aws_session_token`。

每个 IP 集最多容纳 10,000 个地址：请将每个 IP 版本的上限控制在 10,000 以内。不支持中国区域和隔离区域。

### Google Cloud Armor {#google-cloud-armor}

使用 Network Security 的**地址组**（一个 IPv4，一个 IPv6），由全局后端安全策略中的一条 deny 规则引用。此功能需要 Cloud Armor Enterprise。

1. 启用 Network Security API。
2. 使用 `gcloud network-security address-groups create` 创建地址组（`--type IPv4` 或 `IPv6`、`--purpose CLOUD_ARMOR`，并指定 `--capacity`）。
3. 添加一条 deny 规则：`evaluateAddressGroup('shieldon-v4', origin.ip) || evaluateAddressGroup('shieldon-v6', origin.ip)`。
4. 创建一个服务账号及其 JSON 密钥，并为其分配一个自定义角色，该角色仅包含 `networksecurity.addressGroups.get`、`networksecurity.addressGroups.update` 和 `networksecurity.operations.get` 权限。
5. 设置 `google_credentials`（JSON 密钥本身，或存放该密钥的文件路径）、`google_ipv4_group` 和/或 `google_ipv6_group`，以及可选的 `google_project_id` 和 `google_location`（`global`）。

### Azure WAF {#azure-waf}

在 **Front Door** 或 **Application Gateway** 的 WAF 策略中使用带 `IPMatch` 条件的自定义规则。驱动程序只管理名为 `ShieldonBans1`、`ShieldonBans2`……的规则，其优先级从 90 开始递增；策略中的其他规则一律按读取时的原样保留。

1. 在策略中预留 `azure_first_priority` 至 `azure_first_priority + azure_max_rules - 1` 的优先级，不要让其他规则占用。
2. 在 Entra ID 中注册一个应用并创建客户端密码，然后仅在该策略上为其服务主体授予该策略类型的 `read` 和 `write` 权限。
3. 设置 `azure_tenant_id`、`azure_client_id`、`azure_client_secret`、`azure_subscription_id`、`azure_resource_group`、`azure_policy_name` 和 `azure_policy_type`（`front_door`（默认）或 `application_gateway`）。

在 Front Door 上，驱动程序匹配的是 `SocketAddr`，即客户端无法伪造的地址；请使用 `httpx.ForEdge(enums.TrustedEdgeAzure, ...)` 获取客户端地址，它读取的是 `X-Azure-SocketIP`，从而确保规则与防火墙的判断一致。Application Gateway 的 `IPMatch` 仅支持 IPv4。

## 边缘网络之后的客户端真实 IP {#the-real-client-ip-behind-an-edge}

部署在边缘网络之后时，连接来自边缘节点，因此所有封禁都会落到边缘节点的地址上。请使用 `httpx.ForEdge` 构建访客（参见[中间件](middleware.md#behind-a-cdn-or-a-load-balancer)）：只有当连接来自边缘服务商公布的地址段或你列出的代理时，才会读取边缘服务商的请求头，并从右向左遍历 `X-Forwarded-For`。

这些地址段随模块一同发布，并标注了发布日期。若要使用更新的地址段，可通过定时任务获取（Cloudflare 和 AWS 公开发布了地址段；`httpx.EdgeSource` 提供 URL，`httpx.ParseEdgeRanges` 负责解析响应），用 `httpx.WriteEdgeRanges` 写入所有服务器都能读取的目录，再用 `httpx.LoadEdgeRanges` 加载。AWS Application Load Balancer 没有公布的地址段：请将其子网添加到代理列表中。
