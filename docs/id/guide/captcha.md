# Driver CAPTCHA {#captcha-drivers}

[Semua dokumentasi](README.md)

Pengunjung yang diberi tantangan akan melihat halaman berisi CAPTCHA. Menyelesaikannya akan mengangkat pemblokiran sementara mereka dan mengatur ulang hitungan filter dari awal, sehingga permintaan berikutnya akan diloloskan. Halaman ini membandingkan driver-driver yang tersedia, menjelaskan cara driver yang di-host sendiri menyimpan tokennya, serta membahas proof of work dan teka-teki geser: apa yang dibuktikan masing-masing, apa yang tidak dapat dicegahnya, dan berapa biayanya.

## Memilih driver {#choosing-a-driver}

Setiap driver mengimplementasikan `captcha.Captcha`; berikan salah satunya ke [middleware](middleware.md) sebagai `Options.Captcha`.

| Driver | Konstruktor | Yang dilakukan pengunjung | Pihak ketiga |
|---|---|---|---|
| Gambar | `captcha.NewImageCaptcha` | Mengetik karakter dari gambar yang digambar di server. | Tidak ada. |
| Proof of work | `captcha.NewProofOfWorkCaptcha` | Tidak ada: browser bekerja sejenak lalu mengirimkan formulir dengan sendirinya. | Tidak ada. |
| Teka-teki geser | `captcha.NewSliderCaptcha` | Menyeret kepingan puzzle ke celah pada gambar (atau menggunakan tombol panah). | Tidak ada. |
| reCAPTCHA v2, v3 | `captcha.NewReCaptcha`, `captcha.NewReCaptchaV3` | Mencentang kotak centang Google, atau tidak melakukan apa pun (v3 memberi skor di latar belakang). | Google. |
| Turnstile | `captcha.NewTurnstile` | Biasanya tidak ada; Cloudflare yang memutuskan. | Cloudflare. |

- Driver yang di-host sendiri menerima secret minimal 16 byte (jangan simpan di dalam kode Anda), penyimpanan penghitung dan sebuah jam (*clock*), serta opsi yang berawal dari `DefaultImageOptions()`, `DefaultProofOfWorkOptions()`, atau `DefaultSliderOptions()`. Gambarnya digambar dengan pustaka standar; tidak diperlukan pustaka C maupun berkas font.
- reCAPTCHA dan Turnstile menerima site key dan secret key Anda serta sebuah `contracts.FormPoster` yang memverifikasi jawaban ke penyedia: `captcha.NewHTTPFormPoster(nil)` mengirim dengan batas waktu 5 detik dan tidak mengikuti pengalihan (*redirect*); berikan `*http.Client` milik Anda sendiri untuk mengubah salah satunya.
- Dengan reCAPTCHA v3, pengunjung yang mendapat skor di bawah `MinScore` (0,5) tidak memiliki puzzle sebagai cadangan dan akan terus gagal sampai pemblokirannya kedaluwarsa, jadi jangan mengandalkannya saja untuk halaman yang wajib dapat diakses orang.
- Skrip para penyedia harus diizinkan oleh Content-Security-Policy Anda; berikan nonce halaman di `captcha.FormOptions.Nonce` (opsi `FormOptions` pada middleware).

Driver buatan Anda sendiri mengimplementasikan `captcha.Captcha`: `Form` mengembalikan field yang dimasukkan ke formulir, `Verify` memeriksa field yang dikirimkan. Implementasikan juga `captcha.HasStyles` jika driver tersebut memerlukan stylesheet.

## Token yang di-host sendiri {#self-hosted-tokens}

Ketiga driver yang di-host sendiri tidak menyimpan sesi: formulir membawa token yang terikat pada IP pengunjung, berlaku untuk satu kali percobaan dan dihabiskan di penyimpanan penghitung, serta ditandatangani dengan secret yang Anda berikan. Pada beberapa server, setiap server memerlukan secret yang sama dan penyimpanan penghitung yang sama; lihat [Penyimpanan](storage.md). Token dan jawaban dibandingkan dalam waktu konstan (*constant time*).

## Proof of work {#proof-of-work}

Proof of work mengikuti semangat [ALTCHA](https://altcha.org/): halaman memublikasikan SHA-256 dari salt acak dan sebuah angka rahasia, lalu skrip di browser mencoba angka demi angka sampai menemukannya, kemudian mengirimkan formulir; server memeriksa jawabannya dengan satu kali hash. Skripnya disisipkan langsung (*inline*) di halaman, termasuk di halaman HTTP; tidak ada berkas eksternal, cookie, maupun pelacakan.

- Yang dibuktikannya adalah bahwa klien menjalankan JavaScript; menghabiskan CPU bukanlah tujuannya. Penyelesai berbasis skrip (pencarian yang sama dalam kode native) hanya membayar beberapa milidetik per token, dan menyelesaikannya akan mengangkat tantangan serta mengatur ulang hitungan dari awal, sehingga klien semacam itu hanya tertahan oleh batas laju (rate limit) pada jawaban; eskalasi pun tidak menangkapnya. Untuk menghentikan scraper, gunakan CAPTCHA gambar, Turnstile, atau reCAPTCHA.
- `MaxNumber` menentukan tingkat kesulitan, yaitu jumlah angka terbanyak yang dicoba browser (1.000 hingga 10.000.000). Kasus terburuk pada nilai bawaan, 250.000: sekitar 0,3 detik di Chrome desktop, 1 hingga 1,5 detik di ponsel kelas menengah, dan sekitar 3 detik di ponsel lama kelas bawah; rata-ratanya separuh dari angka tersebut. Menggandakan `MaxNumber` akan menggandakan setiap waktu tersebut.
- Dengan Content-Security-Policy, halaman harus menyertakan nonce-nya, atau skripnya akan diblokir. CAPTCHA gambar tidak memerlukan skrip.

## Teka-teki geser {#slider-puzzle}

Teka-teki geser mengikuti interaksi [rc-slider-captcha](https://github.com/caijf/rc-slider-captcha): sebuah celah berbentuk kepingan jigsaw dipotong dari gambar, dan pengunjung menyeret kepingan ke dalamnya dengan mouse, jari, atau pena, atau menggerakkannya dengan tombol panah lalu menekan Enter atau tombolnya.

### Apa yang tidak dapat dicegahnya {#what-it-does-not-stop}

Keunggulannya dibandingkan CAPTCHA gambar hanyalah kemudahan penggunaan di layar sentuh, tidak lebih:

- **Tebakan buta.** Skrip yang tidak pernah melihat gambar dan mengirim nilai x sembarang dalam jangkauan akan lolos pada (2 × toleransi + 1) / jumlah posisi dari percobaannya: sekitar 5% pada nilai bawaan. Konstruktor menolak opsi di atas 6%.
- **Menemukan celah.** Celahnya terlihat jelas di gambar. Pencocokan templat (*template matching*), deteksi tepi (*edge detection*), atau model visi dapat menemukannya.
- **Seretan palsu.** Pemeriksaan seretan (minimal `MinDuration` ms; jejak pointer yang bukan garis lurus sempurna dengan kecepatan seragam) dilakukan oleh browser pengunjung, sehingga bot dapat mengirim apa pun yang lolos.

### Batas meleset {#the-miss-limit}

Yang menahan skrip adalah **batas meleset** (*miss limit*): setelah `MaxMisses` jawaban salah (3), sebuah klien, dihitung dengan cara yang sama seperti filter menghitungnya (satu alamat IPv4, atau satu jaringan IPv6 sebesar `IPv6Prefix` bit), harus menunggu hingga `MissWindow` detik (600) dan formulirnya menyebutkan berapa menit lagi. Hanya jawaban dengan token asli yang dihitung, sehingga tidak ada yang dapat mengunci alamat lain.

Biayanya: **semua orang di balik satu alamat dianggap satu klien.** Pengunjung di NAT operator seluler, di kantor, atau di /64 sebuah sekolah berbagi alamat tersebut; ketika salah satu dari mereka meleset tiga kali, setiap pengunjung yang diberi tantangan di sana harus menunggu. Naikkan `MaxMisses`, perpendek `MissWindow`, atur `MaxMisses` ke 0 untuk menonaktifkan batasnya, atau pilih driver lain untuk situs dengan banyak pengunjung di balik alamat bersama.

### Ukuran, gambar, dan biaya {#size-pictures-and-cost}

Gambarnya berukuran `Width` kali `Height` (320 kali 160) dan kepingannya `PieceSize` (50). Setiap formulir menggambar dua gambar, disisipkan sebagai URI `data:` (halaman berukuran sekitar 30 KB). `Backgrounds` menerima gambar milik Anda sendiri (jalur ke berkas JPEG, PNG, atau GIF), yang dipotong agar pas. Penggunaan pertama gambar berukuran besar akan mendekodenya; salinan yang diskalakan menjadi dua kali ukuran puzzle disimpan di dalam proses dan, dengan `CacheDirectory`, di disk untuk proses lain.

### Gaya dan aksesibilitas {#styles-and-accessibility}

Slider mengimplementasikan `captcha.HasStyles`: middleware menaruh `Styles()` di `<head>` halaman (`middleware.Page.Styles`); halaman buatan Anda sendiri harus melakukan hal yang sama. Pegangannya (*handle*) berupa `role="slider"` beserta nilainya, dan instruksi keyboard-nya dibacakan saat mendapat fokus. Pengunjung yang tidak dapat melihat gambar tidak dapat menyelesaikannya: sediakan tautan kontak di halaman tantangan Anda, atau driver lain.

## Lihat juga {#see-also}

- [Cara kerja](how-it-works.md#bans): pemblokiran sementara yang diangkat oleh CAPTCHA.
- [Middleware](middleware.md#the-pages): halaman tantangan.
