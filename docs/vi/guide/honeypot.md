# Honeypot {#honeypot}

[Tất cả tài liệu](README.md)

Các trình quét lỗ hổng trích xuất các endpoint API từ mã script của trang web rồi thử gọi chúng. Honeypot cung cấp cho chúng vài endpoint để tìm thấy: các URL mồi nhử trông giống endpoint thanh toán, đơn hàng và tài khoản, được giấu trong mã JavaScript đã build của bạn, những URL mà không người thật nào yêu cầu tới.

![Honeypot: TrapGenerator ghi các đường dẫn mồi nhử vào shieldon-honeypot.json; quy trình build của bạn chèn đoạn mã mồi nhử chứa các đường dẫn đó vào mã JavaScript đã build; một trình quét lỗ hổng yêu cầu tới URL mồi nhử sẽ bị từ chối và bị cấm, còn một yêu cầu cross-site từ trình duyệt bị từ chối và ghi nhật ký nhưng mặc định không bị cấm.](../../images/honeypot.svg)

## Thiết lập {#setting-it-up}

Tạo tệp bẫy một lần bằng `honeypot.TrapGenerator` và lưu nó bằng `honeypot.TrapFile`. Đặt `checks.HoneypotRule` vào quy trình kiểm tra, sau quy tắc IP, các quy tắc đã lưu và trình thu thập dữ liệu đáng tin cậy, đồng thời cung cấp cho tường lửa một `rules.RequestedBans` để lưu các lệnh cấm mà bước này yêu cầu:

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

Quy trình build của bạn phải chèn các đường dẫn này vào mã script: `traps.Load().Traps()` liệt kê chúng (`Load` trả về nil khi tệp không tồn tại hoặc không dùng được, và `Problem()` cho biết lý do). Đối số thứ ba của bộ tạo có thể loại trừ những đường dẫn mà ứng dụng của bạn đang phục vụ. Mọi yêu cầu đều phải đến được tường lửa, dù có khớp route hay không, vì vậy hãy bọc toàn bộ router của bạn bằng [middleware](middleware.md).

## Bẫy hoạt động như thế nào {#what-a-trap-does}

Một yêu cầu tới bẫy, với bất kỳ phương thức nào, đều bị từ chối và địa chỉ đó bị cấm trong `BanSeconds` (mặc định là một ngày; đặt nil để cấm vĩnh viễn, đồng thời lệnh cấm sẽ được đẩy lên [tường lửa biên](edge-firewalls.md)). Yêu cầu được ghi nhật ký với lý do `honeypot` và gửi [cảnh báo](alerts.md) dưới dạng `honeypot_ban`.

## Những lượt chạm bẫy không dẫn đến lệnh cấm {#hits-that-do-not-ban}

Một số lượt chạm bẫy chỉ bị từ chối mà không bị cấm, để không ai có thể lợi dụng honeypot nhắm vào chính khách truy cập của bạn:

- Yêu cầu từ trình duyệt không phải do chính script của trang web gửi đi: chỉ những yêu cầu có `Sec-Fetch-Site` là `same-origin` (hoặc `none`), `Sec-Fetch-Dest` là `empty`, `Sec-Fetch-Mode` là `cors` (hoặc `same-origin`) và không có `Sec-Purpose` mới bị cấm. Một thẻ `<img>` trên trang web khác trỏ tới bẫy, một liên kết tới bẫy, hay một `<a ping>` hoặc `<link rel=prefetch>` trong nội dung HTML do người dùng của bạn đăng đều không khiến ai bị cấm. Một yêu cầu không có header nào trong số này (trình quét lỗ hổng, script, client dòng lệnh) sẽ bị cấm, trừ khi nó gửi `Sec-Purpose`.

  Các header này là do client tự khai báo: một trình quét lỗ hổng gửi `Sec-Fetch-Site: cross-site` kèm mọi yêu cầu sẽ thoát được lệnh cấm (dù mỗi yêu cầu tới bẫy vẫn bị từ chối). `BanCrossSite: true` cấm cả những yêu cầu như vậy, nhưng phải đánh đổi bằng chính kiểu tấn công mà cấu hình mặc định ngăn chặn: khi đó bất kỳ trang nào khách truy cập của bạn mở cũng có thể đặt một bẫy trong thẻ `<img>` và khiến họ bị cấm. Xem [Cấm các yêu cầu được tạo cho trang web khác](cross-site-bans.md).
- Địa chỉ nội bộ (loopback, mạng riêng, CGNAT). Khi đặt sau một proxy mà bạn chưa khai báo cho middleware, mọi client đều trông như chính proxy đó; cấm nó đồng nghĩa với cấm tất cả mọi người. Hãy khai báo proxy tin cậy trước.
- Một client mạo nhận user agent của trình thu thập dữ liệu mà bước trình thu thập dữ liệu đáng tin cậy không xác minh được sẽ chỉ bị cấm tối đa 10 phút (truyền danh sách trình thu thập vào `Crawlers`, và đặt bước đó trước honeypot).

## Quản lý bẫy {#managing-the-traps}

Để thay mới các bẫy, hãy ghi một tệp mới, build lại front end và triển khai cả hai cùng lúc. Bước này sẽ đọc tệp bẫy mới hoặc đã chỉnh sửa ở yêu cầu kế tiếp. Hãy đưa tệp này vào gói triển khai của bạn để mọi máy chủ đều có cùng một bộ bẫy.

## Xem thêm {#see-also}

- [Probe quét lỗ hổng](scanner-probes.md): bước còn lại dùng để cấm các trình quét lỗ hổng.
- [Cách hoạt động](how-it-works.md#bans).
