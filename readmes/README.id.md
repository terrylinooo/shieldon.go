<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://pkg.go.dev/github.com/terrylinooo/shieldon.go"><img src="https://pkg.go.dev/badge/github.com/terrylinooo/shieldon.go.svg" alt="Go Reference"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/terrylinooo/shieldon.go" alt="Go Version"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License"></a>
</p>

<p>
  <a href="../README.md">English</a> ·
  <a href="README.zh-tw.md">繁體中文</a> ·
  <a href="README.zh-cn.md">简体中文</a> ·
  <a href="README.ja.md">日本語</a> ·
  <a href="README.ko.md">한국어</a> ·
  <a href="README.fr.md">Français</a> ·
  <a href="README.de.md">Deutsch</a> ·
  <a href="README.es.md">Español</a> ·
  <a href="README.pt.md">Português</a> ·
  <a href="README.it.md">Italiano</a> ·
  <a href="README.ru.md">Русский</a> ·
  <a href="README.tr.md">Türkçe</a> ·
  <a href="README.vi.md">Tiếng Việt</a> ·
  <strong>Bahasa Indonesia</strong> ·
  <a href="README.ar.md">العربية</a>
</p>

Firewall aplikasi web (WAF) untuk Go: middleware `net/http` tanpa ketergantungan di luar pustaka standar.

Shieldon memeriksa setiap permintaan sebelum handler Anda menerimanya. Shieldon menolak alamat dan crawler yang tidak Anda inginkan, memverifikasi mesin pencari melalui DNS, menghitung seberapa cepat dan seberapa janggal setiap klien menjelajah, lalu menampilkan CAPTCHA kepada klien yang tampak seperti skrip. Pengunjung yang berhasil menyelesaikannya dapat terus menjelajah; skrip yang terus membombardir dapat diblokir selamanya, dan pemblokiran permanen dapat didorong ke firewall edge Anda.

Modul ini adalah port Go dari [Shieldon](https://github.com/terrylinooo/shieldon) 3.x Core, bagian proyek PHP yang tidak bergantung pada framework tertentu: aturan deteksi, nilai bawaan, dan ambang batasnya sama, begitu pula tabel basis datanya, sehingga layanan PHP dan Go dapat memakainya bersama. Middleware ini dapat langsung dipakai dengan `net/http`, Chi, dan Gorilla, serta dengan Gin, Echo, dan Fiber melalui adapter masing-masing.

## Cara Shieldon bertahan

![Lapisan Shieldon: permintaan melewati daftar blokir edge (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) yang menjatuhkan klien terblokir, lalu middleware firewall aplikasi Go Anda dan alur inspeksi yang mengembalikan allow, deny 403, challenge CAPTCHA, atau queue 503; pemblokiran yang kedaluwarsa tetap di aplikasi, sedangkan pemblokiran permanen (melalui eskalasi, mati secara bawaan) dan pemblokiran manual didorong ke edge.](../docs/images/layers.svg)

Setiap permintaan melewati alur tahap-tahap di dalam aplikasi Anda. Aturan memutuskan berdasarkan tampilan permintaan, sedangkan filter berdasarkan perilaku klien. Klien yang mencurigakan mendapat CAPTCHA dan pemblokiran sementara; klien yang terus membandel dapat diblokir selamanya, dan pemblokiran permanen didorong ke firewall edge Anda sehingga klien tersebut dijatuhkan sebelum mencapai server Anda. Lihat [Cara kerja](https://terrylinooo.github.io/shieldon.go/id/guide/how-it-works.html).

## Fitur

- **[Aturan](https://terrylinooo.github.io/shieldon.go/id/guide/how-it-works.html#rules)**: daftar izin dan daftar tolak IP, pemblokiran tersimpan, user agent, header, dan reverse DNS.
- **[Crawler tepercaya](https://terrylinooo.github.io/shieldon.go/id/guide/how-it-works.html#rules)**: Google, Bing, dan lainnya diverifikasi melalui DNS; peniru akan ditolak.
- **[Filter perilaku](https://terrylinooo.github.io/shieldon.go/id/guide/how-it-works.html#filters)**: laju permintaan, cookie JavaScript, referer, sesi per klien, dan pengunjung online.
- **[CAPTCHA](https://terrylinooo.github.io/shieldon.go/id/guide/captcha.html)**: gambar, proof of work, atau teka-teki geser tanpa pihak ketiga, atau reCAPTCHA dan Turnstile.
- **[Honeypot](https://terrylinooo.github.io/shieldon.go/id/guide/honeypot.html)**: URL umpan yang disembunyikan di JavaScript Anda memblokir pemindai yang memintanya.
- **[Probe pemindai](https://terrylinooo.github.io/shieldon.go/id/guide/scanner-probes.html)**: `/.env`, `/wp-login.php`, dan jalur lain yang dicoba pemindai akan ditolak, dan pemindai yang terus mencoba akan diblokir.
- **[Komponen aturan](https://terrylinooo.github.io/shieldon.go/id/guide/rule-components.html)**: mengatur ulang urutan tahap dan mengaktifkan/menonaktifkannya saat runtime, dengan pemeriksaan urutan, serta membuat aturan tanpa kode.
- **[Firewall edge](https://terrylinooo.github.io/shieldon.go/id/guide/edge-firewalls.html)**: pemblokiran permanen didorong ke Cloudflare, AWS WAF, Google Cloud Armor, atau Azure WAF, tanpa SDK cloud.
- **[Peringatan](https://terrylinooo.github.io/shieldon.go/id/guide/alerts.html)**: Slack, Discord, dan Telegram, dengan perlindungan banjir notifikasi, dikirim setelah respons.
- **[Pengaturan dan aksi runtime](https://terrylinooo.github.io/shieldon.go/id/guide/configuration.html)**: memblokir, mengizinkan, dan mencabut pemblokiran alamat, mengubah batas, serta mengatur ulang urutan tahap selagi situs berjalan.
- **[Penyimpanan](https://terrylinooo.github.io/shieldon.go/id/guide/storage.html)**: MySQL, PostgreSQL, atau SQLite melalui `database/sql`, cache apa pun untuk penghitung, atau memori untuk satu proses; [beberapa server](https://terrylinooo.github.io/shieldon.go/id/guide/several-servers.html) dapat memakainya bersama.
- **[Framework](https://terrylinooo.github.io/shieldon.go/id/guide/frameworks.html)**: `net/http`, Chi, Gorilla, Echo, Gin, dan Fiber.

## Persyaratan

- Go 1.24 atau yang lebih baru.
- Tanpa modul pihak ketiga. Penyimpanan SQL memerlukan driver `database/sql` yang Anda impor sendiri (misalnya `modernc.org/sqlite`, `github.com/go-sql-driver/mysql`, atau `github.com/jackc/pgx/v5/stdlib`).

Rinciannya ada di [Instalasi](https://terrylinooo.github.io/shieldon.go/id/guide/installation.html#requirements).

## Mulai cepat

Pasang modulnya:

```sh
go get github.com/terrylinooo/shieldon.go
```

Bangun tahap-tahap dan firewall satu kali saat aplikasi dimulai, lalu bungkus seluruh router Anda dengan middleware:

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/captcha"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

func main() {
	ctx := context.Background()
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	db, err := sqlstore.NewDatabase(conn, enums.DialectSQLite, "shieldon_")
	if err != nil {
		log.Fatal(err)
	}
	// Once, when installing, and again after an update (it adds what is
	// missing).
	if err := sqlstore.NewSchema(db).Create(ctx); err != nil {
		log.Fatal(err)
	}

	clk := clock.System{}
	ruleStore := sqlstore.NewRuleRepository(db, clk)
	counters := sqlstore.NewCounterStore(db, clk)

	ipRule, err := checks.NewIPRule([]string{"127.0.0.1"}, nil, false)
	if err != nil {
		log.Fatal(err)
	}
	userAgents, err := checks.NewUserAgentRule([]string{"Ahrefs", "MJ12bot"}, false)
	if err != nil {
		log.Fatal(err)
	}
	perSecond, perMinute := 5, 60
	limits := filters.DefaultFrequencyConfig()
	limits.PerSecond, limits.PerMinute = &perSecond, &perMinute
	frequency, err := filters.NewFrequencyFilter(counters, clk, limits)
	if err != nil {
		log.Fatal(err)
	}
	pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), userAgents, frequency)

	bans, err := rules.NewTemporaryBans(ruleStore, clk, 3600)
	if err != nil {
		log.Fatal(err)
	}
	firewall := shieldon.NewFirewall(pipeline, shieldon.WithTemporaryBans(bans))

	// A random secret of at least 16 bytes, kept out of your code.
	image, err := captcha.NewImageCaptcha(os.Getenv("SHIELDON_CAPTCHA_SECRET"), counters, clk, captcha.DefaultImageOptions())
	if err != nil {
		log.Fatal(err)
	}
	shield, err := middleware.New(firewall, middleware.Options{
		Captcha:    image,
		Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
	})
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })
	log.Fatal(http.ListenAndServe(":8080", shield(mux)))
}
```

Di balik CDN atau load balancer, berikan `Options.Visitors` yang dibangun dengan `httpx.NewVisitorFactory` (proxy Anda) atau `httpx.ForEdge` (Cloudflare, AWS, Google, Azure); jika tidak, setiap pengunjung akan terlihat memakai alamat proxy, dan proxy itu sendiri yang akan diblokir; lihat [Instalasi](https://terrylinooo.github.io/shieldon.go/id/guide/installation.html#behind-a-cdn-or-a-load-balancer). Jadwalkan pembersihan pemblokiran dan penghitung yang kedaluwarsa melalui sebuah job; lihat [Penyimpanan](https://terrylinooo.github.io/shieldon.go/id/guide/storage.html#scheduled-clean-up).

## Dokumentasi

[Indeks dokumentasi](https://terrylinooo.github.io/shieldon.go/id/guide/) menjelaskan setiap panduan. Referensi API tersedia di [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Memulai**: [Instalasi](https://terrylinooo.github.io/shieldon.go/id/guide/installation.html), [Cara kerja](https://terrylinooo.github.io/shieldon.go/id/guide/how-it-works.html), [Konfigurasi](https://terrylinooo.github.io/shieldon.go/id/guide/configuration.html), [Middleware](https://terrylinooo.github.io/shieldon.go/id/guide/middleware.html), [Framework](https://terrylinooo.github.io/shieldon.go/id/guide/frameworks.html).
- **Perlindungan**: [Komponen aturan](https://terrylinooo.github.io/shieldon.go/id/guide/rule-components.html), [Honeypot](https://terrylinooo.github.io/shieldon.go/id/guide/honeypot.html), [Probe pemindai](https://terrylinooo.github.io/shieldon.go/id/guide/scanner-probes.html), [Memblokir permintaan yang dibuat untuk situs lain](https://terrylinooo.github.io/shieldon.go/id/guide/cross-site-bans.html), [Cookie JavaScript](https://terrylinooo.github.io/shieldon.go/id/guide/javascript-cookie.html), [Driver CAPTCHA](https://terrylinooo.github.io/shieldon.go/id/guide/captcha.html).
- **Operasional**: [Peringatan](https://terrylinooo.github.io/shieldon.go/id/guide/alerts.html), [Firewall edge](https://terrylinooo.github.io/shieldon.go/id/guide/edge-firewalls.html), [Penyimpanan](https://terrylinooo.github.io/shieldon.go/id/guide/storage.html), [Menjalankan di beberapa server](https://terrylinooo.github.io/shieldon.go/id/guide/several-servers.html), [Batasan yang diketahui](https://terrylinooo.github.io/shieldon.go/id/guide/known-limitations.html).
- **Di luar middleware**: [Memperluas Shieldon](https://terrylinooo.github.io/shieldon.go/id/guide/extending.html), [Tanpa middleware](https://terrylinooo.github.io/shieldon.go/id/guide/without-middleware.html).
- **Port Go**: [PORTING.md](../PORTING.md) memetakan setiap berkas PHP ke padanannya di Go dan mencantumkan setiap perbedaan yang disengaja dari PHP.

## Juga tersedia untuk

- **PHP**: [Shieldon](https://github.com/terrylinooo/shieldon), versi aslinya, dengan integrasi Laravel dan panel admin ([dokumentasi](https://terrylinooo.github.io/shieldon/)).
- **JavaScript**: [shieldon.js](https://github.com/terrylinooo/shieldon.js).
- **Python**: [shieldon.py](https://github.com/terrylinooo/shieldon.py).

## Pengembangan

```sh
scripts/check.sh
```

menjalankan setiap pemeriksaan: gofmt, go vet, staticcheck, uji arsitektur, rangkaian pengujian dengan `-race`, dan pemeriksaan cakupan pernyataan (*statement coverage*) 100,0%. Semua pemeriksaan ini harus lolos sebelum perubahan apa pun digabungkan. Versi toolchain dipatok di `mise.toml`. [CHANGELOG.md](../CHANGELOG.md) mencantumkan perubahan di setiap rilis.

## Penulis

Dibuat oleh **Terry Lin** — [terryl.in](https://terryl.in) · [Blog (Bahasa Indonesia)](https://terryl.in/id/blog) · [X (@terrylinooo)](https://x.com/terrylinooo) · [PCDIY](https://pcdiy.com)

## Lisensi

MIT
