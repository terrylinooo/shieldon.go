# Depolama {#storage}

[Tüm dokümantasyon](README.md)

Shieldon dört tür durum tutar: kurallar (yasaklamalar ve izinler), sayaçlar (filtrelerin sayımları, kullanılmış CAPTCHA token'ları, uyarı taşma koruması), günlükler ve ayarlar. Her birinin bir sözleşmesi (contract) ve birkaç deposu vardır.

| Durum | Sözleşme | Depolar |
|---|---|---|
| Kurallar | `rules.RuleRepository` | `sqlstore.NewRuleRepository`, `storage.NewInMemoryRuleRepository` |
| Sayaçlar | `contracts.CounterStore` | `sqlstore.NewCounterStore`, herhangi bir `contracts.Cache` üzerinde `cachestore.NewCounterStore`, `storage.NewInMemoryCounterStore` |
| Günlükler | `logs.Repository` | `sqlstore.NewLogRepository`, `storage.NewInMemoryLogRepository` |
| Ayarlar | `contracts.SettingsRepository` | `sqlstore.NewSettingsRepository`, `storage.NewInMemorySettingsRepository` |
| Uç senkronizasyonu durumu | `edge.StateRepository` | `sqlstore.NewEdgeStateRepository`, `storage.NewInMemoryEdgeStateRepository` |

## SQL {#sql}

`storage/sqlstore` paketi, `database/sql` aracılığıyla MySQL (ve MariaDB), PostgreSQL ve SQLite ile çalışır. Tercih ettiğiniz bir sürücüyü içe aktarın; bu modül hiçbirini içe aktarmaz:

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

Tablolar PHP projesindekilerle aynıdır; adları ve sütunları da aynı olduğundan bir PHP servisi ile bir Go servisi bunları paylaşabilir. Tek bir istisna var: ayarlar tablosundaki kimlik bilgileri her tarafın kendi `SecretBox` nesnesiyle mühürlenir (PHP'de Laravel'in şifreleyicisi, Go'da genellikle `settings.AESGCMBox`) ve bir kimlik bilgisini yalnızca onu mühürleyen taraf açabilir; diğer taraf `settings.ErrUnreadableSecret` alır. İki taraf aynı ayarlar tablosunu paylaşıyorsa onlara ikisinin de açabileceği bir box verin ya da kimlik bilgilerini statik yapılandırmada tutun ([Yapılandırma](configuration.md#run-time-settings)). Kendi geçiş (migration) aracınız için `Schema.Statements()` SQL komutlarını döndürür.

## Önbellekler {#caches}

`storage/cachestore`, sayaçları `contracts.Cache` arayüzünü (`Get`, TTL ile `Set`, `Delete`) uygulayan herhangi bir önbellekte tutar: Redis veya Memcached üzerine yazılmış küçük bir adaptör yeterlidir. Önbelleklerde atomik artırma olmadığından, aynı anda sayım yapan iki sunucu zaman zaman bir sayımı kaybedebilir; SQL sayaç deposu ise kesin sonuç verir. `storage/filecache`, yerel bir dizinde tutulan ve aynı makinedeki süreçlerin paylaştığı bir `contracts.Cache` uygulamasıdır.

## Bellekte {#in-memory}

`storage.NewInMemory*` depoları süreç içinde yaşar: testler ve tek bir süreç için uygundur. Süreç sona erdiğinde kurallar ve günlükler kaybolur.

## Birden fazla sunucu {#several-servers}

Bir yük dengeleyici arkasında her sunucunun kural deposunu, sayaç deposunu ve CAPTCHA gizli anahtarlarını paylaşması gerekir; aksi halde her sunucu kendi başına sayar ve isteklerini sunuculara dağıtan bir istemci sınırların altında kalarak gözden kaçar. [Birden fazla sunucuda çalıştırma](several-servers.md) sayfası hangi durumun nerede tutulduğunu ve paylaşılmadığında neyin bozulduğunu listeler.

## Zamanlanmış temizleme {#scheduled-clean-up}

Süresi dolmuş kurallar, eski günlükler ve süresi dolmuş sayaçlar isteklerde değil, her zaman zamanlanmış bir görevle temizlenir: kurallar ve günlükler için `actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &days)`, sayaçlar için ise SQL sayaç deposunun `Prune(ctx)` metodu kullanılır (bellekteki depo kendini temizler; önbellek ise kayıtlarının süresini kendisi doldurur). Bkz. [Middleware olmadan](without-middleware.md#scheduled-clean-up).

## Ayrıca bkz. {#see-also}

- [Birden fazla sunucuda çalıştırma](several-servers.md).
- [Yapılandırma](configuration.md#run-time-settings): ayarlar deposu.
- [Genişletme](extending.md#other-stores-and-channels): kendi depolarınız.
