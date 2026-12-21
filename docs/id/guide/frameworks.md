# Framework {#frameworks}

[Semua dokumentasi](README.md)

`middleware.New` mengembalikan `func(http.Handler) http.Handler` biasa, sehingga dapat langsung dipasang ke router mana pun yang menerima middleware standar, dan ke router lainnya melalui adapter masing-masing. Modul ini tidak bergantung pada satu pun dari router tersebut; cuplikan kode di bawah memakai API milik setiap framework. Dalam semua kasus, buat `shield` sekali saja saat aplikasi dimulai, seperti yang ditunjukkan di [Middleware](middleware.md):

```go
shield, err := middleware.New(firewall, middleware.Options{ /* ... */ })
if err != nil {
	log.Fatal(err)
}
```

Jalankan Shieldon sebelum middleware lain yang melakukan pekerjaan sungguhan (pembacaan basis data untuk sesi, autentikasi, rendering), tetapi setelah middleware yang memulihkan panic, dan setelah middleware sesi Anda bila filter sesi memerlukan cookie-nya. Jangan menaruh middleware "IP asli" di depannya; sebagai gantinya, berikan daftar proxy Anda kepada Shieldon ([Di balik CDN atau load balancer](middleware.md#behind-a-cdn-or-a-load-balancer)).

## net/http {#net-http}

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /", home)

log.Fatal(http.ListenAndServe(":8080", shield(mux)))
```

Untuk melindungi beberapa rute saja, bungkus handler-handler tersebut: `mux.Handle("GET /shop/", shield(shopHandler))`. Probe pemindai dan perangkap honeypot adalah permintaan ke jalur yang tidak Anda layani, jadi bungkus seluruh mux bila Anda memakai [probe](scanner-probes.md) atau [honeypot](honeypot.md).

## Chi {#chi}

```go
import (
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware" // chi's, beside Shieldon's middleware
)

r := chi.NewRouter()
r.Use(chimw.Recoverer)
r.Use(shield)
r.Get("/", home)
```

`r.Use` menerima middleware ini apa adanya. Chi dan modul ini sama-sama memiliki paket bernama `middleware`, jadi impor paket milik chi dengan nama lain (`chimw` di atas). `chimw.RealIP` milik Chi menulis ulang `r.RemoteAddr` berdasarkan header yang dapat dikirim oleh klien mana pun: jangan pasang di depan Shieldon.

## Gorilla mux {#gorilla-mux}

```go
r := mux.NewRouter()
r.Use(shield)
r.HandleFunc("/", home)
```

Gorilla hanya menjalankan middleware `r.Use` pada permintaan yang cocok dengan suatu rute, sehingga probe ke jalur yang tidak Anda layani tidak pernah sampai ke Shieldon. Bungkus router-nya sebagai gantinya, `http.ListenAndServe(":8080", shield(r))`, agar permintaan tersebut juga terlihat.

## Echo {#echo}

```go
e := echo.New()
e.Use(echo.WrapMiddleware(shield))
e.GET("/", home)
```

`echo.WrapMiddleware` mengubah middleware standar menjadi middleware Echo. Echo membaca alamat klien dengan caranya sendiri (`IPExtractor`) untuk `c.RealIP()`; Shieldon membacanya dari `r.RemoteAddr` dan proxy tepercaya yang Anda berikan, jadi konfigurasikan keduanya dengan cara yang sama.

## Gin {#gin}

Middleware Gin berupa `gin.HandlerFunc`; beberapa baris kode cukup untuk mengadaptasi middleware standar:

```go
// wrap runs a net/http middleware as Gin middleware: the request goes on
// down Gin's chain only when the middleware calls the handler it wraps.
func wrap(mw func(http.Handler) http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		passed := false
		mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			passed = true
			c.Request = r
			c.Next()
		})).ServeHTTP(c.Writer, c.Request)
		if !passed {
			c.Abort()
		}
	}
}

r := gin.New()
r.Use(gin.Recovery(), wrap(shield))
r.GET("/", home)
```

Ketika Shieldon memblokir sebuah permintaan, Shieldon menulis respons sendiri dan rantai middleware dihentikan; ketika permintaan diloloskan, sisa rantai Gin berjalan di dalamnya, sehingga peringatan yang ditunda dikirim setelah handler Anda. `gin.WrapH(shield(handler))` juga bisa dipakai, untuk satu rute yang handler-nya berupa handler standar. Middleware yang ditambahkan dengan `r.Use` pada engine juga berjalan untuk jalur yang tidak cocok dengan rute mana pun, sehingga probe dan perangkap honeypot tetap sampai ke Shieldon.

## Fiber {#fiber}

Fiber berjalan di atas fasthttp, bukan `net/http`. Adaptornya mengonversi middleware standar:

```go
import "github.com/gofiber/fiber/v2/middleware/adaptor"

app := fiber.New()
app.Use(adaptor.HTTPMiddleware(shield))
app.Get("/", home)
```

Adaptor tersebut menyalin setiap permintaan ke dalam `http.Request`, yang memakan satu atau dua alokasi per permintaan, dan mengisi `RemoteAddr` dari koneksi; pastikan alamat klien sampai ke Shieldon sesuai harapan Anda di balik proxy Anda.

## Router lainnya {#other-routers}

Router apa pun yang berupa `http.Handler` (httprouter, Gorilla, milik Beego, milik Buffalo, dan lainnya) dapat dibungkus secara utuh: `shield(router)`. Cara ini juga memastikan setiap permintaan, baik yang cocok dengan rute maupun tidak, melewati firewall.
