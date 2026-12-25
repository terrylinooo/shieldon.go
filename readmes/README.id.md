<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=alert_status" alt="Quality Gate Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=security_rating" alt="Security Rating"></a>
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

Di balik CDN atau load balancer, berikan `Options.Visitors` yang dibangun dengan `httpx.NewVisitorFactory` (proxy Anda) atau `httpx.ForEdge` (Cloudflare, AWS, Google, Azure), atau, jika memakai `setup`, `Shieldon.Visitors` yang dibangun dari `trusted_proxies`; jika tidak, setiap pengunjung akan terlihat memakai alamat proxy, dan proxy itu sendiri yang akan diblokir; lihat [Instalasi](https://terrylinooo.github.io/shieldon.go/id/guide/installation.html#behind-a-cdn-or-a-load-balancer). Jadwalkan pembersihan pemblokiran dan penghitung yang kedaluwarsa melalui sebuah job; lihat [Penyimpanan](https://terrylinooo.github.io/shieldon.go/id/guide/storage.html#scheduled-clean-up).

## Memilih penyimpanan

Bagian Mulai cepat membuat setiap penyimpanan dan merangkainya secara manual, dan cara itu tetap dipakai untuk kebutuhan yang tidak biasa. Paket `setup` justru membangun objek-objek yang sama dari satu konfigurasi, seperti yang dilakukan `config/shieldon.php` di paket PHP (`database.connection`, `counters.cache_store`): di mana tabel berada, di mana penghitung berada, dan di mana panel admin menyimpan sesinya.

| Kunci | Nilai | Isinya |
| --- | --- | --- |
| `database.driver` | `memory`, `sqlite`, `mysql`, `pgsql`, `file` | aturan, log, pengaturan, dan status edge milik firewall, serta akun dan kebijakan autentikasi dua faktor milik panel |
| `database.path` | sebuah direktori | berkas-berkas driver `file` |
| `database.connection` | `*sql.DB` milik aplikasi (hanya lewat kode) | wajib untuk `sqlite`, `mysql`, dan `pgsql`: modul ini tidak menyertakan driver SQL, jadi aplikasi membuka basis data dengan driver yang diimpornya sendiri |
| `database.prefix` | `shieldon_` secara bawaan | awalan nama tabel SQL |
| `counters.driver` | `database` (bawaan), `cache`, `memory` | penghitung filter, CAPTCHA, dan percobaan masuk panel; `cache` menerima `counters.cache`, sebuah `contracts.Cache` (hanya lewat kode) |
| `panel.sessions.driver` | `database` (bawaan), `cache`, `memory` | sesi panel; `cache` menerima `panel.sessions.cache` |
| `panel.*` | `path`, `secret_key`, `session_minutes`, `secure_cookie`, `cookie_name`, `app_name`, `locale` | opsi panel |

`memory` menyimpan semuanya di dalam proses: hanya untuk pengujian dan demo, karena setiap restart melupakan semua pemblokiran, log, dan akun (dengan driver ini, penghitung dan sesi juga bawaannya `memory`). `file` tidak memerlukan driver: akun dan kebijakan autentikasi dua faktor panel disimpan sebagai berkas JSON di direktori tersebut, sedangkan penghitung dan sesi berupa cache berkas di dalamnya; aturan, log, pengaturan, dan status edge milik firewall tidak memiliki penyimpanan berkas dan tetap berada di memori, jadi gunakan basis data SQL untuknya bila pemblokiran harus bertahan setelah restart.

Driver mana yang cocok untuk penerapan apa:

| Penerapan | `database.driver` | Penghitung dan sesi |
| --- | --- | --- |
| pengujian, demo | `memory` | `memory` (bawaan bersama driver ini) |
| satu server | `file` (pemblokiran dan log di memori) atau `sqlite` | `database` (bawaan) |
| beberapa server di balik load balancer | `mysql` atau `pgsql` yang dapat dijangkau setiap server | `database`, atau `cache` di atas Redis yang dipakai bersama oleh semua server |

`file` dan `sqlite` hanya milik satu host: dengan beberapa server, masing-masing akan menyimpan pemblokiran, log, pengaturan, penghitung, dan sesinya sendiri (dan dengan `file`, juga akunnya sendiri). [Menjalankan di beberapa server](https://terrylinooo.github.io/shieldon.go/id/guide/several-servers.html) menjelaskan apa lagi yang harus dipakai bersama.

Konfigurasi bisa berasal dari JSON (`setup.LoadConfig`, kunci snake_case), dari kode (`setup.Config`, satu-satunya cara untuk memberikan koneksi atau cache), atau dari environment: `SHIELDON_DB_DRIVER`, `SHIELDON_DB_PATH`, `SHIELDON_DB_PREFIX`, `SHIELDON_COUNTERS_DRIVER`, `SHIELDON_PANEL_SESSIONS_DRIVER`, `SHIELDON_PANEL_PATH`, `SHIELDON_PANEL_SECRET_KEY`, dan `SHIELDON_PANEL_SESSION_MINUTES`. Kunci yang diatur konfigurasi mengalahkan variabelnya, dan variabel mengalahkan nilai bawaan (`cfg.WithEnv(os.Getenv)`): apa yang ditulis kode itulah yang berlaku, sisanya ditentukan oleh penerapan. `setup.Build` memeriksanya, menyebut kunci yang salah (`database.connection is required for driver mysql: ...`), lalu mengembalikan penyimpanan, Firewall, dan panel yang dibangun di atasnya; tidak ada yang bersifat global. `Migrate` membuat semua tabel yang dibutuhkan, termasuk tabel panel, dan aman dijalankan pada setiap penerapan. `database.prefix` hanya menamai tabel SQL, jadi ditolak bersama `memory` dan `file`; `SHIELDON_DB_PREFIX` yang kosong dianggap tidak diatur, jadi tanpa awalan sama sekali harus dinyatakan di JSON (`"prefix": ""`) atau di kode. `panel.session_minutes` bernilai 0 (atau tidak diatur) berarti nilai bawaan, yaitu 30.

Berkas SQLite, dibuka dengan driver milik aplikasi:

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/setup"
)

func main() {
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := setup.Config{
		Database: setup.DatabaseConfig{Driver: "sqlite", Connection: conn},
		Panel:    setup.PanelConfig{SecureCookie: true},
	}.WithEnv(os.Getenv) // SHIELDON_PANEL_SECRET_KEY
	if err != nil {
		log.Fatal(err)
	}
	s, err := setup.Build(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if err := s.Migrate(context.Background()); err != nil {
		log.Fatal(err)
	}

	// The stages of the PHP package's config/shieldon.php (cfg.Firewall.Stages
	// nil), as the panel's Rule components page orders and switches them:
	// read for every request, so a change there is in force at once.
	shield, err := middleware.New(s.Firewall(), middleware.Options{})
	if err != nil {
		log.Fatal(err)
	}
	admin, err := s.Panel() // the configured accounts, sessions, policy and counters
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(admin.Path()+"/", admin)
	mux.Handle(admin.Path(), admin)
	mux.Handle("/", shield(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })))
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

### Tahap-tahap yang dijalankan firewall

`Shieldon.Firewall()` menjalankan tahap-tahap di `Config.Firewall.Stages` (hanya lewat kode), seperti paket PHP menjalankan `shieldon.stages`: sesuai urutannya dan dalam keadaan aktif, dengan setiap tahap bawaan lain yang ditawarkan dalam keadaan nonaktif dan komponen yang dibuat di panel juga nonaktif, lalu urutan dan sakelar yang disimpan halaman Komponen aturan di panel diterapkan di atasnya. Tidak ada yang dibangun di muka:

- `pipeline.Builtin(pipeline.IDIP)` dan id bawaan lainnya dibangun oleh Shieldon dari pengaturan yang berlaku (`rules.ip.deny`, `filters.frequency.per_minute`, ...) dan penyimpanan yang dikonfigurasi, sehingga tahap bawaan yang diaktifkan di panel langsung bekerja tanpa kode apa pun dari aplikasi. Tahap `nil` berarti `pipeline.DefaultStages()`, yaitu milik paket PHP: aturan IP, aturan tersimpan, crawler tepercaya, honeypot, probe pemindai, aturan user agent dan header, serta filter frekuensi.
- `pipeline.Instance(stage)` adalah tahap yang dibangun aplikasi; `pipeline.Lazy((*GeoRule)(nil), factory)` adalah tahap yang dibangun oleh `factory` hanya selama tahap itu aktif, dan sementara itu dideskripsikan melalui tipenya. `Overrides` (berdasarkan id) membangun tahap bawaan dengan cara aplikasi.
- `Traps` (berkas jebakan honeypot), `Routes`, `ProbeGroups`, `TrustedBots`, `TrustedBotLimits` (jumlah pencarian DNS per menit untuk crawler tepercaya dan berapa lama sebuah hasil diingat), `HeaderDeny`, dan `Resolver` adalah hal-hal yang dibutuhkan tahap bawaan selain pengaturan.

Firewall membaca tata letak dan pengaturan yang tersimpan pada setiap permintaan (satu kali baca tabel pengaturan; pengaturan tidak di-cache), dan membangun ulang tahap yang aktif hanya ketika sebuah pengaturan atau komponen yang aktif berubah: sakelar yang diubah di panel berlaku sejak permintaan berikutnya, di setiap proses yang memakai basis data yang sama, tanpa restart, dan tahap yang nonaktif tidak pernah dibangun. Setiap permintaan menanggung biaya pembacaan itu, satu pembacaan komponen yang aktif (bila ada), dan SHA-256 dari pengaturan sebagai penanda versi; permintaan yang bertemu tahap yang sedang berlaku tidak mengambil lock, sedangkan permintaan yang bertemu versi baru menunggu satu kali pembangunannya (factory aplikasi yang lambat akan menahan mereka selama berjalan). Uji coba (dry run) di halaman Komponen aturan membangun tahap yang dicobanya dengan cara yang sama seperti firewall, sehingga memanggil factory `pipeline.Lazy` untuk setiap percobaan: factory tidak boleh menimbulkan efek ke luar.

Panel dan firewall memakai penyimpanan yang sama: `Rules`, `Logs`, `Settings`, dan `EdgeState` di `Config.Panel.Firewall`, bila diberikan, menggantikan yang dikonfigurasi di mana pun (field `Shieldon`, katalog, firewall), dan `setup.Build` menolak `Panel.Firewall.Catalog` maupun `Panel.Firewall.Pipeline` (berikan tahap milik aplikasi di `Config.Firewall.Stages`, dengan `pipeline.Instance` untuk tahap yang sudah dibangun). Demikian pula `panel.New` membaca pengaturan melalui loader milik `Firewall.Catalog`, dan menolak `Firewall.Settings`, `Firewall.Rules`, `Firewall.Defaults`, atau `Firewall.Schema` yang berbeda dari milik katalog. (Halaman Komponen aturan di pratinjau ini menampilkan, memeriksa, dan menguji tata letak; penyimpanannya hadir bersama fitur perubahan dari panel, dan sampai saat itu `actions.ArrangePipeline` menyimpan tata letak dengan cara yang sama seperti halaman tersebut nantinya.) Komponen yang dibuat di panel untuk sementara disimpan di memori (`Config.Firewall.Components`, `components.Repository` apa pun): penyimpanan yang dipakai bersama semua server akan hadir bersama editor komponen di panel.

Alur yang dibangun secara manual (`inspection.NewInspectionPipeline`, seperti di Mulai cepat) tetap berjalan apa adanya (dengan `shieldon.NewFirewall`, bukan `Shieldon.Firewall`): urutan dan sakelar dari panel tidak menjangkaunya, dan halaman Sistem menyatakan hal itu ketika `panel.New` diberi alur tersebut (`panel.Firewall.Pipeline`, tanpa `PanelOptions` dari `setup`, yang menolaknya). Alur milik katalog (`Shieldon.Pipeline()`) tidak termasuk: berikan katalognya ke panel (`panel.Firewall.Catalog`), yang sudah dilakukan oleh `Shieldon.PanelOptions`.

MySQL dengan koneksi milik aplikasi, sisanya di berkas JSON (`{"database": {"driver": "mysql"}, "panel": {"secure_cookie": true}}`):

```go
conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN")) // go-sql-driver/mysql
data, err := os.ReadFile("/etc/myapp/shieldon.json")
cfg, err := setup.LoadConfig(data)
cfg.Database.Connection = conn
cfg, err = cfg.WithEnv(os.Getenv)
s, err := setup.Build(cfg)
```

Penghitung dan sesi panel di Redis yang dipakai bersama semua server (`contracts.Cache` apa pun: Get, Set dengan TTL, Delete), tabel di PostgreSQL:

```go
s, err := setup.Build(setup.Config{
	Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn},
	Counters: setup.StoreConfig{Driver: "cache", Cache: redisCache},
	Panel: setup.PanelConfig{
		SecretKey: os.Getenv("SHIELDON_PANEL_SECRET_KEY"),
		Sessions:  setup.StoreConfig{Driver: "cache", Cache: redisCache},
	},
})
```

Tanpa driver SQL sama sekali, driver `file` hanya dari environment: `SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon`.

Baris perintah membaca konfigurasi yang sama (`--config <file.json>` dan variabelnya): `shieldon migrate` membuat tabel, `shieldon admin` mengelola akun panel di tempat konfigurasi menyimpannya. Perintah ini tidak menautkan driver SQL, jadi hanya bisa membuka driver `memory` dan `file`; untuk basis data SQL, jalankan `setup.Command` dari program kecil milik aplikasi yang menautkan driver-nya dan memberikan koneksinya:

```go
func main() { // myapp-shieldon migrate; myapp-shieldon admin create alice
	conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	// The configuration the app's server builds, the same variables
	// included (SHIELDON_DB_PREFIX names the same tables).
	cfg, err := setup.Config{Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn}}.WithEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	command := &setup.Command{Config: &cfg, Name: "myapp-shieldon", Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	os.Exit(command.Run(context.Background(), os.Args[1:]))
}
```

Dengan `Config`, perintah tidak membaca variabel environment sendiri: berikan apa yang dipakai server untuk membangun konfigurasinya. Di terminal (`os.Stdin`), kata sandi diminta dua kali tanpa ditampilkan, sama seperti `shieldon admin`; bila dialirkan lewat pipe, kata sandi adalah baris pertama.

## Panel admin (pratinjau)

Paket `panel` menyajikan panel admin dari paket PHP: frontend React yang sama (sudah dibangun dan dikompilasi ke dalam paket, jadi Anda tidak pernah memerlukan Node) dan, tahap demi tahap, API yang sama seperti yang dijelaskan [contracts/panel](../contracts/panel/README.md). Pratinjau ini menyajikan halaman-halamannya, proses masuk (kata sandi, lalu kode TOTP atau kode pemulihan bila autentikasi dua faktor aktif, dengan pembatasan percobaan masuk sesuai kontrak), mode sudo, halaman Akun (kata sandi, penyiapan autentikasi dua faktor, dan kode pemulihan), serta, untuk dibaca saja, halaman Dasbor, Aturan, Log, Log audit, Pengguna, Pengaturan, Sistem, Firewall edge (dengan daftar blokir setiap penyedia, uji koneksinya, dan rentang alamat jaringan edge) dan Komponen aturan (alur, pemeriksaan urutan, uji coba permintaan contoh, probe pemindai beserta alat ujinya). Mengubah aturan, pengaturan, komponen, dan akun dari panel, serta halaman-halaman lainnya, akan hadir di tahap berikutnya. Halaman-halaman ini membahas port ini, bukan paket PHP: konfigurasi dan kodenya, variabel `SHIELDON_*`, dan `shieldon migrate`, dalam ke-15 bahasa ([PANEL.md](../PANEL.md), "The frontend's own words"); server MCP dan REST API belum ada di port ini, dan halaman-halamannya menyatakan hal tersebut.

Halaman login, sebelum Owner pertama ada, masih menampilkan perintah paket PHP (`php artisan shieldon:admin create`), karena teks itu ditulis oleh frontend sendiri; perintah untuk port ini adalah `shieldon admin create`, di bawah.

Panel memiliki akunnya sendiri, yang disimpan di berkas (`panel.FileAccountStore`), di basis data SQL milik aplikasi (`panel.SQLAccountStore`, tabel `shieldon_panel_users`), atau di `panel.AccountStore` apa pun. Buat Owner pertama melalui baris perintah, jangan pernah dari web:

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --config /etc/myapp/shieldon.json # where the configuration keeps them
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

(`shieldon admin password alice` menetapkan kata sandi baru, `reset-2fa` mematikan autentikasi dua faktor, `list` menampilkan akun-akun; akun berada di tempat konfigurasi menyimpannya ("Memilih penyimpanan"), atau di berkas `--accounts`, yang bawaannya `$SHIELDON_PANEL_ACCOUNTS`.) Metode `Panel` pada nilai yang dikembalikan `setup.Build` membangun panel di atas penyimpanan yang dikonfigurasi; secara manual:

```go
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/terrylinooo/shieldon.go/panel"
)

func main() {
	p, err := panel.New(panel.Options{
		SecretKey:    []byte(os.Getenv("SHIELDON_PANEL_KEY")), // 32 random bytes or more
		Accounts:     panel.NewFileAccountStore("/var/lib/myapp/panel-accounts.json"),
		CookieSecure: true, // served over HTTPS
	})
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(p.Path()+"/", p) // /shieldon/...
	mux.Handle(p.Path(), p)     // /shieldon
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

Halaman-halaman membaca firewall dari `panel.Options.Firewall`: berikan `Rules`, `Logs`, `Settings`, dan `EdgeState` yang sama dengan yang dipakai middleware, serta `Catalog` dari tahap-tahap yang dijalankan firewall, agar panel menampilkan apa yang dilakukan firewall dan urutan serta sakelarnya benar-benar berlaku. `PanelOptions` dari `setup.Build` mengisi keempat penyimpanan, `Catalog` (`Shieldon.Catalog`, katalog yang dijalankan `Shieldon.Firewall`), dan `Environment` (setiap field yang dibiarkan kosong oleh aplikasi; `Environment.Checks` milik aplikasi dijalankan setelah milik konfigurasi) dari konfigurasi. `TrustedEdge` dan rentang alamat edge berasal dari visitor factory (`trusted_proxies`, `Shieldon.Visitors`), dan `TrustedBots` dari tahap crawler tepercaya yang dijalankan katalog. Sisanya diatur oleh aplikasi, karena hanya aplikasi yang mengetahuinya: `Disabled`, `LogsDisabled`, `CaptchaDrivers`, `EdgeHTTP`:

```go
cfg.TrustedProxies.Preset = enums.TrustedEdgeCloudflare // or SHIELDON_TRUSTED_PROXY_PRESET
s, err := setup.Build(cfg) // cfg.Firewall.Stages: the stages, see "The stages the firewall runs"
shield, err := middleware.New(s.Firewall(), middleware.Options{Visitors: s.Visitors})
admin, err := s.Panel() // the same visitor factory: the Edge firewalls page shows its preset

// The edge sync: soon after each ban while edge.sync_on_change is on
// (give events to the actions and the firewall), and from the app's
// scheduled job.
onChange := admin.EdgeSyncOnChange(0) // panel.DefaultEdgeSyncDelay
events := dispatch.New(dispatch.On(onChange.Handle))
onChange.Events = events
results, err := admin.SyncEdge(ctx, events)
```

Halaman Sistem menjelaskan instalasi dalam istilah Go: versi Go dan platform, variabel environment `SHIELDON_*`, di mana setiap jenis data disimpan, serta pemeriksaan kesehatan (basis data merespons, setiap penyimpanan dapat dibaca, kredensial tersimpan dapat dibuka, urutan alur, firewall edge, ada Owner yang dapat masuk). Log audit mencatat setiap proses masuk dan perubahan akun, di memori (10000 entri terbaru) atau di tabel `shieldon_panel_audit` (`panel.SQLAuditStore`, untuk panel yang dapat diakses dari internet); `Prune(ctx, before)` menghapus entri yang lebih lama.

Di balik proxy atau load balancer, berikan visitor factory milik middleware ke panel (`Options.Visitors`), agar pembatasan percobaan masuk dan informasi login terakhir melihat alamat klien. Dengan beberapa server, simpan akun dan sesi di tempat yang dapat dilihat setiap server, yaitu di basis data aplikasi, dan pakai penghitung bersama (`Options.Counters`):

```go
d, err := sqlstore.NewDatabase(db, enums.DialectMySQL, sqlstore.DefaultPrefix) // db: your *sql.DB and driver
err = panel.SQLSchema(d).Create(ctx) // shieldon_panel_users, _sessions, _files, _audit
p, err := panel.New(panel.Options{
	SecretKey:       key, // the same on every server
	Accounts:        panel.NewSQLAccountStore(d),
	Sessions:        panel.NewSQLSessionStore(d, nil), // or panel.NewCacheSessionStore over a shared cache
	TwoFactorPolicy: panel.NewSQLTwoFactorPolicy(d),
	Audit:           panel.NewSQLAuditStore(d),
})
```

`shieldon admin` membuka driver `file` dan `memory` serta berkas akun; untuk akun di SQL, jalankan `setup.Command` (di atas) atau `panel.AdminCommand` di atas `SQLAccountStore` dari program yang menautkan driver Anda. [PANEL.md](../PANEL.md) menjelaskan bagaimana frontend disalin dari repositori PHP, dibangun, dan diperiksa, apa saja yang berbeda dari PHP, dan bagaimana kasus-kasus serta tangkapan layar dari kontrak diputar ulang.

## Dokumentasi

[Indeks dokumentasi](https://terrylinooo.github.io/shieldon.go/id/guide/) menjelaskan setiap panduan. Referensi API tersedia di [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Memulai**: [Instalasi](https://terrylinooo.github.io/shieldon.go/id/guide/installation.html), [Cara kerja](https://terrylinooo.github.io/shieldon.go/id/guide/how-it-works.html), [Konfigurasi](https://terrylinooo.github.io/shieldon.go/id/guide/configuration.html), [Middleware](https://terrylinooo.github.io/shieldon.go/id/guide/middleware.html), [Framework](https://terrylinooo.github.io/shieldon.go/id/guide/frameworks.html).
- **Perlindungan**: [Komponen aturan](https://terrylinooo.github.io/shieldon.go/id/guide/rule-components.html), [Honeypot](https://terrylinooo.github.io/shieldon.go/id/guide/honeypot.html), [Probe pemindai](https://terrylinooo.github.io/shieldon.go/id/guide/scanner-probes.html), [Memblokir permintaan yang dibuat untuk situs lain](https://terrylinooo.github.io/shieldon.go/id/guide/cross-site-bans.html), [Cookie JavaScript](https://terrylinooo.github.io/shieldon.go/id/guide/javascript-cookie.html), [Driver CAPTCHA](https://terrylinooo.github.io/shieldon.go/id/guide/captcha.html).
- **Operasional**: [Peringatan](https://terrylinooo.github.io/shieldon.go/id/guide/alerts.html), [Firewall edge](https://terrylinooo.github.io/shieldon.go/id/guide/edge-firewalls.html), [Penyimpanan](https://terrylinooo.github.io/shieldon.go/id/guide/storage.html), [Menjalankan di beberapa server](https://terrylinooo.github.io/shieldon.go/id/guide/several-servers.html), [Batasan yang diketahui](https://terrylinooo.github.io/shieldon.go/id/guide/known-limitations.html).
- **Di luar middleware**: [Memperluas Shieldon](https://terrylinooo.github.io/shieldon.go/id/guide/extending.html), [Tanpa middleware](https://terrylinooo.github.io/shieldon.go/id/guide/without-middleware.html).
- **Port Go**: [PORTING.md](../PORTING.md) memetakan setiap berkas PHP ke padanannya di Go dan mencantumkan setiap perbedaan yang disengaja dari PHP; [PANEL.md](../PANEL.md) melakukan hal yang sama untuk panel admin.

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
