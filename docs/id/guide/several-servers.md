# Menjalankan di beberapa server {#running-on-several-servers}

[Semua dokumentasi](README.md)

Shieldon bekerja sama baiknya dalam satu proses maupun di beberapa server aplikasi, VM, atau container di balik load balancer, asalkan semuanya berbagi state yang dijelaskan di bawah ini. Halaman ini menjelaskan di mana setiap state disimpan, apa yang harus dibagikan, apa yang rusak jika tidak dibagikan, serta cara menjalankan tugas terjadwal dan memercayai proxy di banyak server.

Satu proses tidak memerlukan semua ini, karena penyimpanan di memori sudah cukup di sana ([Penyimpanan](storage.md#in-memory)).

## Singkatnya {#in-short}

Di balik load balancer, setiap server harus berbagi penyimpanan aturan, penyimpanan penghitung, secret CAPTCHA, dan berkas perangkap. Jika tidak, setiap server menghitung sendiri-sendiri, sehingga klien yang menyebar permintaannya ke beberapa server dapat lolos dari batas. Jalankan tugas terjadwal (pembersihan, sinkronisasi edge, ringkasan peringatan) di satu server saja.

Middleware tidak menjalankan goroutine apa pun dan tidak menyimpan state sendiri, sedangkan tahap-tahap menyimpan state-nya di penyimpanan yang Anda berikan, jadi tidak ada hal lain yang perlu dibagikan.

## Di mana setiap state disimpan {#what-state-lives-where}

| State | Lokasi | Dibagikan melalui |
|---|---|---|
| Aturan (pemblokiran, izin, pemblokiran sementara beserta percobaan eskalasinya) | penyimpanan aturan, `sqlstore.NewRuleRepository` (`<prefix>rules`) | basis data |
| Log | penyimpanan log, `sqlstore.NewLogRepository` (`<prefix>logs`), jika Anda menulisnya | basis data |
| Pengaturan runtime, urutan tahap, dan sakelar aktif/nonaktifnya | penyimpanan pengaturan, `sqlstore.NewSettingsRepository` (`<prefix>settings`) | basis data; setiap server harus membangun ulang tahap-tahapnya ketika pengaturan berubah |
| State sinkronisasi edge (eksekusi terakhir, entri yang tersimpan) | `sqlstore.NewEdgeStateRepository` (`<prefix>edge_syncs`, `<prefix>edge_entries`) | basis data |
| Penghitung filter (frekuensi, cookie, referer, sesi), probe yang dihitung sebelum pemblokiran, pengunjung online, token CAPTCHA yang sudah dipakai, batas meleset teka-teki geser, kuota pencarian crawler tepercaya, perlindungan banjir notifikasi | penyimpanan penghitung (`contracts.CounterStore`): `sqlstore.NewCounterStore` atau `cachestore.NewCounterStore` | basis data, atau cache bersama |
| Jawaban DNS untuk aturan crawler tepercaya dan rDNS | `dns.CachedResolver` di atas `contracts.Cache` apa pun | tidak perlu: cache per server hanya melakukan pencarian ulang |
| ID sesi (filter sesi menghitung berdasarkan ID ini) | cookie sesi Anda; hitungannya ada di penyimpanan penghitung | ID sesi yang dibaca dengan cara yang sama oleh setiap server |
| Token CAPTCHA | formulir pengunjung, ditandatangani dengan secret milik driver | secret yang sama di setiap server |
| Salinan latar teka-teki geser yang telah diskalakan | di dalam proses, dan di `SliderOptions.CacheDirectory` pada disk masing-masing server | tidak perlu: setiap server mendekode gambar satu kali |
| Berkas perangkap honeypot | berkas yang dibaca `honeypot.NewTrapFile`, di-deploy bersama aplikasi | proses deploy: setiap server mendapatkan berkas yang sama |

CAPTCHA gambar, proof of work, dan teka-teki geser tidak menyimpan apa pun di sesi: tokennya ditandatangani untuk IP pengunjung dan ditandai sebagai sudah dipakai di penyimpanan penghitung, sehingga token yang diterbitkan oleh satu server hanya diterima oleh server lain jika setiap server memiliki secret yang sama dan penyimpanan penghitung yang sama. reCAPTCHA dan Turnstile diverifikasi melalui penyedianya.

## Apa yang harus dibagikan {#what-must-be-shared}

- **Satu basis data** untuk aturan, pengaturan, dan state edge. Jalankan `sqlstore.NewSchema(db).Create(ctx)` sekali untuk setiap rilis, dari langkah deploy, bukan dari setiap server saat dijalankan.
- **Satu penyimpanan penghitung.** `sqlstore.NewCounterStore` pada basis data bersama bersifat akurat; `cachestore.NewCounterStore` di atas Redis atau Memcached bersama (melalui adapter `contracts.Cache` kecil) lebih cepat, tetapi cache tidak memiliki operasi increment atomik, sehingga dua server yang menghitung bersamaan sesekali dapat kehilangan satu hitungan. `storage/filecache` hanya dapat dibagikan oleh proses-proses dalam satu mesin.
- **Secret CAPTCHA yang sama** di setiap server (`captcha.NewImageCaptcha(secret, ...)` dan driver self-hosted lainnya), disimpan di luar kode Anda.
- **Kunci `SecretBox` yang sama** (`settings.NewAESGCMBox`) jika kredensial edge disimpan di tabel pengaturan.

## Apa yang rusak jika tidak dibagikan {#what-breaks-when-it-is-not}

- **Penghitung per server** (`storage.NewInMemoryCounterStore`, atau cache per server). Setiap server menghitung sendiri-sendiri. Penyerang yang menyebar permintaan ke N server dapat mengirim N kali batas sebelum filter terpicu; token CAPTCHA yang sudah dipakai di satu server akan diterima lagi di server lain, dan setiap server menghabiskan kuota pencarian crawler tepercayanya sendiri.
- **Aturan per server** (`storage.NewInMemoryRuleRepository`). Pemblokiran yang dibuat di satu server hanya berlaku di server tersebut, dan CAPTCHA yang diselesaikan hanya mengangkat pemblokiran di satu server.
- **Secret CAPTCHA yang berbeda di setiap server.** Token yang ditandatangani di satu server akan ditolak di server lain, sehingga pengunjung yang jawabannya sampai ke server lain akan gagal menyelesaikan tantangan.
- **Pengaturan diubah tanpa pembangunan ulang.** Firewall tidak menyimpan pengaturan: server yang tidak membangun ulang tahap-tahapnya ketika pengaturan berubah akan tetap memakai tahap lama. Dengarkan `events.SettingsUpdated` di server yang melakukan perubahan, dan buat server lain memuat ulang berdasarkan timer atau pesan milik Anda sendiri.

## Penjadwalan {#scheduling}

Jalankan setiap tugas terjadwal di satu server, melalui cron, Kubernetes CronJob, atau mekanisme pemilihan leader milik Anda sendiri:

- Pembersihan (`actions.PruneExpired`, serta `Prune` milik penyimpanan penghitung SQL), misalnya setiap hari; lihat [Penyimpanan](storage.md#scheduled-clean-up).
- Sinkronisasi edge (`edge.Sync` atau `actions.SyncEdge`), misalnya setiap lima menit. Jalankan hanya satu sinkronisasi dalam satu waktu untuk setiap daftar; lihat [Firewall edge](edge-firewalls.md#running-the-sync).
- Ringkasan peringatan (`send.Flush(ctx)`), setidaknya sekali dalam setiap jendela perlindungan banjir notifikasi, dibangun dengan cara yang sama seperti saat permintaan membangunnya; lihat [Peringatan](alerts.md#the-throttle).

## Proxy tepercaya di balik load balancer dan edge {#trusted-proxies-behind-a-load-balancer-and-an-edge}

Di balik load balancer, setiap permintaan datang dari load balancer: percayai load balancer tersebut di `Options.Visitors` dengan `httpx.NewVisitorFactory` (alamat atau subnetnya), atau dengan `httpx.ForEdge` jika ada edge seperti Cloudflare di depannya juga, sehingga klien dibaca dari header edge dan load balancer dilewati. AWS Application Load Balancer tidak memiliki rentang alamat yang dipublikasikan: daftarkan subnetnya. Detailnya ada di halaman [Middleware](middleware.md#behind-a-cdn-or-a-load-balancer).

## Lihat juga {#see-also}

- [Penyimpanan](storage.md): berbagai penyimpanan beserta kontraknya.
- [Instalasi](installation.md#behind-a-cdn-or-a-load-balancer).
