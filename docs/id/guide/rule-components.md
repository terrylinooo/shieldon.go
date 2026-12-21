# Komponen aturan {#rule-components}

[Semua dokumentasi](README.md)

Panel admin proyek PHP memiliki halaman **Komponen aturan**. Di halaman ini Anda dapat mengatur urutan tahap inspeksi, mengaktifkan dan menonaktifkannya, menilai setiap urutan sebelum disimpan, membuat komponen tanpa kode, serta mencoba permintaan contoh. Panelnya sendiri tidak di-port. Namun, semua yang ditanganinya sudah tersedia: paket `pipeline` berisi tata letak, pemeriksaan urutan, dan dry run (simulasi tanpa perubahan), sedangkan paket `components` berisi komponen. Halaman ini menunjukkan cara memakainya dari halaman admin, CLI, atau pemeriksaan deploy buatan Anda sendiri. Untuk penjelasan tentang tahap-tahapnya, lihat [Cara kerja](how-it-works.md).

## Asal urutan {#where-the-order-comes-from}

Kode Anda membangun tahap-tahapnya, dan secara bawaan urutannya mengikuti keinginan Anda. Saat runtime, sebuah `pipeline.Layout` menerapkan nilai yang tersimpan di atas urutan tersebut. Nilai itu disimpan dalam tiga pengaturan yang hanya berisi hal yang berbeda dari kode Anda:

- `pipeline.order` (`pipeline.SettingOrder`): urutannya, yang baru disimpan setelah berbeda dari urutan bawaan.
- `pipeline.enabled` dan `pipeline.disabled` (`SettingEnabled`, `SettingDisabled`): tahap yang diaktifkan atau dinonaktifkan, berbeda dari keadaan bawaannya. Tahap yang tidak pernah diubah tetap mengikuti kode Anda.

```go
// The stages your code builds, in the order you want by default.
configured := []inspection.Stage{ipRule, ruleList, userAgents, frequency}

entryOf := func(s inspection.Stage, enabled bool) pipeline.Entry {
	name := inspection.TypeName(s)
	source := enums.StageSourceApp
	if pipeline.IsBuiltin(name) {
		source = enums.StageSourceBuiltin
	}
	return pipeline.Entry{Stage: inspection.Describe(s), Source: source, Enabled: enabled, TypeName: name}
}
var entries, builtins []pipeline.Entry
for _, s := range configured {
	entries = append(entries, entryOf(s, true))
}
for _, s := range pipeline.BuiltinStages() {
	builtins = append(builtins, entryOf(s, false))
}
// What your admin page stored over it (pipeline.SettingOrder,
// SettingEnabled and SettingDisabled); the zero Stored is nothing.
layout, err := pipeline.Arrange(entries, builtins, nil, pipeline.Stored{})
if err != nil {
	log.Fatal(err)
}
fmt.Println(layout.IDs())
```

Kode ini mencetak setiap tahap. Tahap yang tidak disertakan kode Anda ditampilkan dalam keadaan nonaktif. Setiap tahap ditempatkan setelah tahap bawaan yang mendahuluinya dalam urutan bawaan:

```text
[ip rule_list trusted_bots honeypot probes user_agent header rdns frequency cookie referer multi_session session_limit]
```

- Jika tidak ada yang tersimpan, tahap-tahap yang dikonfigurasi berjalan sesuai urutannya.
- Urutan yang tersimpan tetap dipakai. Tahap yang ditambahkan setelahnya ditempatkan setelah tahap yang mendahuluinya dalam urutan bawaan. Tahap yang sudah tidak ada akan diabaikan dan dicantumkan oleh `layout.Unknown()`.
- Tahap di `pipeline.disabled` nonaktif dan tahap di `pipeline.enabled` aktif. Tahap lainnya aktif bila kode Anda mengonfigurasinya.

Baca nilai yang tersimpan ke dalam sebuah `pipeline.Stored` dengan getter `Strings` dari pengaturan Anda. Setelah itu, bangun alur inspeksi dari tahap-tahap yang aktif:

```go
// Build the pipeline from the stages switched on, in their order.
byID := map[string]inspection.Stage{}
for _, s := range configured {
	byID[inspection.Describe(s).ID] = s
}
var stages []inspection.Stage
for _, entry := range layout.Enabled() {
	if stage, ok := byID[entry.ID()]; ok {
		stages = append(stages, stage)
	}
}
p := inspection.NewInspectionPipeline(stages...)
```

Ada kalanya sebuah tahap diaktifkan tetapi tidak dibangun oleh kode Anda, misalnya tahap bawaan yang tidak disertakan di `configured`. Tahap seperti itu juga harus dibangun di sana, dan `entry.TypeName` menyebutkan tahap mana yang dimaksud. `layout.Reset()` menghasilkan tata letak yang diberikan kode Anda dengan sendirinya. `layout.ToSettings()` menghasilkan pengaturan yang menyimpan sebuah tata letak.

## Pemeriksaan urutan {#the-order-check}

`pipeline.Judge(layout, temporaryBans)` menilai sebuah urutan sebelum disimpan. Urutan yang mengandung error sebaiknya ditolak. Urutan yang hanya mengandung peringatan cukup ditampilkan peringatannya, lalu tetap diloloskan. Yang dinilai hanyalah tahap yang mendeskripsikan dirinya ([`inspection.DescribedStage`](extending.md#describing-your-stage)).

```go
// Move the frequency filter above the IP rule: refused.
order := []string{"frequency", "ip", "rule_list", "user_agent"}
for _, id := range layout.IDs() {
	if !layout.IsEnabled(id) {
		order = append(order, id)
	}
}
next, err := layout.Rearranged(order, []string{"trusted_bots", "honeypot", "probes", "header", "rdns", "cookie", "referer", "multi_session", "session_limit"})
if err != nil {
	log.Fatal(err)
}
for _, finding := range pipeline.Judge(next, true) {
	fmt.Println(finding.Severity(), finding.Problem, finding.Stage, finding.Other)
}
```

```text
error allow_after_filter ip frequency
error allow_after_filter rule_list frequency
warning deny_after_filter user_agent frequency
```

Sebagian aturan berlaku untuk tahap apa pun, berdasarkan deskripsi tahap itu tentang apa yang dilakukannya:

| Temuan | Jenis | Alasan |
|---|---|---|
| `allow_after_filter`, `custom_allow_after_filter`: tahap yang dapat mengizinkan berjalan di bawah filter | error untuk tahap milik Shieldon sendiri, peringatan untuk komponen atau tahap buatan Anda | Pengunjung yang diloloskannya sudah lebih dulu dihitung dan mungkin sudah diberi tantangan. |
| `deny_after_filter`: tahap yang menolak atau memberi tantangan (bukan filter, dan tidak dapat mengizinkan) berjalan di bawah filter | peringatan | Permintaan dihitung lebih dulu, dan filter mungkin justru memberinya tantangan atau memblokirnya. |
| `costly_before_cheap`: pencarian DNS yang tidak dapat mengizinkan berjalan sebelum tahap lebih murah yang menolak | peringatan | Permintaan yang seharusnya ditolak oleh tahap murah itu malah memakan satu pencarian DNS. |
| `nothing_enabled`: semua tahap nonaktif | peringatan | Setiap permintaan diloloskan. |

Aturan lainnya, berdasarkan id tahap, menjaga perilaku yang diharapkan administrator dari tahap milik Shieldon sendiri:

| Temuan | Jenis | Alasan |
|---|---|---|
| `manual_rules_shadowed`: aturan tersimpan (`rule_list`) berjalan di bawah tahap yang memblokir (bukan filter) selain aturan IP | error | Alamat yang diizinkan tetap bisa diblokir. |
| `bans_skipped`, `custom_bans_skipped`: tahap yang dapat mengizinkan, selain aturan IP, berjalan di atas aturan tersimpan | error untuk crawler tepercaya, peringatan untuk komponen atau tahap buatan Anda | Pihak yang diloloskannya terhindar dari pemblokiran manual dan pemblokiran sementara. |
| `allow_list_shadowed`: aturan IP (`ip`) berjalan di bawah tahap yang memblokir selain aturan tersimpan | error | Daftar izinnya tidak lagi menang. |
| `bans_over_allow_list`: aturan tersimpan berjalan di atas aturan IP | peringatan | Pemblokiran menang atas daftar izin IP. |
| `custom_allow_before_ip`: komponen atau tahap buatan Anda yang dapat mengizinkan berjalan di atas aturan IP | peringatan | Pihak yang diloloskannya terhindar dari daftar tolak IP. |
| `crawlers_blocked`: tahap yang memblokir (bukan filter) berjalan di atas crawler tepercaya, kecuali aturan IP, aturan tersimpan, dan tahap yang meminta pemblokiran | peringatan | Mesin pencari asli yang cocok dengan tahap tersebut sudah diblokir sebelum sempat diverifikasi. |
| `ban_before_allow`: tahap yang meminta pemblokiran (honeypot, probe pemindai) berjalan di atas tahap yang dapat mengizinkan selain aturan IP dan aturan tersimpan | peringatan | Pihak yang seharusnya diloloskan tahap tersebut, seperti crawler tepercaya, justru diblokir. |
| `session_limit_unguarded`: batas online berjalan tanpa filter frekuensi di atasnya | peringatan | Bot yang membuang cookie-nya mengambil kursi baru pada setiap permintaan. |
| `stored_rules_off`: aturan tersimpan nonaktif sementara pemblokiran sementara aktif | peringatan | Pemblokiran tetap disimpan, tetapi tidak ada yang menindaklanjutinya. |

Sebagian peringatan menandakan firewall menjadi lebih longgar, yaitu `custom_bans_skipped`, `custom_allow_before_ip`, `stored_rules_off`, dan `nothing_enabled`. Untuk peringatan tersebut, `NeedsConfirmation()` pada `enums.OrderProblem`-nya bernilai benar. Panel PHP meminta kata sandi lagi sebelum menyimpan urutan seperti itu, jadi halaman admin buatan Anda juga sebaiknya meminta konfirmasi.

Karena itu, tempatkan [honeypot](honeypot.md) dan [probe pemindai](scanner-probes.md#hits-that-do-not-ban) di bawah aturan IP, aturan tersimpan, dan crawler tepercaya, seperti pada urutan bawaan.

## Menyimpan urutan {#saving-an-order}

`actions.NewArrangePipeline(update).Arrange(ctx, layout, order, disabled, temporaryBans)` menilai urutan baru, lalu menyimpannya melalui `actions.UpdateSettings` ([Konfigurasi](configuration.md#run-time-settings)). Hasilnya adalah tata letak yang kini berlaku beserta peringatannya. Urutan yang mengandung error menghasilkan `*pipeline.RefusedError` yang mencantumkan setiap temuan. Urutan yang tidak menyebut setiap tahap tepat satu kali menghasilkan error yang membungkus `pipeline.ErrInvalidArgument`. Aksi ini mengirimkan `events.SettingsUpdated` sehingga listener buatan Anda dapat membangun ulang alur inspeksi.

Jika dua orang menyimpan secara bersamaan, hasil gabungannya bisa saja tidak akan lolos pemeriksaan mana pun. Karena itu, jalankan `Arrange` di bawah kunci buatan Anda sendiri, misalnya lock basis data atau lock Redis, bila beberapa admin atau server dapat menyimpan pada saat yang sama.

## Komponen yang dibuat tanpa kode {#components-built-without-code}

Komponen adalah tahap yang dibangun dari data. Data itu terdiri dari nama, tujuan, satu hingga 20 kondisi, apakah permintaan harus memenuhi semua kondisi atau cukup salah satunya, dan tindakan terhadap permintaan tersebut (izinkan, tolak, atau tantangan). Sebuah kondisi membaca salah satu dari hal berikut: jalur, metode, header (dikirim, sama dengan, mengandung), user agent (mengandung, sama dengan), atau alamat (berada dalam rentang IPv4 atau IPv6). Kondisi juga dapat dinegasikan.

```go
condition, err := components.NewCondition(enums.ConditionFieldPath, enums.ConditionOperatorPrefix, "/admin", "", false)
if err != nil {
	log.Fatal(err)
}
office, err := components.NewCondition(enums.ConditionFieldIP, enums.ConditionOperatorInRange, "198.51.100.0/24", "", true)
if err != nil {
	log.Fatal(err)
}
component, err := components.NewComponent("Admin from the office only", "Denies /admin to everyone outside the office.",
	enums.ComponentMatchAll, enums.ComponentActionDeny, []*components.Condition{condition, office})
if err != nil {
	log.Fatal(err)
}
component, err = component.WithID(1) // the id your store gave it
if err != nil {
	log.Fatal(err)
}
adminOnly := components.NewStage(component) // stage id "component:1"
```

- `components.FromValues` membaca komponen dari JSON yang sudah didekode, seperti yang dikirim oleh formulir admin. Jika ada yang salah, fungsi ini mengembalikan `*components.InvalidComponentError` yang menyebutkan field yang bermasalah (`conditions.2.value`).
- Simpan komponen di penyimpanan buatan Anda sendiri yang mengimplementasikan `components.Repository`, karena modul ini tidak menyediakan tabel untuknya. Teruskan komponen ke `pipeline.Arrange` sebagai argumen ketiga, berupa entri dengan `Source: enums.StageSourcePanel` beserta `Component`-nya. Dengan begitu, komponen dapat diurutkan serta diaktifkan dan dinonaktifkan seperti tahap lainnya. Komponen baru selalu dimulai dalam keadaan nonaktif.
- Permintaan yang diblokir oleh komponen dicatat di log dengan alasan `custom_rule`, dengan nama komponen sebagai detailnya.

### Cara jalur dicocokkan {#how-a-path-is-matched}

- Jalur permintaan dibaca dengan dua cara. Pertama, sebagaimana router mencocokkannya (`Visitor.RouterPath`). Kedua, dalam bentuk yang sudah diresolusi (`Visitor.NormalizedPath`), dengan `//`, `.`, dan `..` diciutkan. Komponen yang menolak atau memberi tantangan sudah cocok jika kondisinya terpenuhi pada salah satu pembacaan. Akibatnya, `/x/../admin` tetap diblokir oleh penolakan pada `/admin`. Sebaliknya, komponen yang mengizinkan hanya cocok jika kondisinya terpenuhi pada kedua pembacaan. Akibatnya, `/x/../webhooks` tidak dapat menumpang izin yang ditulis untuk `/webhooks`. Kondisi jalur yang dinegasikan mengikuti aturan yang sama.
- Jalur dalam kondisi harus ditulis dalam bentuk yang sudah diresolusi. Escape `%`, `//`, `.`, `..`, dan `/` di akhir jalur akan ditolak.
- "Sama dengan" membandingkan seluruh jalur. "Diawali dengan" hanya cocok pada batas segmen, sehingga `/webhooks` cocok dengan `/webhooks` dan `/webhooks/github`, tetapi tidak dengan `/webhooksevil`. Tanda `*` dalam pola mewakili deretan karakter apa pun, termasuk `/`.
- Metode `GET` juga cocok dengan `HEAD`.

Kondisi tidak memakai regular expression, sehingga tidak ada kondisi yang bisa membuat pemeriksaan menjadi lambat. Sebuah pola memuat paling banyak 8 `*`.

Komponen tidak dapat membaca query string maupun body, karena `Visitor` tidak menyimpan keduanya. Untuk hal yang tidak dapat diungkapkan oleh kondisi, tulis [tahap buatan Anda sendiri](extending.md#your-own-stage).

## Mencoba permintaan {#try-a-request}

`pipeline.NewTrial` menjalankan permintaan contoh melalui sebuah tata letak, lalu menyebutkan tahap mana yang akan memutuskannya dan alasannya:

```go
trial := pipeline.NewTrial(func(entry pipeline.Entry) (inspection.Stage, error) {
	if entry.Component != nil {
		return components.NewStage(entry.Component), nil
	}
	return byID[entry.ID()], nil
})
sample, err := inspection.NewVisitor(inspection.VisitorParams{IP: "192.0.2.10", Method: "GET", Path: "/", UserAgent: "curl/8.5"})
if err != nil {
	log.Fatal(err)
}
result, err := trial.Run(ctx, layout, sample)
if err != nil {
	log.Fatal(err)
}
fmt.Println(result.Stage, result.Verdict.Action(), result.Skipped)
```

Jika ada aturan user agent yang menolak `curl`, kode ini mencetak `user_agent deny [rule_list]`. Yang dijalankan hanyalah tahap yang diperiksa di memori, yaitu aturan IP, user agent, dan header, honeypot, probe, serta komponen. Aturan tersimpan, crawler tepercaya, aturan reverse DNS, dan filter dilewati. Karena itu, percobaan tidak menghitung, menyimpan, maupun mencari apa pun. `result.Skipped` mencantumkan tahap yang dilewati sebelum keputusan diambil, karena permintaan sungguhan bisa saja sudah diputuskan di tahap tersebut.

## Lihat juga {#see-also}

- [Cara kerja](how-it-works.md): tahap-tahap dan putusannya.
- [Memperluas Shieldon](extending.md): tahap buatan Anda sendiri, yang dinilai oleh pemeriksaan urutan setelah tahap tersebut mendeskripsikan dirinya.
