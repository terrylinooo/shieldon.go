# Probe pemindai {#scanner-probes}

[Semua dokumentasi](README.md)

Pemindai kerentanan mencoba jalur yang sama di setiap situs: `/.env`, `/.git/config`, `/wp-login.php`, `/phpmyadmin/`, `/backup.sql`, atau nama sebuah web shell. `checks.ProbeRule` menolak permintaan semacam itu dan memblokir klien yang terus mencobanya.

## Menyiapkannya {#setting-it-up}

```go
// The shipped groups without those you switch off, your own first.
groups := append([]probes.ProbeGroup{{Name: "custom", Patterns: []string{"/old-admin/"}}},
	probes.Groups([]string{probes.PHPFilesGroup, "devices"})...)
catalogue, err := probes.NewProbeCatalogue(groups, []string{"/blog/wp-content/"}) // exceptions
if err != nil {
	log.Fatal(err)
}
routes, err := probes.NewStaticAppRoutes([]string{"/info.php", "/admin/"}) // paths your app serves
if err != nil {
	log.Fatal(err)
}
config := checks.DefaultProbeConfig() // a day's ban at the third probe within 10 minutes
config.Routes = routes
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), probeRule /* ... */)
// The counter store counts the probes before the ban, an IPv6 client by its /64.
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)))
```

![Cara probe pemindai mencapai firewall: middleware membungkus seluruh router, sehingga setiap permintaan, baik yang punya rute maupun tidak, diinspeksi sebelum routing; tahap probe pemindai menolak jalur yang ada di katalog dengan 403 dan memblokir klien pada probe ketiga dalam 10 menit, sedangkan jalur yang terdaftar di ProbeConfig.Routes selalu sampai ke handler Anda.](../../images/probes.svg)

Tahap ini hanya melihat permintaan yang sampai kepadanya, padahal sebagian besar probe menyasar jalur yang tidak dilayani rute mana pun. Karena itu, bungkus seluruh router Anda dengan [middleware](middleware.md), bukan hanya rute tertentu.

## Cara kerjanya {#what-it-does}

Permintaan ke jalur probe, dengan metode apa pun, akan ditolak (alasan `scan_probe`). Klien akan diblokir selama `BanSeconds` (satu hari; nil berarti selamanya, yang sekaligus mendorongnya ke [firewall edge](edge-firewalls.md)) setelah mengirim `BanAfter` permintaan semacam itu dalam `BanWindow` detik (secara bawaan 3 permintaan dalam 10 menit). Ambang hitungan ini hanya dimaksudkan agar orang yang sekali membuka tautan usang tidak ikut diblokir, sedangkan pemindai mencoba puluhan jalur.

- Hitungannya disimpan di penyimpanan penghitung yang diberikan ke `RequestedBans`, sehingga dapat dipakai bersama oleh server-server Anda jika penyimpanannya juga dipakai bersama. Tanpa penyimpanan penghitung, pemblokiran langsung disimpan pada probe pertama.
- Hitungannya menjumlahkan jendela waktu saat ini dan jendela sebelumnya, sehingga pemindai yang mengatur jeda probe-nya hingga ke batas jendela tetap terhitung.
- Klien IPv6 dihitung berdasarkan jaringannya, sama seperti pada filter frekuensi.
- Pemblokiran ini dikirim sebagai [peringatan](alerts.md) `probe_ban`.

## Katalog {#the-catalogue}

`probes.DefaultGroups()` berisi grup-grup berikut, yang diperbarui bersama modulnya:

| Grup | Contoh |
|---|---|
| `dotfiles` | `.env`, `.env.*`, `.git/`, `.svn/`, `.aws/`, `.ssh/`, `.htpasswd`, `.DS_Store`, `.idea/`, di kedalaman berapa pun |
| `wordpress` | `wp-login.php`, `xmlrpc.php`, `wp-config.php*`, `wp-admin/`, `wp-includes/`, `wp-content/plugins/` |
| `db_admin` | `phpmyadmin*/`, `adminer*.php` di kedalaman berapa pun; `/pma/`, `/adminer/` dari root |
| `server_info` | `phpinfo.php`, `info.php`, `server-status` |
| `cms` | Jalur Drupal, Joomla, Magento, TYPO3, dan CMS lainnya |
| `frameworks` | `_ignition/`, `telescope/`, `horizon/`, `_debugbar/`, `vendor/phpunit/`; `/actuator/` dari root |
| `config_files` | `config.json`, `config.php.bak`, `web.config`, `docker-compose.yml`, `composer.json` |
| `backups` | `*.sql` beserta arsipnya, `backup.zip`, `site.tar.gz`, salinan dari editor; `/backup/`, `/backups/` dari root |
| `webshells` | `shell*.php`, `c99.php`, `wso*.php`, `alfa*.php` |
| `devices` | Jalur router, gateway VPN, Exchange, Tomcat, WebLogic, dan Solr |
| `php_files` | URL apa pun yang berakhiran `.php`, `.asp`, `.aspx`, atau `.jsp`; mati secara bawaan (`probes.DefaultOff()`) |

`probes.Groups(off)` mengembalikan grup-grup tersebut tanpa grup yang Anda sebutkan. Situs Go tidak melayani `.php`, sehingga biasanya Anda bisa menyalakan `php_files`: cukup berikan `probes.DefaultGroups()` secara utuh.

## Menulis pola {#writing-a-pattern}

| Pola | Yang dicocokkan |
|---|---|
| `/wp-login.php` | Jalur tersebut, dari root. |
| `/wp-admin/` | Akhiran `/`: jalur tersebut beserta semua yang ada di bawahnya. |
| `/*.sql` | `*` mewakili karakter apa pun di dalam satu segmen. |
| `**/.env` | Segmen pertama `**` cocok di kedalaman berapa pun: `/.env` maupun `/api/.env`. |

Huruf besar dan kecil tidak dibedakan. Sebuah pola memerlukan setidaknya 3 karakter selain `*` dan `/`, dan paling banyak 8 bintang, sehingga tidak ada pola yang bisa mencakup semua jalur. Jalur dibandingkan setelah didekode dan diresolusi, sehingga `/%2eenv`, `//.env`, `/x/../.env`, `/.ENV`, dan `/.env.` semuanya dianggap `/.env`. `probes.NewProbeCatalogue` mengembalikan `*probes.InvalidProbePatternError` untuk pola yang ditolaknya.

## Rute aplikasi Anda selalu menang {#a-route-of-your-app-always-wins}

Jalur yang dilayani aplikasi Anda tidak pernah dianggap probe, apa pun bunyi polanya. Berikan rute-rute tersebut sebagai `ProbeConfig.Routes`, berupa `probes.AppRoutes` (satu metode: rute yang menjawab suatu jalur, jika ada). `probes.NewStaticAppRoutes` menerima daftar jalur yang ditulis sebagai pola. Rute yang menjawab apa saja (catch-all milik aplikasi single-page) tidak boleh dicantumkan, karena dengan begitu tidak ada jalur probe yang bisa dianggap "milik Anda". Jalur yang memang milik Anda tetapi tidak dijawab oleh rute aplikasi mana pun (halaman yang dilayani server web di depannya, tautan lama yang tetap dipertahankan) dimasukkan ke daftar pengecualian katalog.

## Kunjungan yang tidak berujung pemblokiran {#hits-that-do-not-ban}

Sama seperti pada [honeypot](honeypot.md#hits-that-do-not-ban): alamat internal ditolak tetapi tidak pernah diblokir; pemblokiran manual dibiarkan apa adanya; klien yang mengaku memakai user agent crawler tepercaya tanpa lolos verifikasi diblokir paling lama 10 menit; dan permintaan browser yang dibuat untuk situs lain (sebuah `<img>` di halaman orang lain yang mengarah ke `/.env`) ditolak tetapi tidak diblokir kecuali `BanCrossSite` bernilai true ([Memblokir permintaan yang dibuat untuk situs lain](cross-site-bans.md)).

Tempatkan tahap ini di bawah aturan IP, aturan tersimpan, dan crawler tepercaya; izinkan pemindai keamanan milik Anda sendiri sebelum mengarahkannya ke situs.
