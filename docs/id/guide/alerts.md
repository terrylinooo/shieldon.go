# Peringatan {#alerts}

[Semua dokumentasi](README.md)

Paket `alerts` mengirim peringatan pemblokiran ke Slack, Discord, dan Telegram melalui `contracts.HTTPClient` apa pun (`*http.Client` termasuk salah satunya). Paket ini dilengkapi perlindungan banjir notifikasi dan dapat menahan peringatan sampai handler Anda selesai.

## Penyiapan {#setting-it-up}

```go
clk := clock.System{}
var ruleStore rules.RuleRepository // your rule store
var counters *sqlstore.CounterStore // your counter store
var pipeline *inspection.InspectionPipeline

// nil: an http.Client with a short timeout that follows no redirects.
poster := alerts.NewHTTPWebhookPoster(nil)
// Only the channels you configured; a malformed one is logged and left out.
channels := alerts.FromSettings(poster, map[string]string{
	"slack_webhook_url":   os.Getenv("SHIELDON_SLACK_WEBHOOK_URL"),
	"discord_webhook_url": os.Getenv("SHIELDON_DISCORD_WEBHOOK_URL"),
	"telegram_bot_token":  os.Getenv("SHIELDON_TELEGRAM_BOT_TOKEN"),
	"telegram_chat_id":    os.Getenv("SHIELDON_TELEGRAM_CHAT_ID"),
}, nil, nil)

throttleConfig := alerts.DefaultThrottleConfig() // one alert per kind every 10 minutes
throttle, err := alerts.NewThrottle(counters, clk, throttleConfig)
if err != nil {
	log.Fatal(err)
}
composer, err := alerts.NewComposer(alerts.ComposerConfig{Site: "example.com", TimeZone: "Asia/Taipei"})
if err != nil {
	log.Fatal(err)
}
send, err := alerts.Throttled(channels, throttle, alerts.BanAlertsConfig{
	Writer: composer,
	Kinds:  []enums.AlertKind{enums.AlertKindBanEscalated, enums.AlertKindTemporaryBan, enums.AlertKindManualBan},
})
if err != nil {
	log.Fatal(err)
}
deferred := alerts.NewDeferredAlerts(send)

// The alerts' listeners and your own, such as a log of blocked visitors.
logBlocked := dispatch.On(func(_ context.Context, e *events.VisitorBlocked) error {
	slog.Info("shieldon blocked a visitor", "ip", e.Visitor.IP())
	return nil
})
dispatcher := dispatch.New(append(deferred.Listeners(), logBlocked)...)

bans, err := rules.NewTemporaryBans(ruleStore, clk, 3600)
if err != nil {
	log.Fatal(err)
}
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatcher), shieldon.WithTemporaryBans(bans))
ban := actions.NewBanIP(ruleStore, clk, dispatcher) // manual bans alert too
_, _ = firewall, ban
// Pass deferred as middleware.Options.Alerts; from a scheduled job,
// send.Flush(ctx) sends the summaries no later ban brings.
```

Kemudian berikan `deferred` ke [middleware](middleware.md) sebagai `Options.Alerts`. Peringatan dari suatu permintaan baru dikirim setelah handler Anda selesai dan middleware mem-flush respons, sehingga pengunjung sudah menerima halamannya sebelum kanal-kanal dihubungi. Tanpa middleware, panggil `deferred.Begin(ctx)` sebelum firewall. Setelah respons ditulis, panggil `http.NewResponseController(w).Flush()`, lalu `deferred.Send(ctx)`. Alasannya, net/http menahan respons berukuran kecil di buffernya sampai handler selesai, sehingga tanpa flush, klien harus menunggu kanal-kanal tersebut.

## Kanal {#channels}

- `alerts.FromSettings` hanya membangun kanal yang Anda konfigurasikan: kanal yang pengaturannya kosong atau tidak ada tidak akan disertakan. Kanal yang pengaturannya keliru (URL `http://`, token yang salah ketik) juga tidak disertakan dan dilaporkan ke argumen `report`-nya atau dicatat di log, sementara kanal lain dan permintaan tetap berjalan. Telegram memerlukan token sekaligus chat id-nya, dan `telegram_api_base` mengarahkannya ke server Bot API milik Anda sendiri.
- Jangan menaruh URL webhook dan token bot di dalam kode Anda karena keduanya adalah rahasia. Pengirim menyimpannya dalam `alerts.Secret`, yang tidak pernah mencetak isinya: `fmt` dan `slog` hanya menampilkan placeholder, sedangkan encoding JSON, teks, dan gob menolaknya. Error yang dikembalikan pengirim juga tidak pernah mengutipnya.
- Untuk layanan lain, implementasikan `alerts.Sender` dan berikan ke `alerts.NewChannels`. Untuk mengirim melalui klien HTTP lain, implementasikan `alerts.WebhookPoster`.
- Untuk memeriksa kanal, kirim pesan uji. Tulis pesannya dengan `composer.Test(time.Now())`, lalu `channels.Send(ctx, alert)` akan mengembalikan `Delivery` dari setiap kanal, beserta error-nya jika pengiriman gagal.
- Discord tidak akan me-mention siapa pun, apa pun isi teksnya. Telegram tidak punya pengaturan semacam itu, sehingga `@username` di dalam nama situs Anda akan mengirim notifikasi ke anggota tersebut.

## Jenis {#kinds}

Secara bawaan, `BanAlertsConfig.Kinds` hanya mencakup pemblokiran permanen (`enums.AlertKindBanEscalated`), sama seperti di PHP. Jenis lainnya adalah `AlertKindTemporaryBan`, `AlertKindManualBan`, `AlertKindHoneypotBan`, `AlertKindProbeBan`, dan `AlertKindStageBan`.

`alerts.Unthrottled` mengirim peringatan untuk setiap pemblokiran, sehingga banjir pemblokiran juga akan membanjiri kanal. Gunakan hanya untuk jenis yang tidak mungkin muncul dalam jumlah membanjir, misalnya jika hanya mencakup pemblokiran manual.

## Pembatasan pengiriman {#the-throttle}

- Dengan `alerts.Throttled`, setiap jenis mengirim paling banyak satu peringatan per jendela waktu (secara bawaan 10 menit). Sisanya diringkas menjadi "N pemblokiran lainnya selama periode ini", yang dikirim bersama peringatan pertama pada jendela berikutnya.
- Pembatas menghitung di penyimpanan penghitung, sehingga semua server yang memakai penyimpanan yang sama juga berbagi batas yang sama. Jendela waktunya tetap dan mengikuti jam (10.00, 10.10, ...), bukan dihitung sejak pemblokiran pertama. Dua pembatas pada satu penyimpanan akan berbagi hitungan, jadi berikan masing-masing `Scope`-nya sendiri.
- Ringkasan sebuah jendela dikirim bersama peringatan pertama pada jendela berikutnya. Agar ringkasan tetap terkirim meskipun tidak ada pemblokiran berikutnya, panggil `send.Flush(ctx)` dari tugas terjadwal setidaknya sekali per jendela. Bangun pembatas dalam tugas tersebut dengan cara yang sama seperti pada permintaan, yaitu dengan penyimpanan, `Window`, `Scope`, dan jenis yang sama. Ringkasan menunggu panggilan tersebut selama enam jendela (satu jam); naikkan `Lookback` untuk menyimpannya lebih lama.
- Ketika penyimpanan gagal, tidak ada peringatan yang dikirim karena mengirim tanpa hitungan dapat membanjiri kanal. Kegagalannya tetap dilaporkan.
- Tidak ada yang dicoba ulang. Kegagalan dilaporkan ke `BanAlertsConfig.Report` atau ke logger, dengan menyebutkan kanal dan jawaban dari layanan tersebut, tanpa pernah menyertakan rahasia.

## Redaksi pesan {#wording}

`alerts.ComposerConfig` menerima nama dan alamat situs, zona waktu, serta `Messages` (dengan kunci yang sama seperti `alerts.DefaultMessages()`). Untuk terjemahan, Anda dapat memberikan `MessagesFunc` sebagai gantinya, yang dipanggil setiap kali peringatan ditulis. Pesan selalu berupa teks biasa di semua kanal: Slack menerima blok teks biasa, Markdown di Discord di-escape, dan Telegram tidak memakai format apa pun. Untuk redaksi buatan Anda sendiri, implementasikan `alerts.Writer`.

## Lihat juga {#see-also}

- [Middleware](middleware.md#alerts-after-the-response).
- [Cara kerja](how-it-works.md#events): event yang memicu peringatan.
