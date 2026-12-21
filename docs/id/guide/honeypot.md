# Honeypot {#honeypot}

[Semua dokumentasi](README.md)

Pemindai mengambil endpoint API dari skrip sebuah situs lalu mencobanya. Honeypot menyediakan sebagian endpoint untuk mereka temukan: URL umpan yang tampak seperti endpoint pembayaran, pesanan, dan akun, tersembunyi di dalam JavaScript hasil build Anda, dan tidak pernah diminta oleh manusia.

![Honeypot: TrapGenerator menulis jalur umpan ke shieldon-honeypot.json; proses build Anda menaruh kode umpan yang menyebut jalur tersebut di JavaScript hasil build; pemindai yang meminta URL umpan akan ditolak dan diblokir, sedangkan permintaan browser lintas situs ditolak dan dicatat di log tetapi secara bawaan tidak diblokir.](../../images/honeypot.svg)

## Menyiapkannya {#setting-it-up}

Buat berkas perangkap sekali dengan `honeypot.TrapGenerator` dan simpan dengan `honeypot.TrapFile`. Letakkan `checks.HoneypotRule` di alur inspeksi setelah aturan IP, aturan tersimpan, dan crawler tepercaya, lalu berikan `rules.RequestedBans` kepada firewall untuk menyimpan pemblokiran yang diminta oleh tahap tersebut:

```go
traps := honeypot.NewTrapFile("/var/lib/myapp/shieldon-honeypot.json")
if !traps.Exists() {
	// 12 traps from the default keywords, drawn with crypto/rand.
	set, err := honeypot.NewTrapGenerator(nil).Generate(12, honeypot.DefaultKeywords(), nil, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	if err := traps.Write(set); err != nil {
		log.Fatal(err)
	}
}

day := int64(86400) // nil bans for good
trapRule, err := checks.NewHoneypotRule(traps, checks.HoneypotConfig{BanSeconds: &day})
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), trapRule /* ... */)
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, nil, 64)))
```

Proses build Anda harus menaruh jalur-jalur tersebut ke dalam skrip Anda: `traps.Load().Traps()` mencantumkannya (`Load` mengembalikan nil jika berkas tidak ada atau tidak dapat dipakai, dan `Problem()` menjelaskan alasannya). Argumen ketiga generator dapat menolak jalur yang dilayani oleh aplikasi Anda. Setiap permintaan harus sampai ke firewall, baik yang memiliki rute maupun tidak, jadi bungkus seluruh router Anda dengan [middleware](middleware.md).

## Apa yang dilakukan perangkap {#what-a-trap-does}

Permintaan ke sebuah perangkap, dengan metode apa pun, akan ditolak dan alamatnya diblokir selama `BanSeconds` (satu hari secara bawaan; nil untuk selamanya, yang juga mendorongnya ke [firewall edge](edge-firewalls.md)). Permintaan tersebut dicatat di log dengan alasan `honeypot` dan dikirimkan sebagai [peringatan](alerts.md) `honeypot_ban`.

## Akses yang tidak berujung pemblokiran {#hits-that-do-not-ban}

Sebagian akses ditolak tanpa pemblokiran, sehingga tidak ada yang dapat mengarahkan honeypot kepada pengunjung Anda sendiri:

- Permintaan browser yang bukan berasal dari skrip milik situs itu sendiri: hanya permintaan dengan `Sec-Fetch-Site` `same-origin` (atau `none`), `Sec-Fetch-Dest` `empty`, `Sec-Fetch-Mode` `cors` (atau `same-origin`), dan tanpa `Sec-Purpose` yang diblokir. `<img>` di situs lain yang mengarah ke perangkap, tautan ke perangkap, serta `<a ping>` atau `<link rel=prefetch>` di HTML yang diunggah pengguna Anda tidak memblokir siapa pun. Permintaan tanpa satu pun header ini (pemindai, skrip, klien baris perintah) akan diblokir, kecuali jika mengirim `Sec-Purpose`.

  Header tersebut hanyalah pengakuan klien: pemindai yang mengirim `Sec-Fetch-Site: cross-site` pada setiap permintaan akan lolos dari pemblokiran (setiap permintaan ke perangkap tetap ditolak). `BanCrossSite: true` juga memblokir permintaan semacam itu, dengan konsekuensi membuka serangan yang dicegah oleh pengaturan bawaan: halaman apa pun yang dibuka pengunjung Anda dapat menaruh perangkap di dalam `<img>` sehingga mereka terblokir. Lihat [Memblokir permintaan yang dibuat untuk situs lain](cross-site-bans.md).
- Alamat internal (loopback, privat, CGNAT). Di balik proxy yang belum Anda beri tahukan kepada middleware, setiap klien akan tampak seperti proxy tersebut; memblokirnya berarti memblokir semua orang. Tetapkan proxy tepercaya Anda terlebih dahulu.
- Klien yang mengaku memakai user agent crawler tetapi tidak dapat diverifikasi oleh tahap crawler tepercaya hanya diblokir paling lama 10 menit (berikan daftar crawler di `Crawlers`, dengan tahap tersebut berada sebelum honeypot).

## Mengelola perangkap {#managing-the-traps}

Untuk mengganti perangkap, tulis berkas baru, build ulang front end Anda, lalu deploy keduanya bersamaan. Tahap ini membaca berkas perangkap yang baru atau diubah pada permintaan berikutnya. Sertakan berkas tersebut dalam deploy Anda, agar setiap server memiliki perangkap yang sama.

## Lihat juga {#see-also}

- [Probe pemindai](scanner-probes.md): tahap lain yang memblokir pemindai.
- [Cara kerja](how-it-works.md#bans).
