# Cấm các yêu cầu phát sinh từ trang web khác {#ban-requests-made-for-other-sites}

[Tất cả tài liệu](README.md)

[Honeypot](honeypot.md) và [probe quét lỗ hổng](scanner-probes.md) cấm một client khi nó yêu cầu một URL mà không khách truy cập nào của trang web bạn từng truy cập. Trang này giải thích vì sao theo mặc định, một yêu cầu do trình duyệt gửi đi thay cho một trang web khác chỉ bị từ chối chứ không bị cấm, tùy chọn bật cấm cả những yêu cầu đó sẽ bắt được những gì, và cái giá phải trả là gì.

## Rủi ro {#the-risk}

Cả hai loại URL đều công khai, nên ai cũng có thể nhúng chúng vào một trang: chỉ cần một thẻ `<img src="https://your-site/.env">` trên một diễn đàn là trình duyệt của mỗi người đọc sẽ gửi yêu cầu tới URL đó, từ chính địa chỉ của người đọc. Nếu cấm những yêu cầu này, bất kỳ trang nào cũng có thể khiến khách truy cập của bạn bị cấm.

## Trình duyệt gửi những gì {#what-browsers-send}

Trình duyệt cho biết yêu cầu xuất phát từ đâu qua header `Sec-Fetch-Site`:

| Giá trị | Yêu cầu |
|---|---|
| `same-origin` | Từ chính các trang của bạn. |
| `none` | Địa chỉ được gõ trực tiếp, hoặc mở từ dấu trang. |
| `same-site` | Từ một origin khác thuộc cùng trang web (một tên miền phụ cùng cấp). |
| `cross-site` | Từ bất kỳ trang web nào khác. |

Theo mặc định, một yêu cầu phát sinh từ trang web hoặc origin khác (`cross-site` hoặc `same-site`) sẽ bị từ chối và ghi nhật ký, nhưng không ai bị cấm. Mỗi bước có một tùy chọn để cấm cả những yêu cầu này: `BanCrossSite` trong `checks.HoneypotConfig` và trong `checks.ProbeConfig` (tương ứng với các cài đặt khi chạy `honeypot.ban_cross_site` và `probes.ban_cross_site`), cả hai đều mặc định là false:

```go
config := checks.DefaultProbeConfig()
config.BanCrossSite = true
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
```

## Tùy chọn {#the-switch}

- **Tắt** (mặc định): không ai có thể khiến khách truy cập của bạn bị cấm bằng cách nhúng URL. Tuy nhiên, header chỉ là lời khai của client, nên một trình quét gửi `Sec-Fetch-Site: cross-site` kèm mọi yêu cầu sẽ bị từ chối mỗi lần nhưng không bao giờ bị cấm.
- **Bật**: những trình quét đó sẽ bị cấm, nhưng mọi khách truy cập có trình duyệt bị một trang buộc phải yêu cầu URL đó (qua một hình ảnh, một link ping, một lệnh prefetch, một liên kết được nhấp vào), trên bất kỳ trang web nào, cũng sẽ bị cấm, chừng nào trang đó còn tồn tại.

Tùy chọn này chỉ bắt được những trình quét ngây ngô giả mạo giá trị `cross-site`. Một trình quét gửi đúng những gì một địa chỉ gõ trực tiếp gửi (`Sec-Fetch-Site: none` kèm `Sec-Fetch-Dest: document`) sẽ bị từ chối và ghi nhật ký mỗi lần nhưng không bao giờ bị cấm, dù tùy chọn được đặt thế nào: một người dán URL vào trình duyệt cũng gửi đúng các header đó.

## Vì sao có hai tùy chọn {#why-there-are-two-switches}

Hai tùy chọn tách riêng vì mức độ rủi ro khác nhau. Đường dẫn probe thì ai cũng biết, nên bất kỳ trang nào cũng có thể nhúng. Bẫy honeypot được giấu trong các script của bạn, và một trang phải đọc bundle của bạn mới tìm ra được; vì vậy bật tùy chọn của honeypot ít rủi ro hơn. Hãy để tùy chọn của probe ở trạng thái tắt, trừ khi những trình quét như vậy gây phiền toái cho bạn hơn rủi ro kể trên.

Trình duyệt quá cũ không gửi các header `Sec-Fetch-*` (Safari trước năm 2023) sẽ bị cấm trong cả hai trường hợp, giống như một trình quét.

## Xem thêm {#see-also}

- [Honeypot](honeypot.md#hits-that-do-not-ban): các lượt truy cập khác mà honeypot từ chối nhưng không cấm.
- [Probe quét lỗ hổng](scanner-probes.md#hits-that-do-not-ban).
