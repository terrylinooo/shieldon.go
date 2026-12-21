# Dokumentasi Shieldon for Go {#shieldon-for-go-documentation}

Panduan untuk memasang, mengonfigurasi, dan menjalankan Shieldon for Go, sebuah firewall aplikasi web (WAF) untuk aplikasi Go: middleware `net/http` tanpa ketergantungan di luar pustaka standar. Mulailah dengan [Instalasi](installation.md) dan [Cara kerja](how-it-works.md); sisanya dapat dibaca dalam urutan apa pun. Halaman depan proyek ini adalah [README](../../../readmes/README.id.md), dan referensi API tersedia di [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

Modul ini adalah port Go dari Core proyek PHP, yaitu bagian Shieldon 3.x yang tidak bergantung pada framework tertentu. Panel admin, REST API, server MCP, dan perintah Artisan milik proyek PHP merupakan bagian dari integrasi Laravel-nya dan tidak di-port; aksi dan pengaturan yang dipanggil oleh fitur-fitur tersebut di-port.

## Memulai {#getting-started}

| Dokumen | Isi |
|---|---|
| [Instalasi](installation.md) | Persyaratan, modul, tabel, membungkus router Anda, alamat klien di balik CDN atau load balancer, pembersihan terjadwal, pembaruan. |
| [Cara kerja](how-it-works.md) | Istilah, alur inspeksi, putusan, aturan, filter, pemblokiran, dan event. |
| [Konfigurasi](configuration.md) | Opsi dan nilai bawaan setiap tahap, pengaturan runtime, aksi, serta halaman beserta terjemahannya. |
| [Middleware](middleware.md) | Opsinya, sesi, halaman, gagal tertutup (fail closed) atau gagal terbuka (fail open), peringatan setelah respons. |
| [Framework](frameworks.md) | `net/http`, Chi, Gorilla, Echo, Gin, dan Fiber. |

## Perlindungan {#protection}

| Dokumen | Isi |
|---|---|
| [Komponen aturan](rule-components.md) | Mengurutkan serta mengaktifkan/menonaktifkan tahap saat runtime, pemeriksaan urutan, komponen yang dibuat tanpa kode, mencoba sebuah permintaan. |
| [Honeypot](honeypot.md) | URL umpan yang disembunyikan di JavaScript Anda dan memblokir siapa pun yang memintanya. |
| [Probe pemindai](scanner-probes.md) | Menolak jalur yang dicoba pemindai kerentanan, dan memblokir klien yang terus mencoba. |
| [Blokir permintaan yang dibuat untuk situs lain](cross-site-bans.md) | Mengapa permintaan yang dibuat browser untuk situs lain tidak diblokir secara bawaan, dan pengaturan yang membuatnya diblokir. |
| [Cookie JavaScript](javascript-cookie.md) | Memberikan tantangan kepada klien yang tidak menjalankan JavaScript, dan menjaga klien AJAX dan API tetap berfungsi. |
| [Driver CAPTCHA](captcha.md) | Gambar, proof of work, teka-teki geser, reCAPTCHA, dan Turnstile: apa yang dibuktikan masing-masing dan berapa biayanya. |

## Operasional {#operations}

| Dokumen | Isi |
|---|---|
| [Peringatan](alerts.md) | Peringatan pemblokiran ke Slack, Discord, dan Telegram, perlindungan banjir notifikasi, pengiriman setelah respons. |
| [Firewall edge](edge-firewalls.md) | Mendorong pemblokiran permanen ke Cloudflare, AWS WAF, Google Cloud Armor, atau Azure WAF, dan membaca alamat klien di balik edge. |
| [Penyimpanan](storage.md) | Penyimpanan SQL, cache, dan di memori, serta pembersihan terjadwal. |
| [Berjalan di beberapa server](several-servers.md) | State apa yang disimpan di mana, dan apa yang harus dibagikan oleh setiap server. |
| [Batasan yang diketahui](known-limitations.md) | Kompromi yang perlu Anda ketahui. |

## Di luar middleware {#beyond-the-middleware}

| Dokumen | Isi |
|---|---|
| [Memperluas Shieldon](extending.md) | Tahap, driver CAPTCHA, pengaturan, dan penyimpanan buatan Anda sendiri. |
| [Tanpa middleware](without-middleware.md) | Menindaklanjuti putusan sendiri, di dalam handler buatan Anda, dengan peringatan, sinkronisasi edge, dan pembersihan yang disambungkan secara manual. |

## Port ini {#the-port}

[PORTING.md](../../../PORTING.md) memetakan setiap berkas Core proyek PHP ke padanannya di Go dan mencantumkan setiap perbedaan yang disengaja dari PHP; [CHANGELOG.md](../../../CHANGELOG.md) mencantumkan perubahan pada setiap rilis. Dokumentasi proyek PHP itu sendiri, untuk integrasi Laravel beserta panel admin-nya, tersedia di <https://terrylinooo.github.io/shieldon/3.x/>.
