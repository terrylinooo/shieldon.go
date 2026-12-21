# Cảnh báo {#alerts}

[Tất cả tài liệu](README.md)

Package `alerts` gửi cảnh báo về lệnh cấm tới Slack, Discord và Telegram thông qua bất kỳ `contracts.HTTPClient` nào (một `*http.Client` cũng là một `contracts.HTTPClient`). Package này có cơ chế chống ngập thông báo và có thể giữ cảnh báo lại cho đến khi handler của bạn trả về.

## Thiết lập {#setting-it-up}

```go
clk := clock.System{}
var ruleStore rules.RuleRepository // your rule store
var counters *sqlstore.CounterStore // your counter store
var pipeline *inspection.InspectionPipeline

// nil: an http.Client with a short timeout that follows no redirects.
poster := alerts.NewHTTPWebhookPoster(nil)
// Only the channels you configured; a malformed one is logged and left out.
channels := alerts.FromSettings(poster, map[string]string{
	"slack_webhook_url":   os.Getenv("SHIELDON_SLACK_WEBHOOK_URL"),
	"discord_webhook_url": os.Getenv("SHIELDON_DISCORD_WEBHOOK_URL"),
	"telegram_bot_token":  os.Getenv("SHIELDON_TELEGRAM_BOT_TOKEN"),
	"telegram_chat_id":    os.Getenv("SHIELDON_TELEGRAM_CHAT_ID"),
}, nil, nil)

throttleConfig := alerts.DefaultThrottleConfig() // one alert per kind every 10 minutes
throttle, err := alerts.NewThrottle(counters, clk, throttleConfig)
if err != nil {
	log.Fatal(err)
}
composer, err := alerts.NewComposer(alerts.ComposerConfig{Site: "example.com", TimeZone: "Asia/Taipei"})
if err != nil {
	log.Fatal(err)
}
send, err := alerts.Throttled(channels, throttle, alerts.BanAlertsConfig{
	Writer: composer,
	Kinds:  []enums.AlertKind{enums.AlertKindBanEscalated, enums.AlertKindTemporaryBan, enums.AlertKindManualBan},
})
if err != nil {
	log.Fatal(err)
}
deferred := alerts.NewDeferredAlerts(send)

// The alerts' listeners and your own, such as a log of blocked visitors.
logBlocked := dispatch.On(func(_ context.Context, e *events.VisitorBlocked) error {
	slog.Info("shieldon blocked a visitor", "ip", e.Visitor.IP())
	return nil
})
dispatcher := dispatch.New(append(deferred.Listeners(), logBlocked)...)

bans, err := rules.NewTemporaryBans(ruleStore, clk, 3600)
if err != nil {
	log.Fatal(err)
}
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatcher), shieldon.WithTemporaryBans(bans))
ban := actions.NewBanIP(ruleStore, clk, dispatcher) // manual bans alert too
_, _ = firewall, ban
// Pass deferred as middleware.Options.Alerts; from a scheduled job,
// send.Flush(ctx) sends the summaries no later ban brings.
```

Sau đó, truyền `deferred` vào [middleware](middleware.md) dưới dạng `Options.Alerts`. Khi đó, các cảnh báo của một yêu cầu chỉ được gửi đi sau khi handler của bạn đã trả về và middleware đã đẩy phản hồi đi, nên khách truy cập nhận được trang trước khi các kênh được gọi. Nếu không dùng middleware, hãy gọi `deferred.Begin(ctx)` trước tường lửa; sau khi phản hồi đã được ghi, gọi `http.NewResponseController(w).Flush()` rồi đến `deferred.Send(ctx)`. Lý do là net/http giữ một phản hồi nhỏ trong bộ đệm cho đến khi handler trả về, nên nếu không flush thì client sẽ phải chờ các kênh.

## Kênh {#channels}

- `alerts.FromSettings` chỉ tạo những kênh mà bạn đã cấu hình: một cài đặt rỗng hoặc bị thiếu sẽ khiến kênh tương ứng bị bỏ qua. Một cài đặt sai định dạng (một URL `http://`, một token gõ nhầm) cũng bị bỏ qua và được báo cho đối số `report` hoặc ghi vào nhật ký; các kênh khác và yêu cầu vẫn tiếp tục bình thường. Telegram cần cả token lẫn chat id; `telegram_api_base` cho phép trỏ nó tới máy chủ Bot API của riêng bạn.
- Đừng đặt các URL webhook và token của bot trong mã nguồn, vì chúng là thông tin bí mật. Các bộ gửi lưu chúng trong một `alerts.Secret`, kiểu này không bao giờ in chúng ra (`fmt` và `slog` chỉ hiển thị một chuỗi giữ chỗ, còn mã hóa JSON, text và gob đều từ chối nó), và các lỗi mà bộ gửi trả về cũng không bao giờ trích dẫn chúng.
- Để dùng một dịch vụ khác, hãy cài đặt `alerts.Sender` và truyền nó vào `alerts.NewChannels`. Để gửi qua một HTTP client khác, hãy cài đặt `alerts.WebhookPoster`.
- Để kiểm tra các kênh, hãy gửi một tin nhắn thử: tạo tin nhắn bằng `composer.Test(time.Now())`, sau đó `channels.Send(ctx, alert)` sẽ trả về `Delivery` của từng kênh, kèm lỗi nếu việc gửi thất bại.
- Discord không ping ai, bất kể nội dung tin nhắn là gì. Telegram không có tùy chọn tương tự: một `@username` trong tên trang web của bạn sẽ gửi thông báo tới thành viên đó.

## Loại {#kinds}

Theo mặc định, `BanAlertsConfig.Kinds` chỉ gồm các lệnh cấm vĩnh viễn (`enums.AlertKindBanEscalated`), giống như bản PHP. Các loại còn lại là `AlertKindTemporaryBan`, `AlertKindManualBan`, `AlertKindHoneypotBan`, `AlertKindProbeBan` và `AlertKindStageBan`.

`alerts.Unthrottled` gửi cảnh báo cho mọi lệnh cấm, nên một đợt lệnh cấm dồn dập sẽ làm ngập các kênh. Chỉ dùng nó cho những loại không thể phát sinh hàng loạt, chẳng hạn như chỉ riêng lệnh cấm thủ công.

## Cơ chế chống ngập thông báo {#the-throttle}

- Với `alerts.Throttled`, mỗi loại chỉ gửi tối đa một cảnh báo trong mỗi cửa sổ thời gian (mặc định là 10 phút), sau đó gửi kèm dòng "thêm N lệnh cấm trong khoảng thời gian này" cùng với cảnh báo đầu tiên của một cửa sổ sau đó.
- Cơ chế này đếm trong kho lưu trữ bộ đếm, nên mọi máy chủ dùng chung kho lưu trữ đó cũng dùng chung giới hạn. Các cửa sổ thời gian là cố định và bám theo đồng hồ (10:00, 10:10, ...), chứ không tính từ lệnh cấm đầu tiên. Hai cơ chế giới hạn dùng chung một kho lưu trữ sẽ dùng chung số đếm: hãy đặt cho mỗi cơ chế một `Scope` riêng.
- Bản tóm tắt của một cửa sổ được gửi đi cùng cảnh báo đầu tiên của một cửa sổ sau đó; để gửi nó ngay cả khi không có lệnh cấm nào tiếp theo, hãy gọi `send.Flush(ctx)` từ một tác vụ định kỳ ít nhất một lần mỗi cửa sổ, được khởi tạo giống hệt như các yêu cầu khởi tạo nó (cùng kho lưu trữ, `Window`, `Scope` và các loại). Bản tóm tắt chờ được gửi trong sáu cửa sổ (một giờ); hãy tăng `Lookback` để giữ nó lâu hơn.
- Khi kho lưu trữ gặp lỗi, không có cảnh báo nào được gửi (gửi mà không có số đếm có thể làm ngập các kênh); lỗi này sẽ được báo cáo.
- Không có gì được thử lại. Lỗi được chuyển tới `BanAlertsConfig.Report` hoặc ghi vào nhật ký, nêu rõ kênh và phản hồi của dịch vụ, nhưng không bao giờ để lộ thông tin bí mật.

## Nội dung tin nhắn {#wording}

`alerts.ComposerConfig` nhận tên và địa chỉ của trang web, múi giờ, cùng `Messages` (dùng các khóa như trong `alerts.DefaultMessages()`) hoặc một `MessagesFunc` được gọi khi soạn cảnh báo, phục vụ việc dịch. Ở mọi kênh, tin nhắn đều là văn bản thuần: Slack nhận các khối văn bản thuần, Discord nhận văn bản đã escape Markdown, còn Telegram không có định dạng. Để tự soạn nội dung theo cách riêng, hãy cài đặt `alerts.Writer`.

## Xem thêm {#see-also}

- [Middleware](middleware.md#alerts-after-the-response).
- [Cách hoạt động](how-it-works.md#events): các sự kiện đứng sau cảnh báo.
