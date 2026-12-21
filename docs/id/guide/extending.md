# Memperluas Shieldon {#extending}

[Semua dokumentasi](README.md)

Shieldon dirancang untuk diperluas di beberapa titik yang sudah jelas. Halaman ini membahas cara menulis tahap Anda sendiri dan mendeskripsikannya untuk pemeriksaan urutan, meminta pemblokiran dari suatu tahap, menambahkan driver CAPTCHA, menambahkan pengaturan, serta mengganti penyimpanan dan kanal peringatan.

## Tahap Anda sendiri {#your-own-stage}

Implementasikan `inspection.Stage` (satu metode, `Inspect`) lalu berikan ke `inspection.NewInspectionPipeline` bersama tahap-tahap lainnya. Implementasikan juga `inspection.Resettable` jika tahap tersebut menghitung per pengunjung, sehingga CAPTCHA yang berhasil diselesaikan akan memulai hitungannya dari awal. Berikan `enums.ReasonCustomRule` pada putusannya dan sebutkan aturan mana yang cocok di bagian detail: log Anda akan mencatat keduanya, dan alasan bawaan tetap khusus untuk tahap-tahap bawaan.

```go
// BlockWpLoginProbes denies requests for WordPress's login page on a site
// that runs no WordPress.
type BlockWpLoginProbes struct{}

func (BlockWpLoginProbes) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	if strings.HasPrefix(visitor.NormalizedPath(), "/wp-login.php") {
		return inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, nil), nil
	}
	return nil, nil
}
```

Kembalikan `nil, nil` agar tahap berikutnya yang memutuskan, dan kembalikan error hanya ketika ada sesuatu yang gagal (penyimpanan, pencarian, atau context yang sudah selesai): error akan menghentikan alur inspeksi, dan middleware menjawab dengan 503. Jika tidak ada tahap yang memutuskan, putusan alur inspeksi adalah `inspection.Undecided()`, yang aksinya adalah izinkan: uji putusan dengan `IsAllowed()` atau `Action()`-nya, jangan pernah dengan membandingkannya dengan putusan buatan Anda sendiri. Baca jalur dengan `NormalizedPath()` (sudah didekode, dengan `//`, `.`, dan `..` sudah diresolusi) agar `/x/../wp-login.php` tidak bisa lolos.

Tahap biasa ditampilkan dengan nama tipenya (`inspection.TypeName`) dalam sebuah [tata letak](rule-components.md), dapat dipindahkan dan dimatikan di sana, dan tidak pernah dinilai oleh pemeriksaan urutan.

### Mendeskripsikan tahap Anda {#describing-your-stage}

Untuk memberinya id, nama, deskripsi, opsi, dan apa yang diputuskannya, implementasikan `inspection.DescribedStage` sebagai gantinya: `Describe` tidak boleh membaca receiver-nya, sehingga tahap yang dimatikan dapat dideskripsikan tanpa dibangun. Id adalah nama yang dipakai oleh urutan yang tersimpan (diawali satu huruf kecil, lalu huruf kecil, angka, `_`, `.`, dan `-`, paling banyak 64 karakter), jadi jangan mengubahnya setelah dirilis; [pemeriksaan urutan](rule-components.md#the-order-check) menilai tahap berdasarkan jenis, putusan, dan biayanya.

```go
// BlockCountries denies the countries Cloudflare names in CF-IPCountry.
// Trust that header only behind Cloudflare (httpx.ForEdge).
type BlockCountries struct {
	Blocked []string // ISO codes, such as "XX"
}

func (*BlockCountries) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:           "app.countries",
		Name:         "Countries",
		Description:  "Denies requests from the blocked countries, by Cloudflare's CF-IPCountry header.",
		Kind:         enums.StageKindRule,
		Verdicts:     []enums.Action{enums.ActionDeny},
		Cost:         enums.StageCostMemory,
		Settings:     []string{"app.countries."},
		Translations: map[string]inspection.Translation{"zh_TW": {Name: "國家"}},
	}
}

func (s *BlockCountries) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	country, _ := visitor.Header("CF-IPCountry")
	if slices.Contains(s.Blocked, strings.ToUpper(country)) {
		return inspection.Deny(enums.ReasonCustomRule, "country "+country, nil, nil), nil
	}
	return nil, nil
}
```

Apa yang dijanjikan deskripsi benar-benar diandalkan: `Verdicts` mencantumkan setiap aksi yang dapat dikembalikan `Inspect`, dan `enums.StageCostMemory` menjanjikan bahwa `Inspect` hanya membaca permintaan dan tidak memiliki efek samping (tanpa penyimpanan, tanpa penghitung, tanpa jaringan), karena [dry run (simulasi tanpa perubahan)](rule-components.md#try-a-request) akan menjalankannya pada permintaan rekaan. `Settings` mencantumkan prefiks kunci dari pengaturan yang menjadi opsinya (tambahkan ke [skema Anda](#your-own-settings)). `inspection.NewStageDescription` memeriksa sebuah deskripsi dan mengembalikan error yang akan ditimbulkan oleh deskripsi yang salah.

### Meminta pemblokiran {#asking-for-a-ban}

Suatu tahap dapat meminta firewall memblokir pengunjung, seperti yang dilakukan honeypot dan probe pemindai: kembalikan putusan tolak beserta `inspection.BanRequest`, dan deskripsikan tahap tersebut dengan `Bans: true` agar pemeriksaan urutan memberi peringatan ketika tahap itu berjalan di atas tahap yang meloloskan pengunjung.

```go
ban, err := inspection.BanFor(3600)
if err != nil {
	log.Fatal(err)
}
ban, err = ban.WaitingFor(3, 600) // the third such request within 600 seconds
if err != nil {
	log.Fatal(err)
}
verdict := inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, &ban)
```

`inspection.BanForGood()` memblokir secara permanen. Firewall menyimpan pemblokiran melalui `rules.RequestedBans` yang Anda berikan dengan `shieldon.WithRequestedBans`; dengan penyimpanan penghitung, firewall menghitung permintaan yang ditunggu oleh suatu pemblokiran. Alamat internal tidak pernah diblokir. Pemblokiran tersebut [diperingatkan](alerts.md) sebagai `stage_ban`; pemblokiran permanen didorong ke [firewall edge](edge-firewalls.md).

## CAPTCHA Anda sendiri {#your-own-captcha}

Implementasikan `captcha.Captcha`: `Form(ctx, visitor, options)` mengembalikan field dan skrip yang masuk ke dalam formulir tantangan, dengan setiap nilai sudah di-escape, dan `Verify(ctx, visitor, input)` melaporkan apakah field yang dikirim berhasil menyelesaikannya; error apa pun dianggap gagal, tidak pernah lolos. Jangan simpan state apa pun di antara kedua pemanggilan tersebut, karena formulir dan jawabannya bisa sampai ke server yang berbeda. Berikan driver tersebut ke middleware sebagai `Options.Captcha`.

Driver yang formulirnya membutuhkan gaya juga mengimplementasikan `captcha.HasStyles`; middleware menempatkannya di `<head>` halaman beserta nonce CSP (lihat [Middleware](middleware.md#the-pages)). Gunakan `options.TextOr(key, def)` untuk teks-teksnya, dengan kunci di bawah prefiksnya sendiri, agar halaman dapat menerjemahkannya.

## Pengaturan Anda sendiri {#your-own-settings}

Tambahkan pengaturan Anda sendiri ke skema agar dapat disunting saat runtime, dengan validasi seperti pengaturan Shieldon:

```go
blocked, err := settings.NewSetting("app.countries.blocked", enums.SettingTypeStrings, settings.Bounds{})
if err != nil {
	log.Fatal(err)
}
schema := settings.DefaultSchema().With(blocked)
```

`settings.Bounds` menerima nilai minimum dan maksimum untuk bilangan bulat, pola untuk string, atau daftar pilihan.

## Penyimpanan dan kanal lainnya {#other-stores-and-channels}

- Setiap penyimpanan adalah sebuah interface: `rules.RuleRepository`, `contracts.CounterStore`, `logs.Repository`, `contracts.SettingsRepository`, `edge.StateRepository`, dan `components.Repository`. Implementasikan salah satunya untuk menyimpan state tersebut di tempat lain; [Penyimpanan](storage.md) mencantumkan yang sudah disertakan. `cachestore.NewCounterStore` menerima `contracts.Cache` apa pun (`Get`, `Set` dengan TTL, `Delete`), yang biasanya lebih sedikit pekerjaannya daripada membuat penyimpanan penghitung sendiri.
- Untuk kanal peringatan lain, implementasikan `alerts.Sender` dan berikan ke `alerts.NewChannels` sebagai `alerts.Channel{Name: "...", Sender: ...}`; untuk mengirim melalui klien HTTP lain, implementasikan `alerts.WebhookPoster`. Lihat [Peringatan](alerts.md#channels).
- Event (paket `events`) dikirim ke `contracts.EventDispatcher` apa pun; `dispatch.New` adalah yang sudah disertakan. Lihat [Cara kerja](how-it-works.md#events).

## Lihat juga {#see-also}

- [Cara kerja](how-it-works.md): alur inspeksi tempat tahap Anda bergabung.
- [Komponen aturan](rule-components.md): pemeriksaan urutan dan dry run.
- [Tanpa middleware](without-middleware.md): menindaklanjuti putusan sendiri.
