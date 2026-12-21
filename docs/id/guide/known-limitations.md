# Batasan yang diketahui {#known-limitations}

[Semua dokumentasi](README.md)

Hal-hal yang tidak dilakukan oleh Shieldon for Go, atau yang dilakukannya dengan kompromi yang perlu Anda ketahui sebelum mengandalkannya.

- **Pemblokiran berlaku per alamat, penghitungan per jaringan.** Pemblokiran sementara dan eskalasi berlaku per alamat IP, sedangkan filter menghitung klien IPv6 per `/64` (`IPv6Prefix` dalam konfigurasi masing-masing filter). Klien yang berganti-ganti alamat di dalam `/64`-nya akan langsung memicu filter lagi karena hitungannya dibagikan, tetapi setiap alamat baru mendapat pemblokirannya sendiri. Memblokir berdasarkan jaringan juga akan memblokir semua pihak yang berbagi jaringan tersebut, dan pemblokiran permanen pada sebuah `/64` terlalu kasar untuk dijadikan bawaan.
- **Firewall gagal tertutup (fail closed).** Jika suatu penyimpanan sedang mati, permintaan yang melewati middleware akan mendapat 503 alih-alih diloloskan tanpa diperiksa, kecuali Anda menyetel `FailOpen` (lihat [Middleware](middleware.md#when-the-firewall-cannot-decide)).
- **Pencarian DNS menahan permintaan.** Aturan crawler tepercaya dan aturan reverse DNS menunggu resolver untuk setiap alamat baru. Aturan crawler tepercaya membatasi pencariannya per klien dan secara keseluruhan; aturan reverse DNS tidak. Bungkus resolver dengan `dns.CachedResolver`, buat batas waktunya singkat (misalnya `options timeout:1 attempts:1` di `/etc/resolv.conf`, atau gunakan resolver caching lokal), dan beri permintaan tenggat waktu: context yang sudah selesai akan menghentikan pencarian.
- **Cache menghitung secara longgar.** `cachestore.NewCounterStore` tidak memiliki penambahan atomik, sehingga dua server yang menghitung secara bersamaan sesekali dapat kehilangan satu hitungan; penyimpanan penghitung SQL selalu tepat.
- **Upsert MySQL menggunakan `VALUES(column)`**, yang sudah usang (deprecated) sejak MySQL 8.0.20 tetapi masih didukung, sehingga MariaDB dan MySQL 5.7 tetap berfungsi.
- **Komponen** tidak dapat membaca query string atau body permintaan (sebuah `Visitor` tidak menyimpan keduanya); tulis [tahap buatan Anda sendiri](extending.md#your-own-stage) untuk keperluan tersebut.
- **Tidak ada panel admin, REST API, maupun server MCP.** Semuanya merupakan bagian dari integrasi Laravel pada proyek PHP. Aksi dan pengaturan yang dipanggilnya sudah di-port ([Konfigurasi](configuration.md#actions)), jadi bangun sendiri halaman yang Anda perlukan di atasnya, atau jalankan panel PHP pada tabel yang sama.
- **Tidak ada log fail2ban.** Proyek PHP dapat menulis pemblokiran permanen ke log yang dibaca fail2ban; port ini tidak. Gunakan [edge firewall](edge-firewalls.md), atau tulis log semacam itu dari listener `events.IPBanned` dan `events.BanEscalated`.
- **Shieldon tidak pernah mengubah firewall milik server.** nftables dan iptables sengaja dibiarkan apa adanya: aplikasi tidak seharusnya berjalan sebagai root.

## Lihat juga {#see-also}

- [CHANGELOG.md](../../../CHANGELOG.md).
- [PORTING.md](../../../PORTING.md): setiap perbedaan yang disengaja dari versi PHP.
