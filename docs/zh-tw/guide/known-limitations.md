# 已知限制 {#known-limitations}

[所有文件](README.md)

本頁列出 Shieldon for Go 不支援的功能，以及雖有支援但伴隨取捨的部分；在依賴這些功能之前，請先了解這些限制。

- **封鎖以位址為單位，計數以網段為單位**。暫時封鎖與升級封鎖皆以單一 IP 位址為單位，而過濾器則以 `/64` 網段為單位計算 IPv6 用戶端（即各過濾器設定中的 `IPv6Prefix`）。由於計數是共用的，在自身 `/64` 網段內輪換位址的用戶端會立即再次觸發過濾器，但每個新位址都會各自被封鎖。若改以網段為封鎖單位，共用該網段的所有人都會一併遭到封鎖；而對整個 `/64` 網段施以永久封鎖過於粗暴，不適合當作預設行為。
- **防火牆採失效封閉（fail-closed）**。若儲存區無法使用，經過中介軟體的請求會收到 503，而不會在未經檢查的情況下直接放行；除非您設定了 `FailOpen`（請參閱[中介軟體](middleware.md#when-the-firewall-cannot-decide)）。
- **DNS 查詢會讓請求等待**。受信任爬蟲規則與反向 DNS 規則遇到新位址時，會等待解析器回應。受信任爬蟲規則會限制每個用戶端及整體的查詢次數，反向 DNS 規則則沒有這項限制。請將解析器包覆在 `dns.CachedResolver` 中，並縮短其逾時時間（例如在 `/etc/resolv.conf` 中設定 `options timeout:1 attempts:1`，或使用本機快取解析器），同時為請求設定期限：context 一旦結束，查詢就會隨之中止。
- **快取的計數不夠精確**。`cachestore.NewCounterStore` 不支援原子性遞增，因此兩台伺服器同時計數時，偶爾可能遺漏計數；SQL 計數器儲存區則能精確計數。
- **MySQL 的 upsert 使用 `VALUES(column)`**，此語法自 MySQL 8.0.20 起已被標示為棄用，但仍受支援，因此 MariaDB 與 MySQL 5.7 依然能正常運作。
- **元件**無法讀取查詢字串或請求主體（`Visitor` 不包含這兩者）；若需判斷這些內容，請撰寫[自訂階段](extending.md#your-own-stage)。
- **沒有管理面板、REST API 或 MCP 伺服器**。這些功能屬於 PHP 專案的 Laravel 整合。它們所呼叫的動作與設定皆已移植（請參閱[設定](configuration.md#actions)），因此您可以在此基礎上自行建置所需的頁面，或讓 PHP 版管理面板直接使用相同的資料表。
- **沒有 fail2ban 日誌**。PHP 專案可將永久封鎖寫入供 fail2ban 讀取的日誌，Go 移植版則未提供此功能。請改用[邊緣防火牆](edge-firewalls.md)，或在 `events.IPBanned` 與 `events.BanEscalated` 的監聽器中自行寫入這類日誌。
- **Shieldon 絕不會修改伺服器本身的防火牆**。依設計，Shieldon 不會更動 nftables 與 iptables：應用程式不應以 root 身分執行。

## 延伸閱讀 {#see-also}

- [CHANGELOG.md](../../../CHANGELOG.md)。
- [PORTING.md](../../../PORTING.md)：與 PHP 版本之間所有刻意設計的差異。
