# Cấu hình {#configuration}

[Tất cả tài liệu](README.md)

Shieldon for Go không có tệp cấu hình: mỗi bước, kho lưu trữ và tùy chọn đều là một đối số của hàm khởi tạo hoặc một struct cấu hình, nên trình biên dịch sẽ kiểm tra chúng. Trang này liệt kê các tùy chọn và giá trị mặc định của từng bước. Tiếp theo là các cài đặt khi chạy mà trang quản trị của riêng bạn có thể thay đổi trong lúc trang web đang hoạt động, các hành động cấm và cho phép địa chỉ, cùng các trang hiển thị cho khách truy cập và bản dịch của chúng.

## Các bước {#the-stages}

Mỗi bước nhận tùy chọn qua hàm khởi tạo của nó. Hàm `Default...Config()` trả về các giá trị mặc định của dự án PHP, và bạn thay đổi từng trường theo nhu cầu. Bước nào bạn không khởi tạo thì không tốn chi phí nào.

| Bước | Hàm khởi tạo | Tùy chọn và giá trị mặc định |
|---|---|---|
| Quy tắc IP | `checks.NewIPRule(allow, deny, denyAll)` | Địa chỉ và dải CIDR, cả IPv4 lẫn IPv6. Danh sách cho phép được ưu tiên; `denyAll` từ chối mọi địa chỉ không được cho phép. |
| Danh sách quy tắc | `checks.NewRuleListRule(ruleStore, clk, escalation)` | `escalation` là nil: không bao giờ leo thang. Truyền một con trỏ tới `rules.DefaultEscalation()` thì client bị cấm vĩnh viễn khi đạt 10 yêu cầu, mỗi yêu cầu cách yêu cầu trước tối đa 5 giây; khoảng nghỉ 1.800 giây sẽ đếm lại từ đầu. |
| Trình thu thập dữ liệu đáng tin cậy | `checks.NewTrustedBotRule(resolver, counters, clk, cfg)` | `checks.DefaultTrustedBotConfig()`: Google, Bing, Yahoo, Yandex, Facebook và Twitter; kẻ giả mạo bị từ chối. Mỗi phút cho phép 10 lượt tra cứu trên mỗi client và tổng cộng 100 lượt. Client đã xác minh được ghi nhớ trong một giờ, kẻ giả mạo trong 5 phút. |
| Honeypot | `checks.NewHoneypotRule(traps, cfg)` | `checks.DefaultHoneypotConfig()`: lệnh cấm một ngày; yêu cầu liên trang (cross-site) không bị cấm. Xem [Honeypot](honeypot.md). |
| Probe quét lỗ hổng | `checks.NewProbeRule(catalogue, cfg)` | `checks.DefaultProbeConfig()`: cấm một ngày khi gặp probe thứ ba trong vòng 10 phút; yêu cầu liên trang không bị cấm. Xem [Probe quét lỗ hổng](scanner-probes.md). |
| User agent | `checks.NewUserAgentRule(deny, denyEmpty)` | Các đoạn chuỗi user agent cần từ chối, và có từ chối user agent rỗng hay không. |
| Header | `checks.NewHeaderRule(deny, require)` | Các `[]checks.HeaderFragments` cần từ chối, và tên các header mà yêu cầu bắt buộc phải có. |
| DNS ngược | `checks.NewRDNSRule(resolver, deny, requireHostname, requireForwardMatch)` | Các tên miền cần từ chối, và client có bắt buộc phải có tên máy chủ phân giải ngược lại đúng địa chỉ hay không. Tắt trong cấu hình mặc định của PHP. |
| Tần suất | `filters.NewFrequencyFilter(counters, clk, cfg)` | `filters.DefaultFrequencyConfig()` tắt mọi giới hạn; hãy đặt `PerSecond`, `PerMinute`, `PerHour` và `PerDay` (`*int`). Bản PHP mặc định là 5, 60, 1.000 và 5.000. |
| Cookie | `filters.NewCookieFilter(counters, clk, cfg)` | `filters.DefaultCookieConfig()`: cookie `ssjd=1`, cho phép 5 yêu cầu không có cookie này mỗi giờ. Xem [Cookie JavaScript](javascript-cookie.md). |
| Referer | `filters.NewRefererFilter(counters, clk, cfg)` | `filters.DefaultRefererConfig()`: cho phép 10 yêu cầu không có `Referer` mỗi giờ. |
| Số session trên mỗi client | `filters.NewMultiSessionFilter(counters, cfg)` | `filters.DefaultMultiSessionConfig()`: 5 session mỗi giờ trên mỗi client. |
| Khách truy cập trực tuyến | `filters.NewSessionLimitFilter(counters, cfg)` | `filters.DefaultSessionLimitConfig()`: 1.000 khách truy cập; mỗi người được tính là trực tuyến trong 300 giây kể từ yêu cầu cuối cùng. |

Mọi bộ lọc, trình thu thập dữ liệu đáng tin cậy và các lệnh cấm cần chờ qua nhiều yêu cầu đều đếm client IPv6 theo mạng của nó. Tiền tố mạng mặc định là `/64`, được đặt bằng `IPv6Prefix` trong cấu hình của từng bộ lọc và của trình thu thập dữ liệu đáng tin cậy, và bằng đối số cuối cùng của `rules.NewRequestedBans` đối với các lệnh cấm cần chờ.

Tường lửa nhận các lệnh cấm áp dụng sau một phán quyết dưới dạng tùy chọn:

```go
bans, err := rules.NewTemporaryBans(ruleStore, clk, rules.DefaultTemporaryBanSeconds) // an hour
if err != nil {
	log.Fatal(err)
}
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithTemporaryBans(bans),
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)),
)
```

`WithEvents` thêm một bộ điều phối sự kiện ([Cách hoạt động](how-it-works.md#events)), còn `WithClock` thêm một đồng hồ dùng cho kiểm thử (`clock.NewFrozenAt`).

## Cài đặt khi chạy {#run-time-settings}

Bảng quản trị của dự án PHP thay đổi tường lửa ngay khi trang web đang chạy: lệnh cấm, lệnh cho phép, giới hạn, thứ tự các bước. Bảng quản trị là tính năng của Laravel, nhưng phần nó gọi tới là Core, và module này chuyển thể toàn bộ phần đó. Package `settings` chứa những gì trang Settings chỉnh sửa, còn package `actions` thực hiện những gì các nút trên bảng quản trị làm. Bạn có thể xây dựng trang quản trị, CLI hoặc API của riêng mình dựa trên hai package này.

`settings.DefaultSchema()` liệt kê mọi cài đặt mà bảng quản trị PHP chỉnh sửa (`filters.frequency.per_minute`, `bans.temporary_seconds`, `rules.ip.allow`, `captcha.driver`, các trường của nhà cung cấp tầng biên, ...); mỗi cài đặt đều có kiểu và giới hạn giá trị riêng. `With` thêm các cài đặt của riêng bạn. `settings.Resolve` đặt các giá trị đã lưu chồng lên cấu hình tĩnh của bạn, và kết quả được đọc bằng các getter có kiểu:

```go
ctx := context.Background()
var db *sqlstore.Database // your database
store := sqlstore.NewSettingsRepository(db)
schema := settings.DefaultSchema()
static := map[string]any{"filters": map[string]any{"frequency": map[string]any{"per_minute": 60}}}

box, err := settings.NewAESGCMBox([]byte(os.Getenv("SHIELDON_SETTINGS_KEY"))) // 32 bytes
if err != nil {
	log.Fatal(err)
}
update := actions.NewUpdateSettings(store, schema, actions.UpdateSettingsConfig{Static: static, Secrets: box})
current, err := update.Update(ctx, map[string]any{"filters.frequency.per_minute": 30}, nil)
if err != nil {
	log.Fatal(err) // an *settings.InvalidSettingError names the setting
}
perMinute, err := current.NullableInt("filters.frequency.per_minute", nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(*perMinute)
```

- Giá trị bị schema từ chối sẽ trả về một `*settings.InvalidSettingError`, có `Key` là tên của cài đặt và bọc `settings.ErrInvalidSetting`.
- Thông tin xác thực (các secret của nhà cung cấp tầng biên) chỉ được lưu sau khi đã niêm phong bằng một `settings.SecretBox`. `settings.NewAESGCMBox` niêm phong bằng AES-256-GCM với khóa 32 byte mà bạn lưu bên ngoài cơ sở dữ liệu; `Settings.Secret` dùng để mở một giá trị đã niêm phong. Giá trị niêm phong bằng khóa khác sẽ trả về `settings.ErrUnreadableSecret`, không bao giờ trả về dữ liệu rác.
- Dịch vụ PHP và dịch vụ Go dùng chung bảng cài đặt không thể mở thông tin xác thực của nhau: PHP niêm phong bằng encrypter của Laravel, còn `AESGCMBox` dùng `aesgcm1:` + AES-256-GCM. Hãy cấp cho cả hai một `SecretBox` mà cả hai đều mở được (chẳng hạn một secret box cùng gọi tới một KMS), hoặc giữ thông tin xác thực trong cấu hình tĩnh. Các cài đặt thông thường thì được dùng chung nguyên trạng.
- `UpdateSettingsConfig.Check` chạy phép kiểm tra của riêng bạn trên các cài đặt sắp được lưu, và có thể từ chối chúng.
- Khi cài đặt thay đổi, hãy khởi tạo lại các bước từ các cài đặt đã được hợp nhất; bản thân tường lửa không lưu giữ cài đặt nào.

## Hành động {#actions}

Mỗi hành động nhận các kho lưu trữ qua hàm khởi tạo, phát sự kiện tương ứng (truyền bộ điều phối nil nếu không cần) và xác thực dữ liệu đầu vào (mọi lỗi đều bọc `actions.ErrInvalidArgument`):

| Hành động | Chức năng | Sự kiện |
|---|---|---|
| `NewBanIP(...).Ban(ctx, ip)`, `.BanFor(ctx, ip, seconds)` | Cấm một địa chỉ, vĩnh viễn hoặc trong một khoảng thời gian. | `IPBanned` |
| `NewUnbanIP(...).Unban(ctx, ip)` | Gỡ bỏ một lệnh cấm. | `IPUnbanned` |
| `NewAllowIP(...).Allow(ctx, ip)`, `.AllowFor(...)` | Cho phép một địa chỉ vượt qua mọi bước. | `IPAllowed` |
| `NewRevokeAllow(...).Revoke(ctx, ip)` | Thu hồi một lệnh cho phép. | `AllowRevoked` |
| `NewResetCounters(...).Reset(ctx, ip)` | Đặt lại số lượt đếm của một client từ đầu. | `CountersReset` |
| `NewResolveChallenge(...).Resolve(...)` | Kiểm tra câu trả lời CAPTCHA và gỡ lệnh cấm tạm thời. | `CaptchaPassed` |
| `NewPruneExpired(...).Prune(ctx, &days)` | Dọn dẹp các quy tắc đã hết hạn và nhật ký cũ. | `ExpiredPruned` |
| `NewUpdateSettings(...).Update(ctx, values, forget)` | Xác thực và lưu các cài đặt. | `SettingsUpdated` |
| `NewArrangePipeline(...).Arrange(...)` | Lưu thứ tự các bước và trạng thái bật/tắt của chúng, sau khi vượt qua kiểm tra thứ tự. | `SettingsUpdated` |
| `NewKeepOffEdge(...).Keep(ctx, ranges)` | Loại trừ các dải địa chỉ khỏi danh sách ở tầng biên. | `SettingsUpdated` |
| `NewSyncEdge(...).Sync(ctx, dryRun)` | Chạy đồng bộ với tầng biên và ghi lại kết quả. | `EdgeSynced` |

Lệnh cấm thủ công không bao giờ bị CAPTCHA gỡ bỏ, và dù có thời hạn hay không, nó đều được đẩy lên [tường lửa biên](edge-firewalls.md).

## Trang hiển thị và bản dịch {#pages-and-translations}

[Middleware](middleware.md#the-pages) dùng `middleware.DefaultRender` để xuất trang chặn (403, hoặc 503 khi xếp hàng) và trang thử thách, đều là các trang tiếng Anh đơn giản. Để các trang khớp với giao diện và ngôn ngữ của trang web bạn:

- `Options.Render` nhận một `middleware.RenderFunc` để xuất các trang bằng template của riêng bạn, dựa trên một `middleware.Page`.
- `Options.FormOptions` trả về, cho từng yêu cầu, ngôn ngữ của CAPTCHA (`Locale`, chẳng hạn `zh_TW`), CSP nonce của trang và các văn bản của CAPTCHA theo khóa (`image.label`, `pow.working`, `slider.hint`, ...). Khóa nào thiếu sẽ dùng văn bản tiếng Anh của driver. Ngôn ngữ và nonce này cũng được truyền cho trang.
- [Cảnh báo](alerts.md#wording) lấy nội dung thông điệp từ `alerts.ComposerConfig.Messages` hoặc `MessagesFunc`.

## Xem thêm {#see-also}

- [Cách hoạt động](how-it-works.md): mỗi bước quyết định điều gì.
- [Thành phần quy tắc](rule-components.md): thứ tự các bước khi chạy.
- [Mở rộng](extending.md#your-own-settings): cài đặt của riêng bạn.
