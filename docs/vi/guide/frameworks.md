# Framework {#frameworks}

[Tất cả tài liệu](README.md)

`middleware.New` trả về một `func(http.Handler) http.Handler` thuần túy, nên nó gắn được vào mọi router nhận middleware chuẩn, và gắn vào các router còn lại thông qua adapter riêng của chúng. Module này không phụ thuộc vào router nào; các đoạn mã bên dưới dùng API riêng của từng framework. Trong mọi trường hợp, hãy khởi tạo `shield` một lần duy nhất khi ứng dụng khởi động, như trang [Middleware](middleware.md) hướng dẫn:

```go
shield, err := middleware.New(firewall, middleware.Options{ /* ... */ })
if err != nil {
	log.Fatal(err)
}
```

Hãy chạy Shieldon trước các middleware khác thực hiện công việc thực sự (đọc cơ sở dữ liệu của session, xác thực, kết xuất giao diện), nhưng sau middleware khôi phục khi panic, và sau middleware session nếu các bộ lọc session cần đến cookie của nó. Đừng đặt middleware kiểu "IP thực" phía trước Shieldon; thay vào đó, hãy khai báo các proxy của bạn cho nó ([Đặt sau CDN hoặc bộ cân bằng tải](middleware.md#behind-a-cdn-or-a-load-balancer)).

## net/http {#net-http}

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /", home)

log.Fatal(http.ListenAndServe(":8080", shield(mux)))
```

Để chỉ bảo vệ một số route, hãy bọc các handler tương ứng: `mux.Handle("GET /shop/", shield(shopHandler))`. Probe quét lỗ hổng và bẫy honeypot là các yêu cầu tới những đường dẫn mà bạn không phục vụ, vì vậy hãy bọc toàn bộ mux khi dùng [probe quét lỗ hổng](scanner-probes.md) hoặc [honeypot](honeypot.md).

## Chi {#chi}

```go
import (
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware" // chi's, beside Shieldon's middleware
)

r := chi.NewRouter()
r.Use(chimw.Recoverer)
r.Use(shield)
r.Get("/", home)
```

`r.Use` nhận middleware nguyên trạng. Cả Chi lẫn module này đều có một package tên là `middleware`, nên hãy import package của Chi dưới một tên khác (`chimw` ở trên). `chimw.RealIP` của Chi ghi đè `r.RemoteAddr` dựa trên các header mà bất kỳ client nào cũng có thể gửi: đừng đặt nó phía trước Shieldon.

## Gorilla mux {#gorilla-mux}

```go
r := mux.NewRouter()
r.Use(shield)
r.HandleFunc("/", home)
```

Gorilla chỉ chạy middleware khai báo bằng `r.Use` trên những yêu cầu khớp với một route, nên các probe tới đường dẫn bạn không phục vụ sẽ không bao giờ tới được nó. Để bắt cả những yêu cầu đó, hãy bọc toàn bộ router: `http.ListenAndServe(":8080", shield(r))`.

## Echo {#echo}

```go
e := echo.New()
e.Use(echo.WrapMiddleware(shield))
e.GET("/", home)
```

`echo.WrapMiddleware` chuyển một middleware chuẩn thành middleware của Echo. Echo đọc địa chỉ của client theo cách riêng (`IPExtractor`) cho `c.RealIP()`; còn Shieldon đọc địa chỉ từ `r.RemoteAddr` và danh sách proxy tin cậy mà bạn cung cấp, vì vậy hãy cấu hình hai bên giống nhau.

## Gin {#gin}

Middleware của Gin là một `gin.HandlerFunc`; chỉ cần vài dòng mã để chuyển đổi một middleware chuẩn:

```go
// wrap runs a net/http middleware as Gin middleware: the request goes on
// down Gin's chain only when the middleware calls the handler it wraps.
func wrap(mw func(http.Handler) http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		passed := false
		mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			passed = true
			c.Request = r
			c.Next()
		})).ServeHTTP(c.Writer, c.Request)
		if !passed {
			c.Abort()
		}
	}
}

r := gin.New()
r.Use(gin.Recovery(), wrap(shield))
r.GET("/", home)
```

Khi Shieldon chặn một yêu cầu, nó tự ghi phản hồi và chuỗi middleware bị hủy; khi Shieldon cho yêu cầu đi qua, phần còn lại của chuỗi Gin chạy bên trong nó, nên các cảnh báo được hoãn lại sẽ được gửi sau handler của bạn. `gin.WrapH(shield(handler))` cũng dùng được cho một route đơn lẻ có handler chuẩn. Middleware thêm bằng `r.Use` trên engine cũng chạy với cả những đường dẫn không khớp route nào, nên probe quét lỗ hổng và bẫy honeypot đều tới được nó.

## Fiber {#fiber}

Fiber chạy trên fasthttp, không phải `net/http`. Adaptor của Fiber có thể chuyển đổi một middleware chuẩn:

```go
import "github.com/gofiber/fiber/v2/middleware/adaptor"

app := fiber.New()
app.Use(adaptor.HTTPMiddleware(shield))
app.Get("/", home)
```

Adaptor sao chép từng yêu cầu sang một `http.Request`, tốn thêm một hai lần cấp phát bộ nhớ cho mỗi yêu cầu, và đặt `RemoteAddr` dựa trên kết nối; hãy kiểm tra để chắc chắn địa chỉ của client đến được Shieldon đúng như bạn mong đợi khi đặt sau các proxy.

## Router khác {#other-routers}

Mọi router là một `http.Handler` (httprouter, Gorilla, router của Beego, của Buffalo...) đều có thể được bọc toàn bộ: `shield(router)`. Đây cũng là cách để bảo đảm mọi yêu cầu, dù khớp route hay không, đều đi qua tường lửa.
