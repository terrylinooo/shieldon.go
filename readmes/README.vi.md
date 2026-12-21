<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://pkg.go.dev/github.com/terrylinooo/shieldon.go"><img src="https://pkg.go.dev/badge/github.com/terrylinooo/shieldon.go.svg" alt="Go Reference"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/terrylinooo/shieldon.go" alt="Go Version"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License"></a>
</p>

<p>
  <a href="../README.md">English</a> ·
  <a href="README.zh-tw.md">繁體中文</a> ·
  <a href="README.zh-cn.md">简体中文</a> ·
  <a href="README.ja.md">日本語</a> ·
  <a href="README.ko.md">한국어</a> ·
  <a href="README.fr.md">Français</a> ·
  <a href="README.de.md">Deutsch</a> ·
  <a href="README.es.md">Español</a> ·
  <a href="README.pt.md">Português</a> ·
  <a href="README.it.md">Italiano</a> ·
  <a href="README.ru.md">Русский</a> ·
  <a href="README.tr.md">Türkçe</a> ·
  <strong>Tiếng Việt</strong> ·
  <a href="README.id.md">Bahasa Indonesia</a> ·
  <a href="README.ar.md">العربية</a>
</p>

Tường lửa ứng dụng web dành cho Go: một middleware `net/http` không phụ thuộc vào bất kỳ thư viện nào ngoài thư viện chuẩn.

Shieldon xem xét mọi yêu cầu trước khi handler của bạn xử lý. Nó từ chối những địa chỉ và trình thu thập dữ liệu bạn không muốn, xác minh các công cụ tìm kiếm qua DNS, theo dõi tốc độ và mức độ bất thường trong cách mỗi client duyệt trang, rồi hiển thị CAPTCHA cho những client trông giống script tự động. Khách truy cập giải xong CAPTCHA sẽ tiếp tục duyệt bình thường. Script nào cứ dồn dập gửi yêu cầu có thể bị cấm vĩnh viễn, và các lệnh cấm vĩnh viễn có thể được đẩy lên tường lửa biên của bạn.

Module này là phiên bản chuyển thể cho Go của [Shieldon](https://github.com/terrylinooo/shieldon) 3.x Core, tức phần không phụ thuộc framework của dự án PHP. Hai bên dùng chung các quy tắc phát hiện, giá trị mặc định, ngưỡng và cả các bảng cơ sở dữ liệu, nên một dịch vụ PHP và một dịch vụ Go có thể dùng chung dữ liệu. Middleware hoạt động ngay với `net/http`, Chi và Gorilla mà không cần chỉnh sửa gì, còn với Gin, Echo và Fiber thì thông qua adapter tương ứng.

## Cách Shieldon phòng thủ

![Các lớp phòng thủ của Shieldon: yêu cầu đi qua danh sách chặn ở tầng biên (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF), nơi loại bỏ các client bị cấm, sau đó đến middleware tường lửa và quy trình kiểm tra trong ứng dụng Go của bạn, trả về allow, deny 403, challenge CAPTCHA hoặc queue 503; các lệnh cấm có thời hạn được lưu lại trong ứng dụng, còn lệnh cấm vĩnh viễn (do leo thang, tắt theo mặc định) và lệnh cấm thủ công được đẩy lên tầng biên.](../docs/images/layers.svg)

Mỗi yêu cầu đều đi qua một quy trình kiểm tra gồm nhiều bước ngay trong ứng dụng của bạn. Các quy tắc quyết định dựa trên đặc điểm của yêu cầu, còn các bộ lọc quyết định dựa trên hành vi của client. Một client đáng ngờ sẽ nhận CAPTCHA kèm một lệnh cấm tạm thời. Nếu vẫn tiếp tục, nó có thể bị cấm vĩnh viễn, và lệnh cấm vĩnh viễn sẽ được đẩy lên tường lửa biên để client bị loại bỏ trước khi chạm tới máy chủ của bạn. Xem [Cách hoạt động](https://terrylinooo.github.io/shieldon.go/vi/guide/how-it-works.html).

## Tính năng

- **[Quy tắc](https://terrylinooo.github.io/shieldon.go/vi/guide/how-it-works.html#rules)**: danh sách cho phép và danh sách từ chối theo IP, các lệnh cấm đã lưu, user agent, header và DNS ngược.
- **[Trình thu thập dữ liệu đáng tin cậy](https://terrylinooo.github.io/shieldon.go/vi/guide/how-it-works.html#rules)**: Google, Bing và các công cụ khác được xác minh qua DNS; kẻ giả mạo sẽ bị từ chối.
- **[Bộ lọc hành vi](https://terrylinooo.github.io/shieldon.go/vi/guide/how-it-works.html#filters)**: tần suất yêu cầu, cookie JavaScript, header referer, số session trên mỗi client và số khách truy cập trực tuyến.
- **[CAPTCHA](https://terrylinooo.github.io/shieldon.go/vi/guide/captcha.html)**: hình ảnh, bằng chứng công việc (proof of work) hoặc câu đố trượt mà không cần bên thứ ba, hoặc dùng reCAPTCHA và Turnstile.
- **[Honeypot](https://terrylinooo.github.io/shieldon.go/vi/guide/honeypot.html)**: các URL mồi nhử được giấu trong mã JavaScript của bạn sẽ cấm những trình quét lỗ hổng truy cập vào chúng.
- **[Probe quét lỗ hổng](https://terrylinooo.github.io/shieldon.go/vi/guide/scanner-probes.html)**: `/.env`, `/wp-login.php` và các đường dẫn khác mà trình quét lỗ hổng thường thử đều bị từ chối, và trình quét nào cứ tiếp tục thử sẽ bị cấm.
- **[Thành phần quy tắc](https://terrylinooo.github.io/shieldon.go/vi/guide/rule-components.html)**: sắp xếp lại và bật/tắt các bước khi đang chạy, có kiểm tra thứ tự, và tạo quy tắc mà không cần viết mã.
- **[Tường lửa biên](https://terrylinooo.github.io/shieldon.go/vi/guide/edge-firewalls.html)**: đẩy lệnh cấm vĩnh viễn lên Cloudflare, AWS WAF, Google Cloud Armor hoặc Azure WAF mà không cần SDK đám mây nào.
- **[Cảnh báo](https://terrylinooo.github.io/shieldon.go/vi/guide/alerts.html)**: gửi qua Slack, Discord và Telegram, có cơ chế chống ngập thông báo, và được gửi sau khi phản hồi đã trả về.
- **[Cài đặt khi chạy và hành động](https://terrylinooo.github.io/shieldon.go/vi/guide/configuration.html)**: cấm, cho phép và gỡ lệnh cấm cho các địa chỉ, thay đổi giới hạn và sắp xếp lại các bước trong khi trang web vẫn đang hoạt động.
- **[Bộ lưu trữ](https://terrylinooo.github.io/shieldon.go/vi/guide/storage.html)**: MySQL, PostgreSQL hoặc SQLite thông qua `database/sql`, bất kỳ cache nào cho các bộ đếm, hoặc lưu trong bộ nhớ khi chỉ chạy một tiến trình; [nhiều máy chủ](https://terrylinooo.github.io/shieldon.go/vi/guide/several-servers.html) có thể dùng chung chúng.
- **[Framework](https://terrylinooo.github.io/shieldon.go/vi/guide/frameworks.html)**: `net/http`, Chi, Gorilla, Echo, Gin và Fiber.

## Yêu cầu hệ thống

- Go 1.24 trở lên.
- Không cần module bên thứ ba nào. Các kho lưu trữ SQL cần một driver `database/sql` do bạn tự import (ví dụ `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` hoặc `github.com/jackc/pgx/v5/stdlib`).

Xem chi tiết tại [Cài đặt](https://terrylinooo.github.io/shieldon.go/vi/guide/installation.html#requirements).

## Bắt đầu nhanh

Cài đặt module:

```sh
go get github.com/terrylinooo/shieldon.go
```

Tạo các bước và tường lửa một lần duy nhất lúc khởi động, rồi bọc toàn bộ router của bạn bằng middleware:

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/captcha"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

func main() {
	ctx := context.Background()
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	db, err := sqlstore.NewDatabase(conn, enums.DialectSQLite, "shieldon_")
	if err != nil {
		log.Fatal(err)
	}
	// Once, when installing, and again after an update (it adds what is
	// missing).
	if err := sqlstore.NewSchema(db).Create(ctx); err != nil {
		log.Fatal(err)
	}

	clk := clock.System{}
	ruleStore := sqlstore.NewRuleRepository(db, clk)
	counters := sqlstore.NewCounterStore(db, clk)

	ipRule, err := checks.NewIPRule([]string{"127.0.0.1"}, nil, false)
	if err != nil {
		log.Fatal(err)
	}
	userAgents, err := checks.NewUserAgentRule([]string{"Ahrefs", "MJ12bot"}, false)
	if err != nil {
		log.Fatal(err)
	}
	perSecond, perMinute := 5, 60
	limits := filters.DefaultFrequencyConfig()
	limits.PerSecond, limits.PerMinute = &perSecond, &perMinute
	frequency, err := filters.NewFrequencyFilter(counters, clk, limits)
	if err != nil {
		log.Fatal(err)
	}
	pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), userAgents, frequency)

	bans, err := rules.NewTemporaryBans(ruleStore, clk, 3600)
	if err != nil {
		log.Fatal(err)
	}
	firewall := shieldon.NewFirewall(pipeline, shieldon.WithTemporaryBans(bans))

	// A random secret of at least 16 bytes, kept out of your code.
	image, err := captcha.NewImageCaptcha(os.Getenv("SHIELDON_CAPTCHA_SECRET"), counters, clk, captcha.DefaultImageOptions())
	if err != nil {
		log.Fatal(err)
	}
	shield, err := middleware.New(firewall, middleware.Options{
		Captcha:    image,
		Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
	})
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })
	log.Fatal(http.ListenAndServe(":8080", shield(mux)))
}
```

Khi đặt sau CDN hoặc bộ cân bằng tải, hãy truyền `Options.Visitors` được tạo bằng `httpx.NewVisitorFactory` (cho các proxy của riêng bạn) hoặc `httpx.ForEdge` (Cloudflare, AWS, Google, Azure). Nếu không, mọi khách truy cập đều mang địa chỉ của proxy và chính proxy sẽ bị cấm; xem [Cài đặt](https://terrylinooo.github.io/shieldon.go/vi/guide/installation.html#behind-a-cdn-or-a-load-balancer). Hãy lên lịch một tác vụ định kỳ để dọn dẹp các lệnh cấm và bộ đếm đã hết hạn; xem [Bộ lưu trữ](https://terrylinooo.github.io/shieldon.go/vi/guide/storage.html#scheduled-clean-up).

## Tài liệu

[Mục lục tài liệu](https://terrylinooo.github.io/shieldon.go/vi/guide/) giới thiệu từng hướng dẫn. Tài liệu tham khảo API có trên [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Bắt đầu**: [Cài đặt](https://terrylinooo.github.io/shieldon.go/vi/guide/installation.html), [Cách hoạt động](https://terrylinooo.github.io/shieldon.go/vi/guide/how-it-works.html), [Cấu hình](https://terrylinooo.github.io/shieldon.go/vi/guide/configuration.html), [Middleware](https://terrylinooo.github.io/shieldon.go/vi/guide/middleware.html), [Framework](https://terrylinooo.github.io/shieldon.go/vi/guide/frameworks.html).
- **Bảo vệ**: [Thành phần quy tắc](https://terrylinooo.github.io/shieldon.go/vi/guide/rule-components.html), [Honeypot](https://terrylinooo.github.io/shieldon.go/vi/guide/honeypot.html), [Probe quét lỗ hổng](https://terrylinooo.github.io/shieldon.go/vi/guide/scanner-probes.html), [Cấm các yêu cầu được tạo cho trang web khác](https://terrylinooo.github.io/shieldon.go/vi/guide/cross-site-bans.html), [Cookie JavaScript](https://terrylinooo.github.io/shieldon.go/vi/guide/javascript-cookie.html), [Driver CAPTCHA](https://terrylinooo.github.io/shieldon.go/vi/guide/captcha.html).
- **Vận hành**: [Cảnh báo](https://terrylinooo.github.io/shieldon.go/vi/guide/alerts.html), [Tường lửa biên](https://terrylinooo.github.io/shieldon.go/vi/guide/edge-firewalls.html), [Bộ lưu trữ](https://terrylinooo.github.io/shieldon.go/vi/guide/storage.html), [Chạy trên nhiều máy chủ](https://terrylinooo.github.io/shieldon.go/vi/guide/several-servers.html), [Giới hạn đã biết](https://terrylinooo.github.io/shieldon.go/vi/guide/known-limitations.html).
- **Vượt ra ngoài middleware**: [Mở rộng](https://terrylinooo.github.io/shieldon.go/vi/guide/extending.html), [Không dùng middleware](https://terrylinooo.github.io/shieldon.go/vi/guide/without-middleware.html).
- **Phiên bản chuyển thể**: [PORTING.md](../PORTING.md) đối chiếu từng tệp PHP với tệp Go tương ứng và liệt kê mọi điểm khác biệt có chủ đích so với PHP.

## Các phiên bản khác

- **PHP**: [Shieldon](https://github.com/terrylinooo/shieldon), phiên bản gốc, có tích hợp Laravel và bảng quản trị ([tài liệu](https://terrylinooo.github.io/shieldon/)).
- **JavaScript**: [shieldon.js](https://github.com/terrylinooo/shieldon.js).
- **Python**: [shieldon.py](https://github.com/terrylinooo/shieldon.py).

## Phát triển

```sh
scripts/check.sh
```

Lệnh trên chạy mọi bước kiểm tra: gofmt, go vet, staticcheck, bài kiểm thử kiến trúc, bộ kiểm thử với `-race`, và kiểm tra độ bao phủ câu lệnh đạt 100.0%. Mọi thay đổi đều phải vượt qua các bước này trước khi được hợp nhất. Phiên bản toolchain được cố định trong `mise.toml`. [CHANGELOG.md](../CHANGELOG.md) liệt kê các thay đổi theo từng bản phát hành.

## Tác giả

Phát triển bởi **Terry Lin** — [terryl.in](https://terryl.in) · [Blog (Tiếng Việt)](https://terryl.in/vi/blog) · [X (@terrylinooo)](https://x.com/terrylinooo) · [PCDIY](https://pcdiy.com)

## Giấy phép

MIT
