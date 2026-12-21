# Tường lửa biên {#edge-firewalls}

[Tất cả tài liệu](README.md)

Shieldon quyết định ai bị cấm; tường lửa biên (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) có thể loại bỏ những client đó trước khi chúng đến được máy chủ của bạn. Gói `edge` đẩy các lệnh cấm vĩnh viễn lên đó. Bạn không cần SDK đám mây nào: các driver giao tiếp với REST API của từng nhà cung cấp qua bất kỳ `*http.Client` nào và tự ký các yêu cầu của mình (AWS SigV4, JWT của tài khoản dịch vụ Google, luồng client credentials của Azure).

- [Những gì được đẩy lên](#what-is-pushed)
- [Chạy đồng bộ](#running-the-sync)
- [Nhà cung cấp](#providers)
- [Địa chỉ IP thực của client phía sau tầng biên](#the-real-client-ip-behind-an-edge)

## Những gì được đẩy lên {#what-is-pushed}

- **Lệnh cấm vĩnh viễn và lệnh cấm thủ công**: mọi lệnh cấm thủ công (có hoặc không có thời hạn), các lệnh cấm tạm thời đã leo thang thành lệnh cấm vĩnh viễn và các lệnh cấm không thời hạn do một bước yêu cầu. Lệnh cấm có thời hạn do một bước yêu cầu sẽ không được đẩy lên.
- **Lệnh cấm tạm thời được giữ lại trong ứng dụng**. Tường lửa thử thách những khách truy cập này, và họ có thể gỡ lệnh cấm bằng cách giải CAPTCHA, điều mà một client đã bị loại bỏ ở tầng biên không bao giờ làm được.
- **Lệnh cấm thủ công được ưu tiên trước, sau đó đến các lệnh cấm gần đây nhất, cho đến khi chạm mức giới hạn** (tham số `maxEntries` của `NewDesiredBlocklist`), nhờ vậy lệnh cấm tự động không bao giờ chiếm chỗ của lệnh cấm thủ công. Hãy giữ mức giới hạn này trong phạm vi hạn mức của nhà cung cấp.

Một mục sẽ không bao giờ được đẩy lên nếu nó có chung bất kỳ địa chỉ nào với một dải địa chỉ dành cho mục đích đặc biệt (mạng riêng, loopback, link-local, CGNAT, dải dành cho tài liệu, multicast, dải dự trữ), với danh sách `neverBlock` mà bạn truyền cho `edge.NewSafety` (các máy chủ, bộ cân bằng tải, văn phòng của bạn), với danh sách cho phép theo IP (`allowed`), hoặc với một trình thu thập dữ liệu đã được bước trình thu thập dữ liệu đáng tin cậy xác minh (hãy truyền `trustedBotRule.IsVerified` làm đối số thứ ba của `NewSafety`).

## Chạy đồng bộ {#running-the-sync}

Mỗi lần chạy sẽ đọc danh sách của nhà cung cấp, đối chiếu với các lệnh cấm lẽ ra phải có trong đó rồi áp dụng phần chênh lệch. Nhờ vậy, các lệnh cấm đã được gỡ hoặc đã hết hạn sẽ bị xóa khỏi danh sách, còn một lần chạy thất bại, một sự cố gián đoạn hay một lần chỉnh sửa thủ công sẽ được lần chạy kế tiếp khắc phục. Shieldon xóa mọi thứ không phải do nó thêm vào, vì vậy **hãy dành riêng cho Shieldon một danh sách**, được chặn bởi một quy tắc WAF. Hãy chạy đồng bộ từ cron, chẳng hạn năm phút một lần, và không bao giờ chạy trong quá trình xử lý yêu cầu:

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

- `Run` không bao giờ thất bại toàn bộ: `edge.SyncResult` của từng nhà cung cấp cho biết những gì đã thay đổi và, nếu thất bại, nguyên nhân là gì, trong đó thông tin xác thực đã được che đi. `dryRun` tính toán phần chênh lệch mà không thay đổi gì.
- Với mỗi danh sách, chỉ chạy một tiến trình đồng bộ tại một thời điểm.
- `actions.SyncEdge` chạy cùng quy trình đồng bộ đó, ghi lại từng kết quả vào một kho lưu trữ trạng thái tầng biên (`sqlstore.NewEdgeStateRepository`) và phát sự kiện `events.EdgeSynced`. `actions.KeepOffEdge` thêm các dải địa chỉ vào cài đặt `edge.never_block` đã lưu.

## Nhà cung cấp {#providers}

`edge.FromSettings` dựng các driver từ các cài đặt dạng phẳng, đúng như khi chúng được lấy từ biến môi trường; nhà cung cấp có toàn bộ cài đặt để trống sẽ bị bỏ qua, còn nhà cung cấp đã được thiết lập nhưng sai định dạng sẽ bị bỏ qua và được báo lỗi. Các bước thiết lập và hạn mức dưới đây là của từng nhà cung cấp; liên kết tới tài liệu của họ có trong [hướng dẫn tường lửa biên](https://terrylinooo.github.io/shieldon/3.x/edge-firewalls.html#providers) của dự án PHP.

### Cloudflare {#cloudflare}

Một **danh sách IP** ở cấp tài khoản, được dùng bởi một **quy tắc tùy chỉnh WAF** trên mỗi zone.

1. Tạo một danh sách tùy chỉnh kiểu IP trong tài khoản, ví dụ `shieldon_bans`. Không dùng danh sách này cho bất kỳ việc gì khác.
2. Thêm một quy tắc tùy chỉnh WAF vào zone, với biểu thức `ip.src in $shieldon_bans` và hành động Block.
3. Tạo một API token chỉ có duy nhất quyền **Account Filter Lists Edit** cho tài khoản đó.
4. Đặt `cloudflare_api_token`, `cloudflare_account_id` và `cloudflare_list_id`.

Một danh sách IP nhận các dải IPv4 từ /8 đến /32 và IPv6 từ /12 đến /128. Tổng số mục trên tất cả các danh sách tùy chỉnh: 10.000 với các gói Free, Pro và Business, 500.000 với gói Enterprise.

### AWS WAF {#aws-waf}

Hai **tập IP** (IP set), một tập `IPV4` và một tập `IPV6`, mỗi tập được tham chiếu bởi một quy tắc Block của web ACL.

1. Tạo các tập IP trong Region của web ACL (với CloudFront, dùng scope `CLOUDFRONT` tại `us-east-1`). Không dùng các tập này cho bất kỳ việc gì khác.
2. Thêm một quy tắc vào web ACL: so khớp "IP set" trên từng tập, hành động Block.
3. Tạo một danh tính IAM cho tiến trình đồng bộ, chỉ được phép thực hiện `wafv2:GetIPSet` và `wafv2:UpdateIPSet` trên ARN của hai tập này.
4. Đặt `aws_access_key_id`, `aws_secret_access_key`, `aws_region`, `aws_ipv4_set_name` cùng `aws_ipv4_set_id`, `aws_ipv6_set_name` cùng `aws_ipv6_set_id`, và `aws_scope` (`REGIONAL`, giá trị mặc định, hoặc `CLOUDFRONT`). Nếu dùng thông tin xác thực tạm thời, hãy đặt thêm `aws_session_token`.

Mỗi tập IP chứa tối đa 10.000 địa chỉ: hãy giữ mức giới hạn trong phạm vi 10.000 cho mỗi phiên bản IP. Các Region tại Trung Quốc và các Region biệt lập sẽ bị từ chối.

### Google Cloud Armor {#google-cloud-armor}

Các **nhóm địa chỉ** (address group) của Network Security (một nhóm IPv4, một nhóm IPv6), được tham chiếu bởi một quy tắc deny của một chính sách bảo mật backend toàn cục. Các nhóm này yêu cầu Cloud Armor Enterprise.

1. Bật Network Security API.
2. Tạo các nhóm bằng `gcloud network-security address-groups create` (`--type IPv4` hoặc `IPv6`, `--purpose CLOUD_ARMOR` và một giá trị `--capacity`).
3. Thêm một quy tắc deny: `evaluateAddressGroup('shieldon-v4', origin.ip) || evaluateAddressGroup('shieldon-v6', origin.ip)`.
4. Tạo một tài khoản dịch vụ và một khóa JSON, kèm một vai trò tùy chỉnh chỉ gồm các quyền `networksecurity.addressGroups.get`, `networksecurity.addressGroups.update` và `networksecurity.operations.get`.
5. Đặt `google_credentials` (khóa JSON, hoặc đường dẫn tới tệp chứa khóa), `google_ipv4_group` và/hoặc `google_ipv6_group`, cùng với `google_project_id` và `google_location` (`global`) nếu cần.

### Azure WAF {#azure-waf}

Các quy tắc tùy chỉnh có điều kiện `IPMatch` trong một chính sách WAF của **Front Door** hoặc **Application Gateway**. Driver quản lý các quy tắc mang tên `ShieldonBans1`, `ShieldonBans2`, ... với độ ưu tiên từ 90 trở lên, và giữ nguyên mọi quy tắc khác của chính sách đúng như khi đọc được.

1. Để trống các độ ưu tiên từ `azure_first_priority` đến `azure_first_priority + azure_max_rules - 1` trong chính sách.
2. Đăng ký một ứng dụng trong Entra ID với một client secret, rồi cấp cho service principal của ứng dụng đó, chỉ trên chính sách này, các quyền `read` và `write` của loại chính sách tương ứng.
3. Đặt `azure_tenant_id`, `azure_client_id`, `azure_client_secret`, `azure_subscription_id`, `azure_resource_group`, `azure_policy_name` và `azure_policy_type` (`front_door`, giá trị mặc định, hoặc `application_gateway`).

Trên Front Door, driver so khớp theo `SocketAddr`, là địa chỉ mà client không thể giả mạo; hãy xác định client bằng `httpx.ForEdge(enums.TrustedEdgeAzure, ...)`, vốn đọc header `X-Azure-SocketIP`, để quy tắc và tường lửa nhìn thấy cùng một địa chỉ. `IPMatch` của Application Gateway chỉ nhận IPv4.

## Địa chỉ IP thực của client phía sau tầng biên {#the-real-client-ip-behind-an-edge}

Phía sau tầng biên, kết nối đến từ chính tầng biên: mọi lệnh cấm sẽ rơi vào địa chỉ của tầng biên. Hãy tạo khách truy cập bằng `httpx.ForEdge` (xem [Middleware](middleware.md#behind-a-cdn-or-a-load-balancer)): header của tầng biên chỉ được đọc khi kết nối đến từ các dải địa chỉ đã công bố của tầng biên hoặc từ các proxy bạn liệt kê, và `X-Forwarded-For` được duyệt từ phải sang trái.

Các dải địa chỉ được đóng gói sẵn cùng module, kèm ngày công bố. Để dùng dải mới hơn, hãy tải chúng về bằng một tác vụ định kỳ (Cloudflare và AWS có công bố dải địa chỉ; `httpx.EdgeSource` cung cấp URL, `httpx.ParseEdgeRanges` đọc dữ liệu trả về), ghi chúng bằng `httpx.WriteEdgeRanges` vào một thư mục mà mọi máy chủ đều đọc được, rồi nạp chúng bằng `httpx.LoadEdgeRanges`. Application Load Balancer của AWS không có dải địa chỉ công bố: hãy thêm các subnet của nó vào danh sách proxy.
