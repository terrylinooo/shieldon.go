# Bộ lưu trữ {#storage}

[Tất cả tài liệu](README.md)

Shieldon lưu giữ bốn loại trạng thái: quy tắc (các lệnh cấm và lệnh cho phép), bộ đếm (số lượt đếm của các bộ lọc, các token CAPTCHA đã dùng, cơ chế chống ngập thông báo của cảnh báo), nhật ký và cài đặt. Mỗi loại có một contract (giao diện hợp đồng) và nhiều kho lưu trữ.

| Trạng thái | Contract | Kho lưu trữ |
|---|---|---|
| Quy tắc | `rules.RuleRepository` | `sqlstore.NewRuleRepository`, `storage.NewInMemoryRuleRepository` |
| Bộ đếm | `contracts.CounterStore` | `sqlstore.NewCounterStore`, `cachestore.NewCounterStore` trên bất kỳ `contracts.Cache` nào, `storage.NewInMemoryCounterStore` |
| Nhật ký | `logs.Repository` | `sqlstore.NewLogRepository`, `storage.NewInMemoryLogRepository` |
| Cài đặt | `contracts.SettingsRepository` | `sqlstore.NewSettingsRepository`, `storage.NewInMemorySettingsRepository` |
| Trạng thái đồng bộ với tầng biên | `edge.StateRepository` | `sqlstore.NewEdgeStateRepository`, `storage.NewInMemoryEdgeStateRepository` |

## SQL {#sql}

Gói `storage/sqlstore` hoạt động với MySQL (và MariaDB), PostgreSQL và SQLite thông qua `database/sql`. Hãy import một driver tùy ý; bản thân module này không import driver nào:

```go
conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL")) // github.com/jackc/pgx/v5/stdlib
if err != nil {
	log.Fatal(err)
}
db, err := sqlstore.NewDatabase(conn, enums.DialectPostgreSQL, "shieldon_")
if err != nil {
	log.Fatal(err)
}
if err := sqlstore.NewSchema(db).Create(ctx); err != nil { // once, and after an upgrade
	log.Fatal(err)
}
```

Các bảng giống hệt của dự án PHP, cùng tên và cùng cột, nên một dịch vụ PHP và một dịch vụ Go có thể dùng chung. Có một ngoại lệ: thông tin xác thực trong bảng cài đặt được niêm phong bởi `SecretBox` của từng bên (bộ mã hóa của Laravel bên PHP, bên Go thường là `settings.AESGCMBox`), và chỉ bên đã niêm phong mới mở được; bên còn lại sẽ nhận `settings.ErrUnreadableSecret`. Khi hai bên dùng chung một bảng cài đặt, hãy cung cấp cho chúng một secret box mà cả hai đều mở được, hoặc giữ thông tin xác thực trong cấu hình tĩnh ([Cấu hình](configuration.md#run-time-settings)). `Schema.Statements()` trả về các câu lệnh SQL để bạn dùng với công cụ migration của riêng mình.

## Cache {#caches}

`storage/cachestore` lưu bộ đếm trong bất kỳ cache nào triển khai `contracts.Cache` (`Get`, `Set` kèm TTL, `Delete`): chỉ cần một adapter nhỏ bọc quanh Redis hoặc Memcached là đủ. Cache không có thao tác tăng giá trị nguyên tử, nên khi hai máy chủ cùng đếm một lúc, thỉnh thoảng có thể bị mất một lượt đếm; kho lưu trữ bộ đếm SQL thì đếm chính xác. `storage/filecache` là một `contracts.Cache` nằm trong một thư mục cục bộ, được các tiến trình trên cùng một máy dùng chung.

## Trong bộ nhớ {#in-memory}

Các kho lưu trữ `storage.NewInMemory*` nằm ngay trong tiến trình: phù hợp cho kiểm thử và cho một tiến trình đơn lẻ. Quy tắc và nhật ký sẽ mất khi tiến trình kết thúc.

## Nhiều máy chủ {#several-servers}

Khi đặt sau bộ cân bằng tải, mọi máy chủ phải dùng chung kho lưu trữ quy tắc, kho lưu trữ bộ đếm và các khóa bí mật của CAPTCHA; nếu không, mỗi máy chủ sẽ đếm riêng, và một client rải yêu cầu của mình qua các máy chủ sẽ lọt qua dưới ngưỡng giới hạn. Trang [Chạy trên nhiều máy chủ](several-servers.md) liệt kê trạng thái nào nằm ở đâu và điều gì sẽ hỏng khi trạng thái đó không được dùng chung.

## Dọn dẹp định kỳ {#scheduled-clean-up}

Các quy tắc đã hết hạn, nhật ký cũ và bộ đếm đã hết hạn được xóa bởi một tác vụ định kỳ, không bao giờ xóa trong lúc xử lý yêu cầu: `actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &days)` cho quy tắc và nhật ký, và `Prune(ctx)` của kho lưu trữ bộ đếm SQL cho bộ đếm (kho lưu trữ trong bộ nhớ tự dọn dẹp; cache tự hết hạn các mục của nó). Xem [Không dùng middleware](without-middleware.md#scheduled-clean-up).

## Xem thêm {#see-also}

- [Chạy trên nhiều máy chủ](several-servers.md).
- [Cấu hình](configuration.md#run-time-settings): kho lưu trữ cài đặt.
- [Mở rộng](extending.md#other-stores-and-channels): kho lưu trữ của riêng bạn.
