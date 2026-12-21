# Trình điều khiển CAPTCHA {#captcha-drivers}

[Tất cả tài liệu](README.md)

Khách truy cập bị thử thách sẽ thấy một trang có CAPTCHA. Giải xong CAPTCHA sẽ gỡ lệnh cấm tạm thời của họ và đặt lại các bộ đếm của bộ lọc về từ đầu, nên yêu cầu tiếp theo sẽ được cho qua. Trang này so sánh các trình điều khiển và giải thích cách các trình điều khiển tự lưu trữ (self-hosted) quản lý token. Trang cũng trình bày về bằng chứng công việc (proof of work) và câu đố trượt: mỗi loại chứng minh được điều gì, không ngăn được điều gì và tốn chi phí ra sao.

## Chọn trình điều khiển {#choosing-a-driver}

Mọi trình điều khiển đều triển khai `captcha.Captcha`; hãy truyền một trình điều khiển cho [middleware](middleware.md) qua `Options.Captcha`.

| Trình điều khiển | Hàm khởi tạo | Khách truy cập cần làm gì | Bên thứ ba |
|---|---|---|---|
| Hình ảnh | `captcha.NewImageCaptcha` | Gõ lại các ký tự trong một hình ảnh được vẽ trên máy chủ. | Không có. |
| Bằng chứng công việc (proof of work) | `captcha.NewProofOfWorkCaptcha` | Không cần làm gì: trình duyệt xử lý trong giây lát rồi tự gửi biểu mẫu. | Không có. |
| Câu đố trượt | `captcha.NewSliderCaptcha` | Kéo một mảnh ghép vào chỗ trống trên bức ảnh (hoặc dùng các phím mũi tên). | Không có. |
| reCAPTCHA v2, v3 | `captcha.NewReCaptcha`, `captcha.NewReCaptchaV3` | Đánh dấu vào ô kiểm của Google, hoặc không cần làm gì (v3 chấm điểm ngầm phía sau). | Google. |
| Turnstile | `captcha.NewTurnstile` | Thường không cần làm gì; Cloudflare tự quyết định. | Cloudflare. |

- Các trình điều khiển tự lưu trữ nhận một khóa bí mật dài ít nhất 16 byte (đừng để khóa này trong mã nguồn), kho lưu trữ bộ đếm và một đồng hồ, cùng các tùy chọn khởi đầu từ `DefaultImageOptions()`, `DefaultProofOfWorkOptions()` hoặc `DefaultSliderOptions()`. Các hình ảnh được vẽ bằng thư viện chuẩn; không cần thư viện C hay tệp phông chữ nào.
- reCAPTCHA và Turnstile nhận site key, secret key của bạn và một `contracts.FormPoster` dùng để xác minh câu trả lời với nhà cung cấp: `captcha.NewHTTPFormPoster(nil)` gửi yêu cầu với thời gian chờ 5 giây và không đi theo bất kỳ chuyển hướng nào; hãy truyền `*http.Client` của riêng bạn nếu muốn thay đổi một trong hai điều này.
- Với reCAPTCHA v3, khách truy cập bị chấm điểm dưới `MinScore` (0,5) không có câu đố nào để dự phòng và sẽ liên tục thất bại cho đến khi lệnh cấm hết hạn, vì vậy đừng chỉ dựa vào nó cho những trang mà người dùng bắt buộc phải truy cập được.
- Các script của nhà cung cấp phải được Content-Security-Policy của bạn cho phép; hãy truyền nonce của trang vào `captcha.FormOptions.Nonce` (tùy chọn `FormOptions` của middleware).

Trình điều khiển của riêng bạn cần triển khai `captcha.Captcha`: `Form` trả về các trường cần đặt vào biểu mẫu, `Verify` kiểm tra các trường được gửi lên. Hãy triển khai thêm `captcha.HasStyles` nếu trình điều khiển cần một stylesheet.

## Token của các trình điều khiển tự lưu trữ {#self-hosted-tokens}

Ba trình điều khiển tự lưu trữ không giữ session: biểu mẫu mang theo một token gắn với IP của khách truy cập, chỉ có hiệu lực cho một lần thử và được đánh dấu là đã dùng trong kho lưu trữ bộ đếm, được ký bằng khóa bí mật bạn cung cấp. Khi chạy trên nhiều máy chủ, mọi máy chủ đều cần dùng cùng một khóa bí mật và cùng một kho lưu trữ bộ đếm; xem [Bộ lưu trữ](storage.md). Token và câu trả lời được so sánh trong thời gian hằng định (constant time).

## Bằng chứng công việc {#proof-of-work}

Bằng chứng công việc được thiết kế theo tinh thần của [ALTCHA](https://altcha.org/): trang công bố giá trị SHA-256 của một salt ngẫu nhiên kèm một số bí mật, rồi một script trong trình duyệt thử lần lượt từng số cho đến khi tìm ra số đó và tự gửi biểu mẫu; máy chủ chỉ cần một lần băm để kiểm tra câu trả lời. Script được nhúng trực tiếp trong trang, kể cả trên các trang HTTP; không có tệp bên ngoài, cookie hay cơ chế theo dõi nào.

- Điều nó chứng minh là client có chạy JavaScript; mục đích không phải là tiêu tốn CPU. Một trình giải tự động (thực hiện cùng phép tìm kiếm đó bằng mã native) chỉ mất vài mili giây cho mỗi token, và giải xong sẽ gỡ thử thách và đếm lại từ đầu, nên một client như vậy chỉ bị kìm lại bởi giới hạn tần suất áp lên các câu trả lời; leo thang lệnh cấm cũng không bắt được nó. Để ngăn các bot thu thập dữ liệu (scraper), hãy dùng CAPTCHA hình ảnh, Turnstile hoặc reCAPTCHA.
- `MaxNumber` quy định độ khó, tức số lượng số tối đa mà trình duyệt phải thử (từ 1.000 đến 10.000.000). Trường hợp xấu nhất với giá trị mặc định 250.000: khoảng 0,3 giây trên Chrome máy tính, 1 đến 1,5 giây trên điện thoại tầm trung và khoảng 3 giây trên điện thoại cấp thấp đời cũ; thời gian trung bình bằng một nửa con số đó. Tăng gấp đôi `MaxNumber` sẽ làm mọi thời gian tăng gấp đôi.
- Khi dùng Content-Security-Policy, trang phải truyền nonce của mình, nếu không script sẽ bị chặn. CAPTCHA hình ảnh không cần script.

## Câu đố trượt {#slider-puzzle}

Câu đố trượt mô phỏng cách tương tác của [rc-slider-captcha](https://github.com/caijf/rc-slider-captcha): một chỗ trống hình mảnh ghép được cắt ra khỏi bức ảnh, và khách truy cập kéo mảnh ghép vào đó bằng chuột, ngón tay hoặc bút, hoặc di chuyển nó bằng các phím mũi tên rồi nhấn Enter hoặc nút bấm.

### Những gì nó không ngăn được {#what-it-does-not-stop}

Ưu điểm của nó so với CAPTCHA hình ảnh chỉ là dễ dùng trên màn hình cảm ứng, ngoài ra không hơn gì:

- **Đoán mò**: một script không hề nhìn vào bức ảnh mà chỉ gửi bất kỳ giá trị x nào trong phạm vi cho phép sẽ vượt qua (2 × dung sai + 1) / số vị trí trong tổng số lần thử: khoảng 5% với các giá trị mặc định. Hàm khởi tạo từ chối các tùy chọn vượt quá 6%.
- **Tìm chỗ trống**: chỗ trống hiện rõ ràng trên bức ảnh. So khớp mẫu (template matching), phát hiện cạnh hoặc một mô hình thị giác máy tính đều tìm ra được nó.
- **Giả mạo thao tác kéo**: các bước kiểm tra thao tác kéo (kéo dài tối thiểu `MinDuration` ms; quỹ đạo con trỏ không phải là một đường thẳng tắp với tốc độ đều) do trình duyệt của khách truy cập thực hiện, nên bot có thể gửi bất cứ dữ liệu nào vượt qua được.

### Giới hạn trả lời sai {#the-miss-limit}

Thứ thực sự kìm hãm một script là **giới hạn trả lời sai**: sau `MaxMisses` câu trả lời sai (3), một client, được xác định giống như cách các bộ lọc xác định (một địa chỉ IPv4 hoặc một mạng IPv6 có `IPv6Prefix` bit), phải chờ tối đa `MissWindow` giây (600), và biểu mẫu của nó cho biết còn phải chờ bao nhiêu phút. Chỉ những câu trả lời có token hợp lệ mới được tính, nên không ai có thể khóa một địa chỉ khác.

Cái giá phải trả: **mọi người dùng chung một địa chỉ đều được tính là một client**. Khách truy cập sau NAT của nhà mạng, trong văn phòng hay trên mạng /64 của một trường học đều dùng chung địa chỉ đó; khi một người trong số họ trả lời sai ba lần, mọi khách truy cập bị thử thách tại đó đều phải chờ. Hãy tăng `MaxMisses`, rút ngắn `MissWindow`, đặt `MaxMisses` thành 0 để tắt giới hạn này, hoặc chọn trình điều khiển khác cho trang web có nhiều khách truy cập dùng chung địa chỉ.

### Kích thước, hình ảnh và chi phí {#size-pictures-and-cost}

Bức ảnh có kích thước `Width` × `Height` (320 × 160) và mảnh ghép có kích thước `PieceSize` (50). Mỗi biểu mẫu vẽ hai hình ảnh, được nhúng trực tiếp dưới dạng URI `data:` (trang nặng khoảng 30 KB). `Backgrounds` nhận các bức ảnh của riêng bạn (đường dẫn tới tệp JPEG, PNG hoặc GIF), được cắt cho vừa khung. Lần đầu sử dụng một ảnh lớn sẽ phải giải mã ảnh đó; một bản sao được thu nhỏ về gấp đôi kích thước câu đố sẽ được giữ trong tiến trình và, nếu có `CacheDirectory`, cả trên đĩa để các tiến trình khác dùng.

### Kiểu dáng và khả năng truy cập {#styles-and-accessibility}

Câu đố trượt triển khai `captcha.HasStyles`: middleware đặt `Styles()` vào `<head>` của trang (`middleware.Page.Styles`); trang của riêng bạn cũng phải làm như vậy. Tay nắm kéo là một phần tử `role="slider"` kèm theo giá trị của nó, và hướng dẫn thao tác bằng bàn phím được đọc lên khi nó nhận focus. Khách truy cập không nhìn thấy bức ảnh sẽ không thể giải được: hãy cung cấp một liên kết liên hệ trên trang thử thách, hoặc dùng trình điều khiển khác.

## Xem thêm {#see-also}

- [Cách hoạt động](how-it-works.md#bans): lệnh cấm tạm thời mà CAPTCHA gỡ bỏ.
- [Middleware](middleware.md#the-pages): trang thử thách.
