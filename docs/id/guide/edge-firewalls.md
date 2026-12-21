# Firewall edge {#edge-firewalls}

[Semua dokumentasi](README.md)

Shieldon menentukan siapa yang diblokir; firewall edge (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) dapat menjatuhkan klien tersebut sebelum mereka mencapai server Anda. Paket `edge` mendorong pemblokiran permanen ke sana. Tidak diperlukan SDK cloud: driver berkomunikasi dengan REST API milik penyedia melalui `*http.Client` apa pun, dan menandatangani permintaannya sendiri (AWS SigV4, JWT akun layanan Google, kredensial klien Azure).

- [Apa yang didorong](#what-is-pushed)
- [Menjalankan sinkronisasi](#running-the-sync)
- [Penyedia](#providers)
- [IP asli klien di balik edge](#the-real-client-ip-behind-an-edge)

## Apa yang didorong {#what-is-pushed}

- **Pemblokiran permanen dan pemblokiran manual**: setiap pemblokiran manual (dengan atau tanpa kedaluwarsa), pemblokiran sementara yang dieskalasi menjadi pemblokiran permanen, serta pemblokiran selamanya yang diminta oleh suatu tahap. Pemblokiran yang diminta oleh tahap dengan kedaluwarsa tidak didorong.
- **Pemblokiran sementara tetap berada di aplikasi.** Firewall memberikan tantangan kepada pengunjung tersebut, dan menyelesaikan CAPTCHA akan mengangkat pemblokirannya, sesuatu yang tidak akan pernah bisa dilakukan oleh klien yang sudah dijatuhkan di edge.
- **Pemblokiran manual didahulukan, lalu yang paling baru, hingga batas tertentu** (`maxEntries` milik `NewDesiredBlocklist`), sehingga pemblokiran otomatis tidak pernah menggeser tempat pemblokiran manual. Jaga batas tersebut agar tetap di dalam limit penyedia.

Sebuah entri tidak pernah didorong jika ada alamatnya yang beririsan dengan rentang khusus (privat, loopback, link-local, CGNAT, dokumentasi, multicast, reserved), dengan daftar `neverBlock` yang Anda berikan ke `edge.NewSafety` (server, load balancer, kantor Anda), dengan daftar izin IP (`allowed`), atau dengan crawler yang telah diverifikasi oleh tahap crawler tepercaya (berikan `trustedBotRule.IsVerified` sebagai argumen ketiga `NewSafety`).

## Menjalankan sinkronisasi {#running-the-sync}

Setiap kali dijalankan, sinkronisasi membaca daftar milik penyedia, membandingkannya dengan pemblokiran yang seharusnya ada di sana, lalu menerapkan selisihnya, sehingga pemblokiran yang sudah diangkat maupun yang kedaluwarsa keluar dari daftar, dan proses yang gagal, gangguan layanan, atau suntingan manual akan dibereskan oleh proses berikutnya. Shieldon menghapus apa pun yang tidak ditaruhnya sendiri, jadi **berikan Shieldon daftar khusus miliknya sendiri**, yang diblokir oleh satu aturan WAF. Jalankan dari cron, misalnya setiap lima menit, dan jangan pernah di jalur permintaan:

```go
ctx := context.Background()
var ruleStore rules.RuleRepository // your rule store

safety, err := edge.NewSafety([]string{"198.51.100.10", "2001:db8::10"}, []string{"127.0.0.1"}, nil)
if err != nil {
	log.Fatal(err)
}
desired, err := edge.NewDesiredBlocklist(ruleStore, safety, 5000)
if err != nil {
	log.Fatal(err)
}
providers := edge.FromSettings(edge.NewHTTPSender(nil), map[string]any{
	"cloudflare_api_token":  os.Getenv("SHIELDON_CLOUDFLARE_API_TOKEN"),
	"cloudflare_account_id": os.Getenv("SHIELDON_CLOUDFLARE_ACCOUNT_ID"),
	"cloudflare_list_id":    os.Getenv("SHIELDON_CLOUDFLARE_LIST_ID"),
}, nil, nil)
sync, err := edge.NewSync(desired, providers)
if err != nil {
	log.Fatal(err)
}
dryRun := len(os.Args) > 1 && os.Args[1] == "--dry-run"
for _, result := range sync.Run(ctx, dryRun) {
	fmt.Println(result.Summary())
}
```

- `Run` tidak pernah gagal secara keseluruhan: `edge.SyncResult` milik setiap penyedia menyebutkan apa yang berubah dan, jika gagal, apa penyebabnya, dengan kredensial disamarkan. `dryRun` (dry run, simulasi tanpa perubahan) menghitung selisihnya tanpa mengubah apa pun.
- Jalankan hanya satu sinkronisasi pada satu waktu untuk setiap daftar.
- `actions.SyncEdge` menjalankan sinkronisasi yang sama, mencatat setiap hasilnya di penyimpanan status edge (`sqlstore.NewEdgeStateRepository`), dan mengirimkan event `events.EdgeSynced`. `actions.KeepOffEdge` menambahkan rentang ke pengaturan `edge.never_block` yang tersimpan.

## Penyedia {#providers}

`edge.FromSettings` membangun driver dari pengaturan datar, sebagaimana diperoleh dari environment; penyedia yang semua pengaturannya kosong akan dilewati, sedangkan penyedia yang diatur tetapi formatnya salah akan dilewati dan dilaporkan. Langkah penyiapan dan batasan di bawah ini ditetapkan oleh masing-masing penyedia; tautannya tersedia di [panduan firewall edge](https://terrylinooo.github.io/shieldon/3.x/edge-firewalls.html#providers) proyek PHP.

### Cloudflare {#cloudflare}

Satu **daftar IP** tingkat akun, yang digunakan oleh satu **aturan kustom WAF** di setiap zona.

1. Buat daftar kustom bertipe IP di akun, misalnya `shieldon_bans`. Jangan gunakan daftar ini untuk keperluan lain.
2. Tambahkan aturan kustom WAF ke zona, dengan ekspresi `ip.src in $shieldon_bans` dan aksi Block.
3. Buat token API dengan satu izin saja, yaitu **Account Filter Lists Edit**, untuk akun tersebut.
4. Atur `cloudflare_api_token`, `cloudflare_account_id`, dan `cloudflare_list_id`.

Daftar IP menerima rentang IPv4 dari /8 hingga /32 dan IPv6 dari /12 hingga /128. Jumlah item di seluruh daftar kustom: 10.000 pada paket Free, Pro, dan Business, serta 500.000 pada Enterprise.

### AWS WAF {#aws-waf}

Dua **IP set**, satu `IPV4` dan satu `IPV6`, yang masing-masing dirujuk oleh aturan Block di web ACL.

1. Buat IP set di Region milik web ACL (untuk CloudFront, gunakan scope `CLOUDFRONT` di `us-east-1`). Jangan gunakan set ini untuk keperluan lain.
2. Tambahkan aturan ke web ACL: pencocokan "IP set" pada setiap set, dengan aksi Block.
3. Buat identitas IAM untuk sinkronisasi yang hanya diizinkan melakukan `wafv2:GetIPSet` dan `wafv2:UpdateIPSet` pada ARN kedua set tersebut.
4. Atur `aws_access_key_id`, `aws_secret_access_key`, `aws_region`, `aws_ipv4_set_name` beserta `aws_ipv4_set_id`, `aws_ipv6_set_name` beserta `aws_ipv6_set_id`, dan `aws_scope` (`REGIONAL` sebagai bawaan, atau `CLOUDFRONT`). Jika memakai kredensial sementara, atur juga `aws_session_token`.

Setiap IP set menampung 10.000 alamat: jaga batasnya tetap di dalam 10.000 untuk setiap versi IP. Region Tiongkok dan Region terisolasi ditolak.

### Google Cloud Armor {#google-cloud-armor}

**Address group** Network Security (satu IPv4, satu IPv6), yang dirujuk oleh satu aturan deny dari kebijakan keamanan backend global. Fitur ini memerlukan Cloud Armor Enterprise.

1. Aktifkan Network Security API.
2. Buat grup-grup tersebut dengan `gcloud network-security address-groups create` (`--type IPv4` atau `IPv6`, `--purpose CLOUD_ARMOR`, serta sebuah `--capacity`).
3. Tambahkan aturan deny: `evaluateAddressGroup('shieldon-v4', origin.ip) || evaluateAddressGroup('shieldon-v6', origin.ip)`.
4. Buat akun layanan beserta kunci JSON, dengan peran kustom yang hanya memiliki `networksecurity.addressGroups.get`, `networksecurity.addressGroups.update`, dan `networksecurity.operations.get`.
5. Atur `google_credentials` (kunci JSON, atau path berkas yang menyimpannya), `google_ipv4_group` dan/atau `google_ipv6_group`, serta secara opsional `google_project_id` dan `google_location` (`global`).

### Azure WAF {#azure-waf}

Aturan kustom dengan kondisi `IPMatch` dalam kebijakan WAF **Front Door** atau **Application Gateway**. Driver mengelola aturan bernama `ShieldonBans1`, `ShieldonBans2`, ... dengan prioritas mulai dari 90 ke atas, dan membiarkan setiap aturan lain dalam kebijakan tersebut persis seperti saat dibacanya.

1. Biarkan prioritas `azure_first_priority` hingga `azure_first_priority + azure_max_rules - 1` tetap kosong di kebijakan.
2. Daftarkan sebuah aplikasi di Entra ID dengan client secret, lalu berikan service principal-nya, hanya pada kebijakan tersebut, izin `read` dan `write` untuk tipe kebijakan itu.
3. Atur `azure_tenant_id`, `azure_client_id`, `azure_client_secret`, `azure_subscription_id`, `azure_resource_group`, `azure_policy_name`, dan `azure_policy_type` (`front_door` sebagai bawaan, atau `application_gateway`).

Pada Front Door, driver mencocokkan `SocketAddr`, yaitu alamat yang tidak dapat dipalsukan oleh klien; baca klien dengan `httpx.ForEdge(enums.TrustedEdgeAzure, ...)`, yang membaca `X-Azure-SocketIP`, sehingga aturan dan firewall memakai alamat yang sama. `IPMatch` milik Application Gateway hanya menerima IPv4.

## IP asli klien di balik edge {#the-real-client-ip-behind-an-edge}

Di balik edge, koneksi datang dari edge: setiap pemblokiran akan jatuh pada alamat edge. Bangun objek pengunjung dengan `httpx.ForEdge` (lihat [Middleware](middleware.md#behind-a-cdn-or-a-load-balancer)): header edge hanya dibaca jika koneksi berasal dari rentang yang dipublikasikan oleh edge atau dari proxy yang Anda daftarkan, dengan menelusuri `X-Forwarded-For` dari kanan.

Rentang tersebut disertakan bersama modul, lengkap dengan tanggal publikasinya. Untuk memakai rentang yang lebih baru, ambil dari job terjadwal (rentang Cloudflare dan AWS dipublikasikan; `httpx.EdgeSource` memberikan URL-nya, `httpx.ParseEdgeRanges` membaca jawabannya), tulis dengan `httpx.WriteEdgeRanges` ke direktori yang dibaca oleh setiap server, lalu muat dengan `httpx.LoadEdgeRanges`. Application Load Balancer AWS tidak memiliki rentang yang dipublikasikan: tambahkan subnet-nya ke daftar proxy.
