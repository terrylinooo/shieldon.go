# Tài liệu Shieldon for Go {#shieldon-for-go-documentation}

Các hướng dẫn cài đặt, cấu hình và vận hành Shieldon for Go, một tường lửa ứng dụng web (WAF) dành cho các ứng dụng Go: middleware `net/http` không phụ thuộc thư viện ngoài, chỉ dùng thư viện chuẩn. Hãy bắt đầu với [Cài đặt](installation.md) và [Cách hoạt động](how-it-works.md); các trang còn lại có thể đọc theo bất kỳ thứ tự nào. Trang giới thiệu của dự án là [README](../../../readmes/README.vi.md), còn tài liệu tham khảo API nằm trên [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

Module này là phiên bản chuyển thể cho Go của phần Core trong dự án PHP, tức phần không phụ thuộc framework của Shieldon 3.x. Bảng quản trị, REST API, máy chủ MCP và các lệnh Artisan của dự án PHP thuộc về phần tích hợp Laravel nên không được chuyển thể; tuy nhiên các hành động và cài đặt mà chúng gọi tới thì có.

## Bắt đầu {#getting-started}

| Tài liệu | Nội dung |
|---|---|
| [Cài đặt](installation.md) | Yêu cầu hệ thống, module, các bảng, bọc router của bạn, địa chỉ của client khi đặt sau CDN hoặc bộ cân bằng tải, tác vụ dọn dẹp định kỳ, cập nhật. |
| [Cách hoạt động](how-it-works.md) | Các thuật ngữ, quy trình kiểm tra, phán quyết, quy tắc, bộ lọc, lệnh cấm và sự kiện. |
| [Cấu hình](configuration.md) | Tùy chọn và giá trị mặc định của từng bước, cài đặt khi chạy, các hành động, cùng các trang và bản dịch của chúng. |
| [Middleware](middleware.md) | Các tùy chọn, session, các trang, chặn khi lỗi (fail closed) hoặc cho qua khi lỗi (fail open), gửi cảnh báo sau khi trả phản hồi. |
| [Framework](frameworks.md) | `net/http`, Chi, Gorilla, Echo, Gin và Fiber. |

## Bảo vệ {#protection}

| Tài liệu | Nội dung |
|---|---|
| [Thành phần quy tắc](rule-components.md) | Sắp xếp thứ tự và bật/tắt các bước khi chạy, kiểm tra thứ tự, các thành phần được tạo mà không cần viết mã, thử nghiệm một yêu cầu. |
| [Honeypot](honeypot.md) | Các URL mồi nhử ẩn trong mã JavaScript của bạn, cấm bất kỳ ai yêu cầu tới chúng. |
| [Probe quét lỗ hổng](scanner-probes.md) | Từ chối các đường dẫn mà trình quét lỗ hổng thường thử, và cấm những client cứ tiếp tục thử. |
| [Cấm các yêu cầu được tạo cho trang web khác](cross-site-bans.md) | Vì sao một yêu cầu do trình duyệt tạo cho trang web khác không bị cấm theo mặc định, và công tắc để cấm nó. |
| [Cookie JavaScript](javascript-cookie.md) | Thử thách các client không chạy JavaScript, đồng thời giữ cho client AJAX và API vẫn hoạt động. |
| [Các driver CAPTCHA](captcha.md) | Hình ảnh, bằng chứng công việc (proof of work), câu đố trượt, reCAPTCHA và Turnstile: mỗi loại chứng minh điều gì và tốn chi phí ra sao. |

## Vận hành {#operations}

| Tài liệu | Nội dung |
|---|---|
| [Cảnh báo](alerts.md) | Gửi cảnh báo lệnh cấm tới Slack, Discord và Telegram, cơ chế chống ngập thông báo, gửi sau khi trả phản hồi. |
| [Tường lửa biên](edge-firewalls.md) | Đẩy các lệnh cấm vĩnh viễn lên Cloudflare, AWS WAF, Google Cloud Armor hoặc Azure WAF, và đọc địa chỉ của client khi đặt sau tầng biên. |
| [Bộ lưu trữ](storage.md) | Các kho lưu trữ SQL, cache và trong bộ nhớ, cùng tác vụ dọn dẹp định kỳ. |
| [Chạy trên nhiều máy chủ](several-servers.md) | Trạng thái nào nằm ở đâu và những gì mọi máy chủ phải dùng chung. |
| [Giới hạn đã biết](known-limitations.md) | Những đánh đổi cần lưu ý. |

## Ngoài middleware {#beyond-the-middleware}

| Tài liệu | Nội dung |
|---|---|
| [Mở rộng](extending.md) | Tự xây dựng bước, driver CAPTCHA, cài đặt và kho lưu trữ của riêng bạn. |
| [Không dùng middleware](without-middleware.md) | Tự xử lý phán quyết trong một handler của riêng bạn, với cảnh báo, đồng bộ với tầng biên và tác vụ dọn dẹp được kết nối thủ công. |

## Phiên bản chuyển thể {#the-port}

[PORTING.md](../../../PORTING.md) đối chiếu từng tệp trong phần Core của dự án PHP với tệp tương ứng trong Go và liệt kê mọi điểm khác biệt có chủ đích so với PHP; [CHANGELOG.md](../../../CHANGELOG.md) liệt kê các thay đổi theo từng bản phát hành. Tài liệu riêng của dự án PHP, dành cho phần tích hợp Laravel và bảng quản trị của nó, có tại <https://terrylinooo.github.io/shieldon/3.x/>.
