# Cookie JavaScript {#the-javascript-cookie}

[Semua dokumentasi](README.md)

`filters.CookieFilter` memberikan tantangan kepada klien yang tidak menjalankan JavaScript. Halaman ini membahas cara mengaktifkannya, skrip yang menyetel cookie, permintaan mana saja yang membawa cookie tersebut (AJAX, aplikasi single-page, host lain, klien API), serta hal-hal yang tidak dapat dicegah oleh filter ini. Filter ini mati dalam pengaturan bawaan proyek PHP.

## Mengaktifkannya {#turning-it-on}

1. Bangun filternya dan masukkan ke dalam alur inspeksi, bersama filter-filter lain setelah aturan:

   ```go
   cookieFilter, err := filters.NewCookieFilter(counters, clk, filters.DefaultCookieConfig())
   if err != nil {
   	log.Fatal(err)
   }
   pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), frequency, cookieFilter)
   ```

2. Cetak `cookieFilter.Script(nonce)` di dalam `<head>` pada setiap halaman yang dilindungi filter, sebelum skrip Anda sendiri. Dengan `html/template`, teruskan sebagai `template.HTML`:

   ```go
   var page = template.Must(template.New("page").Parse(
   	`<!doctype html><html><head>{{.Cookie}}<script src="/app.js"></script></head><body>Hello</body></html>`))

   mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
   	// Pass your Content-Security-Policy nonce instead of "", if you have one.
   	page.Execute(w, map[string]any{"Cookie": template.HTML(cookieFilter.Script(""))})
   })
   ```

   Ini mencetak satu skrip inline yang menyetel cookie selama 30 hari:

   ```html
   <script>document.cookie="ssjd=1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>
   ```

Setelah itu, browser mengirim cookie tersebut pada setiap permintaan ke host yang sama, termasuk panggilan `fetch` dan XHR dari halaman, sehingga permintaan-permintaan itu lolos. Permintaan tanpa cookie dihitung per klien: sebanyak `Limit` (5) permintaan dalam `Window` detik (satu jam) akan diloloskan, karena kunjungan pertama memang belum memiliki cookie; permintaan berikutnya akan diberi tantangan, dan klien tersebut diblokir seperti pengunjung lain yang mendapat tantangan. `CookieConfig.Name` dan `Value` mengubah cookie tersebut (berupa token sederhana yang terdiri dari huruf, angka, `_`, dan `-`).

## AJAX dan API {#ajax-and-apis}

Yang menentukan adalah apakah klien menjalankan skrip tersebut, bukan apakah permintaannya berupa AJAX:

| Permintaan | Membawa cookie? |
|---|---|
| `fetch` / XHR dari halaman yang mencetak skrip | Ya, pada host yang sama. |
| Aplikasi single-page yang HTML-nya tidak dirender oleh kode Go Anda, pada host yang sama | Hanya jika aplikasi itu menyetel cookie-nya sendiri (lihat di bawah). |
| Front-end pada host lain (`app.example.com` yang memanggil `api.example.com`) | Tidak: cookie hanya disetel untuk host halaman tersebut. |
| curl, aplikasi seluler, webhook, server lain, klien API | Tidak. |

Klien tanpa cookie akan diberi tantangan setelah `Limit` permintaan dan menerima halaman tantangan, yang tidak dapat diselesaikan oleh klien API. Tahap-tahap berlaku untuk setiap permintaan yang dilalui middleware, jadi berikan rute untuk klien semacam itu firewall tersendiri, yang dibangun dari alur inspeksi tanpa filter cookie:

```go
apiShield, err := middleware.New(shieldon.NewFirewall(apiPipeline, shieldon.WithTemporaryBans(bans)), middleware.Options{})
if err != nil {
	log.Fatal(err)
}
root := http.NewServeMux()
root.Handle("/api/", apiShield(api))
root.Handle("/", shield(site))
log.Fatal(http.ListenAndServe(":8080", root))
```

## Front-end yang tidak dirender oleh Go {#a-front-end-not-rendered-by-go}

Front-end yang HTML-nya tidak dirender oleh kode Go Anda harus menyetel cookie yang sama sebelum permintaan pertamanya, dengan nama dan nilai dari `CookieConfig`:

```js
document.cookie = 'ssjd=1; path=/; max-age=2592000; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');
```

## Apa yang tidak dicegahnya {#what-it-does-not-stop}

Cookie ini tidak membawa rahasia apa pun dan tidak dapat diberi atribut `HttpOnly`, karena JavaScript-lah yang menulisnya. Bot yang menyetelnya secara manual akan lolos: filter ini hanya menyaring klien yang sama sekali tidak menjalankan skrip, sementara filter frekuensi tetap menghitung semua pihak.

## Lihat juga {#see-also}

- [Cara kerja](how-it-works.md#filters): filter-filter lainnya.
- [Driver CAPTCHA](captcha.md): apa yang dilihat klien yang mendapat tantangan.
