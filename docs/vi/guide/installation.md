# Cài đặt {#installation}

[Tất cả tài liệu](README.md)

Trang này hướng dẫn cài đặt Shieldon trong một ứng dụng Go: các yêu cầu hệ thống, module, các bảng dữ liệu, middleware bọc quanh router, địa chỉ của client khi đặt sau CDN hoặc bộ cân bằng tải, tác vụ dọn dẹp định kỳ, cách kiểm tra nhanh xem mọi thứ đã hoạt động chưa, và những việc cần làm sau khi cập nhật.

## Yêu cầu hệ thống {#requirements}

- Go 1.24 trở lên.
- Không cần module bên thứ ba nào: Shieldon chỉ phụ thuộc vào thư viện chuẩn.
- Một cơ sở dữ liệu cho các quy tắc (lệnh cấm và lệnh cho phép), bộ đếm và nhật ký: MySQL (hoặc MariaDB), PostgreSQL hoặc SQLite, thông qua `database/sql` và một driver do bạn tự import, chẳng hạn `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` hoặc `github.com/jackc/pgx/v5/stdlib`. Nếu chỉ chạy một tiến trình, bạn có thể giữ mọi thứ trong bộ nhớ thay vì dùng cơ sở dữ liệu ([Bộ lưu trữ](storage.md#in-memory)).
- Khi chạy trên nhiều máy chủ, cần các kho lưu trữ mà mọi máy chủ cùng dùng chung; xem [Chạy trên nhiều máy chủ](several-servers.md).

## Cài đặt module {#install-the-module}

```sh
go get github.com/terrylinooo/shieldon.go
```

Đường dẫn import là `github.com/terrylinooo/shieldon.go`; package gốc của nó có tên `shieldon`. Tài liệu tham khảo API có trên [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

## Tạo các bảng {#create-the-tables}

`sqlstore.NewSchema(db).Create(ctx)` tạo các bảng, với tiền tố bảng mà bạn truyền cho `sqlstore.NewDatabase`. Hãy chạy lệnh này khi cài đặt và chạy lại sau mỗi lần cập nhật: nó chỉ bổ sung những gì còn thiếu và giữ nguyên phần còn lại. Các bảng này giống hệt bảng của dự án PHP, cùng tên và cùng cột, nên một dịch vụ PHP và một dịch vụ Go có thể dùng chung. `Schema.Statements()` trả về câu lệnh SQL, để bạn dùng với công cụ migration của riêng mình.

## Bảo vệ các route {#protect-your-routes}

Hãy khởi tạo các kho lưu trữ, các bước và tường lửa một lần duy nhất lúc khởi động, rồi bọc toàn bộ router bằng middleware:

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

- Quy trình kiểm tra chạy các bước theo đúng thứ tự bạn truyền vào: quy tắc trước, bộ lọc sau. [Cách hoạt động](how-it-works.md#the-inspection-pipeline) liệt kê mọi bước theo thứ tự mà dự án PHP cung cấp, còn [Cấu hình](configuration.md) mô tả tùy chọn của từng bước.
- Ở đây `127.0.0.1` nằm trong danh sách cho phép theo IP, nên các yêu cầu bạn gửi từ chính máy đó sẽ không bao giờ bị kiểm tra thêm. Hãy bỏ nó ra nếu muốn thử các giới hạn ngay trên máy cục bộ.
- Hãy bọc toàn bộ router chứ không bọc từng route riêng lẻ: [probe quét lỗ hổng](scanner-probes.md) và [honeypot](honeypot.md) bắt các yêu cầu tới những đường dẫn không có route nào phục vụ. [Framework](frameworks.md) trình bày cách dùng với Chi, Gorilla, Echo, Gin và Fiber.
- Tường lửa chặn khi lỗi (fail closed): khi một kho lưu trữ không hoạt động, khách truy cập nhận mã 503 ([Middleware](middleware.md#when-the-firewall-cannot-decide)).

## Đặt sau CDN hoặc bộ cân bằng tải {#behind-a-cdn-or-a-load-balancer}

Mặc định, client được xác định bằng `r.RemoteAddr`. Khi đặt sau proxy, mọi yêu cầu đều đến từ proxy, nên mọi lệnh cấm đều rơi vào proxy, tức là rơi vào tất cả mọi người. Trước khi đưa vào vận hành phía sau proxy, hãy truyền `Options.Visitors` được tạo bằng `httpx.NewVisitorFactory` (proxy của riêng bạn) hoặc `httpx.ForEdge` (Cloudflare, AWS, Google, Azure):

```go
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
if err != nil {
	log.Fatal(err)
}
shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

[Middleware](middleware.md#behind-a-cdn-or-a-load-balancer) liệt kê từng nhà cung cấp tầng biên và header mà mỗi nhà cung cấp sử dụng.

## Lên lịch dọn dẹp {#schedule-the-clean-up}

Các lệnh cấm đã hết hạn, nhật ký cũ và bộ đếm hết hạn không bao giờ được xóa trong lúc xử lý yêu cầu. Hãy chạy tác vụ dọn dẹp từ một job định kỳ, trên một máy chủ duy nhất, chẳng hạn mỗi ngày một lần:

```go
retention := 30 // days of logs to keep; nil keeps them all
if _, err := actions.NewPruneExpired(ruleStore, logStore, clk, nil).Prune(ctx, &retention); err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
```

`logStore` là `sqlstore.NewLogRepository(db)`; xem [Bộ lưu trữ](storage.md#scheduled-clean-up).

## Kiểm tra thiết lập {#check-the-setup}

Khởi động chương trình mà không có `127.0.0.1` trong danh sách cho phép và có một khóa bí mật trong `SHIELDON_CAPTCHA_SECRET`, rồi gửi sáu yêu cầu trong vòng một giây:

```sh
for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/; done
```

Năm yêu cầu đầu tiên trả về `200`; yêu cầu thứ sáu nhận `403` cùng trang CAPTCHA, và mọi yêu cầu trong một giờ tiếp theo cũng vậy, cho đến khi CAPTCHA được giải trên trình duyệt. Địa chỉ đó nằm trong bảng quy tắc dưới dạng một lệnh cấm tạm thời.

## Sau khi cập nhật Shieldon {#after-updating-shieldon}

Đọc [CHANGELOG.md](../../../CHANGELOG.md) của bản phát hành, sau đó chạy lại `sqlstore.NewSchema(db).Create(ctx)` (lệnh này bổ sung những gì bản phát hành mới cần). Mọi máy chủ phải chạy cùng một phiên bản, vì chúng dùng chung các bảng và bộ đếm.

## Xem thêm {#see-also}

- [Cách hoạt động](how-it-works.md): các bước, phán quyết và lệnh cấm.
- [Middleware](middleware.md): các tùy chọn, session và các trang của middleware.
- [Cấu hình](configuration.md): tùy chọn của từng bước và cài đặt khi chạy.
