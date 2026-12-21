# Penyimpanan {#storage}

[Semua dokumentasi](README.md)

Shieldon menyimpan empat jenis state: aturan (pemblokiran dan izin), penghitung (hitungan milik filter, token CAPTCHA yang sudah dipakai, pembatas peringatan), log, dan pengaturan. Masing-masing memiliki kontrak dan beberapa penyimpanan.

| State | Kontrak | Penyimpanan |
|---|---|---|
| Aturan | `rules.RuleRepository` | `sqlstore.NewRuleRepository`, `storage.NewInMemoryRuleRepository` |
| Penghitung | `contracts.CounterStore` | `sqlstore.NewCounterStore`, `cachestore.NewCounterStore` di atas `contracts.Cache` apa pun, `storage.NewInMemoryCounterStore` |
| Log | `logs.Repository` | `sqlstore.NewLogRepository`, `storage.NewInMemoryLogRepository` |
| Pengaturan | `contracts.SettingsRepository` | `sqlstore.NewSettingsRepository`, `storage.NewInMemorySettingsRepository` |
| State sinkronisasi edge | `edge.StateRepository` | `sqlstore.NewEdgeStateRepository`, `storage.NewInMemoryEdgeStateRepository` |

## SQL {#sql}

Paket `storage/sqlstore` bekerja dengan MySQL (dan MariaDB), PostgreSQL, serta SQLite melalui `database/sql`. Impor driver pilihan Anda sendiri; modul ini tidak mengimpor driver apa pun:

```go
conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL")) // github.com/jackc/pgx/v5/stdlib
if err != nil {
	log.Fatal(err)
}
db, err := sqlstore.NewDatabase(conn, enums.DialectPostgreSQL, "shieldon_")
if err != nil {
	log.Fatal(err)
}
if err := sqlstore.NewSchema(db).Create(ctx); err != nil { // once, and after an upgrade
	log.Fatal(err)
}
```

Tabel-tabelnya sama dengan milik proyek PHP, dengan nama dan kolom yang sama, sehingga layanan PHP dan layanan Go dapat berbagi tabel tersebut. Ada satu pengecualian: kredensial di tabel pengaturan disegel oleh `SecretBox` milik masing-masing sisi (encrypter Laravel di PHP, biasanya `settings.AESGCMBox` di Go), dan hanya sisi yang menyegelnya yang dapat membukanya; sisi lainnya akan mendapat `settings.ErrUnreadableSecret`. Jika keduanya berbagi satu tabel pengaturan, berikan secret box yang dapat dibuka oleh keduanya, atau simpan kredensial tersebut di konfigurasi statis ([Konfigurasi](configuration.md#run-time-settings)). `Schema.Statements()` mengembalikan SQL-nya, untuk alat migrasi milik Anda sendiri.

## Cache {#caches}

`storage/cachestore` menyimpan penghitung di cache apa pun yang mengimplementasikan `contracts.Cache` (`Get`, `Set` dengan TTL, `Delete`): adapter kecil di atas Redis atau Memcached sudah cukup. Cache tidak memiliki operasi increment atomik, sehingga dua server yang menghitung bersamaan sesekali dapat kehilangan satu hitungan; penyimpanan penghitung SQL selalu akurat. `storage/filecache` adalah `contracts.Cache` di sebuah direktori lokal, yang dipakai bersama oleh proses-proses di satu mesin.

## Di memori {#in-memory}

Penyimpanan `storage.NewInMemory*` hidup di dalam proses: cocok untuk pengujian dan untuk satu proses tunggal. Aturan dan log akan hilang saat proses berakhir.

## Beberapa server {#several-servers}

Di balik load balancer, setiap server harus berbagi penyimpanan aturan, penyimpanan penghitung, dan rahasia CAPTCHA; jika tidak, setiap server menghitung sendiri-sendiri dan klien yang menyebarkan permintaannya ke server-server tersebut dapat lolos di bawah batas. [Berjalan di beberapa server](several-servers.md) mencantumkan di mana setiap state disimpan dan apa yang rusak jika state tersebut tidak dibagikan.

## Pembersihan terjadwal {#scheduled-clean-up}

Aturan yang kedaluwarsa, log lama, dan penghitung yang kedaluwarsa dihapus oleh tugas terjadwal, tidak pernah saat menangani permintaan: `actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &days)` untuk aturan dan log, serta `Prune(ctx)` milik penyimpanan penghitung SQL untuk penghitung (penyimpanan di memori membersihkan dirinya sendiri; cache membuat entrinya kedaluwarsa dengan sendirinya). Lihat [Tanpa middleware](without-middleware.md#scheduled-clean-up).

## Lihat juga {#see-also}

- [Berjalan di beberapa server](several-servers.md).
- [Konfigurasi](configuration.md#run-time-settings): penyimpanan pengaturan.
- [Memperluas](extending.md#other-stores-and-channels): penyimpanan buatan Anda sendiri.
