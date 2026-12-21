# Konfigurasi {#configuration}

[Semua dokumentasi](README.md)

Shieldon for Go tidak memiliki berkas konfigurasi: setiap tahap, penyimpanan, dan opsi berupa argumen konstruktor atau struct konfigurasi, sehingga diperiksa oleh compiler. Halaman ini mencantumkan opsi dan nilai bawaan setiap tahap, lalu pengaturan runtime yang dapat diubah oleh halaman admin buatan Anda selama situs berjalan, aksi untuk memblokir dan mengizinkan alamat, serta halaman yang ditampilkan kepada pengunjung beserta terjemahannya.

## Tahap-tahap {#the-stages}

Setiap tahap menerima opsinya melalui konstruktor; fungsi `Default...Config()` mengembalikan nilai bawaan proyek PHP, yang dapat Anda ubah per field. Tahap yang tidak Anda bangun tidak memakan biaya apa pun.

| Tahap | Konstruktor | Opsi dan nilai bawaan |
|---|---|---|
| Aturan IP | `checks.NewIPRule(allow, deny, denyAll)` | Alamat dan rentang CIDR, IPv4 dan IPv6. Daftar izin selalu menang; `denyAll` menolak semua pihak yang tidak diizinkan. |
| Daftar aturan | `checks.NewRuleListRule(ruleStore, clk, escalation)` | `escalation` bernilai nil: tidak pernah melakukan eskalasi; pointer ke `rules.DefaultEscalation()` memblokir selamanya pada permintaan ke-10, masing-masing paling lama 5 detik setelah permintaan sebelumnya, dan jeda 1.800 detik mengulang hitungan dari awal. |
| Crawler tepercaya | `checks.NewTrustedBotRule(resolver, counters, clk, cfg)` | `checks.DefaultTrustedBotConfig()`: Google, Bing, Yahoo, Yandex, Facebook, dan Twitter; peniru ditolak; 10 pencarian per klien dan 100 secara keseluruhan per menit; klien yang terverifikasi diingat selama satu jam dan peniru selama 5 menit. |
| Honeypot | `checks.NewHoneypotRule(traps, cfg)` | `checks.DefaultHoneypotConfig()`: pemblokiran selama satu hari, permintaan lintas situs tidak diblokir. Lihat [Honeypot](honeypot.md). |
| Probe pemindai | `checks.NewProbeRule(catalogue, cfg)` | `checks.DefaultProbeConfig()`: pemblokiran selama satu hari pada probe ketiga dalam 10 menit, permintaan lintas situs tidak diblokir. Lihat [Probe pemindai](scanner-probes.md). |
| User agent | `checks.NewUserAgentRule(deny, denyEmpty)` | Potongan user agent yang ditolak, dan apakah user agent kosong ditolak. |
| Header | `checks.NewHeaderRule(deny, require)` | `[]checks.HeaderFragments` yang ditolak, dan nama header yang wajib dimiliki oleh permintaan. |
| Reverse DNS | `checks.NewRDNSRule(resolver, deny, requireHostname, requireForwardMatch)` | Domain yang ditolak, dan apakah klien wajib memiliki nama host yang meresolvasi kembali ke IP-nya. Mati dalam nilai bawaan PHP. |
| Frekuensi | `filters.NewFrequencyFilter(counters, clk, cfg)` | `filters.DefaultFrequencyConfig()` mematikan semua batas; atur `PerSecond`, `PerMinute`, `PerHour`, dan `PerDay` (`*int`). PHP memakai 5, 60, 1.000, dan 5.000. |
| Cookie | `filters.NewCookieFilter(counters, clk, cfg)` | `filters.DefaultCookieConfig()`: cookie `ssjd=1`, 5 permintaan tanpa cookie tersebut per jam. Lihat [Cookie JavaScript](javascript-cookie.md). |
| Referer | `filters.NewRefererFilter(counters, clk, cfg)` | `filters.DefaultRefererConfig()`: 10 permintaan tanpa `Referer` per jam. |
| Sesi per klien | `filters.NewMultiSessionFilter(counters, cfg)` | `filters.DefaultMultiSessionConfig()`: 5 sesi per jam per klien. |
| Pengunjung online | `filters.NewSessionLimitFilter(counters, cfg)` | `filters.DefaultSessionLimitConfig()`: 1.000 pengunjung, masing-masing dianggap online selama 300 detik setelah permintaan terakhirnya. |

Setiap filter, crawler tepercaya, dan pemblokiran yang menunggu beberapa permintaan menghitung klien IPv6 berdasarkan jaringannya: `IPv6Prefix` dalam konfigurasi setiap filter dan crawler tepercaya, serta argumen terakhir `rules.NewRequestedBans` untuk pemblokiran yang menunggu, `/64` secara bawaan.

Firewall menerima pemblokiran yang menyusul suatu putusan sebagai opsi:

```go
bans, err := rules.NewTemporaryBans(ruleStore, clk, rules.DefaultTemporaryBanSeconds) // an hour
if err != nil {
	log.Fatal(err)
}
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithTemporaryBans(bans),
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)),
)
```

`WithEvents` menambahkan dispatcher ([Cara kerja](how-it-works.md#events)), dan `WithClock` menambahkan jam untuk pengujian (`clock.NewFrozenAt`).

## Pengaturan runtime {#run-time-settings}

Panel admin proyek PHP mengubah firewall selama situs berjalan: pemblokiran, izin, batas, dan urutan tahap. Panel tersebut merupakan fitur Laravel, tetapi yang dipanggilnya adalah Core, dan modul ini mem-port semuanya: paket `settings` menyimpan apa yang diedit oleh halaman Settings, dan paket `actions` melakukan apa yang dilakukan tombol-tombol panel. Bangun halaman admin, CLI, atau API Anda sendiri di atasnya.

`settings.DefaultSchema()` mencantumkan setiap pengaturan yang diedit oleh panel PHP (`filters.frequency.per_minute`, `bans.temporary_seconds`, `rules.ip.allow`, `captcha.driver`, field milik penyedia edge, ...), masing-masing bertipe dan memiliki batas nilai. `With` menambahkan pengaturan Anda sendiri. `settings.Resolve` melapiskan nilai yang tersimpan di atas konfigurasi statis Anda, dan hasilnya dibaca dengan getter bertipe:

```go
ctx := context.Background()
var db *sqlstore.Database // your database
store := sqlstore.NewSettingsRepository(db)
schema := settings.DefaultSchema()
static := map[string]any{"filters": map[string]any{"frequency": map[string]any{"per_minute": 60}}}

box, err := settings.NewAESGCMBox([]byte(os.Getenv("SHIELDON_SETTINGS_KEY"))) // 32 bytes
if err != nil {
	log.Fatal(err)
}
update := actions.NewUpdateSettings(store, schema, actions.UpdateSettingsConfig{Static: static, Secrets: box})
current, err := update.Update(ctx, map[string]any{"filters.frequency.per_minute": 30}, nil)
if err != nil {
	log.Fatal(err) // an *settings.InvalidSettingError names the setting
}
perMinute, err := current.NullableInt("filters.frequency.per_minute", nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(*perMinute)
```

- Nilai yang ditolak oleh skema mengembalikan `*settings.InvalidSettingError` yang `Key`-nya menyebutkan nama pengaturan tersebut, membungkus `settings.ErrInvalidSetting`.
- Kredensial (rahasia milik penyedia edge) hanya disimpan dalam keadaan tersegel oleh `settings.SecretBox`. `settings.NewAESGCMBox` menyegel dengan AES-256-GCM menggunakan kunci 32 byte yang Anda simpan di luar basis data; `Settings.Secret` membukanya. Nilai yang disegel dengan kunci lain akan terbaca sebagai `settings.ErrUnreadableSecret`, tidak pernah sebagai data acak.
- Layanan PHP dan layanan Go yang berbagi tabel pengaturan tidak dapat membuka kredensial satu sama lain: PHP menyegel dengan encrypter Laravel, sedangkan `AESGCMBox` dengan `aesgcm1:` + AES-256-GCM. Berikan keduanya `SecretBox` yang dapat dibuka oleh keduanya (misalnya, yang memanggil KMS yang sama), atau simpan kredensial dalam konfigurasi statis; pengaturan biasa dibagikan apa adanya.
- `UpdateSettingsConfig.Check` menjalankan pemeriksaan buatan Anda sendiri terhadap pengaturan yang akan disimpan, dan dapat menolaknya.
- Bangun ulang tahap-tahap dari pengaturan yang sudah di-resolve setiap kali pengaturan berubah; firewall sendiri tidak menyimpan pengaturan apa pun.

## Aksi {#actions}

Setiap aksi menerima penyimpanannya melalui konstruktor, mengirimkan event-nya (dispatcher nil jika tidak ada), dan memvalidasi masukannya (error membungkus `actions.ErrInvalidArgument`):

| Aksi | Fungsinya | Event |
|---|---|---|
| `NewBanIP(...).Ban(ctx, ip)`, `.BanFor(ctx, ip, seconds)` | Memblokir alamat, selamanya atau untuk sementara waktu. | `IPBanned` |
| `NewUnbanIP(...).Unban(ctx, ip)` | Mengangkat pemblokiran. | `IPUnbanned` |
| `NewAllowIP(...).Allow(ctx, ip)`, `.AllowFor(...)` | Mengizinkan alamat melewati setiap tahap. | `IPAllowed` |
| `NewRevokeAllow(...).Revoke(ctx, ip)` | Mencabut izin. | `AllowRevoked` |
| `NewResetCounters(...).Reset(ctx, ip)` | Mengulang hitungan klien dari awal. | `CountersReset` |
| `NewResolveChallenge(...).Resolve(...)` | Memeriksa jawaban CAPTCHA dan mengangkat pemblokiran sementara. | `CaptchaPassed` |
| `NewPruneExpired(...).Prune(ctx, &days)` | Menghapus aturan yang kedaluwarsa dan log lama. | `ExpiredPruned` |
| `NewUpdateSettings(...).Update(ctx, values, forget)` | Memvalidasi dan menyimpan pengaturan. | `SettingsUpdated` |
| `NewArrangePipeline(...).Arrange(...)` | Menyimpan urutan tahap dan status aktifnya, setelah pemeriksaan urutan. | `SettingsUpdated` |
| `NewKeepOffEdge(...).Keep(ctx, ranges)` | Menjauhkan rentang alamat dari daftar edge. | `SettingsUpdated` |
| `NewSyncEdge(...).Sync(ctx, dryRun)` | Menjalankan sinkronisasi edge dan mencatatnya. | `EdgeSynced` |

Pemblokiran manual tidak pernah dapat diangkat oleh CAPTCHA, dan dengan atau tanpa kedaluwarsa, pemblokiran tersebut didorong ke [edge firewall](edge-firewalls.md).

## Halaman dan terjemahan {#pages-and-translations}

[Middleware](middleware.md#the-pages) menulis halaman blokir (403, atau 503 untuk antrean) dan halaman tantangan dengan `middleware.DefaultRender`, berupa halaman sederhana berbahasa Inggris. Untuk menyesuaikan dengan tampilan dan bahasa situs Anda:

- `Options.Render` menerima `middleware.RenderFunc` yang menulis halaman-halaman tersebut dengan templat Anda sendiri, berdasarkan `middleware.Page`.
- `Options.FormOptions` mengembalikan, per permintaan, bahasa CAPTCHA (`Locale`, seperti `zh_TW`), nonce CSP halaman, dan teks CAPTCHA berdasarkan kunci (`image.label`, `pow.working`, `slider.hint`, ...); kunci yang tidak ada akan kembali ke teks bahasa Inggris milik driver. Bahasa dan nonce yang sama juga diteruskan ke halaman.
- [Peringatan](alerts.md#wording) mengambil susunan katanya dari `alerts.ComposerConfig.Messages` atau `MessagesFunc`.

## Lihat juga {#see-also}

- [Cara kerja](how-it-works.md): apa yang diputuskan setiap tahap.
- [Komponen aturan](rule-components.md): urutan tahap saat runtime.
- [Memperluas Shieldon](extending.md#your-own-settings): pengaturan buatan Anda sendiri.
