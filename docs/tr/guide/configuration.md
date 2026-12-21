# Yapılandırma {#configuration}

[Tüm dokümantasyon](README.md)

Shieldon for Go'nun bir yapılandırma dosyası yoktur. Her aşama, depo ve seçenek bir yapıcı (constructor) argümanı ya da bir yapılandırma struct'ıdır; böylece derleyici bunları denetler. Bu sayfa önce her aşamanın seçeneklerini ve varsayılanlarını listeler. Ardından kendi yönetim sayfanızın site çalışırken değiştirebileceği çalışma zamanı ayarlarını, adresleri yasaklayan ve izin veren eylemleri, ziyaretçinin gördüğü sayfaları ve bunların çevirilerini ele alır.

## Aşamalar {#the-stages}

Her aşama seçeneklerini yapıcısında alır. Bir `Default...Config()` fonksiyonu PHP projesinin varsayılanlarını döndürür ve siz bunları alan alan değiştirirsiniz. Oluşturmadığınız bir aşamanın hiçbir maliyeti yoktur.

| Aşama | Yapıcı | Seçenekler ve varsayılanlar |
|---|---|---|
| IP kuralı | `checks.NewIPRule(allow, deny, denyAll)` | IPv4 ve IPv6 adresleri ile CIDR aralıkları. İzin listesi kazanır; `denyAll` izin verilmeyen herkesi reddeder. |
| Kural listesi | `checks.NewRuleListRule(ruleStore, clk, escalation)` | `escalation` nil ise hiçbir zaman yükseltme yapılmaz. `rules.DefaultEscalation()` değerine bir işaretçi verilirse, her biri bir öncekinden en fazla 5 saniye sonra gelen 10 istekte istemci kalıcı olarak yasaklanır; 1.800 saniyelik bir duraklama sayımı baştan başlatır. |
| Güvenilir tarayıcılar | `checks.NewTrustedBotRule(resolver, counters, clk, cfg)` | `checks.DefaultTrustedBotConfig()`: Google, Bing, Yahoo, Yandex, Facebook ve Twitter. Taklitçiler reddedilir. Dakikada istemci başına en fazla 10, toplamda en fazla 100 sorgu yapılır. Doğrulanan istemciler bir saat, taklitçiler 5 dakika boyunca hatırlanır. |
| Honeypot | `checks.NewHoneypotRule(traps, cfg)` | `checks.DefaultHoneypotConfig()`: bir günlük yasaklama; siteler arası (cross-site) istekler yasaklanmaz. Bkz. [Honeypot](honeypot.md). |
| Tarayıcı yoklamaları | `checks.NewProbeRule(catalogue, cfg)` | `checks.DefaultProbeConfig()`: 10 dakika içindeki üçüncü yoklamada bir günlük yasaklama; siteler arası istekler yasaklanmaz. Bkz. [Tarayıcı yoklamaları](scanner-probes.md). |
| User agent | `checks.NewUserAgentRule(deny, denyEmpty)` | Reddedilecek user agent parçaları ve boş bir user agent'ın reddedilip reddedilmeyeceği. |
| Başlıklar | `checks.NewHeaderRule(deny, require)` | Reddedilecek `[]checks.HeaderFragments` değerleri ve bir isteğin sahip olması gereken başlık adları. |
| Ters DNS | `checks.NewRDNSRule(resolver, deny, requireHostname, requireForwardMatch)` | Reddedilecek alan adları ve bir istemcinin geri çözümlenen bir ana bilgisayar adına sahip olması gerekip gerekmediği. PHP'nin varsayılanlarında kapalıdır. |
| Frekans | `filters.NewFrequencyFilter(counters, clk, cfg)` | `filters.DefaultFrequencyConfig()` tüm sınırları kapatır; `PerSecond`, `PerMinute`, `PerHour` ve `PerDay` (`*int`) değerlerini kendiniz ayarlayın. PHP'de bu değerler varsayılan olarak 5, 60, 1.000 ve 5.000'dir. |
| Çerez | `filters.NewCookieFilter(counters, clk, cfg)` | `filters.DefaultCookieConfig()`: `ssjd=1` çerezi; çerez olmadan saatte 5 istek. Bkz. [JavaScript çerezi](javascript-cookie.md). |
| Referer | `filters.NewRefererFilter(counters, clk, cfg)` | `filters.DefaultRefererConfig()`: `Referer` olmadan saatte 10 istek. |
| İstemci başına oturumlar | `filters.NewMultiSessionFilter(counters, cfg)` | `filters.DefaultMultiSessionConfig()`: istemci başına saatte 5 oturum. |
| Çevrimiçi ziyaretçiler | `filters.NewSessionLimitFilter(counters, cfg)` | `filters.DefaultSessionLimitConfig()`: 1.000 ziyaretçi; her ziyaretçi son isteğinden sonra 300 saniye boyunca çevrimiçi sayılır. |

Tüm filtreler, güvenilir tarayıcılar ve birden fazla isteği bekleyen yasaklamalar, bir IPv6 istemcisini ağına göre sayar. Bu ağ, filtreler ve güvenilir tarayıcılar için her birinin yapılandırmasındaki `IPv6Prefix` ile, bekleyen yasaklamalar için ise `rules.NewRequestedBans` fonksiyonunun son argümanıyla belirlenir; varsayılan değer `/64`'tür.

Güvenlik duvarı, bir kararın ardından gelen yasaklamaları seçenek olarak alır:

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

`WithEvents` bir olay dağıtıcısı (dispatcher) ekler ([Nasıl çalışır](how-it-works.md#events)), `WithClock` ise testler için bir saat ekler (`clock.NewFrozenAt`).

## Çalışma zamanı ayarları {#run-time-settings}

PHP projesinin yönetim paneli, site çalışırken güvenlik duvarını değiştirir: yasaklamaları, izinleri, sınırları ve aşama sırasını. Panel bir Laravel özelliğidir, ancak çağırdığı kod Core'dadır ve bu modül onun tamamını Go'ya taşır. `settings` paketi Ayarlar sayfasının düzenlediği değerleri tutar, `actions` paketi ise panelin düğmelerinin yaptığı işleri yapar. Kendi yönetim sayfalarınızı, CLI'nizi veya API'nizi bunların üzerine kurun.

`settings.DefaultSchema()`, PHP panelinin düzenlediği tüm ayarları (`filters.frequency.per_minute`, `bans.temporary_seconds`, `rules.ip.allow`, `captcha.driver`, uç sağlayıcılarının alanları, ...) her birinin türü ve sınırlarıyla birlikte listeler. `With` kendi ayarlarınızı ekler. `settings.Resolve`, saklanan değerleri statik yapılandırmanızın üzerine yerleştirir; sonuç, türe özgü getter'larla okunur:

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

- Şemanın reddettiği bir değer, bir `*settings.InvalidSettingError` döndürür. Bu hatanın `Key` alanı ayarın adını verir ve hata `settings.ErrInvalidSetting` hatasını sarmalar.
- Kimlik bilgileri (uç sağlayıcılarının gizli anahtarları) yalnızca bir `settings.SecretBox` ile mühürlenmiş olarak saklanır. `settings.NewAESGCMBox`, veritabanının dışında tuttuğunuz 32 baytlık bir anahtarla AES-256-GCM kullanarak mühürler; `Settings.Secret` mühürlü bir değeri açar. Başka bir anahtarla mühürlenmiş bir değer hiçbir zaman anlamsız veri olarak okunmaz, `settings.ErrUnreadableSecret` hatası döner.
- Ayarlar tablosunu paylaşan bir PHP servisi ile bir Go servisi, birbirlerinin kimlik bilgilerini açamaz: PHP Laravel'in şifreleyicisiyle mühürler, `AESGCMBox` ise `aesgcm1:` + AES-256-GCM ile. İki servise de her ikisinin açabileceği bir `SecretBox` verin (örneğin aynı KMS'yi çağıran bir tane) ya da kimlik bilgilerini statik yapılandırmada tutun. Düz ayarlar olduğu gibi paylaşılır.
- `UpdateSettingsConfig.Check`, saklanmak üzere olan ayarlar üzerinde kendi denetiminizi çalıştırır ve gerekirse onları reddedebilir.
- Ayarlar değiştiğinde aşamaları çözümlenmiş ayarlardan yeniden oluşturun; güvenlik duvarının kendisi hiçbir ayar tutmaz.

## Eylemler {#actions}

Her eylem kullandığı depoları yapıcısında alır, kendi olayını dağıtır (olay istemiyorsanız dağıtıcı olarak nil verin) ve girdisini doğrular (hatalar `actions.ErrInvalidArgument` hatasını sarmalar):

| Eylem | Ne yapar | Olay |
|---|---|---|
| `NewBanIP(...).Ban(ctx, ip)`, `.BanFor(ctx, ip, seconds)` | Bir adresi kalıcı olarak veya bir süreliğine yasaklar. | `IPBanned` |
| `NewUnbanIP(...).Unban(ctx, ip)` | Bir yasaklamayı kaldırır. | `IPUnbanned` |
| `NewAllowIP(...).Allow(ctx, ip)`, `.AllowFor(...)` | Bir adresin tüm aşamaları atlamasına izin verir. | `IPAllowed` |
| `NewRevokeAllow(...).Revoke(ctx, ip)` | Verilmiş bir izni geri alır. | `AllowRevoked` |
| `NewResetCounters(...).Reset(ctx, ip)` | Bir istemcinin sayaçlarını sıfırlar. | `CountersReset` |
| `NewResolveChallenge(...).Resolve(...)` | Bir CAPTCHA yanıtını denetler ve geçici yasaklamayı kaldırır. | `CaptchaPassed` |
| `NewPruneExpired(...).Prune(ctx, &days)` | Süresi dolmuş kuralları ve eski günlükleri temizler. | `ExpiredPruned` |
| `NewUpdateSettings(...).Update(ctx, values, forget)` | Ayarları doğrular ve saklar. | `SettingsUpdated` |
| `NewArrangePipeline(...).Arrange(...)` | Sıra denetiminden sonra aşama sırasını ve açık/kapalı durumlarını saklar. | `SettingsUpdated` |
| `NewKeepOffEdge(...).Keep(ctx, ranges)` | Belirtilen aralıkları uç listelerinin dışında tutar. | `SettingsUpdated` |
| `NewSyncEdge(...).Sync(ctx, dryRun)` | Uç senkronizasyonunu çalıştırır ve kaydını tutar. | `EdgeSynced` |

Manuel bir yasaklama CAPTCHA ile hiçbir zaman kaldırılmaz ve süresi olsun ya da olmasın [uç güvenlik duvarlarına](edge-firewalls.md) gönderilir.

## Sayfalar ve çeviriler {#pages-and-translations}

[Middleware (ara yazılım)](middleware.md#the-pages), engelleme sayfasını (403, kuyruk için 503) ve doğrulama sayfasını `middleware.DefaultRender` ile yazar; bunlar sade İngilizce sayfalardır. Sitenizin görünümüne ve dillerine uyarlamak için:

- `Options.Render`, sayfaları bir `middleware.Page` üzerinden kendi şablonlarınızla yazan bir `middleware.RenderFunc` alır.
- `Options.FormOptions`, her istek için CAPTCHA'nın dilini (`zh_TW` gibi bir `Locale`), sayfanın CSP nonce değerini ve CAPTCHA'nın metinlerini anahtara göre (`image.label`, `pow.working`, `slider.hint`, ...) döndürür. Eksik bir anahtar için sürücünün İngilizce metni kullanılır. Aynı dil ve nonce sayfaya da aktarılır.
- [Uyarılar](alerts.md#wording) metinlerini `alerts.ComposerConfig.Messages` veya `MessagesFunc` üzerinden alır.

## Ayrıca bkz. {#see-also}

- [Nasıl çalışır](how-it-works.md): her aşamanın neye göre karar verdiği.
- [Kural bileşenleri](rule-components.md): çalışma zamanında aşama sırası.
- [Genişletme](extending.md#your-own-settings): kendi ayarlarınız.
