# Birden fazla sunucuda çalıştırma {#running-on-several-servers}

[Tüm dokümantasyon](README.md)

Shieldon, aşağıda açıklanan durumu paylaştıkları sürece tek bir süreçte de, bir yük dengeleyici arkasındaki birden fazla uygulama sunucusunda, sanal makinede veya konteynerde de aynı şekilde çalışır. Bu sayfa hangi durumun nerede tutulduğunu, neyin paylaşılması gerektiğini ve paylaşılmadığında neyin bozulduğunu anlatır. Ayrıca zamanlanmış işlerin nasıl çalıştırılacağını ve proxy'lere sunucular arasında nasıl güvenileceğini açıklar.

Tek bir süreçte bunların hiçbirine gerek yoktur; orada bellekte tutulan depolar yeterlidir ([Depolama](storage.md#in-memory)).

## Kısaca {#in-short}

Bir yük dengeleyici arkasında her sunucu kural deposunu, sayaç deposunu, CAPTCHA gizli anahtarlarını ve tuzak dosyasını paylaşmalıdır. Aksi halde her sunucu kendi başına sayar ve isteklerini sunuculara dağıtan bir istemci sınırlara takılmadan geçer. Zamanlanmış işleri (temizleme, uç senkronizasyonu, uyarı özetleri) yalnızca tek bir sunucuda çalıştırın.

Middleware (ara yazılım) hiçbir goroutine başlatmaz ve kendine ait durum tutmaz. Aşamalar da durumlarını kendilerine verdiğiniz depolarda saklar; bu yüzden başka hiçbir şeyin paylaşılmasına gerek yoktur.

## Hangi durum nerede tutulur {#what-state-lives-where}

| Durum | Nerede | Paylaşımı sağlayan |
|---|---|---|
| Kurallar (yasaklamalar, izinler, geçici yasaklamalar ve bunların yükseltme denemeleri) | kural deposu, `sqlstore.NewRuleRepository` (`<prefix>rules`) | veritabanı |
| Günlükler | günlük deposu, `sqlstore.NewLogRepository` (`<prefix>logs`), günlük yazıyorsanız | veritabanı |
| Çalışma zamanı ayarları, aşama sırası ve açma/kapama anahtarları | ayar deposu, `sqlstore.NewSettingsRepository` (`<prefix>settings`) | veritabanı; bunlar değiştiğinde her sunucu kendi aşamalarını yeniden oluşturmalıdır |
| Uç senkronizasyonu durumu (son çalıştırma, tutulan girdiler) | `sqlstore.NewEdgeStateRepository` (`<prefix>edge_syncs`, `<prefix>edge_entries`) | veritabanı |
| Filtre sayaçları (frekans, çerez, referer, oturumlar), yasaklamadan önce sayılan yoklamalar, çevrimiçi ziyaretçiler, kullanılmış CAPTCHA belirteçleri, kaydırmalı bulmacanın hatalı deneme sınırı, güvenilir tarayıcıların arama bütçeleri, uyarıların taşma koruması | sayaç deposu (`contracts.CounterStore`): `sqlstore.NewCounterStore` veya `cachestore.NewCounterStore` | veritabanı veya paylaşılan bir önbellek |
| Güvenilir tarayıcı ve rDNS kuralları için DNS yanıtları | herhangi bir `contracts.Cache` üzerinde çalışan `dns.CachedResolver` | gerek yok: sunucu başına bir önbellek yalnızca sorguyu yeniden yapar |
| Oturum kimliği (oturum filtreleri sayımı buna göre yapar) | oturum çereziniz; sayımlar sayaç deposundadır | her sunucunun aynı şekilde okuduğu bir oturum kimliği |
| CAPTCHA belirteçleri | ziyaretçinin formu; sürücünün gizli anahtarıyla imzalanır | her sunucuda aynı gizli anahtar |
| Kaydırmalı bulmaca arka planlarının ölçeklenmiş kopyaları | süreç içinde ve her sunucunun kendi diskindeki `SliderOptions.CacheDirectory` içinde | gerek yok: her sunucu bir görseli yalnızca bir kez çözer |
| Honeypot tuzak dosyası | `honeypot.NewTrapFile` tarafından okunan ve uygulamayla birlikte dağıtılan dosya | dağıtım: her sunucu aynı dosyayı alır |

Görsel, iş kanıtı (proof of work) ve kaydırmalı bulmaca CAPTCHA'ları oturumda hiçbir şey tutmaz. Belirteçleri ziyaretçinin IP adresi için imzalanır ve sayaç deposunda kullanılmış olarak işaretlenir. Bu nedenle bir sunucunun verdiği belirteci başka bir sunucu ancak tüm sunucular aynı gizli anahtara ve aynı sayaç deposuna sahipse kabul eder. reCAPTCHA ve Turnstile ise sağlayıcı üzerinden doğrulanır.

## Neyin paylaşılması gerekir {#what-must-be-shared}

- **Tek bir veritabanı**: kurallar, ayarlar ve uç durumu için. `sqlstore.NewSchema(db).Create(ctx)` çağrısını her sunucuda başlangıçta yapmak yerine her sürümde bir kez, bir dağıtım adımından çalıştırın.
- **Tek bir sayaç deposu.** Paylaşılan veritabanı üzerindeki `sqlstore.NewCounterStore` kesin sayım yapar. Paylaşılan bir Redis veya Memcached üzerindeki `cachestore.NewCounterStore` (küçük bir `contracts.Cache` adaptörüyle) daha hızlıdır, ancak önbellekte atomik artırma bulunmadığından aynı anda sayan iki sunucu ara sıra bir sayımı kaybedebilir. `storage/filecache` yalnızca aynı makinedeki süreçler arasında paylaşılır.
- **Aynı CAPTCHA gizli anahtarı**: her sunucuda aynı olmalı (`captcha.NewImageCaptcha(secret, ...)` ve kendi sunucunuzda barındırılan diğer sürücüler) ve kodunuzun dışında tutulmalıdır.
- **Aynı `SecretBox` anahtarı** (`settings.NewAESGCMBox`): uç kimlik bilgileri ayarlar tablosunda saklandığında gereklidir.

## Paylaşılmadığında ne bozulur {#what-breaks-when-it-is-not}

- **Sunucu başına sayaçlar** (`storage.NewInMemoryCounterStore` veya sunucu başına bir önbellek). Her sunucu kendi başına sayar. İsteklerini N sunucuya dağıtan bir saldırgan, herhangi bir filtre tetiklenmeden önce sınırın N katı kadar istek gönderebilir. Bir sunucuda kullanılmış bir CAPTCHA belirteci başka bir sunucuda yeniden kabul edilir ve her sunucu kendi güvenilir tarayıcı arama bütçesini ayrı ayrı harcar.
- **Sunucu başına kurallar** (`storage.NewInMemoryRuleRepository`). Bir sunucuda yapılan yasaklama yalnızca o sunucuda geçerli olur. Çözülen bir CAPTCHA da yasaklamayı yalnızca tek bir sunucuda kaldırır.
- **Her sunucuda farklı bir CAPTCHA gizli anahtarı.** Bir sunucuda imzalanan belirteç başka bir sunucuda reddedilir. Bu yüzden yanıtı başka bir sunucuya ulaşan ziyaretçi doğrulamayı geçemez.
- **Yeniden oluşturma yapılmadan değiştirilen ayarlar.** Güvenlik duvarı hiçbir ayar tutmaz. Ayarlar değiştiğinde aşamalarını yeniden oluşturmayan bir sunucu eski ayarlarla çalışmaya devam eder. Değişikliği yapan sunucuda `events.SettingsUpdated` olayını dinleyin; diğer sunucuların ise bir zamanlayıcıyla ya da sizin göndereceğiniz bir mesajla ayarları yeniden yüklemesini sağlayın.

## Zamanlama {#scheduling}

Her zamanlanmış işi tek bir sunucuda çalıştırın: cron, bir Kubernetes CronJob veya kendi belirlediğiniz bir lider üzerinden.

- Temizleme (`actions.PruneExpired` ve SQL sayaç deposunun `Prune` yöntemi): örneğin günde bir kez; bkz. [Depolama](storage.md#scheduled-clean-up).
- Uç senkronizasyonu (`edge.Sync` veya `actions.SyncEdge`): örneğin beş dakikada bir. Her liste için aynı anda yalnızca tek bir senkronizasyon çalıştırın; bkz. [Uç güvenlik duvarları](edge-firewalls.md#running-the-sync).
- Uyarı özetleri (`send.Flush(ctx)`): taşma koruması penceresi başına en az bir kez çalıştırın. `send`, isteklerde kullanılanla aynı şekilde oluşturulmalıdır; bkz. [Uyarılar](alerts.md#the-throttle).

## Bir yük dengeleyici ve bir uç arkasında güvenilir proxy'ler {#trusted-proxies-behind-a-load-balancer-and-an-edge}

Bir yük dengeleyici arkasında her istek yük dengeleyiciden gelir. Bu yüzden yük dengeleyiciye `Options.Visitors` içinde güvenin. Bunun için `httpx.NewVisitorFactory` kullanın ve yük dengeleyicinin adreslerini veya alt ağlarını verin. Yük dengeleyicinin önünde Cloudflare gibi bir uç da varsa `httpx.ForEdge` kullanın; böylece istemci ucun başlığından okunur ve yük dengeleyici atlanır. AWS Application Load Balancer'ın yayımlanmış IP aralıkları yoktur, bu nedenle alt ağlarını listeleyin. Ayrıntılar için [Middleware sayfasına](middleware.md#behind-a-cdn-or-a-load-balancer) bakın.

## Ayrıca bkz. {#see-also}

- [Depolama](storage.md): depolar ve sözleşmeleri.
- [Kurulum](installation.md#behind-a-cdn-or-a-load-balancer).
