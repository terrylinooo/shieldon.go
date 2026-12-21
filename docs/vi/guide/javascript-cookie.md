# Cookie JavaScript {#the-javascript-cookie}

[Tất cả tài liệu](README.md)

`filters.CookieFilter` thử thách các client không chạy JavaScript. Trang này hướng dẫn cách bật bộ lọc, giới thiệu đoạn mã thiết lập cookie, cho biết những yêu cầu nào mang cookie (AJAX, ứng dụng một trang, host khác, client API) và những gì bộ lọc không ngăn chặn được. Trong cấu hình mặc định của dự án PHP, bộ lọc này bị tắt.

## Bật bộ lọc {#turning-it-on}

1. Tạo bộ lọc và đưa nó vào quy trình kiểm tra, đặt cùng các bộ lọc khác sau các quy tắc:

   ```go
   cookieFilter, err := filters.NewCookieFilter(counters, clk, filters.DefaultCookieConfig())
   if err != nil {
   	log.Fatal(err)
   }
   pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), frequency, cookieFilter)
   ```

2. In `cookieFilter.Script(nonce)` trong thẻ `<head>` của mọi trang mà bộ lọc bảo vệ, trước các đoạn mã của riêng bạn. Với `html/template`, hãy truyền nó dưới dạng `template.HTML`:

   ```go
   var page = template.Must(template.New("page").Parse(
   	`<!doctype html><html><head>{{.Cookie}}<script src="/app.js"></script></head><body>Hello</body></html>`))

   mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
   	// Pass your Content-Security-Policy nonce instead of "", if you have one.
   	page.Execute(w, map[string]any{"Cookie": template.HTML(cookieFilter.Script(""))})
   })
   ```

   Lệnh này in ra một đoạn mã nội tuyến, thiết lập cookie có hiệu lực trong 30 ngày:

   ```html
   <script>document.cookie="ssjd=1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>
   ```

Sau đó, trình duyệt sẽ gửi cookie kèm mọi yêu cầu tới cùng host, kể cả các lời gọi `fetch` và XHR từ trang, nên các yêu cầu này đều được cho qua. Các yêu cầu không có cookie được đếm theo từng client: `Limit` yêu cầu đầu tiên (5) trong vòng `Window` giây (một giờ) vẫn được cho qua, vì lần truy cập đầu tiên chưa có cookie; yêu cầu tiếp theo sẽ bị thử thách, và client bị cấm như mọi khách truy cập bị thử thách khác. `CookieConfig.Name` và `Value` dùng để thay đổi cookie (là các token đơn giản gồm chữ cái, chữ số, `_` và `-`).

## AJAX và API {#ajax-and-apis}

Điều quan trọng là client có chạy đoạn mã hay không, chứ không phải yêu cầu đó có phải AJAX hay không:

| Yêu cầu | Có cookie không? |
|---|---|
| `fetch` / XHR từ một trang đã in đoạn mã | Có, trên cùng host. |
| Ứng dụng một trang có HTML không do mã Go của bạn render, trên cùng host | Chỉ khi ứng dụng tự thiết lập cookie (xem bên dưới). |
| Front-end trên một host khác (`app.example.com` gọi `api.example.com`) | Không: cookie chỉ được thiết lập cho host của trang. |
| curl, ứng dụng di động, webhook, máy chủ khác, client API | Không. |

Các client không có cookie sẽ bị thử thách sau `Limit` yêu cầu và nhận trang thử thách, thứ mà một client API không thể giải được. Các bước áp dụng cho mọi yêu cầu mà middleware xử lý, vì vậy hãy cấp cho các route phục vụ những client này một tường lửa riêng, được xây dựng từ một quy trình kiểm tra không có bộ lọc cookie:

```go
apiShield, err := middleware.New(shieldon.NewFirewall(apiPipeline, shieldon.WithTemporaryBans(bans)), middleware.Options{})
if err != nil {
	log.Fatal(err)
}
root := http.NewServeMux()
root.Handle("/api/", apiShield(api))
root.Handle("/", shield(site))
log.Fatal(http.ListenAndServe(":8080", root))
```

## Front-end không do Go render {#a-front-end-not-rendered-by-go}

Một front-end có HTML không do mã Go của bạn render cần tự thiết lập cùng cookie đó trước yêu cầu đầu tiên, với tên và giá trị của `CookieConfig`:

```js
document.cookie = 'ssjd=1; path=/; max-age=2592000; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');
```

## Những gì bộ lọc không ngăn chặn được {#what-it-does-not-stop}

Cookie không chứa bí mật nào và không thể đặt `HttpOnly`, vì chính JavaScript ghi ra nó. Một bot tự thiết lập cookie bằng tay vẫn vượt qua được: bộ lọc chỉ loại bỏ những client hoàn toàn không chạy đoạn mã nào, còn bộ lọc tần suất vẫn đếm tất cả mọi người.

## Xem thêm {#see-also}

- [Cách hoạt động](how-it-works.md#filters): các bộ lọc khác.
- [Trình điều khiển CAPTCHA](captcha.md): những gì một client bị thử thách nhìn thấy.
