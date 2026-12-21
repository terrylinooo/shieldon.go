# Probe quét lỗ hổng {#scanner-probes}

[Tất cả tài liệu](README.md)

Các trình quét lỗ hổng thử cùng những đường dẫn trên mọi trang web: `/.env`, `/.git/config`, `/wp-login.php`, `/phpmyadmin/`, `/backup.sql`, hay tên của một web shell. `checks.ProbeRule` từ chối những yêu cầu đó và cấm client nào cứ tiếp tục thử.

## Thiết lập {#setting-it-up}

```go
// The shipped groups without those you switch off, your own first.
groups := append([]probes.ProbeGroup{{Name: "custom", Patterns: []string{"/old-admin/"}}},
	probes.Groups([]string{probes.PHPFilesGroup, "devices"})...)
catalogue, err := probes.NewProbeCatalogue(groups, []string{"/blog/wp-content/"}) // exceptions
if err != nil {
	log.Fatal(err)
}
routes, err := probes.NewStaticAppRoutes([]string{"/info.php", "/admin/"}) // paths your app serves
if err != nil {
	log.Fatal(err)
}
config := checks.DefaultProbeConfig() // a day's ban at the third probe within 10 minutes
config.Routes = routes
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), probeRule /* ... */)
// The counter store counts the probes before the ban, an IPv6 client by its /64.
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)))
```

![Cách một probe quét lỗ hổng đến được tường lửa: middleware bao bọc toàn bộ router, nên mọi yêu cầu, dù có route hay không, đều được kiểm tra trước khi định tuyến; bước probe quét lỗ hổng từ chối một đường dẫn có trong danh mục bằng mã 403 và ra lệnh cấm ở lần probe thứ ba trong vòng 10 phút, còn một đường dẫn được liệt kê trong ProbeConfig.Routes luôn đến được handler của bạn.](../../images/probes.svg)

Bước này chỉ thấy những yêu cầu đến được nó, mà phần lớn probe nhắm vào các đường dẫn không có route nào phục vụ: hãy bọc toàn bộ router bằng [middleware](middleware.md), chứ đừng bọc từng route riêng lẻ.

## Cách hoạt động {#what-it-does}

Một yêu cầu tới đường dẫn probe, với bất kỳ phương thức nào, đều bị từ chối (lý do `scan_probe`), và client bị cấm khi đã gửi `BanAfter` yêu cầu như vậy trong vòng `BanWindow` giây (mặc định là 3 lần trong 10 phút), với thời hạn `BanSeconds` (một ngày; đặt nil để cấm vĩnh viễn, khi đó lệnh cấm cũng được đẩy lên [tường lửa biên](edge-firewalls.md)). Cơ chế đếm này chỉ nhằm tha cho người lỡ bấm vào một liên kết cũ, trong khi trình quét lỗ hổng thử hàng chục đường dẫn.

- Số lượt đếm được lưu trong kho lưu trữ bộ đếm truyền cho `RequestedBans`, nên được các máy chủ của bạn dùng chung nếu kho lưu trữ đó dùng chung. Nếu không có kho lưu trữ bộ đếm, lệnh cấm được lưu ngay từ lần probe đầu tiên.
- Nó cộng dồn cửa sổ thời gian hiện tại và cửa sổ liền trước, nên một trình quét cố giãn các lần probe sát ranh giới cửa sổ vẫn bị đếm.
- Nó đếm một client IPv6 theo mạng của client đó, giống như bộ lọc tần suất.
- Lệnh cấm được [cảnh báo](alerts.md) với tên `probe_ban`.

## Danh mục {#the-catalogue}

`probes.DefaultGroups()` chứa các nhóm, được cập nhật cùng với module:

| Nhóm | Ví dụ |
|---|---|
| `dotfiles` | `.env`, `.env.*`, `.git/`, `.svn/`, `.aws/`, `.ssh/`, `.htpasswd`, `.DS_Store`, `.idea/`, ở mọi độ sâu |
| `wordpress` | `wp-login.php`, `xmlrpc.php`, `wp-config.php*`, `wp-admin/`, `wp-includes/`, `wp-content/plugins/` |
| `db_admin` | `phpmyadmin*/`, `adminer*.php` ở mọi độ sâu; `/pma/`, `/adminer/` tính từ gốc |
| `server_info` | `phpinfo.php`, `info.php`, `server-status` |
| `cms` | Các đường dẫn của Drupal, Joomla, Magento, TYPO3 và các CMS khác |
| `frameworks` | `_ignition/`, `telescope/`, `horizon/`, `_debugbar/`, `vendor/phpunit/`; `/actuator/` tính từ gốc |
| `config_files` | `config.json`, `config.php.bak`, `web.config`, `docker-compose.yml`, `composer.json` |
| `backups` | `*.sql` và các tệp nén của nó, `backup.zip`, `site.tar.gz`, các bản sao do trình soạn thảo tạo ra; `/backup/`, `/backups/` tính từ gốc |
| `webshells` | `shell*.php`, `c99.php`, `wso*.php`, `alfa*.php` |
| `devices` | Các đường dẫn của router, cổng VPN, Exchange, Tomcat, WebLogic và Solr |
| `php_files` | Mọi URL `.php`, `.asp`, `.aspx` hoặc `.jsp`; tắt theo mặc định (`probes.DefaultOff()`) |

`probes.Groups(off)` trả về các nhóm này trừ những nhóm bạn chỉ định. Một trang web viết bằng Go không phục vụ tệp `.php` nào, nên thường có thể bật `php_files`: hãy truyền nguyên vẹn `probes.DefaultGroups()`.

## Viết mẫu đường dẫn {#writing-a-pattern}

| Mẫu | Khớp với |
|---|---|
| `/wp-login.php` | Đúng đường dẫn đó, tính từ gốc. |
| `/wp-admin/` | Có dấu `/` ở cuối: đường dẫn đó và mọi thứ bên dưới. |
| `/*.sql` | `*` đại diện cho ký tự bất kỳ trong phạm vi một đoạn đường dẫn. |
| `**/.env` | Đoạn đầu tiên là `**` sẽ khớp ở mọi độ sâu: cả `/.env` lẫn `/api/.env`. |

Chữ hoa và chữ thường không được phân biệt. Một mẫu cần ít nhất 3 ký tự ngoài `*` và `/`, và tối đa 8 dấu sao, để không mẫu nào có thể khớp mọi đường dẫn. Đường dẫn được so sánh sau khi đã giải mã và chuẩn hóa, nên `/%2eenv`, `//.env`, `/x/../.env`, `/.ENV` và `/.env.` đều được xem là `/.env`. `probes.NewProbeCatalogue` trả về một `*probes.InvalidProbePatternError` cho mẫu mà nó từ chối.

## Route của ứng dụng luôn được ưu tiên {#a-route-of-your-app-always-wins}

Một đường dẫn mà ứng dụng của bạn phục vụ không bao giờ bị coi là probe, bất kể các mẫu nói gì. Hãy truyền các route qua `ProbeConfig.Routes`, một `probes.AppRoutes` (chỉ có một phương thức: trả về route đáp ứng một đường dẫn, nếu có). `probes.NewStaticAppRoutes` nhận một danh sách đường dẫn, viết dưới dạng mẫu. Không được liệt kê một route đáp ứng mọi đường dẫn (route bắt tất cả của ứng dụng trang đơn): khi đó không đường dẫn probe nào còn bị coi là "không phải của bạn". Những đường dẫn thuộc về bạn nhưng không có route nào của ứng dụng đáp ứng (một trang do máy chủ web phía trước phục vụ, một liên kết cũ vẫn được giữ lại) thì đưa vào danh sách ngoại lệ của danh mục.

## Những lượt truy cập không dẫn đến lệnh cấm {#hits-that-do-not-ban}

Giống như với [honeypot](honeypot.md#hits-that-do-not-ban): một địa chỉ nội bộ bị từ chối nhưng không bao giờ bị cấm; một lệnh cấm thủ công được giữ nguyên; một client tự nhận user agent của trình thu thập dữ liệu đáng tin cậy mà không được xác minh sẽ bị cấm tối đa 10 phút; và một yêu cầu do trình duyệt gửi đi thay cho một trang web khác (một thẻ `<img>` trên trang của người khác trỏ tới `/.env`) bị từ chối nhưng không bị cấm, trừ khi `BanCrossSite` là true ([Cấm các yêu cầu được gửi thay cho trang web khác](cross-site-bans.md)).

Hãy đặt bước này sau quy tắc IP, các quy tắc đã lưu và trình thu thập dữ liệu đáng tin cậy; hãy cho phép các trình quét bảo mật của chính bạn trước khi cho chúng quét trang web.
