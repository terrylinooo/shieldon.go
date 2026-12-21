# Memblokir permintaan yang dibuat untuk situs lain {#ban-requests-made-for-other-sites}

[Semua dokumentasi](README.md)

[Honeypot](honeypot.md) dan [probe pemindai](scanner-probes.md) memblokir klien yang meminta URL yang tidak pernah diminta oleh pengunjung situs Anda. Halaman ini menjelaskan mengapa permintaan yang dibuat browser untuk situs lain secara bawaan ditolak tetapi tidak diblokir, apa saja yang tertangkap oleh sakelar yang ikut memblokir permintaan semacam itu, dan apa risikonya.

## Risikonya {#the-risk}

Kedua jenis URL tersebut bersifat publik, sehingga siapa pun dapat menyematkannya di sebuah halaman: sebuah `<img src="https://your-site/.env">` di forum membuat browser setiap pembaca memintanya, dari alamat pembaca itu sendiri. Jika permintaan semacam itu diblokir, halaman mana pun dapat membuat pengunjung Anda terblokir.

## Apa yang dikirim browser {#what-browsers-send}

Browser menyatakan asal sebuah permintaan melalui `Sec-Fetch-Site`:

| Nilai | Permintaan |
|---|---|
| `same-origin` | Dari halaman Anda sendiri. |
| `none` | Alamat yang diketik langsung, atau bookmark. |
| `same-site` | Dari origin lain di situs yang sama (subdomain saudara). |
| `cross-site` | Dari situs lain mana pun. |

Secara bawaan, permintaan yang dibuat untuk situs atau origin lain (`cross-site` atau `same-site`) ditolak dan dicatat di log, tetapi tidak memblokir siapa pun. Setiap tahap memiliki sakelar untuk ikut memblokirnya: `BanCrossSite` di `checks.HoneypotConfig` dan di `checks.ProbeConfig` (pengaturan runtime `honeypot.ban_cross_site` dan `probes.ban_cross_site`), keduanya bernilai false secara bawaan:

```go
config := checks.DefaultProbeConfig()
config.BanCrossSite = true
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
```

## Sakelarnya {#the-switch}

- **Mati** (bawaan): tidak ada yang dapat membuat pengunjung Anda diblokir dengan menyematkan URL tersebut. Namun, header ini hanyalah pengakuan klien, sehingga pemindai yang mengirim `Sec-Fetch-Site: cross-site` di setiap permintaan akan ditolak setiap kali tetapi tidak pernah diblokir.
- **Hidup**: pemindai semacam itu akan diblokir, begitu pula setiap pengunjung yang browsernya dibuat oleh suatu halaman untuk meminta URL tersebut (gambar, ping tautan, prefetch, tautan yang diikuti), di situs mana pun, selama halaman itu masih ada.

Sakelar ini hanya menangkap pemindai naif yang memalsukan `cross-site`. Pemindai yang mengirim header seperti alamat yang diketik langsung (`Sec-Fetch-Site: none` dengan `Sec-Fetch-Dest: document`) akan ditolak dan dicatat di log setiap kali tetapi tidak pernah diblokir, apa pun posisi sakelarnya: orang yang menempelkan URL tersebut mengirim header yang sama.

## Mengapa ada dua sakelar {#why-there-are-two-switches}

Sakelarnya dipisahkan karena taruhannya pun berbeda. Jalur probe diketahui semua orang, sehingga halaman mana pun dapat menyematkannya. Perangkap honeypot tersembunyi di dalam skrip Anda, dan sebuah halaman harus membaca bundle Anda terlebih dahulu untuk menemukannya; menyalakan sakelar honeypot lebih kecil risikonya. Biarkan sakelar probe tetap mati kecuali pemindai semacam itu lebih merepotkan Anda daripada risiko tersebut.

Browser yang terlalu lama untuk mengirim `Sec-Fetch-*` (Safari sebelum 2023) tetap diblokir dalam kedua kondisi, sama seperti pemindai.

## Lihat juga {#see-also}

- [Honeypot](honeypot.md#hits-that-do-not-ban): permintaan lain yang ditolak honeypot tanpa pemblokiran.
- [Probe pemindai](scanner-probes.md#hits-that-do-not-ban).
