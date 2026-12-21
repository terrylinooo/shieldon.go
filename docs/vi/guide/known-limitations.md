# Giới hạn đã biết {#known-limitations}

[Tất cả tài liệu](README.md)

Những gì Shieldon cho Go không làm, hoặc có làm nhưng kèm một sự đánh đổi mà bạn nên biết trước khi dựa vào nó.

- **Lệnh cấm tính theo địa chỉ, bộ đếm tính theo mạng**. Lệnh cấm tạm thời và leo thang lệnh cấm được áp dụng theo từng địa chỉ IP, trong khi các bộ lọc đếm client IPv6 theo tiền tố `/64` (`IPv6Prefix` trong cấu hình của từng bộ lọc). Một client xoay vòng địa chỉ trong cùng dải `/64` sẽ lập tức kích hoạt lại các bộ lọc vì bộ đếm được dùng chung, nhưng mỗi địa chỉ mới lại nhận một lệnh cấm riêng. Nếu áp lệnh cấm theo cả mạng thì mọi người dùng chung mạng đó cũng bị cấm theo, và một lệnh cấm vĩnh viễn trên cả dải `/64` là quá mạnh tay để làm mặc định.
- **Tường lửa chặn khi lỗi (fail closed)**. Nếu một kho lưu trữ ngừng hoạt động, các yêu cầu đi qua middleware sẽ nhận mã 503 thay vì được cho qua mà không kiểm tra, trừ khi bạn đặt `FailOpen` (xem [Middleware](middleware.md#when-the-firewall-cannot-decide)).
- **Tra cứu DNS làm yêu cầu phải chờ**. Quy tắc trình thu thập dữ liệu đáng tin cậy và quy tắc DNS ngược phải đợi trình phân giải khi gặp một địa chỉ mới. Quy tắc trình thu thập dữ liệu đáng tin cậy giới hạn số lần tra cứu theo từng client và trên toàn hệ thống; quy tắc DNS ngược thì không. Hãy bọc trình phân giải trong một `dns.CachedResolver`, giữ thời gian chờ của nó ngắn (chẳng hạn `options timeout:1 attempts:1` trong `/etc/resolv.conf`, hoặc dùng một trình phân giải có cache cục bộ), và đặt hạn chót cho các yêu cầu: một context đã kết thúc sẽ dừng việc tra cứu.
- **Cache đếm không hoàn toàn chính xác**. `cachestore.NewCounterStore` không có thao tác tăng nguyên tử, nên thỉnh thoảng hai máy chủ đếm cùng lúc có thể làm mất một lượt đếm; kho lưu trữ bộ đếm SQL thì đếm chính xác.
- **Lệnh upsert của MySQL dùng `VALUES(column)`**, cú pháp đã bị đánh dấu lỗi thời từ MySQL 8.0.20 nhưng vẫn được hỗ trợ, nhờ vậy MariaDB và MySQL 5.7 vẫn hoạt động bình thường.
- **Các thành phần quy tắc** không thể đọc chuỗi truy vấn hay phần thân của yêu cầu (một `Visitor` không chứa cả hai); với những trường hợp đó, hãy viết một [bước của riêng bạn](extending.md#your-own-stage).
- **Không có bảng quản trị, REST API hay máy chủ MCP**. Chúng thuộc phần tích hợp Laravel của dự án PHP. Các hành động và cài đặt mà chúng gọi tới đều đã được chuyển thể ([Cấu hình](configuration.md#actions)), vì vậy bạn có thể tự xây dựng những trang cần thiết dựa trên đó, hoặc chạy bảng quản trị PHP trên cùng các bảng dữ liệu.
- **Không có tệp nhật ký cho fail2ban**. Dự án PHP có thể ghi các lệnh cấm vĩnh viễn vào một tệp nhật ký để fail2ban đọc; phiên bản chuyển thể này thì không. Hãy dùng [tường lửa biên](edge-firewalls.md), hoặc tự ghi một tệp nhật ký như vậy từ một listener của `events.IPBanned` và `events.BanEscalated`.
- **Shieldon không bao giờ thay đổi tường lửa riêng của máy chủ**. nftables và iptables được để nguyên một cách có chủ đích: một ứng dụng không nên chạy với quyền root.

## Xem thêm {#see-also}

- [CHANGELOG.md](../../../CHANGELOG.md).
- [PORTING.md](../../../PORTING.md): mọi điểm khác biệt có chủ đích so với bản PHP.
