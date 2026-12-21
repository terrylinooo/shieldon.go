# Middleware {#the-middleware}

[Tất cả tài liệu](README.md)

Gói `github.com/terrylinooo/shieldon.go/middleware` chạy tường lửa phía trước bất kỳ handler `net/http` nào. `middleware.New` trả về một `func(http.Handler) http.Handler`, đúng dạng mà mọi router của Go đều nhận; xem [Framework](frameworks.md). Trang này trình bày cách middleware xử lý từng phán quyết, các tùy chọn của nó, cách lấy địa chỉ của client khi đặt sau proxy, session, các trang hiển thị và giao diện của chúng, cùng những gì xảy ra khi một kho lưu trữ ngừng hoạt động.

- [Middleware làm gì](#what-it-does)
- [Tùy chọn](#options)
- [Đặt sau CDN hoặc bộ cân bằng tải](#behind-a-cdn-or-a-load-balancer)
- [Session](#sessions)
- [Các trang hiển thị](#the-pages)
- [Khi tường lửa không thể ra quyết định](#when-the-firewall-cannot-decide)
- [Cảnh báo sau phản hồi](#alerts-after-the-response)

## Middleware làm gì {#what-it-does}

Hãy khởi tạo tường lửa một lần khi ứng dụng khởi động (trang [Cài đặt](installation.md#protect-your-routes) có một chương trình hoàn chỉnh), rồi bọc handler của bạn:

```go
shield, err := middleware.New(firewall, middleware.Options{
	Captcha:    image,
	Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
})
if err != nil {
	log.Fatal(err)
}
http.ListenAndServe(":8080", shield(mux))
```

Với mỗi yêu cầu, middleware tạo đối tượng `Visitor`, đưa nó qua tường lửa rồi xử lý theo phán quyết:

| Phán quyết | Phản hồi |
|---|---|
| allow | Handler của bạn xử lý yêu cầu. |
| challenge | 403 kèm một trang chứa biểu mẫu CAPTCHA. Biểu mẫu gửi về chính URL đó; trả lời đúng sẽ gỡ lệnh cấm tạm thời của khách truy cập, đặt lại bộ đếm của họ và chuyển hướng (303) đến URL họ đã yêu cầu. Trả lời sai thì biểu mẫu hiện lại, kèm thông báo rằng câu trả lời chưa đúng. |
| deny | 403 kèm trang chặn, có header `Retry-After` khi lệnh chặn có thời điểm kết thúc. |
| queue | 503 kèm trang chặn ("trang web đang bận"). |

Khi không có CAPTCHA (`Options.Captcha` là nil), khách truy cập bị thử thách sẽ nhận trang chặn. Các trang được gửi kèm `Cache-Control: no-store` và `X-Content-Type-Options: nosniff`.

Header `Retry-After` được gửi mỗi khi ngữ cảnh hiển thị của phán quyết có `retry_after` (`inspection.ContextRetryAfter`, thuộc bất kỳ kiểu số nguyên nào). Lệnh cấm có thời hạn luôn cung cấp giá trị này, nên header cũng đi kèm các trang 403, và điều đó là có chủ đích: lệnh cấm tạm thời sẽ kết thúc, và đây chính là header mà các client vốn quen đọc để hiểu thông điệp "hãy quay lại sau". Giới hạn trực tuyến có sẵn (`filters.SessionLimitFilter`) chỉ xếp hàng kèm vị trí của khách truy cập, nên phản hồi 503 của nó không có `Retry-After`; một bước xếp hàng do bạn tự viết có thể thêm header này. Các mã lý do nội bộ (như `minutely_limit`) không bao giờ được hiển thị, vì chúng sẽ cho bot thu thập dữ liệu biết nó đã chạm giới hạn nào.

## Tùy chọn {#options}

Chỉ có tường lửa là bắt buộc. `New` trả về một lỗi bọc `middleware.ErrInvalidOptions` khi tường lửa là nil, hoặc khi có CAPTCHA nhưng thiếu `Challenges`.

| Tùy chọn | Mặc định | Tác dụng |
|---|---|---|
| `Visitors` | không có proxy tin cậy | Tạo đối tượng khách truy cập; xem [bên dưới](#behind-a-cdn-or-a-load-balancer). |
| `SessionID` | không có session | Trả về session id của yêu cầu, dùng cho các bộ lọc session. |
| `Captcha` | không có | CAPTCHA mà khách truy cập bị thử thách phải giải; xem [Trình điều khiển CAPTCHA](captcha.md). |
| `Challenges` | không có | Một `middleware.ChallengeResolver` dùng để kiểm tra câu trả lời: `actions.NewResolveChallenge(...)`, hoặc resolver của riêng bạn bọc quanh nó. Bắt buộc khi có `Captcha`. |
| `FormOptions` | tiếng Anh, không có nonce | Ngôn ngữ của CAPTCHA, nonce CSP của trang và các văn bản đã dịch, theo từng yêu cầu. |
| `Render` | `middleware.DefaultRender` | Tạo ra trang chặn và trang thử thách. |
| `Alerts` | không có | `alerts.DeferredAlerts`: các cảnh báo lệnh cấm của yêu cầu được gửi đi sau khi handler của bạn đã trả về và phản hồi đã được flush. |
| `Skip` | không có | Cho yêu cầu đi qua mà không kiểm tra khi hàm này trả về true (health check, các trang quản trị của riêng bạn). |
| `FailOpen` | false | Cho yêu cầu đi qua khi không thể kiểm tra nó; xem [bên dưới](#when-the-firewall-cannot-decide). |
| `MaxFormBytes` | 64 KiB | Kích thước tối đa của phần thân câu trả lời được đọc. |
| `Logger` | `slog.Default()` | Nhận các sự cố phát sinh: từ kho lưu trữ, CAPTCHA hay trang hiển thị. |

Middleware không khởi chạy goroutine nào và không tự lưu trạng thái: bộ đếm, lệnh cấm và các token CAPTCHA đã dùng đều nằm trong các kho lưu trữ mà bạn cung cấp cho các bước. Nhờ vậy, middleware an toàn khi dùng đồng thời và hoạt động y hệt trên nhiều máy chủ dùng chung các kho lưu trữ đó ([Bộ lưu trữ](storage.md)).

## Đặt sau CDN hoặc bộ cân bằng tải {#behind-a-cdn-or-a-load-balancer}

Theo mặc định, client được xác định bằng `r.RemoteAddr`. Khi đặt sau proxy, mọi yêu cầu đều đến từ proxy: mọi lệnh cấm đều rơi vào proxy, và vì thế rơi vào tất cả mọi người. Hãy cho middleware biết những proxy nào đáng tin cậy:

```go
// Your own load balancers (addresses or CIDR ranges): the client is read
// from X-Forwarded-For, walking from the right past the trusted hops.
visitors, err := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})

// Behind an edge: its published ranges (shipped with the module) and your
// own proxies are trusted, and the client is read from the edge's header.
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})

shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

| Tầng biên | Header được đọc |
|---|---|
| `TrustedEdgeCloudflare` | `CF-Connecting-IP` |
| `TrustedEdgeAWS` | `X-Forwarded-For` (các dải địa chỉ phía origin của CloudFront) |
| `TrustedEdgeGoogle` | `X-Forwarded-For`, bỏ đi địa chỉ của chính bộ cân bằng tải |
| `TrustedEdgeAzure` | `X-Azure-SocketIP` (không bao giờ dùng `X-Azure-ClientIP`, header mà client có thể tự ghi) |

Header chỉ được đọc khi kết nối đến từ một địa chỉ tin cậy, nên client truy cập thẳng vào máy chủ không thể tự khai địa chỉ của mình. Để dùng các dải địa chỉ tầng biên mới hơn bản đi kèm sẵn, hãy ghi chúng bằng `httpx.WriteEdgeRanges` từ một tác vụ định kỳ, đọc chúng bằng `ranges := httpx.LoadEdgeRanges(edge, directory)` rồi truyền `&ranges` làm đối số thứ hai của `ForEdge`. Trang [Tường lửa biên](edge-firewalls.md#the-real-client-ip-behind-an-edge) có thông tin chi tiết.

Đừng đặt middleware "real IP" của router (chẳng hạn `middleware.RealIP` của Chi) phía trước Shieldon: nó ghi đè `r.RemoteAddr` dựa trên các header mà bất kỳ client nào cũng có thể gửi.

## Session {#sessions}

Các bộ lọc session (`filters.MultiSessionFilter`, `filters.SessionLimitFilter`) đếm theo session id. Hãy cung cấp cho middleware một hàm đọc giá trị này, từ thư viện session của bạn hoặc từ cookie:

```go
SessionID: func(r *http.Request) string {
	if c, err := r.Cookie("session_id"); err == nil {
		return c.Value
	}
	return ""
},
```

Nếu middleware session là nơi thiết lập cookie, nó phải chạy trước middleware của Shieldon. Một yêu cầu không có session sẽ bị tính là một session mới ở mỗi lần gửi, vì vậy hãy giữ bộ lọc tần suất ở phía trước các bộ lọc session.

## Các trang hiển thị {#the-pages}

`DefaultRender` tạo ra các trang tiếng Anh đơn giản bằng `html/template`. Để trang có giao diện và ngôn ngữ phù hợp với trang web của bạn, hãy truyền vào một `RenderFunc`:

```go
var pages = template.Must(template.ParseFS(templates, "shieldon/*.html"))

Render: func(w io.Writer, page middleware.Page) error {
	if page.Challenge {
		return pages.ExecuteTemplate(w, "challenge.html", page)
	}
	return pages.ExecuteTemplate(w, "blocked.html", page)
},
```

Một `Page` chứa mã trạng thái, phán quyết, khách truy cập, `Retry` (câu trả lời gần nhất bị sai), `RetryAfter` (số giây, hoặc 0), `Lang`, `Nonce`, và với trang thử thách thì có thêm `Form` và `Styles` của CAPTCHA:

- `Form` được đặt bên trong `<form method="post">`, cùng một input ẩn `middleware.ChallengeField` (`shieldon_challenge`) và một nút gửi. Đây là HTML đã được CAPTCHA escape; trong `html/template`, hãy chuyển đổi nó bằng `template.HTML(page.Form)`.
- `Styles` (dành cho câu đố trượt) được đặt trong một thẻ `<style>` nằm trong `<head>` của trang, kèm nonce nếu có (`template.CSS(page.Styles)`).
- Chỉ hiển thị cho khách truy cập `page.Verdict.VisibleContext()` (thời gian phải chờ, vị trí trong hàng đợi), tuyệt đối không hiển thị `Context()` hay `Detail()`, vì chúng có thể để lộ các quy tắc của bạn.

`FormOptions` thiết lập ngôn ngữ của CAPTCHA (`Locale`, chẳng hạn `zh_TW`), nonce CSP của trang và các văn bản của CAPTCHA theo từng yêu cầu; ngôn ngữ và nonce đó cũng được truyền cho trang. Nếu việc render thất bại, lỗi sẽ được ghi nhật ký và trang được thay bằng một trang văn bản thuần với cùng mã trạng thái.

## Khi tường lửa không thể ra quyết định {#when-the-firewall-cannot-decide}

Khi yêu cầu không thể được kiểm tra (cơ sở dữ liệu ngừng hoạt động, không tạo được đối tượng khách truy cập), lỗi sẽ được ghi nhật ký và khách truy cập nhận mã 503: tường lửa chặn khi lỗi (fail closed), tương tự như phiên bản PHP để lỗi chặn đứng yêu cầu. Đặt `FailOpen: true` thì các yêu cầu như vậy sẽ được cho đi tiếp tới handler của bạn; cách này giữ cho trang web hoạt động khi các kho lưu trữ gặp sự cố, với cái giá là không có lớp bảo vệ nào trong suốt thời gian đó.

`FailOpen` không áp dụng cho thử thách. Khi CAPTCHA không thể tạo biểu mẫu, hoặc kho lưu trữ quy tắc gặp lỗi trong lúc kiểm tra câu trả lời, lỗi sẽ được ghi nhật ký và phản hồi là 503, bất kể giá trị của `FailOpen`: cho qua khi lỗi (fail open) ở đây đồng nghĩa với việc để khách truy cập đang bị thử thách vượt qua thử thách. Nếu không kết nối được tới nhà cung cấp CAPTCHA (reCAPTCHA, Turnstile) trong lúc kiểm tra câu trả lời, câu trả lời sẽ bị tính là sai, nên khách truy cập lại thấy biểu mẫu kèm mã 403.

## Cảnh báo sau phản hồi {#alerts-after-the-response}

Khi `Options.Alerts` được đặt là một `alerts.DeferredAlerts` có các listener gắn trên dispatcher của tường lửa, các cảnh báo lệnh cấm của một yêu cầu sẽ được giữ lại và chỉ gửi đi sau khi handler của bạn đã trả về. Khi một yêu cầu có cảnh báo cần gửi, middleware sẽ flush phản hồi trước, để khách truy cập có yêu cầu gây ra lệnh cấm nhận được trang trước khi Slack hoặc Telegram được gọi (PHP gọi `fastcgi_finish_request()` cũng vì lý do này). Nếu `ResponseWriter` không thể flush (một wrapper che mất `http.Flusher` và không có `Unwrap`), client sẽ phải chờ các kênh gửi xong. Xem [Cảnh báo](alerts.md).

## Xem thêm {#see-also}

- [Framework](frameworks.md): dùng middleware với Gin, Echo, Chi và các framework khác.
- [Không dùng middleware](without-middleware.md): tự viết handler của riêng bạn.
- [Cách hoạt động](how-it-works.md): các bước và các phán quyết.
