# Middleware {#the-middleware}

[Semua dokumentasi](README.md)

Paket `github.com/terrylinooo/shieldon.go/middleware` menjalankan firewall di depan handler `net/http` apa pun. `middleware.New` mengembalikan `func(http.Handler) http.Handler`, yaitu bentuk yang diterima setiap router Go; lihat [Framework](frameworks.md). Halaman ini membahas apa yang dilakukan middleware terhadap setiap putusan, opsi-opsinya, alamat klien di balik proxy, sesi, halaman-halaman beserta tampilannya, serta apa yang terjadi ketika penyimpanan tidak tersedia.

- [Apa yang dilakukannya](#what-it-does)
- [Opsi](#options)
- [Di balik CDN atau load balancer](#behind-a-cdn-or-a-load-balancer)
- [Sesi](#sessions)
- [Halaman](#the-pages)
- [Ketika firewall tidak dapat memutuskan](#when-the-firewall-cannot-decide)
- [Peringatan setelah respons](#alerts-after-the-response)

## Apa yang dilakukannya {#what-it-does}

Bangun firewall sekali saja, saat aplikasi dimulai ([Instalasi](installation.md#protect-your-routes) menampilkan program lengkapnya), lalu bungkus handler Anda:

```go
shield, err := middleware.New(firewall, middleware.Options{
	Captcha:    image,
	Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
})
if err != nil {
	log.Fatal(err)
}
http.ListenAndServe(":8080", shield(mux))
```

Untuk setiap permintaan, middleware membangun `Visitor`, menjalankannya melalui firewall, lalu bertindak sesuai putusannya:

| Putusan | Respons |
|---|---|
| allow (izinkan) | Handler Anda melayani permintaan tersebut. |
| challenge (tantangan) | 403 dan halaman berisi formulir CAPTCHA. Formulir dikirim kembali ke URL yang sama; jawaban yang benar mengangkat pemblokiran sementara pengunjung, mengulang hitungannya dari awal, dan mengalihkannya (303) ke URL yang dimintanya. Jawaban yang salah menampilkan formulir lagi disertai pemberitahuan bahwa jawabannya salah. |
| deny (tolak) | 403 dan halaman blokir, disertai `Retry-After` jika blokirnya memiliki akhir. |
| queue (antre) | 503 dan halaman blokir ("situs sedang sibuk"). |

Tanpa CAPTCHA (`Options.Captcha` bernilai nil), pengunjung yang diberi tantangan akan menerima halaman blokir. Halaman-halaman ini dikirim dengan `Cache-Control: no-store` dan `X-Content-Type-Options: nosniff`.

`Retry-After` dikirim setiap kali konteks putusan yang terlihat memuat `retry_after` (`inspection.ContextRetryAfter`, bertipe integer apa pun): pemblokiran berjangka waktu menyertakannya, sehingga header ini juga ikut dikirim bersama halaman 403, dan memang disengaja: pemblokiran sementara memiliki akhir, dan header inilah yang sudah umum dibaca klien untuk "coba lagi nanti". Batas online bawaan (`filters.SessionLimitFilter`) mengantrekan pengunjung hanya dengan posisinya, sehingga respons 503-nya tidak memiliki `Retry-After`; tahap antrean buatan Anda sendiri dapat menambahkannya. Kode alasan internal (seperti `minutely_limit`) tidak pernah ditampilkan: kode tersebut akan memberi tahu scraper batas mana yang terkena.

## Opsi {#options}

Hanya firewall yang wajib diisi. `New` mengembalikan error yang membungkus `middleware.ErrInvalidOptions` ketika firewall bernilai nil, atau ketika CAPTCHA diberikan tanpa `Challenges`.

| Opsi | Bawaan | Fungsinya |
|---|---|---|
| `Visitors` | tanpa proxy tepercaya | Membangun pengunjung; lihat [di bawah](#behind-a-cdn-or-a-load-balancer). |
| `SessionID` | tanpa sesi | Mengembalikan id sesi permintaan, untuk filter sesi. |
| `Captcha` | tidak ada | CAPTCHA yang diselesaikan pengunjung yang diberi tantangan; lihat [Driver CAPTCHA](captcha.md). |
| `Challenges` | tidak ada | `middleware.ChallengeResolver` yang memeriksa jawaban: `actions.NewResolveChallenge(...)`, atau resolver Anda sendiri yang membungkusnya. Wajib jika `Captcha` diisi. |
| `FormOptions` | bahasa Inggris, tanpa nonce | Bahasa CAPTCHA, nonce CSP halaman, dan teks terjemahan, per permintaan. |
| `Render` | `middleware.DefaultRender` | Menulis halaman blokir dan halaman tantangan. |
| `Alerts` | tidak ada | `alerts.DeferredAlerts`: peringatan pemblokiran dari permintaan dikirim setelah handler Anda selesai dan respons di-flush. |
| `Skip` | tidak ada | Meloloskan permintaan tanpa diinspeksi jika fungsi ini mengembalikan true (pemeriksaan kesehatan, halaman admin Anda sendiri). |
| `FailOpen` | false | Meloloskan permintaan yang tidak dapat diinspeksi; lihat [di bawah](#when-the-firewall-cannot-decide). |
| `MaxFormBytes` | 64 KiB | Ukuran terbesar body jawaban yang dibaca. |
| `Logger` | `slog.Default()` | Menerima apa pun yang gagal: penyimpanan, CAPTCHA, halaman. |

Middleware ini tidak menjalankan goroutine apa pun dan tidak menyimpan state sendiri: hitungan, pemblokiran, dan token CAPTCHA yang sudah terpakai berada di penyimpanan yang Anda berikan kepada tahap-tahap, sehingga middleware aman digunakan secara konkuren dan bekerja dengan cara yang sama di beberapa server yang berbagi penyimpanan tersebut ([Penyimpanan](storage.md)).

## Di balik CDN atau load balancer {#behind-a-cdn-or-a-load-balancer}

Secara bawaan, klien adalah `r.RemoteAddr`. Di balik proxy, setiap permintaan datang dari proxy tersebut: setiap pemblokiran akan jatuh kepadanya, dan dengan demikian kepada semua orang. Beri tahu middleware proxy mana yang tepercaya:

```go
// Your own load balancers (addresses or CIDR ranges): the client is read
// from X-Forwarded-For, walking from the right past the trusted hops.
visitors, err := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})

// Behind an edge: its published ranges (shipped with the module) and your
// own proxies are trusted, and the client is read from the edge's header.
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})

shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

| Edge | Header yang dibaca |
|---|---|
| `TrustedEdgeCloudflare` | `CF-Connecting-IP` |
| `TrustedEdgeAWS` | `X-Forwarded-For` (rentang alamat CloudFront yang menghadap origin) |
| `TrustedEdgeGoogle` | `X-Forwarded-For`, tanpa alamat milik load balancer itu sendiri |
| `TrustedEdgeAzure` | `X-Azure-SocketIP` (tidak pernah `X-Azure-ClientIP`, yang dapat ditulis oleh klien) |

Header hanya dibaca jika koneksi berasal dari alamat tepercaya, sehingga klien yang mengakses server secara langsung tidak dapat menentukan alamatnya sendiri. Untuk memakai rentang edge yang lebih baru daripada yang disertakan, tulis rentang tersebut dengan `httpx.WriteEdgeRanges` dari tugas terjadwal, baca dengan `ranges := httpx.LoadEdgeRanges(edge, directory)`, lalu berikan `&ranges` sebagai argumen kedua `ForEdge`. [Firewall edge](edge-firewalls.md#the-real-client-ip-behind-an-edge) menjelaskan detailnya.

Jangan letakkan middleware "real IP" milik router (seperti `middleware.RealIP` milik Chi) di depan Shieldon: middleware semacam itu menulis ulang `r.RemoteAddr` berdasarkan header yang dapat dikirim oleh klien mana pun.

## Sesi {#sessions}

Filter sesi (`filters.MultiSessionFilter`, `filters.SessionLimitFilter`) menghitung berdasarkan id sesi. Berikan kepada middleware sebuah fungsi yang membacanya, dari pustaka sesi Anda atau dari cookie:

```go
SessionID: func(r *http.Request) string {
	if c, err := r.Cookie("session_id"); err == nil {
		return c.Value
	}
	return ""
},
```

Middleware sesi, jika ia yang menyetel cookie, harus berjalan sebelum middleware Shieldon. Permintaan tanpa sesi dihitung sebagai sesi baru setiap kali, jadi pertahankan filter frekuensi di depan filter sesi.

## Halaman {#the-pages}

`DefaultRender` menulis halaman sederhana berbahasa Inggris dengan `html/template`. Untuk tampilan dan bahasa situs Anda sendiri, berikan sebuah `RenderFunc`:

```go
var pages = template.Must(template.ParseFS(templates, "shieldon/*.html"))

Render: func(w io.Writer, page middleware.Page) error {
	if page.Challenge {
		return pages.ExecuteTemplate(w, "challenge.html", page)
	}
	return pages.ExecuteTemplate(w, "blocked.html", page)
},
```

Sebuah `Page` memuat status, putusan, pengunjung, `Retry` (jawaban terakhir salah), `RetryAfter` (dalam detik, atau 0), `Lang`, `Nonce`, serta, untuk halaman tantangan, `Form` dan `Styles` milik CAPTCHA:

- `Form` diletakkan di dalam `<form method="post">`, bersama input tersembunyi `middleware.ChallengeField` (`shieldon_challenge`) dan tombol kirim. Isinya adalah HTML yang sudah di-escape oleh CAPTCHA; di `html/template`, ubah dengan `template.HTML(page.Form)`.
- `Styles` (milik teka-teki geser) diletakkan di dalam `<style>` pada `<head>` halaman, disertai nonce jika ada (`template.CSS(page.Styles)`).
- Tampilkan kepada pengunjung hanya `page.Verdict.VisibleContext()` (waktu tunggu, posisi antrean), jangan pernah `Context()` atau `Detail()`, karena keduanya dapat mengungkap aturan Anda.

`FormOptions` menetapkan bahasa CAPTCHA (`Locale`, seperti `zh_TW`), nonce CSP halaman, dan teks CAPTCHA per permintaan; bahasa dan nonce yang sama juga diteruskan ke halaman. Render yang gagal akan dicatat di log dan diganti dengan halaman teks biasa berstatus sama.

## Ketika firewall tidak dapat memutuskan {#when-the-firewall-cannot-decide}

Ketika permintaan tidak dapat diinspeksi (basis data mati, pengunjung tidak dapat dibangun), error dicatat di log dan pengunjung menerima 503: firewall gagal tertutup (fail closed), sebagaimana versi PHP membiarkan error menghentikan permintaan. `FailOpen: true` justru meloloskan permintaan semacam itu ke handler Anda; opsi ini menjaga situs tetap berjalan selama penyimpanan mengalami gangguan, dengan konsekuensi tidak ada perlindungan selama gangguan berlangsung.

`FailOpen` tidak berlaku untuk tantangan. CAPTCHA yang tidak dapat menampilkan formulirnya, atau penyimpanan aturan yang gagal saat jawaban diperiksa, akan dicatat di log dan dijawab dengan 503 apa pun nilai `FailOpen`: gagal terbuka (fail open) di titik itu akan meloloskan pengunjung yang diberi tantangan melewati tantangannya. Penyedia CAPTCHA yang tidak dapat dihubungi saat jawaban diperiksa (reCAPTCHA, Turnstile) dianggap sebagai jawaban salah, sehingga pengunjung melihat formulir lagi dengan status 403.

## Peringatan setelah respons {#alerts-after-the-response}

Dengan `Options.Alerts` diisi `alerts.DeferredAlerts` yang listener-nya terpasang pada dispatcher firewall, peringatan pemblokiran dari suatu permintaan akan ditahan dan baru dikirim setelah handler Anda selesai. Ketika suatu permintaan memiliki peringatan untuk dikirim, middleware melakukan flush respons terlebih dahulu, sehingga pengunjung yang permintaannya memicu pemblokiran sudah menerima halamannya sebelum Slack atau Telegram dipanggil (versi PHP memanggil `fastcgi_finish_request()` untuk alasan yang sama). Di balik `ResponseWriter` yang tidak dapat melakukan flush (wrapper yang menyembunyikan `http.Flusher` dan tidak memiliki `Unwrap`), klien harus menunggu hingga semua kanal selesai. Lihat [Peringatan](alerts.md).

## Lihat juga {#see-also}

- [Framework](frameworks.md): middleware di Gin, Echo, Chi, dan lainnya.
- [Tanpa middleware](without-middleware.md): handler buatan Anda sendiri.
- [Cara kerja](how-it-works.md): tahap-tahap dan putusan.
