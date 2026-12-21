# Mở rộng {#extending}

[Tất cả tài liệu](README.md)

Shieldon được thiết kế để có thể mở rộng tại một số điểm đã định sẵn. Trang này hướng dẫn cách viết một bước của riêng bạn và mô tả nó cho kiểm tra thứ tự, cách yêu cầu một lệnh cấm từ một bước, thêm driver CAPTCHA, thêm cài đặt, cũng như thay thế các kho lưu trữ và các kênh cảnh báo.

## Bước của riêng bạn {#your-own-stage}

Hãy triển khai `inspection.Stage` (chỉ một phương thức, `Inspect`) và truyền nó vào `inspection.NewInspectionPipeline` cùng các bước khác. Nếu bước của bạn đếm theo từng khách truy cập, hãy triển khai thêm `inspection.Resettable` để khi CAPTCHA được giải, bộ đếm của nó bắt đầu lại từ đầu. Hãy gán cho các phán quyết của nó lý do `enums.ReasonCustomRule` và ghi rõ quy tắc nào đã khớp trong phần chi tiết: nhật ký của bạn sẽ có cả hai thông tin, còn các lý do dựng sẵn được giữ lại cho các bước dựng sẵn.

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

Trả về `nil, nil` để bước tiếp theo quyết định, và chỉ trả về lỗi khi có gì đó thất bại (kho lưu trữ, một lần tra cứu, context đã kết thúc): lỗi sẽ dừng quy trình kiểm tra và middleware trả về 503. Khi không có bước nào quyết định, phán quyết của quy trình kiểm tra là `inspection.Undecided()`, với hành động là cho phép: hãy kiểm tra một phán quyết bằng `IsAllowed()` hoặc `Action()` của nó, đừng bao giờ so sánh nó với một phán quyết do bạn tự tạo. Hãy đọc đường dẫn bằng `NormalizedPath()` (đã giải mã, đã xử lý `//`, `.` và `..`) để `/x/../wp-login.php` không thể lọt qua.

Một bước thông thường hiển thị dưới tên kiểu của nó (`inspection.TypeName`) trong một [bố cục](rule-components.md), có thể được di chuyển và tắt tại đó, và không bao giờ bị kiểm tra thứ tự đánh giá.

### Mô tả bước của bạn {#describing-your-stage}

Để gán cho bước một id, một tên, một mô tả, các tùy chọn và những gì nó quyết định, hãy triển khai `inspection.DescribedStage` thay thế: `Describe` không được đọc receiver của nó, nhờ đó một bước đang tắt vẫn được mô tả mà không cần khởi tạo. Id là tên mà một thứ tự đã lưu dùng để tham chiếu (một chữ cái thường, sau đó là các chữ cái thường, chữ số, `_`, `.` và `-`, tối đa 64 ký tự), vì vậy hãy giữ nguyên id sau khi đã phát hành; [kiểm tra thứ tự](rule-components.md#the-order-check) đánh giá bước theo loại, các phán quyết và chi phí của nó.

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

Những gì bản mô tả cam kết sẽ được dựa vào: `Verdicts` liệt kê mọi hành động mà `Inspect` có thể trả về, còn `enums.StageCostMemory` cam kết rằng `Inspect` chỉ đọc yêu cầu và không có tác dụng phụ (không kho lưu trữ, không bộ đếm, không mạng), vì khi đó [chạy thử (dry run)](rule-components.md#try-a-request) sẽ chạy nó trên một yêu cầu giả lập. `Settings` liệt kê các tiền tố khóa của những cài đặt đóng vai trò tùy chọn của bước (hãy thêm chúng vào [schema của bạn](#your-own-settings)). `inspection.NewStageDescription` kiểm tra một bản mô tả và trả về lỗi mà một bản mô tả sai sẽ gây ra.

### Yêu cầu một lệnh cấm {#asking-for-a-ban}

Một bước có thể yêu cầu tường lửa cấm khách truy cập, giống như honeypot và probe quét lỗ hổng: hãy trả về một phán quyết deny kèm `inspection.BanRequest`, và mô tả bước với `Bans: true` để kiểm tra thứ tự cảnh báo khi bước này chạy phía trên một bước cho khách truy cập đi qua.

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

`inspection.BanForGood()` cấm vĩnh viễn. Tường lửa lưu lệnh cấm thông qua `rules.RequestedBans` mà bạn truyền vào bằng `shieldon.WithRequestedBans`; khi có kho lưu trữ bộ đếm, nó sẽ đếm số yêu cầu mà một lệnh cấm chờ đợi. Địa chỉ nội bộ không bao giờ bị cấm. Lệnh cấm được [gửi cảnh báo](alerts.md) dưới dạng `stage_ban`; lệnh cấm vĩnh viễn được đẩy lên [tường lửa biên](edge-firewalls.md).

## CAPTCHA của riêng bạn {#your-own-captcha}

Hãy triển khai `captcha.Captcha`: `Form(ctx, visitor, options)` trả về các trường và script nằm bên trong biểu mẫu thử thách, với mọi giá trị đều đã được escape, còn `Verify(ctx, visitor, input)` cho biết các trường được gửi lên có giải được thử thách hay không; mọi lỗi đều tính là thất bại, không bao giờ là vượt qua. Đừng lưu trạng thái giữa hai lần gọi, vì biểu mẫu và câu trả lời có thể đến các máy chủ khác nhau. Hãy truyền driver cho middleware qua `Options.Captcha`.

Driver nào có biểu mẫu cần style thì triển khai thêm `captcha.HasStyles`; middleware sẽ đặt chúng vào `<head>` của trang cùng với nonce CSP (xem [Middleware](middleware.md#the-pages)). Hãy dùng `options.TextOr(key, def)` cho các văn bản của driver, với các khóa nằm dưới một tiền tố riêng, để trang có thể dịch chúng.

## Cài đặt của riêng bạn {#your-own-settings}

Hãy thêm cài đặt của riêng bạn vào schema để có thể chỉnh sửa chúng khi chạy, và được kiểm tra hợp lệ giống như cài đặt của Shieldon:

```go
blocked, err := settings.NewSetting("app.countries.blocked", enums.SettingTypeStrings, settings.Bounds{})
if err != nil {
	log.Fatal(err)
}
schema := settings.DefaultSchema().With(blocked)
```

`settings.Bounds` nhận giá trị tối thiểu và tối đa cho số nguyên, một mẫu (pattern) cho chuỗi, hoặc một danh sách lựa chọn.

## Các kho lưu trữ và kênh khác {#other-stores-and-channels}

- Mỗi kho lưu trữ là một interface: `rules.RuleRepository`, `contracts.CounterStore`, `logs.Repository`, `contracts.SettingsRepository`, `edge.StateRepository` và `components.Repository`. Hãy triển khai một interface để lưu trạng thái tương ứng ở nơi khác; trang [Bộ lưu trữ](storage.md) liệt kê các kho lưu trữ có sẵn. `cachestore.NewCounterStore` nhận bất kỳ `contracts.Cache` nào (`Get`, `Set` kèm TTL, `Delete`), cách này thường ít công sức hơn so với tự viết một kho lưu trữ bộ đếm.
- Để thêm một kênh cảnh báo khác, hãy triển khai `alerts.Sender` và truyền nó vào `alerts.NewChannels` dưới dạng `alerts.Channel{Name: "...", Sender: ...}`; để gửi qua một HTTP client khác, hãy triển khai `alerts.WebhookPoster`. Xem [Cảnh báo](alerts.md#channels).
- Các sự kiện (package `events`) được gửi tới bất kỳ `contracts.EventDispatcher` nào; `dispatch.New` là bản có sẵn. Xem [Cách hoạt động](how-it-works.md#events).

## Xem thêm {#see-also}

- [Cách hoạt động](how-it-works.md): quy trình kiểm tra mà bước của bạn tham gia.
- [Thành phần quy tắc](rule-components.md): kiểm tra thứ tự và chạy thử (dry run).
- [Không dùng middleware](without-middleware.md): tự xử lý theo phán quyết.
