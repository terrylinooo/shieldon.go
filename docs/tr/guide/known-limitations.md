# Bilinen sınırlamalar {#known-limitations}

[Tüm dokümantasyon](README.md)

Shieldon for Go'nun yapmadıkları ya da ona güvenmeden önce bilmeniz gereken bir ödünleşimle yaptıkları.

- **Yasaklamalar adres başına, sayımlar ağ başına yapılır.** Geçici yasaklamalar ve yükseltme IP adresi başına uygulanırken filtreler IPv6 istemcilerini `/64` başına sayar (her filtrenin yapılandırmasındaki `IPv6Prefix`). Kendi `/64` ağı içinde adres değiştiren bir istemci, sayım paylaşıldığı için filtreleri hemen yeniden tetikler, ancak her yeni adres kendi yasaklamasını alır. Yasaklamaları ağa göre tutmak o ağı paylaşan herkesi de yasaklardı; bir `/64` üzerine kalıcı yasaklama ise varsayılan olamayacak kadar kaba bir araçtır.
- **Güvenlik duvarı kapalı kalır (fail-closed).** Bir depo erişilemez durumdaysa, `FailOpen` ayarlanmadıkça middleware (ara yazılım) üzerinden geçen istekler denetlenmeden geçmek yerine 503 yanıtı alır (bkz. [Middleware](middleware.md#when-the-firewall-cannot-decide)).
- **DNS sorguları isteği bekletir.** Güvenilir tarayıcı ve ters DNS kuralları, yeni bir adreste çözümleyiciyi bekler. Güvenilir tarayıcı kuralı sorgularını istemci başına ve toplamda sınırlar; ters DNS kuralı sınırlamaz. Çözümleyiciyi bir `dns.CachedResolver` ile sarmalayın, zaman aşımını kısa tutun (örneğin `/etc/resolv.conf` içinde `options timeout:1 attempts:1` ya da yerel bir önbellekli çözümleyici) ve isteklere bir son süre verin: sona ermiş bir bağlam (context) sorguyu durdurur.
- **Önbellek gevşek sayar.** `cachestore.NewCounterStore` atomik artırma sunmaz, bu nedenle aynı anda sayan iki sunucu ara sıra bir sayımı kaybedebilir; SQL sayaç deposu ise kesindir.
- **MySQL upsert işlemi `VALUES(column)` kullanır**; bu, MySQL 8.0.20'den beri kullanımdan kaldırılmış olsa da hâlâ desteklenmektedir ve böylece MariaDB ile MySQL 5.7 çalışmaya devam eder.
- **Bileşenler** sorgu dizesini veya gövdeyi okuyamaz (bir `Visitor` ikisini de tutmaz); bunlar için [kendi aşamanızı](extending.md#your-own-stage) yazın.
- **Yönetim paneli, REST API veya MCP sunucusu yoktur.** Bunlar PHP projesinin Laravel entegrasyonunun parçasıdır. Çağırdıkları eylemler ve ayarlar Go sürümüne aktarılmıştır ([Yapılandırma](configuration.md#actions)); dolayısıyla ihtiyaç duyduğunuz sayfaları bunların üzerine kurun ya da PHP panelini aynı tablolar üzerinde çalıştırın.
- **fail2ban günlüğü yoktur.** PHP projesi kalıcı yasaklamaları fail2ban'ın okuduğu bir günlüğe yazabilir; bu sürüm yazmaz. [Uç güvenlik duvarlarını](edge-firewalls.md) kullanın ya da böyle bir günlüğü `events.IPBanned` ve `events.BanEscalated` olaylarının bir dinleyicisinden yazın.
- **Shieldon sunucunun kendi güvenlik duvarını asla değiştirmez.** nftables ve iptables bilinçli olarak kendi haline bırakılır: bir uygulama root olarak çalışmamalıdır.

## Ayrıca bkz. {#see-also}

- [CHANGELOG.md](../../../CHANGELOG.md).
- [PORTING.md](../../../PORTING.md): PHP'den bilinçli olarak yapılan her farklılık.
