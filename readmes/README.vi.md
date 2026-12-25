<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=alert_status" alt="Quality Gate Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=security_rating" alt="Security Rating"></a>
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

Khi đặt sau CDN hoặc bộ cân bằng tải, hãy truyền `Options.Visitors` được tạo bằng `httpx.NewVisitorFactory` (cho các proxy của riêng bạn) hoặc `httpx.ForEdge` (Cloudflare, AWS, Google, Azure), hoặc nếu dùng `setup` thì truyền `Shieldon.Visitors` do `trusted_proxies` tạo ra. Nếu không, mọi khách truy cập đều mang địa chỉ của proxy và chính proxy sẽ bị cấm; xem [Cài đặt](https://terrylinooo.github.io/shieldon.go/vi/guide/installation.html#behind-a-cdn-or-a-load-balancer). Hãy lên lịch một tác vụ định kỳ để dọn dẹp các lệnh cấm và bộ đếm đã hết hạn; xem [Bộ lưu trữ](https://terrylinooo.github.io/shieldon.go/vi/guide/storage.html#scheduled-clean-up).

## Chọn bộ lưu trữ

Phần Bắt đầu nhanh tự tạo từng kho lưu trữ và nối chúng lại bằng tay; đó vẫn là cách làm cho mọi trường hợp đặc biệt. Còn package `setup` tạo ra đúng các đối tượng đó từ một cấu hình duy nhất, giống như `config/shieldon.php` của package PHP (`database.connection`, `counters.cache_store`): các bảng nằm ở đâu, các bộ đếm nằm ở đâu, và bảng quản trị lưu session ở đâu.

| Khóa | Giá trị | Lưu gì |
| --- | --- | --- |
| `database.driver` | `memory`, `sqlite`, `mysql`, `pgsql`, `file` | quy tắc, nhật ký, cài đặt và trạng thái tầng biên của tường lửa, cùng tài khoản và chính sách xác thực hai yếu tố của bảng quản trị |
| `database.path` | một thư mục | các tệp của driver `file` |
| `database.connection` | `*sql.DB` của ứng dụng (chỉ qua mã) | bắt buộc với `sqlite`, `mysql` và `pgsql`: module không kèm driver SQL nào, nên ứng dụng tự mở cơ sở dữ liệu bằng driver mà nó import |
| `database.prefix` | mặc định là `shieldon_` | tiền tố của các bảng SQL |
| `counters.driver` | `database` (mặc định), `cache`, `memory` | bộ đếm của các bộ lọc, của CAPTCHA và bộ đếm đăng nhập của bảng quản trị; `cache` nhận `counters.cache`, một `contracts.Cache` (chỉ qua mã) |
| `panel.sessions.driver` | `database` (mặc định), `cache`, `memory` | session của bảng quản trị; `cache` nhận `panel.sessions.cache` |
| `panel.*` | `path`, `secret_key`, `session_minutes`, `secure_cookie`, `cookie_name`, `app_name`, `locale` | các tùy chọn của bảng quản trị |

`memory` giữ mọi thứ trong tiến trình: chỉ dành cho kiểm thử và bản demo, mỗi lần khởi động lại sẽ mất hết lệnh cấm, nhật ký và tài khoản (khi dùng nó, bộ đếm và session mặc định cũng là `memory`). `file` không cần driver nào: tài khoản và chính sách xác thực hai yếu tố của bảng quản trị là các tệp JSON trong thư mục, còn bộ đếm và session là một cache dạng tệp trong đó; quy tắc, nhật ký, cài đặt và trạng thái tầng biên của tường lửa không có kho lưu trữ dạng tệp và nằm trong bộ nhớ, vì vậy nếu lệnh cấm phải tồn tại qua các lần khởi động lại thì hãy dùng cơ sở dữ liệu SQL cho chúng.

Driver nào phù hợp với kiểu triển khai nào:

| Triển khai | `database.driver` | Bộ đếm và session |
| --- | --- | --- |
| kiểm thử, demo | `memory` | `memory` (mặc định khi dùng driver này) |
| một máy chủ | `file` (lệnh cấm và nhật ký nằm trong bộ nhớ) hoặc `sqlite` | `database` (mặc định) |
| nhiều máy chủ sau bộ cân bằng tải | `mysql` hoặc `pgsql` mà mọi máy chủ đều truy cập được | `database`, hoặc `cache` trên một Redis mà mọi máy chủ dùng chung |

`file` và `sqlite` chỉ thuộc về một máy: với nhiều máy chủ, mỗi máy sẽ giữ lệnh cấm, nhật ký, cài đặt, bộ đếm và session riêng (và với `file` thì cả tài khoản riêng). [Chạy trên nhiều máy chủ](https://terrylinooo.github.io/shieldon.go/vi/guide/several-servers.html) cho biết những gì khác cần được dùng chung.

Cấu hình có thể đến từ JSON (`setup.LoadConfig`, khóa dạng snake_case), từ mã (`setup.Config`, cách duy nhất để truyền một kết nối hoặc một cache), hoặc từ biến môi trường: `SHIELDON_DB_DRIVER`, `SHIELDON_DB_PATH`, `SHIELDON_DB_PREFIX`, `SHIELDON_COUNTERS_DRIVER`, `SHIELDON_PANEL_SESSIONS_DRIVER`, `SHIELDON_PANEL_PATH`, `SHIELDON_PANEL_SECRET_KEY` và `SHIELDON_PANEL_SESSION_MINUTES`. Khóa được đặt trong cấu hình sẽ thắng biến môi trường tương ứng, và biến môi trường thắng giá trị mặc định (`cfg.WithEnv(os.Getenv)`): mã nói gì thì theo đó, phần còn lại do môi trường triển khai quyết định. `setup.Build` kiểm tra cấu hình, nêu tên khóa bị sai (`database.connection is required for driver mysql: ...`), rồi trả về các kho lưu trữ, Firewall và bảng quản trị được dựng trên chúng; không có gì là toàn cục. `Migrate` tạo mọi bảng mà chúng cần, kể cả các bảng của bảng quản trị, và có thể chạy ở mỗi lần triển khai. `database.prefix` chỉ dùng để đặt tên bảng SQL, nên bị từ chối khi dùng `memory` và `file`; một `SHIELDON_DB_PREFIX` rỗng được coi là chưa đặt, vì vậy muốn không có tiền tố nào thì phải khai báo trong JSON (`"prefix": ""`) hoặc trong mã. `panel.session_minutes` bằng 0 (hoặc không đặt) nghĩa là dùng giá trị mặc định, 30.

Một tệp SQLite, được mở bằng driver của ứng dụng:

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/setup"
)

func main() {
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := setup.Config{
		Database: setup.DatabaseConfig{Driver: "sqlite", Connection: conn},
		Panel:    setup.PanelConfig{SecureCookie: true},
	}.WithEnv(os.Getenv) // SHIELDON_PANEL_SECRET_KEY
	if err != nil {
		log.Fatal(err)
	}
	s, err := setup.Build(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if err := s.Migrate(context.Background()); err != nil {
		log.Fatal(err)
	}

	// The stages of the PHP package's config/shieldon.php (cfg.Firewall.Stages
	// nil), as the panel's Rule components page orders and switches them:
	// read for every request, so a change there is in force at once.
	shield, err := middleware.New(s.Firewall(), middleware.Options{})
	if err != nil {
		log.Fatal(err)
	}
	admin, err := s.Panel() // the configured accounts, sessions, policy and counters
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(admin.Path()+"/", admin)
	mux.Handle(admin.Path(), admin)
	mux.Handle("/", shield(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })))
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

### Các bước mà tường lửa chạy

`Shieldon.Firewall()` chạy các bước trong `Config.Firewall.Stages` (chỉ qua mã), giống như package PHP chạy `shieldon.stages`: theo đúng thứ tự và ở trạng thái bật; mọi bước tích hợp sẵn khác được cung cấp ở trạng thái tắt, các thành phần được tạo trong bảng quản trị cũng ở trạng thái tắt, và thứ tự cùng trạng thái bật/tắt mà trang Thành phần quy tắc của bảng quản trị lưu lại sẽ được áp dụng lên trên. Không có gì được dựng trước:

- `pipeline.Builtin(pipeline.IDIP)` và các id tích hợp sẵn khác được Shieldon dựng từ các cài đặt đang có hiệu lực (`rules.ip.deny`, `filters.frequency.per_minute`, ...) và các kho lưu trữ đã cấu hình, nên một bước tích hợp sẵn được bật trong bảng quản trị sẽ hoạt động mà ứng dụng không cần viết dòng mã nào. Các bước `nil` là `pipeline.DefaultStages()`, tức các bước của package PHP: quy tắc IP, các quy tắc đã lưu, trình thu thập dữ liệu đáng tin cậy, honeypot, probe quét lỗ hổng, quy tắc user agent và header, và bộ lọc tần suất.
- `pipeline.Instance(stage)` là một bước do ứng dụng tự dựng; `pipeline.Lazy((*GeoRule)(nil), factory)` là một bước chỉ được `factory` dựng khi nó đang bật, trong lúc chưa bật thì được mô tả bằng kiểu của nó. `Overrides` (theo id) dựng một bước tích hợp sẵn theo cách của ứng dụng.
- `Traps` (tệp bẫy của honeypot), `Routes`, `ProbeGroups`, `TrustedBots`, `TrustedBotLimits` (số lần tra cứu DNS mỗi phút của trình thu thập dữ liệu đáng tin cậy và thời gian ghi nhớ một kết quả), `HeaderDeny` và `Resolver` là những gì các bước tích hợp sẵn cần ngoài các cài đặt.

Tường lửa đọc bố cục và cài đặt đã lưu ở mỗi yêu cầu (một lần đọc bảng cài đặt; cài đặt không được cache), và chỉ dựng lại các bước đang bật khi một cài đặt hoặc một thành phần đang bật thay đổi: công tắc được gạt trong bảng quản trị có hiệu lực từ yêu cầu tiếp theo, trong mọi tiến trình dùng chung cơ sở dữ liệu, không cần khởi động lại, và một bước đang tắt sẽ không bao giờ được dựng. Mỗi yêu cầu tốn lần đọc đó, một lần đọc các thành phần đang bật (nếu có), và một mã SHA-256 của các cài đặt làm dấu phiên bản; yêu cầu gặp các bước đang có hiệu lực không phải giữ khóa, còn các yêu cầu gặp phiên bản mới sẽ chờ lần dựng duy nhất của phiên bản đó (một factory chậm của ứng dụng sẽ giữ chúng lại trong lúc chạy). Chế độ chạy thử (dry run) của trang Thành phần quy tắc dựng các bước nó thử giống hệt cách tường lửa làm, nên nó gọi factory của `pipeline.Lazy` cho mỗi lần thử: một factory không được tác động ra bên ngoài.

Bảng quản trị và tường lửa dùng chung kho lưu trữ: `Rules`, `Logs`, `Settings` và `EdgeState` của `Config.Panel.Firewall`, khi được cung cấp, sẽ thay thế các kho đã cấu hình ở mọi nơi (các trường của `Shieldon`, catalog, tường lửa), và `setup.Build` từ chối `Panel.Firewall.Catalog` hoặc `Panel.Firewall.Pipeline` (hãy đưa các bước của ứng dụng vào `Config.Firewall.Stages`, dùng `pipeline.Instance` cho bước đã được dựng sẵn). Tương tự, `panel.New` đọc cài đặt thông qua bộ nạp của `Firewall.Catalog`, và từ chối `Firewall.Settings`, `Firewall.Rules`, `Firewall.Defaults` hoặc `Firewall.Schema` khác với của catalog. (Trang Thành phần quy tắc trong bản xem trước này hiển thị, kiểm tra và chạy thử bố cục; chức năng lưu sẽ đến cùng với các thay đổi của bảng quản trị, và cho đến lúc đó `actions.ArrangePipeline` lưu bố cục theo đúng cách trang sẽ lưu.) Các thành phần được tạo trong bảng quản trị hiện được giữ trong bộ nhớ (`Config.Firewall.Components`, bất kỳ `components.Repository` nào): kho lưu trữ dùng chung cho mọi máy chủ sẽ đến cùng trình chỉnh sửa thành phần của bảng quản trị.

Một pipeline dựng bằng tay (`inspection.NewInspectionPipeline`, như trong Bắt đầu nhanh) vẫn chạy đúng như khi được dựng (với `shieldon.NewFirewall`, không phải `Shieldon.Firewall`): thứ tự và công tắc của bảng quản trị không tác động tới nó, và trang Hệ thống sẽ cho biết điều đó khi `panel.New` nhận pipeline này (`panel.Firewall.Pipeline`, không qua `PanelOptions` của `setup`, vốn từ chối nó). Pipeline của một catalog (`Shieldon.Pipeline()`) thì không như vậy: hãy đưa catalog của nó cho bảng quản trị (`panel.Firewall.Catalog`), điều mà `Shieldon.PanelOptions` đã làm sẵn.

MySQL với kết nối của ứng dụng, phần còn lại nằm trong một tệp JSON (`{"database": {"driver": "mysql"}, "panel": {"secure_cookie": true}}`):

```go
conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN")) // go-sql-driver/mysql
data, err := os.ReadFile("/etc/myapp/shieldon.json")
cfg, err := setup.LoadConfig(data)
cfg.Database.Connection = conn
cfg, err = cfg.WithEnv(os.Getenv)
s, err := setup.Build(cfg)
```

Bộ đếm và session của bảng quản trị nằm trong một Redis mà mọi máy chủ dùng chung (bất kỳ `contracts.Cache` nào: Get, Set có TTL, Delete), các bảng nằm trong PostgreSQL:

```go
s, err := setup.Build(setup.Config{
	Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn},
	Counters: setup.StoreConfig{Driver: "cache", Cache: redisCache},
	Panel: setup.PanelConfig{
		SecretKey: os.Getenv("SHIELDON_PANEL_SECRET_KEY"),
		Sessions:  setup.StoreConfig{Driver: "cache", Cache: redisCache},
	},
})
```

Không cần driver SQL nào, chỉ dùng driver `file` qua biến môi trường: `SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon`.

Dòng lệnh đọc cùng một cấu hình (`--config <file.json>` và các biến môi trường): `shieldon migrate` tạo các bảng, `shieldon admin` quản lý tài khoản của bảng quản trị ở nơi cấu hình lưu chúng. Nó không liên kết driver SQL nào, nên chỉ mở được driver `memory` và `file`; với cơ sở dữ liệu SQL, hãy chạy `setup.Command` từ một chương trình nhỏ của ứng dụng, nơi liên kết driver và truyền kết nối vào:

```go
func main() { // myapp-shieldon migrate; myapp-shieldon admin create alice
	conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	// The configuration the app's server builds, the same variables
	// included (SHIELDON_DB_PREFIX names the same tables).
	cfg, err := setup.Config{Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn}}.WithEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	command := &setup.Command{Config: &cfg, Name: "myapp-shieldon", Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	os.Exit(command.Run(context.Background(), os.Args[1:]))
}
```

Khi có `Config`, lệnh không tự đọc biến môi trường nào: hãy truyền cho nó những gì máy chủ dùng để dựng cấu hình. Trên terminal (`os.Stdin`), mật khẩu được hỏi hai lần và không hiển thị ký tự, giống như `shieldon admin`; khi truyền qua pipe, mật khẩu là dòng đầu tiên.

## Bảng quản trị (bản xem trước)

Package `panel` phục vụ bảng quản trị của package PHP: cùng một frontend React (đã được build và biên dịch sẵn vào package, nên bạn không bao giờ cần đến Node) và, theo từng giai đoạn, cùng một API như [contracts/panel](../contracts/panel/README.md) mô tả. Bản xem trước này phục vụ các trang, việc đăng nhập (mật khẩu, sau đó là mã TOTP hoặc mã khôi phục khi bật xác thực hai yếu tố, với cơ chế giới hạn đăng nhập theo hợp đồng), chế độ sudo, trang Tài khoản (mật khẩu, thiết lập xác thực hai yếu tố và mã khôi phục), và ở chế độ chỉ đọc là các trang Bảng điều khiển, Quy tắc, Nhật ký, Nhật ký kiểm toán, Người dùng, Cài đặt, Hệ thống, Tường lửa biên (với danh sách chặn của từng nhà cung cấp, bài kiểm tra kết nối và dải địa chỉ của các mạng biên) và Thành phần quy tắc (pipeline, kiểm tra thứ tự, chạy thử một yêu cầu mẫu, các probe quét lỗ hổng và công cụ thử của chúng). Việc thay đổi quy tắc, cài đặt, thành phần và tài khoản từ bảng quản trị, cùng các trang khác, sẽ có trong các giai đoạn tiếp theo. Các trang nói về bản chuyển thể này chứ không phải package PHP: cấu hình và mã của nó, các biến `SHIELDON_*` và `shieldon migrate`, bằng cả 15 ngôn ngữ ([PANEL.md](../PANEL.md), "The frontend's own words"); máy chủ MCP và REST API chưa có trong bản chuyển thể này, và các trang có nói rõ điều đó.

Trang đăng nhập, trước khi có Owner đầu tiên, vẫn hiển thị lệnh của package PHP (`php artisan shieldon:admin create`), vì dòng chữ này do chính frontend viết; lệnh của bản chuyển thể này là `shieldon admin create`, ở bên dưới.

Bảng quản trị có tài khoản riêng, được lưu trong một tệp (`panel.FileAccountStore`), trong cơ sở dữ liệu SQL của ứng dụng (`panel.SQLAccountStore`, bảng `shieldon_panel_users`) hoặc trong bất kỳ `panel.AccountStore` nào. Hãy tạo Owner đầu tiên bằng dòng lệnh, không bao giờ từ web:

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --config /etc/myapp/shieldon.json # where the configuration keeps them
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

(`shieldon admin password alice` đặt mật khẩu mới, `reset-2fa` tắt xác thực hai yếu tố, `list` liệt kê các tài khoản; tài khoản nằm ở nơi cấu hình lưu chúng ("Chọn bộ lưu trữ"), hoặc trong tệp của `--accounts`, mặc định là `$SHIELDON_PANEL_ACCOUNTS`.) Phương thức `Panel` của giá trị mà `setup.Build` trả về sẽ dựng bảng quản trị trên các kho lưu trữ đã cấu hình; còn nếu làm bằng tay:

```go
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/terrylinooo/shieldon.go/panel"
)

func main() {
	p, err := panel.New(panel.Options{
		SecretKey:    []byte(os.Getenv("SHIELDON_PANEL_KEY")), // 32 random bytes or more
		Accounts:     panel.NewFileAccountStore("/var/lib/myapp/panel-accounts.json"),
		CookieSecure: true, // served over HTTPS
	})
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(p.Path()+"/", p) // /shieldon/...
	mux.Handle(p.Path(), p)     // /shieldon
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

Các trang đọc tường lửa từ `panel.Options.Firewall`: hãy truyền vào đó đúng `Rules`, `Logs`, `Settings` và `EdgeState` mà middleware dùng, cùng `Catalog` của các bước mà tường lửa chạy, để bảng quản trị hiển thị đúng những gì tường lửa làm và thứ tự cũng như công tắc của nó có hiệu lực. `PanelOptions` của `setup.Build` điền bốn kho lưu trữ, `Catalog` (`Shieldon.Catalog`, chính catalog mà `Shieldon.Firewall` chạy) và `Environment` (mọi trường mà ứng dụng để trống; các `Environment.Checks` của ứng dụng chạy sau các kiểm tra của cấu hình) từ cấu hình. `TrustedEdge` và dải địa chỉ của tầng biên đến từ visitor factory (`trusted_proxies`, `Shieldon.Visitors`), còn `TrustedBots` đến từ bước trình thu thập dữ liệu đáng tin cậy mà catalog chạy. Phần còn lại do ứng dụng tự đặt, vì chỉ ứng dụng mới biết: `Disabled`, `LogsDisabled`, `CaptchaDrivers`, `EdgeHTTP`:

```go
cfg.TrustedProxies.Preset = enums.TrustedEdgeCloudflare // or SHIELDON_TRUSTED_PROXY_PRESET
s, err := setup.Build(cfg) // cfg.Firewall.Stages: the stages, see "The stages the firewall runs"
shield, err := middleware.New(s.Firewall(), middleware.Options{Visitors: s.Visitors})
admin, err := s.Panel() // the same visitor factory: the Edge firewalls page shows its preset

// The edge sync: soon after each ban while edge.sync_on_change is on
// (give events to the actions and the firewall), and from the app's
// scheduled job.
onChange := admin.EdgeSyncOnChange(0) // panel.DefaultEdgeSyncDelay
events := dispatch.New(dispatch.On(onChange.Handle))
onChange.Events = events
results, err := admin.SyncEdge(ctx, events)
```

Trang Hệ thống mô tả bản cài đặt theo cách nhìn của Go: phiên bản Go và nền tảng, các biến môi trường `SHIELDON_*`, nơi lưu từng loại dữ liệu, và các bước kiểm tra tình trạng (cơ sở dữ liệu phản hồi, mỗi kho lưu trữ đọc được, thông tin xác thực đã lưu mở được, thứ tự của pipeline, các tường lửa biên, một Owner có thể đăng nhập). Nhật ký kiểm toán ghi lại mọi lần đăng nhập và mọi thay đổi tài khoản, trong bộ nhớ (10000 mục mới nhất) hoặc trong bảng `shieldon_panel_audit` (`panel.SQLAuditStore`, dành cho bảng quản trị có thể truy cập từ internet); `Prune(ctx, before)` xóa các mục cũ hơn.

Khi đặt sau proxy hoặc bộ cân bằng tải, hãy truyền cho bảng quản trị visitor factory của middleware (`Options.Visitors`), để cơ chế giới hạn đăng nhập và thông tin lần đăng nhập gần nhất thấy được địa chỉ của client. Với nhiều máy chủ, hãy lưu tài khoản và session ở nơi mọi máy chủ đều thấy, trong cơ sở dữ liệu của ứng dụng, và dùng chung bộ đếm (`Options.Counters`):

```go
d, err := sqlstore.NewDatabase(db, enums.DialectMySQL, sqlstore.DefaultPrefix) // db: your *sql.DB and driver
err = panel.SQLSchema(d).Create(ctx) // shieldon_panel_users, _sessions, _files, _audit
p, err := panel.New(panel.Options{
	SecretKey:       key, // the same on every server
	Accounts:        panel.NewSQLAccountStore(d),
	Sessions:        panel.NewSQLSessionStore(d, nil), // or panel.NewCacheSessionStore over a shared cache
	TwoFactorPolicy: panel.NewSQLTwoFactorPolicy(d),
	Audit:           panel.NewSQLAuditStore(d),
})
```

`shieldon admin` mở được driver `file`, `memory` và các tệp tài khoản; với tài khoản lưu trong SQL, hãy chạy `setup.Command` (ở trên) hoặc `panel.AdminCommand` trên `SQLAccountStore` từ một chương trình có liên kết driver của bạn. [PANEL.md](../PANEL.md) cho biết frontend được sao chép từ kho PHP, build và kiểm tra như thế nào, những điểm khác với PHP, và cách phát lại các trường hợp cùng ảnh chụp màn hình của hợp đồng.

## Tài liệu

[Mục lục tài liệu](https://terrylinooo.github.io/shieldon.go/vi/guide/) giới thiệu từng hướng dẫn. Tài liệu tham khảo API có trên [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Bắt đầu**: [Cài đặt](https://terrylinooo.github.io/shieldon.go/vi/guide/installation.html), [Cách hoạt động](https://terrylinooo.github.io/shieldon.go/vi/guide/how-it-works.html), [Cấu hình](https://terrylinooo.github.io/shieldon.go/vi/guide/configuration.html), [Middleware](https://terrylinooo.github.io/shieldon.go/vi/guide/middleware.html), [Framework](https://terrylinooo.github.io/shieldon.go/vi/guide/frameworks.html).
- **Bảo vệ**: [Thành phần quy tắc](https://terrylinooo.github.io/shieldon.go/vi/guide/rule-components.html), [Honeypot](https://terrylinooo.github.io/shieldon.go/vi/guide/honeypot.html), [Probe quét lỗ hổng](https://terrylinooo.github.io/shieldon.go/vi/guide/scanner-probes.html), [Cấm các yêu cầu được tạo cho trang web khác](https://terrylinooo.github.io/shieldon.go/vi/guide/cross-site-bans.html), [Cookie JavaScript](https://terrylinooo.github.io/shieldon.go/vi/guide/javascript-cookie.html), [Driver CAPTCHA](https://terrylinooo.github.io/shieldon.go/vi/guide/captcha.html).
- **Vận hành**: [Cảnh báo](https://terrylinooo.github.io/shieldon.go/vi/guide/alerts.html), [Tường lửa biên](https://terrylinooo.github.io/shieldon.go/vi/guide/edge-firewalls.html), [Bộ lưu trữ](https://terrylinooo.github.io/shieldon.go/vi/guide/storage.html), [Chạy trên nhiều máy chủ](https://terrylinooo.github.io/shieldon.go/vi/guide/several-servers.html), [Giới hạn đã biết](https://terrylinooo.github.io/shieldon.go/vi/guide/known-limitations.html).
- **Vượt ra ngoài middleware**: [Mở rộng](https://terrylinooo.github.io/shieldon.go/vi/guide/extending.html), [Không dùng middleware](https://terrylinooo.github.io/shieldon.go/vi/guide/without-middleware.html).
- **Phiên bản chuyển thể**: [PORTING.md](../PORTING.md) đối chiếu từng tệp PHP với tệp Go tương ứng và liệt kê mọi điểm khác biệt có chủ đích so với PHP; [PANEL.md](../PANEL.md) làm điều tương tự cho bảng quản trị.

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
