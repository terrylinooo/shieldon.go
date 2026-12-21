# Instalasi {#installation}

[Semua dokumentasi](README.md)

Halaman ini memandu pemasangan Shieldon di aplikasi Go: persyaratannya, modulnya, tabel-tabelnya, middleware yang membungkus router Anda, alamat klien di balik CDN atau load balancer, pembersihan terjadwal, pemeriksaan singkat bahwa semuanya berfungsi, serta apa yang perlu dilakukan setelah pembaruan.

## Persyaratan {#requirements}

- Go 1.24 atau yang lebih baru.
- Tanpa modul pihak ketiga: Shieldon hanya bergantung pada pustaka standar.
- Basis data untuk aturan (pemblokiran dan izin), penghitung, dan log: MySQL (atau MariaDB), PostgreSQL, atau SQLite, melalui `database/sql` dan driver yang Anda impor sendiri, misalnya `modernc.org/sqlite`, `github.com/go-sql-driver/mysql`, atau `github.com/jackc/pgx/v5/stdlib`. Sebagai gantinya, aplikasi yang berjalan dalam satu proses dapat menyimpan semuanya di memori ([Penyimpanan](storage.md#in-memory)).
- Jika berjalan di beberapa server, gunakan penyimpanan yang dipakai bersama oleh semua server; lihat [Berjalan di beberapa server](several-servers.md).

## Memasang modul {#install-the-module}

```sh
go get github.com/terrylinooo/shieldon.go
```

Jalur impornya adalah `github.com/terrylinooo/shieldon.go`; paket akarnya bernama `shieldon`. Referensi API tersedia di [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

## Membuat tabel {#create-the-tables}

`sqlstore.NewSchema(db).Create(ctx)` membuat tabel-tabel dengan prefiks tabel yang Anda berikan ke `sqlstore.NewDatabase`. Jalankan saat instalasi, lalu jalankan lagi setelah setiap pembaruan: perintah ini menambahkan apa yang belum ada dan tidak mengubah sisanya. Tabel-tabelnya sama dengan milik proyek PHP, dengan nama dan kolom yang sama, sehingga layanan PHP dan layanan Go dapat memakainya bersama. `Schema.Statements()` mengembalikan SQL-nya, untuk alat migrasi Anda sendiri.

## Melindungi rute Anda {#protect-your-routes}

Bangun penyimpanan, tahap, dan firewall satu kali saja, saat aplikasi dimulai, lalu bungkus seluruh router Anda dengan middleware:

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

- Alur inspeksi menjalankan tahap-tahap sesuai urutan yang Anda berikan: aturan terlebih dahulu, kemudian filter. [Cara kerja](how-it-works.md#the-inspection-pipeline) mencantumkan setiap tahap sesuai urutan bawaan proyek PHP, dan [Konfigurasi](configuration.md) menjelaskan opsi masing-masing.
- Di sini `127.0.0.1` masuk dalam daftar izin IP, sehingga permintaan yang Anda kirim dari mesin itu sendiri tidak pernah diinspeksi lebih lanjut. Hapus alamat tersebut jika ingin mencoba batasnya secara lokal.
- Bungkus seluruh router, bukan rute satu per satu: [probe pemindai](scanner-probes.md) dan [honeypot](honeypot.md) menangkap permintaan ke jalur yang tidak dilayani rute mana pun. [Framework](frameworks.md) menunjukkan contoh untuk Chi, Gorilla, Echo, Gin, dan Fiber.
- Firewall ini gagal tertutup (fail closed): ketika suatu penyimpanan tidak tersedia, pengunjung menerima 503 ([Middleware](middleware.md#when-the-firewall-cannot-decide)).

## Di balik CDN atau load balancer {#behind-a-cdn-or-a-load-balancer}

Secara bawaan, klien diambil dari `r.RemoteAddr`. Di balik proxy, setiap permintaan tampak berasal dari proxy tersebut, sehingga setiap pemblokiran jatuh pada proxy itu, dan berarti pada semua orang. Sebelum aplikasi berjalan di produksi di balik proxy, berikan `Options.Visitors` yang dibangun dengan `httpx.NewVisitorFactory` (untuk proxy Anda sendiri) atau `httpx.ForEdge` (Cloudflare, AWS, Google, Azure):

```go
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
if err != nil {
	log.Fatal(err)
}
shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

[Middleware](middleware.md#behind-a-cdn-or-a-load-balancer) mencantumkan setiap edge beserta header yang dibacanya.

## Menjadwalkan pembersihan {#schedule-the-clean-up}

Pemblokiran yang kedaluwarsa, log lama, dan penghitung yang kedaluwarsa tidak pernah dihapus saat menangani permintaan. Jalankan pembersihan dari tugas terjadwal, di satu server saja, misalnya setiap hari:

```go
retention := 30 // days of logs to keep; nil keeps them all
if _, err := actions.NewPruneExpired(ruleStore, logStore, clk, nil).Prune(ctx, &retention); err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
```

`logStore` adalah `sqlstore.NewLogRepository(db)`; lihat [Penyimpanan](storage.md#scheduled-clean-up).

## Memeriksa pemasangan {#check-the-setup}

Jalankan program tanpa `127.0.0.1` di daftar izin dan dengan secret di `SHIELDON_CAPTCHA_SECRET`, lalu kirim enam permintaan dalam satu detik:

```sh
for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/; done
```

Lima permintaan pertama mendapat jawaban `200`; permintaan keenam mendapat `403` beserta halaman CAPTCHA, begitu pula setiap permintaan selama satu jam berikutnya, sampai CAPTCHA diselesaikan di browser. Alamat tersebut tercatat di tabel aturan sebagai pemblokiran sementara.

## Setelah memperbarui Shieldon {#after-updating-shieldon}

Baca [CHANGELOG.md](../../../CHANGELOG.md) untuk rilis tersebut, lalu jalankan lagi `sqlstore.NewSchema(db).Create(ctx)` (perintah ini menambahkan apa yang dibutuhkan rilis baru). Setiap server harus menjalankan versi yang sama, karena semuanya berbagi tabel dan penghitung.

## Lihat juga {#see-also}

- [Cara kerja](how-it-works.md): tahap, putusan, dan pemblokiran.
- [Middleware](middleware.md): opsi, sesi, dan halamannya.
- [Konfigurasi](configuration.md): opsi setiap tahap dan pengaturan runtime.
