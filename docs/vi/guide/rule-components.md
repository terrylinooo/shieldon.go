# Thành phần quy tắc {#rule-components}

[Tất cả tài liệu](README.md)

Bảng quản trị của dự án PHP có trang **Thành phần quy tắc**: trang này sắp xếp thứ tự các bước kiểm tra, bật và tắt chúng, đánh giá mọi thứ tự trước khi lưu, tạo thành phần mà không cần viết mã và chạy thử một yêu cầu mẫu. Bảng quản trị không được chuyển thể sang Go, nhưng mọi thứ mà nó sử dụng thì đều có trong package `pipeline` (bố cục, kiểm tra thứ tự, chạy thử (dry run)) và package `components` (các thành phần). Trang này hướng dẫn cách dùng chúng từ trang quản trị, CLI hoặc bước kiểm tra khi triển khai do bạn tự viết. Về bản thân các bước, xem [Cách hoạt động](how-it-works.md).

## Thứ tự đến từ đâu {#where-the-order-comes-from}

Mã của bạn tạo các bước theo thứ tự bạn muốn, và đó là thứ tự mặc định. Khi chạy, một `pipeline.Layout` áp phần đã lưu lên trên thứ tự đó. Phần này nằm trong ba cài đặt, và chúng chỉ chứa những gì khác với mã của bạn:

- `pipeline.order` (`pipeline.SettingOrder`): thứ tự các bước, chỉ được lưu khi khác với thứ tự mặc định.
- `pipeline.enabled` và `pipeline.disabled` (`SettingEnabled`, `SettingDisabled`): các bước được bật hoặc tắt khác với mặc định của chúng. Bước nào chưa từng được bật/tắt sẽ tiếp tục tuân theo mã của bạn.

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

Đoạn mã này in ra mọi bước. Những bước mà mã của bạn không đưa vào sẽ ở trạng thái tắt, và mỗi bước được đặt sau bước tích hợp sẵn đứng trước nó trong thứ tự mặc định:

```text
[ip rule_list trusted_bots honeypot probes user_agent header rdns frequency cookie referer multi_session session_limit]
```

- Khi chưa có gì được lưu, các bước đã cấu hình chạy theo thứ tự của chúng.
- Thứ tự đã lưu được giữ nguyên. Bước được thêm vào sau đó sẽ được đặt sau bước đứng trước nó trong thứ tự mặc định. Bước không còn tồn tại sẽ bị bỏ ra và được liệt kê trong `layout.Unknown()`.
- Bước nằm trong `pipeline.disabled` thì tắt, bước nằm trong `pipeline.enabled` thì bật, còn mọi bước khác sẽ bật nếu mã của bạn cấu hình chúng.

Hãy đọc các giá trị đã lưu bằng getter `Strings` của cài đặt vào một `pipeline.Stored`, rồi tạo quy trình kiểm tra từ các bước đang bật:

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

Bước được bật nhưng mã của bạn chưa tạo (một bước tích hợp sẵn bị bỏ khỏi `configured`) cũng phải được tạo tại đó; `entry.TypeName` cho biết đó là bước nào. `layout.Reset()` là bố cục do riêng mã của bạn tạo ra, còn `layout.ToSettings()` là các cài đặt dùng để lưu một bố cục.

## Kiểm tra thứ tự {#the-order-check}

`pipeline.Judge(layout, temporaryBans)` đánh giá một thứ tự trước khi lưu. Thứ tự có lỗi nên bị từ chối; với cảnh báo thì chỉ cần hiển thị rồi cho qua. Chỉ những bước tự mô tả chức năng của mình ([`inspection.DescribedStage`](extending.md#describing-your-stage)) mới được đánh giá.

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

Một số quy tắc kiểm tra áp dụng cho mọi bước, dựa trên chức năng mà bước đó tự khai báo:

| Phát hiện | Loại | Lý do |
|---|---|---|
| `allow_after_filter`, `custom_allow_after_filter`: một bước có thể cho phép lại đứng sau một bộ lọc | lỗi với các bước của chính Shieldon, cảnh báo với thành phần hoặc bước của riêng bạn | Khách truy cập mà bước đó cho qua đã bị đếm, và có thể đã bị thử thách, trước đó. |
| `deny_after_filter`: một bước từ chối hoặc thử thách (không phải bộ lọc và không thể cho phép) đứng sau một bộ lọc | cảnh báo | Yêu cầu bị đếm trước, và có thể bộ lọc sẽ thử thách hoặc cấm nó trước khi đến lượt bước này. |
| `costly_before_cheap`: một bước tra cứu DNS không thể cho phép lại chạy trước một bước rẻ hơn có từ chối | cảnh báo | Yêu cầu mà bước rẻ hơn lẽ ra đã từ chối lại tốn thêm một lần tra cứu. |
| `nothing_enabled`: mọi bước đều tắt | cảnh báo | Mọi yêu cầu đều được cho qua. |

Các quy tắc kiểm tra khác, dựa theo id, bảo đảm các bước của chính Shieldon hoạt động đúng như quản trị viên mong đợi:

| Phát hiện | Loại | Lý do |
|---|---|---|
| `manual_rules_shadowed`: các quy tắc đã lưu (`rule_list`) đứng sau một bước có chặn (không phải bộ lọc) khác ngoài quy tắc IP | lỗi | Một địa chỉ được phép vẫn có thể bị chặn. |
| `bans_skipped`, `custom_bans_skipped`: một bước có thể cho phép, khác ngoài quy tắc IP, đứng trước các quy tắc đã lưu | lỗi với trình thu thập dữ liệu đáng tin cậy, cảnh báo với thành phần hoặc bước của riêng bạn | Những ai được bước đó cho vào sẽ né được lệnh cấm thủ công và lệnh cấm tạm thời. |
| `allow_list_shadowed`: quy tắc IP (`ip`) đứng sau một bước có chặn khác ngoài các quy tắc đã lưu | lỗi | Danh sách cho phép của quy tắc IP không còn được ưu tiên. |
| `bans_over_allow_list`: các quy tắc đã lưu đứng trước quy tắc IP | cảnh báo | Lệnh cấm được ưu tiên hơn danh sách cho phép IP. |
| `custom_allow_before_ip`: một thành phần hoặc bước của riêng bạn có thể cho phép lại đứng trước quy tắc IP | cảnh báo | Những ai được bước đó cho vào sẽ né được danh sách từ chối IP. |
| `crawlers_blocked`: một bước có chặn (không phải bộ lọc), khác ngoài quy tắc IP, các quy tắc đã lưu và bước có yêu cầu lệnh cấm, đứng trước trình thu thập dữ liệu đáng tin cậy | cảnh báo | Công cụ tìm kiếm thật nào khớp với bước đó sẽ bị chặn trước khi kịp được xác minh. |
| `ban_before_allow`: một bước có yêu cầu lệnh cấm (honeypot, probe quét lỗ hổng) đứng trước một bước có thể cho phép, khác ngoài quy tắc IP và các quy tắc đã lưu | cảnh báo | Bất kỳ ai mà bước kia lẽ ra cho vào, chẳng hạn trình thu thập dữ liệu đáng tin cậy, sẽ bị cấm. |
| `session_limit_unguarded`: giới hạn trực tuyến chạy mà không có bộ lọc tần suất đứng trước | cảnh báo | Bot bỏ cookie sẽ chiếm thêm một chỗ trên mỗi yêu cầu. |
| `stored_rules_off`: các quy tắc đã lưu đang tắt trong khi lệnh cấm tạm thời đang bật | cảnh báo | Lệnh cấm vẫn được lưu nhưng không có gì thực thi chúng. |

Các cảnh báo làm lỏng tường lửa (`custom_bans_skipped`, `custom_allow_before_ip`, `stored_rules_off`, `nothing_enabled`) trả về `NeedsConfirmation()` trên `enums.OrderProblem` của chúng: bảng quản trị PHP yêu cầu nhập lại mật khẩu trước khi lưu những thứ tự này, và trang quản trị của riêng bạn cũng nên yêu cầu xác nhận.

Vì vậy, hãy giữ [honeypot](honeypot.md) và [probe quét lỗ hổng](scanner-probes.md#hits-that-do-not-ban) ở sau quy tắc IP, các quy tắc đã lưu và trình thu thập dữ liệu đáng tin cậy, đúng như mặc định.

## Lưu một thứ tự {#saving-an-order}

`actions.NewArrangePipeline(update).Arrange(ctx, layout, order, disabled, temporaryBans)` đánh giá thứ tự mới, lưu nó qua một `actions.UpdateSettings` ([Cấu hình](configuration.md#run-time-settings)), rồi trả về bố cục đang có hiệu lực kèm các cảnh báo. Thứ tự có lỗi sẽ trả về một `*pipeline.RefusedError` liệt kê mọi phát hiện; thứ tự không nêu tên mỗi bước đúng một lần sẽ trả về một lỗi bao bọc `pipeline.ErrInvalidArgument`. Hành động này phát đi sự kiện `events.SettingsUpdated`, nhờ đó listener của bạn có thể tạo lại quy trình kiểm tra.

Hai người lưu cùng lúc có thể cùng nhau tạo ra một thứ tự mà lẽ ra không lần kiểm tra nào cho phép: hãy chạy `Arrange` bên trong một khóa của riêng bạn (khóa cơ sở dữ liệu hoặc khóa Redis) nếu nhiều quản trị viên hoặc nhiều máy chủ có thể lưu cùng lúc.

## Thành phần tạo không cần viết mã {#components-built-without-code}

Thành phần là một bước được tạo từ dữ liệu: tên, mục đích, từ 1 đến 20 điều kiện, việc yêu cầu phải thỏa mãn tất cả hay chỉ cần một trong các điều kiện đó, và cách xử lý yêu cầu (cho phép, từ chối hoặc thử thách). Một điều kiện có thể xét đường dẫn, phương thức, một header (có được gửi, là, chứa), user agent (chứa, là) hoặc địa chỉ (nằm trong một dải IPv4 hoặc IPv6), và có thể được phủ định.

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

- `components.FromValues` đọc một thành phần từ JSON đã giải mã, đúng như dữ liệu mà biểu mẫu quản trị gửi lên, và trả về một `*components.InvalidComponentError` nêu tên trường bị lỗi (`conditions.2.value`).
- Hãy lưu các thành phần trong một kho lưu trữ của riêng bạn triển khai `components.Repository`; module không cung cấp sẵn bảng nào cho chúng. Truyền chúng vào `pipeline.Arrange` làm đối số thứ ba, dưới dạng các mục có `Source: enums.StageSourcePanel` và `Component` tương ứng, để có thể sắp xếp thứ tự và bật/tắt chúng như mọi bước khác. Thành phần mới ban đầu ở trạng thái tắt.
- Yêu cầu bị một thành phần chặn sẽ được ghi nhật ký với lý do `custom_rule`, phần chi tiết là tên của thành phần.

### Cách so khớp đường dẫn {#how-a-path-is-matched}

- Đường dẫn của yêu cầu được đọc theo hai cách: theo cách router so khớp (`Visitor.RouterPath`) và ở dạng đã chuẩn hóa (`Visitor.NormalizedPath`), trong đó `//`, `.` và `..` đã được rút gọn. Thành phần từ chối hoặc thử thách sẽ khớp khi các điều kiện của nó đúng với một trong hai cách đọc, nên `/x/../admin` vẫn bị chặn bởi một lệnh từ chối trên `/admin`; thành phần cho phép chỉ khớp khi các điều kiện đúng với cả hai cách đọc, nên `/x/../webhooks` không thể mượn quyền cho phép vốn được viết cho `/webhooks`. Điều kiện đường dẫn bị phủ định cũng tuân theo nguyên tắc này.
- Đường dẫn trong điều kiện phải được viết ở dạng đã chuẩn hóa (các ký tự thoát `%`, `//`, `.`, `..` và dấu `/` ở cuối đều bị từ chối).
- "Là" so sánh toàn bộ đường dẫn; "bắt đầu bằng" dừng ở ranh giới một đoạn đường dẫn, nên `/webhooks` khớp với `/webhooks` và `/webhooks/github` nhưng không khớp với `/webhooksevil`; dấu `*` trong mẫu đại diện cho một chuỗi ký tự bất kỳ, kể cả `/`.
- Phương thức `GET` cũng khớp với `HEAD`.

Không có biểu thức chính quy, nên không thể tạo ra một điều kiện chạy chậm; mỗi mẫu chứa tối đa 8 dấu `*`.

Thành phần không thể đọc chuỗi truy vấn hay phần thân yêu cầu (`Visitor` không chứa cả hai). Với những gì điều kiện không thể biểu đạt, hãy viết một [bước của riêng bạn](extending.md#your-own-stage).

## Thử một yêu cầu {#try-a-request}

`pipeline.NewTrial` chạy một yêu cầu mẫu qua một bố cục và cho biết bước nào sẽ quyết định yêu cầu đó, cũng như lý do:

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

Với một quy tắc user agent từ chối `curl`, đoạn mã này in ra `user_agent deny [rule_list]`. Chỉ những bước được kiểm tra trong bộ nhớ mới chạy (quy tắc IP, user agent và header, honeypot, probe và các thành phần): các quy tắc đã lưu, trình thu thập dữ liệu đáng tin cậy, quy tắc DNS ngược và các bộ lọc đều bị bỏ qua, nên một lần thử không đếm, không lưu và không tra cứu gì cả. `result.Skipped` liệt kê những bước bị bỏ qua trước khi có quyết định, vì với một yêu cầu thật, việc quyết định có thể đã xảy ra ở đó.

## Xem thêm {#see-also}

- [Cách hoạt động](how-it-works.md): các bước và phán quyết của chúng.
- [Mở rộng](extending.md): các bước của riêng bạn, sẽ được kiểm tra thứ tự đánh giá khi chúng tự mô tả chức năng của mình.
