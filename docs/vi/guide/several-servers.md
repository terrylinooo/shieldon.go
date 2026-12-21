# Chạy trên nhiều máy chủ {#running-on-several-servers}

[Tất cả tài liệu](README.md)

Shieldon hoạt động như nhau dù chạy trong một tiến trình duy nhất hay trên nhiều máy chủ ứng dụng, máy ảo hoặc container đặt sau một bộ cân bằng tải, miễn là các máy này dùng chung những trạng thái được liệt kê bên dưới. Trang này cho biết từng trạng thái nằm ở đâu, những gì bắt buộc phải dùng chung, điều gì sẽ hỏng nếu không dùng chung, cũng như cách chạy các tác vụ định kỳ và cấu hình proxy tin cậy khi triển khai trên nhiều máy chủ.

Nếu chỉ chạy một tiến trình, bạn không cần quan tâm đến những điều này: các kho lưu trữ trong bộ nhớ là đủ ([Bộ lưu trữ](storage.md#in-memory)).

## Tóm tắt {#in-short}

Khi đặt sau một bộ cân bằng tải, mọi máy chủ phải dùng chung kho lưu trữ quy tắc, kho lưu trữ bộ đếm, khóa bí mật của CAPTCHA và tệp bẫy. Nếu không, mỗi máy chủ sẽ tự đếm riêng, và một client phân tán yêu cầu của mình qua các máy chủ sẽ lọt dưới ngưỡng giới hạn. Chỉ chạy các tác vụ định kỳ (dọn dẹp, đồng bộ với tầng biên, gửi bản tổng hợp cảnh báo) trên một máy chủ duy nhất.

Middleware không khởi chạy goroutine nào và không tự giữ trạng thái, còn các bước lưu trạng thái của chúng vào những kho lưu trữ mà bạn cung cấp, nên ngoài những thứ trên thì không còn gì khác cần dùng chung.

## Trạng thái nằm ở đâu {#what-state-lives-where}

| Trạng thái | Vị trí | Dùng chung qua |
|---|---|---|
| Quy tắc (lệnh cấm, lệnh cho phép, lệnh cấm tạm thời và số lần vi phạm phục vụ leo thang) | kho lưu trữ quy tắc, `sqlstore.NewRuleRepository` (`<prefix>rules`) | cơ sở dữ liệu |
| Nhật ký | kho lưu trữ nhật ký, `sqlstore.NewLogRepository` (`<prefix>logs`), nếu bạn ghi nhật ký | cơ sở dữ liệu |
| Cài đặt khi chạy, thứ tự và trạng thái bật/tắt của các bước | kho lưu trữ cài đặt, `sqlstore.NewSettingsRepository` (`<prefix>settings`) | cơ sở dữ liệu; mỗi máy chủ phải dựng lại các bước của mình khi cài đặt thay đổi |
| Trạng thái đồng bộ với tầng biên (lần chạy gần nhất, các mục đang giữ) | `sqlstore.NewEdgeStateRepository` (`<prefix>edge_syncs`, `<prefix>edge_entries`) | cơ sở dữ liệu |
| Bộ đếm của bộ lọc (tần suất, cookie, referer, session), số probe được đếm trước khi cấm, khách truy cập trực tuyến, các token CAPTCHA đã dùng, giới hạn số lần trượt của câu đố trượt, ngân sách tra cứu của trình thu thập dữ liệu đáng tin cậy, cơ chế chống ngập thông báo | kho lưu trữ bộ đếm (`contracts.CounterStore`): `sqlstore.NewCounterStore` hoặc `cachestore.NewCounterStore` | cơ sở dữ liệu, hoặc một cache dùng chung |
| Kết quả DNS cho quy tắc trình thu thập dữ liệu đáng tin cậy và quy tắc rDNS | `dns.CachedResolver` trên bất kỳ `contracts.Cache` nào | không cần: cache riêng cho từng máy chủ chỉ khiến việc tra cứu lặp lại |
| Session id (các bộ lọc session đếm theo giá trị này) | session cookie của bạn; số lượt đếm nằm trong kho lưu trữ bộ đếm | một session id mà mọi máy chủ đều đọc theo cùng một cách |
| Token CAPTCHA | biểu mẫu của khách truy cập, được ký bằng khóa bí mật của driver | cùng một khóa bí mật trên mọi máy chủ |
| Bản thu nhỏ của ảnh nền câu đố trượt | trong tiến trình, và trong `SliderOptions.CacheDirectory` trên ổ đĩa riêng của mỗi máy chủ | không cần: mỗi máy chủ chỉ giải mã mỗi ảnh một lần |
| Tệp bẫy honeypot | tệp mà `honeypot.NewTrapFile` đọc, được triển khai cùng ứng dụng | quá trình triển khai: mọi máy chủ nhận cùng một tệp |

CAPTCHA hình ảnh, CAPTCHA bằng chứng công việc (proof of work) và câu đố trượt không lưu gì trong session: token của chúng được ký gắn với IP của khách truy cập và được đánh dấu đã dùng trong kho lưu trữ bộ đếm, vì vậy một token do máy chủ này cấp chỉ được máy chủ khác chấp nhận khi mọi máy chủ có cùng khóa bí mật và cùng kho lưu trữ bộ đếm. reCAPTCHA và Turnstile được xác minh thông qua nhà cung cấp.

## Những gì phải dùng chung {#what-must-be-shared}

- **Một cơ sở dữ liệu** cho quy tắc, cài đặt và trạng thái đồng bộ với tầng biên. Chạy `sqlstore.NewSchema(db).Create(ctx)` một lần cho mỗi bản phát hành, từ một bước trong quy trình triển khai, thay vì để mọi máy chủ tự chạy khi khởi động.
- **Một kho lưu trữ bộ đếm.** `sqlstore.NewCounterStore` trên cơ sở dữ liệu dùng chung cho kết quả chính xác; `cachestore.NewCounterStore` trên Redis hoặc Memcached dùng chung (thông qua một adapter `contracts.Cache` nhỏ) nhanh hơn, nhưng cache không có thao tác tăng nguyên tử, nên khi hai máy chủ cùng đếm một lúc, thỉnh thoảng có thể mất một lượt đếm. `storage/filecache` chỉ được dùng chung giữa các tiến trình trên cùng một máy.
- **Cùng một khóa bí mật CAPTCHA** trên mọi máy chủ (`captcha.NewImageCaptcha(secret, ...)` và các driver tự lưu trữ khác), và không đặt khóa này trong mã nguồn.
- **Cùng một khóa `SecretBox`** (`settings.NewAESGCMBox`) khi thông tin xác thực của tầng biên được lưu trong bảng cài đặt.

## Điều gì hỏng khi không dùng chung {#what-breaks-when-it-is-not}

- **Bộ đếm riêng cho từng máy chủ** (`storage.NewInMemoryCounterStore`, hoặc mỗi máy chủ một cache). Mỗi máy chủ tự đếm riêng. Kẻ tấn công phân tán yêu cầu qua N máy chủ có thể gửi gấp N lần giới hạn trước khi một bộ lọc bị kích hoạt; một token CAPTCHA đã dùng trên máy chủ này vẫn được máy chủ khác chấp nhận lại, và mỗi máy chủ tiêu tốn ngân sách tra cứu trình thu thập dữ liệu đáng tin cậy của riêng mình.
- **Quy tắc riêng cho từng máy chủ** (`storage.NewInMemoryRuleRepository`). Một lệnh cấm tạo trên máy chủ này chỉ có hiệu lực tại đó, và việc giải xong CAPTCHA cũng chỉ gỡ lệnh cấm trên một máy chủ.
- **Mỗi máy chủ một khóa bí mật CAPTCHA khác nhau.** Token được ký trên máy chủ này sẽ bị máy chủ khác từ chối, nên khách truy cập có câu trả lời được chuyển tới một máy chủ khác sẽ không vượt qua được thử thách.
- **Thay đổi cài đặt mà không dựng lại.** Tường lửa không giữ cài đặt: máy chủ nào không dựng lại các bước khi cài đặt thay đổi sẽ tiếp tục dùng cài đặt cũ. Hãy lắng nghe `events.SettingsUpdated` trên máy chủ đã thực hiện thay đổi, và cho các máy chủ còn lại tải lại theo định kỳ hoặc khi nhận được một thông điệp do bạn tự gửi.

## Lập lịch {#scheduling}

Chạy mỗi tác vụ định kỳ trên một máy chủ duy nhất, từ cron, một Kubernetes CronJob hoặc một cơ chế bầu leader của riêng bạn:

- Dọn dẹp (`actions.PruneExpired`, `Prune` của kho lưu trữ bộ đếm SQL), chẳng hạn mỗi ngày một lần; xem [Bộ lưu trữ](storage.md#scheduled-clean-up).
- Đồng bộ với tầng biên (`edge.Sync` hoặc `actions.SyncEdge`), chẳng hạn năm phút một lần. Mỗi danh sách chỉ chạy một lượt đồng bộ tại một thời điểm; xem [Tường lửa biên](edge-firewalls.md#running-the-sync).
- Gửi bản tổng hợp cảnh báo (`send.Flush(ctx)`), ít nhất một lần trong mỗi cửa sổ chống ngập thông báo, và được dựng theo đúng cách các yêu cầu dựng nó; xem [Cảnh báo](alerts.md#the-throttle).

## Proxy tin cậy khi đặt sau bộ cân bằng tải và tầng biên {#trusted-proxies-behind-a-load-balancer-and-an-edge}

Khi đặt sau một bộ cân bằng tải, mọi yêu cầu đều đến từ bộ cân bằng tải: hãy khai báo nó là tin cậy trong `Options.Visitors` bằng `httpx.NewVisitorFactory` (các địa chỉ hoặc subnet của nó), hoặc bằng `httpx.ForEdge` khi phía trước còn có một tầng biên như Cloudflare, để địa chỉ của client được đọc từ header của tầng biên và bộ cân bằng tải được bỏ qua. AWS Application Load Balancer không công bố dải địa chỉ: hãy liệt kê các subnet của nó. Trang [Middleware](middleware.md#behind-a-cdn-or-a-load-balancer) trình bày chi tiết.

## Xem thêm {#see-also}

- [Bộ lưu trữ](storage.md): các kho lưu trữ và contract của chúng.
- [Cài đặt](installation.md#behind-a-cdn-or-a-load-balancer).
