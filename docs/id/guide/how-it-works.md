# Cara kerja {#how-it-works}

[Semua dokumentasi](README.md)

Halaman ini menjelaskan apa yang dilakukan Shieldon terhadap sebuah permintaan: istilah yang digunakan, lapisan-lapisannya, alur inspeksi yang dilalui setiap permintaan, putusan yang dapat dihasilkan, aturan dan filter yang menghasilkan putusan tersebut, serta pemblokiran yang menyusul.

## Istilah {#terms}

| Istilah | Arti |
|---|---|
| Tahap (*Stage*) | Satu langkah dalam alur inspeksi: berupa aturan atau filter (`inspection.Stage`). |
| Aturan (*Rule*) | Tahap yang memutuskan berdasarkan ciri permintaan (alamat, user agent, header, jalur). Paket `inspection/checks`. |
| Filter | Tahap yang memutuskan berdasarkan perilaku klien dari waktu ke waktu (jumlah permintaannya). Paket `inspection/filters`. |
| Putusan (*Verdict*) | Keputusan yang dihasilkan suatu tahap: izinkan, tolak, tantangan, atau antre (`inspection.Verdict`). |
| Diblokir (*Blocked*) | Permintaan yang mendapat putusan apa pun selain izinkan. |
| Crawler tepercaya (*Trusted crawler*) | Crawler mesin pencari (Google, Bing, dan lainnya) yang diverifikasi melalui DNS. |
| Pemblokiran sementara (*Temporary ban*) | Pemblokiran yang dimulai ketika suatu tahap (biasanya filter) memberikan tantangan kepada pengunjung; berakhir setelah jangka waktu tertentu, atau ketika pengunjung menyelesaikan CAPTCHA. |
| Pemblokiran permanen (*Permanent ban*) | Pemblokiran yang tidak pernah berakhir sendiri dan tidak dapat diangkat oleh CAPTCHA: pemblokiran hasil eskalasi, pemblokiran manual tanpa kedaluwarsa, atau pemblokiran yang diminta oleh suatu tahap tanpa kedaluwarsa. Pemblokiran ini, beserta pemblokiran manual dengan kedaluwarsa, didorong ke [firewall edge](edge-firewalls.md). |
| Pemblokiran manual (*Manual ban*) | Pemblokiran yang dibuat dengan `actions.BanIP`, dengan atau tanpa kedaluwarsa. CAPTCHA tidak dapat mengangkatnya. |
| Pemblokiran permintaan tahap (*Stage-requested ban*) | Pemblokiran yang diminta oleh suatu tahap saat menolak permintaan, seperti honeypot: secara bawaan selama satu hari, atau tanpa kedaluwarsa. |

## Lapisan pertahanan {#the-layers}

![Lapisan Shieldon: permintaan melewati daftar blokir edge (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) yang menjatuhkan klien terblokir, lalu middleware firewall aplikasi Go Anda dan alur inspeksi yang mengembalikan izinkan, tolak 403, tantangan CAPTCHA, atau antre 503; pemblokiran yang kedaluwarsa tetap di aplikasi sedangkan pemblokiran permanen (melalui eskalasi, mati secara bawaan) dan pemblokiran manual didorong ke edge.](../../images/layers.svg)

Shieldon berjalan di dalam aplikasi Anda, di depan handler Anda. Klien yang mencurigakan mendapat CAPTCHA dan pemblokiran sementara; klien yang terus membandel dapat diblokir selamanya, dan pemblokiran permanen dapat didorong ke [firewall edge](edge-firewalls.md) Anda, sehingga klien tersebut sudah dijatuhkan sebelum mencapai server Anda.

## Alur inspeksi {#the-inspection-pipeline}

![Cara permintaan bergerak melalui alur inspeksi: tahap-tahap berjalan berurutan, aturan IP dan aturan tersimpan terlebih dahulu, lalu crawler tepercaya, honeypot, probe pemindai, dan aturan lainnya, kemudian filter; tahap pertama yang mengembalikan putusan menjadi penentu; izinkan meloloskan permintaan ke aplikasi, tolak menjawab 403, tantangan menampilkan CAPTCHA dan memulai pemblokiran sementara, antre menjawab 503; permintaan yang tidak diputuskan tahap mana pun akan diizinkan.](../../images/pipeline.svg)

Setiap permintaan menjadi sebuah `inspection.Visitor` (alamat, user agent, header, sesi, metode, jalur) yang dibangun oleh `httpx.VisitorFactory`. `shieldon.Firewall` menjalankannya melalui `inspection.InspectionPipeline`: tahap-tahap yang Anda bangun, sesuai urutan yang Anda berikan. Tahap pertama yang mengembalikan putusan menjadi penentu; pengunjung yang melewati semua tahap akan diizinkan (`Verdict.Undecided()` melaporkan kasus tersebut).

Urutan yang disertakan oleh proyek PHP, yang merupakan titik awal yang baik:

| Tahap | Konstruktor | Dasar keputusannya |
|---|---|---|
| Aturan IP | `checks.NewIPRule` | Daftar izin dan daftar tolak IP (alamat dan rentang CIDR). |
| Daftar aturan | `checks.NewRuleListRule` | Izin dan pemblokiran yang tersimpan di penyimpanan aturan. |
| Crawler tepercaya | `checks.NewTrustedBotRule` | Mesin pencari, diverifikasi dengan reverse dan forward DNS. |
| Honeypot | `checks.NewHoneypotRule` | Permintaan ke [URL umpan](honeypot.md). |
| Probe pemindai | `checks.NewProbeRule` | Jalur yang dicoba oleh [pemindai kerentanan](scanner-probes.md). |
| User agent | `checks.NewUserAgentRule` | Potongan user agent yang ditolak. |
| Header | `checks.NewHeaderRule` | Nilai header yang ditolak, header yang wajib dimiliki permintaan. |
| Reverse DNS | `checks.NewRDNSRule` | Nama reverse DNS klien. Mati dalam bawaan PHP. |
| Frekuensi | `filters.NewFrequencyFilter` | Permintaan per detik, menit, jam, dan hari. |
| Cookie | `filters.NewCookieFilter` | Apakah klien menjalankan skrip yang menyetel cookie. |
| Referer | `filters.NewRefererFilter` | Permintaan tanpa `Referer`. |
| Sesi per klien | `filters.NewMultiSessionFilter` | Jumlah sesi berbeda per klien. |
| Pengunjung online | `filters.NewSessionLimitFilter` | Pengunjung yang online secara bersamaan. |

Pertahankan aturan sebelum filter: IP yang diizinkan atau crawler tepercaya akan melewati setiap tahap setelah aturannya. Tahap yang tidak Anda bangun tidak memakan biaya apa pun. `pipeline.Judge` memeriksa sebuah susunan dan memperingatkan kesalahan yang sama dengan yang diperingatkan oleh panel PHP (misalnya tahap yang memblokir diletakkan di atas tahap yang mengizinkan); lihat [Komponen aturan](rule-components.md).

## Putusan {#verdicts}

| Putusan | Konstruktor | Apa yang diterima pengunjung dari [middleware](middleware.md) |
|---|---|---|
| allow (izinkan) | `inspection.Allow` | Handler Anda. |
| deny (tolak) | `inspection.Deny` | Halaman 403. |
| challenge (tantangan) | `inspection.Challenge` | Halaman 403 berisi [CAPTCHA](captcha.md). Menyelesaikannya akan mengangkat pemblokiran sementara pengunjung, mengatur ulang penghitungnya, dan mengembalikannya ke halaman yang diminta. |
| queue (antre) | `inspection.Queue` | Halaman 503 yang menyatakan situs sedang sibuk (batas online). |

`Verdict.VisibleContext()` berisi apa yang boleh dilihat pengunjung (`retry_after`, `position` antrean); `Context()` dan `Detail()` dapat menggambarkan aturan Anda dan hanya untuk log Anda. Uji putusan dengan `IsAllowed()`, bukan dengan membandingkannya dengan nilai buatan Anda sendiri: permintaan yang tidak diputuskan oleh tahap mana pun adalah izin dengan alasan kosong.

## Aturan {#rules}

- **Aturan IP**: alamat IPv4 dan IPv6 serta rentang CIDR. Daftar izin selalu menang; `denyAll` menolak semua pihak yang tidak diizinkan.
- **Daftar aturan**: izin dan pemblokiran di penyimpanan aturan (izin dan pemblokiran manual, pemblokiran sementara, pemblokiran yang diminta oleh tahap).
- **Crawler tepercaya**: Google, Bing, Yahoo, Yandex, Facebook, dan Twitter (`checks.DefaultTrustedBots()`), serta crawler apa pun yang Anda tambahkan, diverifikasi dengan reverse dan forward DNS. Crawler tepercaya diizinkan; peniru yang memakai user agent-nya akan ditolak. Setiap hasil diingat per alamat, dan alamat baru diverifikasi dalam batas kuota pencarian (*lookup budget*) per klien dan secara keseluruhan, sehingga banjir crawler palsu tidak dapat menahan setiap permintaan pada pencarian DNS. Berikan `dns.CachedResolver` di atas `dns.SystemResolver`.
- **Honeypot**: memblokir klien yang meminta URL umpan; lihat [Honeypot](honeypot.md).
- **Probe pemindai**: menolak jalur yang dicoba pemindai, seperti `/.env` atau `/wp-login.php`, dan memblokir klien yang terus mencoba; lihat [Probe pemindai](scanner-probes.md).
- **User agent**: potongan user agent yang ditolak (misalnya crawler SEO dan pengarsip), serta opsi menolak user agent kosong.
- **Header**: nilai header yang ditolak, dan header yang dikirim setiap browser yang wajib dimiliki oleh permintaan.
- **Reverse DNS**: menolak nama host di bawah domain yang Anda daftarkan, serta opsi menolak klien tanpa nama host atau yang nama host-nya tidak meresolvasi kembali. Aturan ini melakukan pencarian DNS untuk setiap alamat baru tanpa kuota pencarian, jadi gunakan hanya di balik sesuatu yang membatasinya, seperti CDN atau batas laju (rate limit) pada proxy.

## Filter {#filters}

Filter menghitung apa yang dilakukan setiap klien, dan memberikan tantangan kepada klien yang melampaui batas:

- **Frekuensi**: permintaan per detik, menit, jam, dan hari. Setiap batas berupa `*int` di `filters.FrequencyConfig`; nil mematikannya, dan `DefaultFrequencyConfig()` tidak menyetel satu pun, jadi setel batas yang Anda inginkan. Bawaan proyek PHP adalah 5, 60, 1.000, dan 5.000.
- **Cookie**: cookie yang disetel oleh JavaScript. Cetak `CookieFilter.Script(nonce)` di `<head>` halaman Anda; klien yang tidak pernah menjalankannya akan diberi tantangan. Lihat [Cookie JavaScript](javascript-cookie.md).
- **Referer**: permintaan tanpa `Referer`.
- **Sesi per klien**: jumlah sesi berbeda per klien (opsi `SessionID` pada middleware).
- **Pengunjung online**: pengunjung yang online secara bersamaan. Alih-alih tantangan, pengunjung yang melampaui batas akan diantrekan (503). Pengunjung dihitung berdasarkan sesi, sehingga bot yang membuang cookie sesinya akan mengambil kursi baru di setiap permintaan: pertahankan filter frekuensi di depannya.

Satu klien adalah satu alamat IPv4 atau satu jaringan IPv6 (`/64` secara bawaan, `IPv6Prefix` dalam konfigurasi setiap filter). Hitungannya disimpan di penyimpanan penghitung, yang harus dibagikan oleh semua server ([Penyimpanan](storage.md)).

## Pemblokiran {#bans}

- **Pemblokiran sementara** (`rules.NewTemporaryBans`, diberikan melalui `shieldon.WithTemporaryBans`). Pengunjung yang diberi tantangan oleh suatu tahap diblokir selama jumlah detik yang Anda tentukan (satu jam dalam bawaan PHP) dan melihat CAPTCHA pada setiap permintaan sampai mereka menyelesaikannya atau masa blokirnya habis. Tanpa fitur ini, tantangan hanya berlangsung selama jendela waktu filter yang terpicu.
- **Eskalasi** (mati secara bawaan, seperti di PHP). Berikan `rules.DefaultEscalation()` (atau `rules.NewEscalation`) ke `checks.NewRuleListRule`: pengunjung terblokir yang terus mengirim permintaan secara beruntun dalam waktu singkat (10 permintaan, masing-masing paling lama 5 detik setelah permintaan sebelumnya; jeda 1.800 detik mengulang hitungan dari awal) akan diblokir selamanya. Fitur ini memakan satu penulisan per permintaan dari pengunjung yang terblokir. Aktifkan dengan hati-hati: pengguna asli juga bisa memicunya (seseorang yang memuat ulang halaman tantangan, aplikasi single-page yang mengirim beberapa permintaan per tampilan, banyak pengguna di balik satu alamat).
- **Pemblokiran manual** dibuat dengan `actions.BanIP`; CAPTCHA tidak dapat mengangkatnya. `actions.UnbanIP` mengangkat pemblokiran, `actions.AllowIP` mengizinkan sebuah alamat.
- **Pemblokiran yang diminta oleh tahap.** [Honeypot](honeypot.md) dan [probe pemindai](scanner-probes.md) memblokir klien secara langsung; tahap buatan Anda sendiri juga dapat melakukannya, dengan mengembalikan `inspection.Deny(reason, detail, ctx, inspection.BanFor(3600))` (atau `inspection.BanForGood()`). Pemblokiran ini disimpan oleh `rules.RequestedBans` yang Anda berikan melalui `shieldon.WithRequestedBans`.

Pemblokiran dibaca oleh tahap daftar aturan. Tanpanya, pemblokiran sementara tetap tersimpan tetapi tidak ada yang menindaklanjutinya. Pemblokiran permanen dapat didorong ke [firewall edge](edge-firewalls.md).

## Event {#events}

Firewall dan aksi-aksi mengirimkan event (paket `events`): `VisitorBlocked`, `IPBanned`, `BanEscalated`, `CaptchaPassed`, `IPUnbanned`, `IPAllowed`, `AllowRevoked`, `CountersReset`, `ExpiredPruned`, `SettingsUpdated`, dan `EdgeSynced`. Berikan `dispatch.EventDispatcher` melalui `shieldon.WithEvents`, lalu dengarkan dengan `dispatch.On`:

```go
logBlocked := dispatch.On(func(ctx context.Context, e *events.VisitorBlocked) error {
	slog.InfoContext(ctx, "blocked", "ip", e.Visitor.IP(), "reason", e.Verdict.Reason())
	return nil
})
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatch.New(logBlocked)))
```

Untuk menyimpan log permintaan yang diblokir seperti yang dilakukan panel PHP, tulis permintaan tersebut dengan `logs.Repository` (versi SQL-nya adalah `sqlstore.NewLogRepository`) dari listener semacam itu.

## Lihat juga {#see-also}

- [Middleware](middleware.md) dan [Framework](frameworks.md).
- [Konfigurasi](configuration.md): pengaturan runtime dan aksi.
