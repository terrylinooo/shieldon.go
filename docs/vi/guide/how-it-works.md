# Cách hoạt động {#how-it-works}

[Tất cả tài liệu](README.md)

Trang này giải thích những gì Shieldon thực hiện với một yêu cầu: các thuật ngữ sử dụng, các lớp phòng thủ, quy trình kiểm tra mà mọi yêu cầu đều đi qua, các phán quyết có thể đưa ra, các quy tắc và bộ lọc đưa ra phán quyết đó, cùng các lệnh cấm theo sau.

## Thuật ngữ {#terms}

| Thuật ngữ | Ý nghĩa |
|---|---|
| Bước (Stage) | Một bước trong quy trình kiểm tra: là một quy tắc hoặc một bộ lọc (`inspection.Stage`). |
| Quy tắc (Rule) | Một bước ra quyết định dựa trên đặc điểm của yêu cầu (địa chỉ, user agent, header, đường dẫn). Nằm trong package `inspection/checks`. |
| Bộ lọc (Filter) | Một bước ra quyết định dựa trên hành vi của client theo thời gian (số lượt đếm của nó). Nằm trong package `inspection/filters`. |
| Phán quyết (Verdict) | Kết quả một bước đưa ra: cho phép (allow), từ chối (deny), thử thách (challenge) hoặc hàng đợi (queue) (`inspection.Verdict`). |
| Bị chặn (Blocked) | Một yêu cầu nhận được bất kỳ phán quyết nào khác cho phép. |
| Trình thu thập dữ liệu đáng tin cậy (Trusted crawler) | Trình thu thập dữ liệu của công cụ tìm kiếm (Google, Bing và các công cụ khác) được xác minh qua DNS. |
| Lệnh cấm tạm thời (Temporary ban) | Lệnh cấm bắt đầu khi một bước (thường là bộ lọc) thử thách khách truy cập; lệnh cấm kết thúc sau một khoảng thời gian, hoặc khi khách truy cập giải xong CAPTCHA. |
| Lệnh cấm vĩnh viễn (Permanent ban) | Lệnh cấm không bao giờ tự kết thúc và CAPTCHA không thể gỡ bỏ: gồm lệnh cấm leo thang, lệnh cấm thủ công không có thời hạn, hoặc lệnh cấm do một bước yêu cầu mà không có thời hạn. Các lệnh này, cùng lệnh cấm thủ công có thời hạn, được đẩy lên [tường lửa biên](edge-firewalls.md). |
| Lệnh cấm thủ công (Manual ban) | Lệnh cấm được tạo bằng `actions.BanIP`, có hoặc không có thời hạn. CAPTCHA không thể gỡ bỏ lệnh cấm này. |
| Lệnh cấm do bước yêu cầu (Stage-requested ban) | Lệnh cấm mà một bước yêu cầu khi từ chối, chẳng hạn như lệnh cấm của honeypot: mặc định trong một ngày, hoặc không có thời hạn. |

## Các lớp phòng thủ {#the-layers}

![Các lớp phòng thủ của Shieldon: yêu cầu đi qua danh sách chặn ở tầng biên (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) nơi loại bỏ các client bị cấm, rồi đến middleware tường lửa và quy trình kiểm tra trong ứng dụng Go của bạn, trả về cho phép, từ chối 403, thử thách bằng CAPTCHA hoặc hàng đợi 503; các lệnh cấm có thời hạn lưu lại trong ứng dụng, còn lệnh cấm vĩnh viễn (do leo thang, tắt theo mặc định) và lệnh cấm thủ công được đẩy lên tầng biên.](../../images/layers.svg)

Shieldon chạy bên trong ứng dụng của bạn, phía trước các handler. Một client đáng ngờ sẽ nhận CAPTCHA và một lệnh cấm tạm thời; nếu vẫn tiếp tục, client đó có thể bị cấm vĩnh viễn, và các lệnh cấm vĩnh viễn có thể được đẩy ra [tường lửa biên](edge-firewalls.md) của bạn để client bị loại bỏ trước khi chạm tới máy chủ.

## Quy trình kiểm tra {#the-inspection-pipeline}

![Cách một yêu cầu đi qua quy trình kiểm tra: các bước chạy theo thứ tự, quy tắc IP và các quy tắc đã lưu trước, tiếp đến là trình thu thập dữ liệu đáng tin cậy, honeypot, probe quét lỗ hổng và các quy tắc khác, rồi đến các bộ lọc; bước đầu tiên trả về phán quyết sẽ quyết định kết quả; cho phép đưa yêu cầu đi tiếp vào ứng dụng, từ chối trả về 403, thử thách hiển thị CAPTCHA và bắt đầu lệnh cấm tạm thời, hàng đợi trả về 503; một yêu cầu không có bước nào ra quyết định sẽ được cho phép.](../../images/pipeline.svg)

Mỗi yêu cầu được chuyển thành một `inspection.Visitor` (địa chỉ, user agent, header, session, phương thức, đường dẫn), do `httpx.VisitorFactory` tạo ra. `shieldon.Firewall` đưa nó qua `inspection.InspectionPipeline`: các bước bạn đã tạo, theo đúng thứ tự bạn đưa vào. Bước đầu tiên trả về phán quyết sẽ định đoạt kết quả; khách truy cập vượt qua mọi bước sẽ được cho phép (`Verdict.Undecided()` cho biết trường hợp này).

Thứ tự mà dự án PHP cung cấp sẵn, một điểm khởi đầu tốt:

| Bước | Hàm khởi tạo | Căn cứ ra quyết định |
|---|---|---|
| Quy tắc IP | `checks.NewIPRule` | Danh sách cho phép và danh sách từ chối theo IP (địa chỉ và dải CIDR). |
| Danh sách quy tắc | `checks.NewRuleListRule` | Các lệnh cho phép và lệnh cấm lưu trong kho lưu trữ quy tắc. |
| Trình thu thập dữ liệu đáng tin cậy | `checks.NewTrustedBotRule` | Các công cụ tìm kiếm, được xác minh bằng DNS ngược và DNS xuôi. |
| Honeypot | `checks.NewHoneypotRule` | Yêu cầu gửi tới một [URL mồi nhử](honeypot.md). |
| Probe quét lỗ hổng | `checks.NewProbeRule` | Đường dẫn mà các [trình quét lỗ hổng](scanner-probes.md) thường thử. |
| User agent | `checks.NewUserAgentRule` | Các đoạn chuỗi user agent cần từ chối. |
| Header | `checks.NewHeaderRule` | Các giá trị header cần từ chối, các header mà yêu cầu bắt buộc phải có. |
| DNS ngược | `checks.NewRDNSRule` | Tên DNS ngược của client. Tắt trong cấu hình mặc định của PHP. |
| Tần suất | `filters.NewFrequencyFilter` | Số yêu cầu mỗi giây, mỗi phút, mỗi giờ và mỗi ngày. |
| Cookie | `filters.NewCookieFilter` | Client có chạy đoạn mã thiết lập cookie hay không. |
| Referer | `filters.NewRefererFilter` | Các yêu cầu không có `Referer`. |
| Số session mỗi client | `filters.NewMultiSessionFilter` | Số session riêng biệt trên mỗi client. |
| Khách truy cập trực tuyến | `filters.NewSessionLimitFilter` | Số khách truy cập trực tuyến cùng một lúc. |

Hãy giữ các quy tắc ở trước các bộ lọc: một IP được cho phép hoặc một trình thu thập dữ liệu đáng tin cậy sẽ bỏ qua mọi bước đứng sau quy tắc của nó. Một bước bạn không tạo ra thì không tốn chi phí nào. `pipeline.Judge` kiểm tra một cách sắp xếp và cảnh báo những lỗi mà bảng quản trị của PHP vẫn cảnh báo (chẳng hạn một bước ra lệnh cấm lại đặt phía trên một bước cho phép); xem [Thành phần quy tắc](rule-components.md).

## Phán quyết {#verdicts}

| Phán quyết | Hàm khởi tạo | Khách truy cập nhận được gì từ [middleware](middleware.md) |
|---|---|---|
| allow (cho phép) | `inspection.Allow` | Handler của bạn. |
| deny (từ chối) | `inspection.Deny` | Trang 403. |
| challenge (thử thách) | `inspection.Challenge` | Trang 403 kèm [CAPTCHA](captcha.md). Giải xong sẽ gỡ lệnh cấm tạm thời của khách truy cập, đếm lại từ đầu cho họ và đưa họ quay lại trang đã yêu cầu. |
| queue (hàng đợi) | `inspection.Queue` | Trang 503 thông báo trang web đang bận (đạt giới hạn trực tuyến). |

`Verdict.VisibleContext()` là những gì khách truy cập được phép thấy (`retry_after`, vị trí `position` trong hàng đợi); `Context()` và `Detail()` có thể mô tả các quy tắc của bạn nên chỉ dành cho nhật ký của bạn. Hãy kiểm tra phán quyết bằng `IsAllowed()`, đừng so sánh nó với một giá trị do bạn tự đặt: một yêu cầu không được bước nào quyết định là một phán quyết cho phép với lý do rỗng.

## Quy tắc {#rules}

- **Quy tắc IP**: địa chỉ IPv4, IPv6 và các dải CIDR. Danh sách cho phép được ưu tiên; `denyAll` từ chối mọi địa chỉ không được cho phép.
- **Danh sách quy tắc**: các lệnh cho phép và lệnh cấm trong kho lưu trữ quy tắc (cho phép và cấm thủ công, lệnh cấm tạm thời, các lệnh cấm do bước yêu cầu).
- **Trình thu thập dữ liệu đáng tin cậy**: Google, Bing, Yahoo, Yandex, Facebook và Twitter (`checks.DefaultTrustedBots()`), cùng bất kỳ trình thu thập nào bạn thêm vào, được xác minh bằng DNS ngược và DNS xuôi. Trình thu thập dữ liệu đáng tin cậy được cho phép; kẻ mạo danh dùng user agent của chúng sẽ bị từ chối. Kết quả cho mỗi địa chỉ được ghi nhớ, và các địa chỉ mới được xác minh trong phạm vi ngân sách tra cứu trên mỗi client và trên toàn hệ thống, để một đợt tràn ngập trình thu thập giả mạo không thể giam mọi yêu cầu vào việc tra cứu DNS. Hãy cung cấp cho quy tắc này một `dns.CachedResolver` bọc ngoài `dns.SystemResolver`.
- **Honeypot**: cấm client yêu cầu một URL mồi nhử; xem [Honeypot](honeypot.md).
- **Probe quét lỗ hổng**: từ chối các đường dẫn mà trình quét lỗ hổng thường thử, chẳng hạn `/.env` hoặc `/wp-login.php`, và cấm client nếu tiếp tục thử; xem [Probe quét lỗ hổng](scanner-probes.md).
- **User agent**: các đoạn chuỗi user agent cần từ chối (chẳng hạn các trình thu thập SEO và lưu trữ trang web), và tùy chọn từ chối user agent rỗng.
- **Header**: các giá trị header cần từ chối, và các header mà mọi trình duyệt đều gửi nên yêu cầu bắt buộc phải có.
- **DNS ngược**: từ chối các tên máy chủ thuộc những tên miền bạn liệt kê, và tùy chọn từ chối các client không có tên máy chủ hoặc có tên máy chủ không phân giải ngược lại đúng địa chỉ. Quy tắc này tra cứu DNS cho mọi địa chỉ mới mà không có ngân sách tra cứu, vì vậy chỉ dùng nó phía sau một lớp có thể giới hạn việc đó, chẳng hạn CDN hoặc giới hạn tần suất của proxy.

## Bộ lọc {#filters}

Bộ lọc đếm hành vi của từng client và thử thách client nào vượt giới hạn:

- **Tần suất**: số yêu cầu mỗi giây, mỗi phút, mỗi giờ và mỗi ngày. Mỗi giới hạn là một `*int` trong `filters.FrequencyConfig`; giá trị nil sẽ tắt giới hạn đó, và `DefaultFrequencyConfig()` không đặt giới hạn nào, nên hãy tự đặt những giới hạn bạn cần. Giá trị mặc định của dự án PHP là 5, 60, 1.000 và 5.000.
- **Cookie**: một cookie được thiết lập bằng JavaScript. Hãy in `CookieFilter.Script(nonce)` vào `<head>` của các trang; client nào không bao giờ chạy đoạn mã này sẽ bị thử thách. Xem [Cookie JavaScript](javascript-cookie.md).
- **Referer**: các yêu cầu không có `Referer`.
- **Số session mỗi client**: số session riêng biệt trên mỗi client (tùy chọn `SessionID` của middleware).
- **Khách truy cập trực tuyến**: số khách truy cập trực tuyến cùng lúc. Thay vì bị thử thách, khách truy cập vượt giới hạn sẽ được đưa vào hàng đợi (mã 503). Khách truy cập được đếm theo session, nên một bot bỏ session cookie sẽ chiếm một chỗ mới cho mỗi yêu cầu: hãy giữ bộ lọc tần suất ở phía trước.

Một client là một địa chỉ IPv4 hoặc một mạng IPv6 (mặc định là `/64`, cấu hình qua `IPv6Prefix` trong cấu hình của từng bộ lọc). Số lượt đếm được lưu trong kho lưu trữ bộ đếm, nơi mọi máy chủ phải dùng chung ([Bộ lưu trữ](storage.md)).

## Lệnh cấm {#bans}

- **Lệnh cấm tạm thời** (`rules.NewTemporaryBans`, truyền vào qua `shieldon.WithTemporaryBans`). Khách truy cập bị một bước thử thách sẽ bị cấm trong số giây bạn chỉ định (một giờ theo mặc định của PHP) và thấy CAPTCHA trên mọi yêu cầu cho đến khi giải xong hoặc lệnh cấm kết thúc. Nếu không dùng tính năng này, thử thách chỉ kéo dài đúng bằng cửa sổ thời gian đã bị kích hoạt.
- **Leo thang** (mặc định tắt, giống PHP). Truyền `rules.DefaultEscalation()` (hoặc `rules.NewEscalation`) vào `checks.NewRuleListRule`: khách truy cập đang bị cấm mà vẫn liên tục gửi yêu cầu dồn dập (10 yêu cầu, mỗi yêu cầu cách lần trước tối đa 5 giây; khoảng nghỉ 1.800 giây sẽ đếm lại từ đầu) sẽ bị cấm vĩnh viễn. Tính năng này tốn một lần ghi cho mỗi yêu cầu từ khách truy cập đang bị cấm. Hãy thận trọng khi bật: người dùng thật cũng có thể chạm ngưỡng (ai đó tải lại trang thử thách, ứng dụng một trang gửi nhiều yêu cầu cho mỗi màn hình, nhiều người dùng chung một địa chỉ).
- **Lệnh cấm thủ công** được tạo bằng `actions.BanIP`; CAPTCHA không thể gỡ bỏ chúng. `actions.UnbanIP` gỡ một lệnh cấm, `actions.AllowIP` cho phép một địa chỉ.
- **Lệnh cấm do bước yêu cầu.** [Honeypot](honeypot.md) và [probe quét lỗ hổng](scanner-probes.md) tự cấm client; một bước của riêng bạn cũng có thể làm vậy bằng cách trả về `inspection.Deny(reason, detail, ctx, inspection.BanFor(3600))` (hoặc `inspection.BanForGood()`). Các lệnh cấm này được lưu bởi `rules.RequestedBans` mà bạn truyền vào qua `shieldon.WithRequestedBans`.

Các lệnh cấm được đọc bởi bước danh sách quy tắc. Nếu không có bước này, lệnh cấm tạm thời vẫn được lưu nhưng không có gì thực thi chúng. Các lệnh cấm vĩnh viễn có thể được đẩy lên [tường lửa biên](edge-firewalls.md).

## Sự kiện {#events}

Tường lửa và các hành động phát ra sự kiện (package `events`): `VisitorBlocked`, `IPBanned`, `BanEscalated`, `CaptchaPassed`, `IPUnbanned`, `IPAllowed`, `AllowRevoked`, `CountersReset`, `ExpiredPruned`, `SettingsUpdated` và `EdgeSynced`. Truyền một `dispatch.EventDispatcher` qua `shieldon.WithEvents`, và lắng nghe bằng `dispatch.On`:

```go
logBlocked := dispatch.On(func(ctx context.Context, e *events.VisitorBlocked) error {
	slog.InfoContext(ctx, "blocked", "ip", e.Visitor.IP(), "reason", e.Verdict.Reason())
	return nil
})
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatch.New(logBlocked)))
```

Để lưu nhật ký các yêu cầu bị chặn như bảng quản trị của PHP, hãy ghi chúng bằng một `logs.Repository` (bản SQL là `sqlstore.NewLogRepository`) từ một listener như vậy.

## Xem thêm {#see-also}

- [Middleware](middleware.md) và [Framework](frameworks.md).
- [Cấu hình](configuration.md): cài đặt khi chạy và các hành động.
