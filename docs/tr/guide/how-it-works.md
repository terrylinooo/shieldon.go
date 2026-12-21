# Nasıl çalışır {#how-it-works}

[Tüm dokümantasyon](README.md)

Bu sayfa Shieldon'un bir istekle ne yaptığını açıklar: kullandığı terimler, katmanlar, her isteğin geçtiği denetim hattı, verebileceği kararlar, bu kararlara ulaşan kurallar ve filtreler ile ardından gelen yasaklamalar.

## Terimler {#terms}

| Terim | Anlamı |
|---|---|
| Aşama | Denetim hattının bir adımı: bir kural veya bir filtre (`inspection.Stage`). |
| Kural | İsteğin nasıl göründüğüne (adresi, user agent'ı, başlıkları, yolu) göre karar veren bir aşama. Paket: `inspection/checks`. |
| Filtre | İstemcinin zaman içindeki davranışına (sayaçlarına) göre karar veren bir aşama. Paket: `inspection/filters`. |
| Karar | Bir aşamanın verdiği hüküm: izin ver (allow), reddet (deny), doğrulama (challenge) veya kuyruk (queue) (`inspection.Verdict`). |
| Engellenen | İzin ver (allow) dışında herhangi bir karar alan istek. |
| Güvenilir tarayıcı | DNS ile doğrulanan bir arama motoru tarayıcısı (Google, Bing ve diğerleri). |
| Geçici yasaklama | Bir aşama (genellikle bir filtre) ziyaretçiye doğrulama (challenge) sunduğunda başlayan yasaklama; bir süre sonra veya ziyaretçi CAPTCHA'yı çözdüğünde sona erer. |
| Kalıcı yasaklama | Kendi kendine asla bitmeyen ve CAPTCHA ile kaldırılamayan yasaklama: yükseltilmiş bir yasaklama, süresi olmayan bir manuel yasaklama veya aşama tarafından istenen süresiz bir yasaklama. Bunlar ve süresi olan manuel yasaklamalar [uç güvenlik duvarlarına](edge-firewalls.md) gönderilir. |
| Manuel yasaklama | `actions.BanIP` ile süreli veya süresiz olarak yapılan yasaklama. CAPTCHA bunu kaldıramaz. |
| Aşama tarafından istenen yasaklama | Bir aşamanın isteği reddederken talep ettiği yasaklama (örneğin honeypot'unki): varsayılan olarak bir günlük veya süresiz. |

## Katmanlar {#the-layers}

![Shieldon'un katmanları: istekler önce yasaklı istemcileri düşüren uç engelleme listesinden (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF), ardından Go uygulamanızın güvenlik duvarı middleware'inden ve izin ver, reddet 403, doğrulama CAPTCHA veya kuyruk 503 döndüren denetim hattından geçer; süresi dolan yasaklamalar uygulamada kalırken kalıcı yasaklamalar (varsayılan olarak kapalı olan yükseltme yoluyla) ve manuel yasaklamalar uca gönderilir.](../../images/layers.svg)

Shieldon uygulamanızın içinde, handler'larınızın (işleyicilerinizin) önünde çalışır. Şüpheli bir istemciye CAPTCHA ve geçici yasaklama verilir; devam eden bir istemci kalıcı olarak yasaklanabilir ve kalıcı yasaklamalar [uç güvenlik duvarınıza](edge-firewalls.md) gönderilebilir; böylece istemci sunucularınıza ulaşmadan düşürülür.

## Denetim hattı {#the-inspection-pipeline}

![Bir isteğin denetim hattı boyunca nasıl ilerlediği: aşamalar sırayla çalışır; önce IP kuralı ve kayıtlı kurallar, ardından güvenilir tarayıcılar, honeypot, tarayıcı yoklamaları ve diğer kurallar, sonra da filtreler; karar döndüren ilk aşama sonucu belirler; izin ver isteği uygulamaya geçirir, reddet 403 yanıtı verir, doğrulama bir CAPTCHA gösterir ve geçici yasaklama başlatır, kuyruk 503 yanıtı verir; hiçbir aşamanın karar vermediği isteğe izin verilir.](../../images/pipeline.svg)

Her istek, `httpx.VisitorFactory` tarafından oluşturulan bir `inspection.Visitor` nesnesine (adres, user agent, başlıklar, oturum, yöntem, yol) dönüşür. `shieldon.Firewall` bunu `inspection.InspectionPipeline` içinden geçirir: oluşturduğunuz aşamalar, verdiğiniz sırayla çalışır. Karar döndüren ilk aşama sonucu belirler; tüm aşamaları geçen ziyaretçiye izin verilir (bu durumu `Verdict.Undecided()` bildirir).

PHP projesinin kullandığı sıra, iyi bir başlangıç noktasıdır:

| Aşama | Yapıcı | Neye göre karar verir |
|---|---|---|
| IP kuralı | `checks.NewIPRule` | IP izin ve red listeleri (adresler ve CIDR aralıkları). |
| Kural listesi | `checks.NewRuleListRule` | Kural deposunda saklanan izinler ve yasaklamalar. |
| Güvenilir tarayıcılar | `checks.NewTrustedBotRule` | Ters ve ileri DNS ile doğrulanan arama motorları. |
| Honeypot | `checks.NewHoneypotRule` | Bir [tuzak URL](honeypot.md) isteği. |
| Tarayıcı yoklamaları | `checks.NewProbeRule` | [Zafiyet tarayıcılarının](scanner-probes.md) denediği bir yol. |
| User agent | `checks.NewUserAgentRule` | Reddedilecek user agent parçaları. |
| Başlıklar | `checks.NewHeaderRule` | Reddedilecek başlık değerleri, bir isteğin sahip olması gereken başlıklar. |
| Ters DNS | `checks.NewRDNSRule` | İstemcinin ters DNS adı. PHP'nin varsayılanlarında kapalıdır. |
| Frekans | `filters.NewFrequencyFilter` | Saniye, dakika, saat ve gün başına istek sayısı. |
| Çerez | `filters.NewCookieFilter` | İstemcinin çerez ayarlayan bir betiği çalıştırıp çalıştırmadığı. |
| Referer | `filters.NewRefererFilter` | `Referer` olmadan gelen istekler. |
| İstemci başına oturumlar | `filters.NewMultiSessionFilter` | İstemci başına farklı oturum sayısı. |
| Çevrimiçi ziyaretçiler | `filters.NewSessionLimitFilter` | Aynı anda çevrimiçi olan ziyaretçiler. |

Kuralları filtrelerin önünde tutun: izin verilen bir IP veya güvenilir bir tarayıcı, kendi kuralından sonraki tüm aşamaları atlar. Oluşturmadığınız bir aşamanın hiçbir maliyeti yoktur. `pipeline.Judge` bir düzeni denetler ve PHP panelinin uyardığı hatalar konusunda uyarır (örneğin yasaklayan bir aşamanın izin veren bir aşamanın üstüne yerleştirilmesi); bkz. [Kural bileşenleri](rule-components.md).

## Kararlar {#verdicts}

| Karar | Yapıcı | Ziyaretçinin [middleware (ara yazılım)](middleware.md) üzerinden aldığı yanıt |
|---|---|---|
| izin ver (allow) | `inspection.Allow` | Handler'ınız. |
| reddet (deny) | `inspection.Deny` | 403 sayfası. |
| doğrulama (challenge) | `inspection.Challenge` | Bir [CAPTCHA](captcha.md) içeren 403 sayfası. Bunu çözmek ziyaretçinin geçici yasaklamasını kaldırır, sayaçlarını sıfırlar ve onu istediği sayfaya geri gönderir. |
| kuyruk (queue) | `inspection.Queue` | Sitenin yoğun olduğunu söyleyen 503 sayfası (çevrimiçi sınırı). |

`Verdict.VisibleContext()` bir ziyaretçinin görebileceği bilgidir (`retry_after`, bir kuyruk `position` değeri); `Context()` ve `Detail()` kurallarınızı açığa vurabilir ve yalnızca kendi günlükleriniz içindir. Bir kararı kendi tanımladığınız bir değerle karşılaştırarak değil, `IsAllowed()` ile test edin: hiçbir aşamanın karar vermediği bir istek, nedeni boş olan bir izin kararıdır.

## Kurallar {#rules}

- **IP kuralı**: IPv4 ve IPv6 adresleri ile CIDR aralıkları. İzin listesi kazanır; `denyAll` izin verilmeyen herkesi reddeder.
- **Kural listesi**: kural deposundaki izinler ve yasaklamalar (manuel izinler ve yasaklamalar, geçici yasaklamalar, aşamaların istediği yasaklamalar).
- **Güvenilir tarayıcılar**: Google, Bing, Yahoo, Yandex, Facebook ve Twitter (`checks.DefaultTrustedBots()`) ile eklediğiniz herhangi bir tarayıcı; ters ve ileri DNS ile doğrulanır. Güvenilir bir tarayıcıya izin verilir; onun user agent'ını kullanan taklitçiler reddedilir. Her sonuç adres başına hatırlanır ve yeni adresler hem istemci başına hem de toplamda bir sorgu bütçesi içinde doğrulanır; böylece sahte tarayıcı seli tüm istekleri DNS sorgularında bekletemez. Bu kurala `dns.SystemResolver` üzerine kurulu bir `dns.CachedResolver` verin.
- **Honeypot**: tuzak URL isteyen bir istemciyi yasaklar; bkz. [Honeypot](honeypot.md).
- **Tarayıcı yoklamaları**: `/.env` veya `/wp-login.php` gibi tarayıcıların denediği yolları reddeder ve denemeye devam eden istemciyi yasaklar; bkz. [Tarayıcı yoklamaları](scanner-probes.md).
- **User agent**: reddedilecek user agent parçaları (örneğin SEO tarayıcıları ve arşivleyiciler) ve isteğe bağlı olarak boş bir user agent.
- **Başlıklar**: reddedilecek başlık değerleri ve her tarayıcının gönderdiği, bir isteğin sahip olması gereken başlıklar.
- **Ters DNS**: listelediğiniz alan adları altındaki ana bilgisayar adlarını ve isteğe bağlı olarak ana bilgisayar adı olmayan ya da ana bilgisayar adı geri çözümlenmeyen istemcileri reddeder. Her yeni adres için sorgu bütçesi olmadan DNS sorgusu yapar; bu yüzden yalnızca bunu sınırlayan bir katmanın (örneğin bir CDN veya bir proxy'nin hız sınırı) arkasında kullanın.

## Filtreler {#filters}

Filtreler her istemcinin ne yaptığını sayar ve sınırı aşan bir istemciye doğrulama (challenge) sunar:

- **Frekans**: saniye, dakika, saat ve gün başına istek sayısı. Her sınır `filters.FrequencyConfig` içinde bir `*int` değeridir; nil sınırı kapatır ve `DefaultFrequencyConfig()` hiçbirini ayarlamaz, bu yüzden istediklerinizi kendiniz ayarlayın. PHP projesinin varsayılanları 5, 60, 1.000 ve 5.000'dir.
- **Çerez**: JavaScript tarafından ayarlanan bir çerez. `CookieFilter.Script(nonce)` çıktısını sayfalarınızın `<head>` bölümüne yazdırın; bunu hiç çalıştırmayan bir istemciye doğrulama sunulur. Bkz. [JavaScript çerezi](javascript-cookie.md).
- **Referer**: `Referer` olmadan gelen istekler.
- **İstemci başına oturumlar**: istemci başına farklı oturum sayısı (middleware'in `SessionID` seçeneği).
- **Çevrimiçi ziyaretçiler**: aynı anda çevrimiçi olan ziyaretçiler. Sınırı aşan bir ziyaretçiye doğrulama yerine kuyruk verilir (503). Ziyaretçiler oturuma göre sayılır, bu nedenle oturum çerezini bırakan bir bot her istekte yeni bir yer kapar: frekans filtresini bunun önünde tutun.

Bir istemci, bir IPv4 adresi veya bir IPv6 ağıdır (varsayılan olarak `/64`; her filtrenin yapılandırmasındaki `IPv6Prefix`). Sayaçlar, tüm sunucuların paylaşması gereken sayaç deposunda tutulur ([Depolama](storage.md)).

## Yasaklamalar {#bans}

- **Geçici yasaklamalar** (`rules.NewTemporaryBans`, `shieldon.WithTemporaryBans` ile verilir). Bir aşamanın doğrulama sunduğu ziyaretçi, verdiğiniz saniye kadar (PHP'nin varsayılanlarında bir saat) yasaklanır ve CAPTCHA'yı çözene veya yasaklama bitene kadar her istekte onu görür. Bu olmadan doğrulama yalnızca tetiklenen pencere süresince geçerlidir.
- **Yükseltme** (PHP'de olduğu gibi varsayılan olarak kapalıdır). `checks.NewRuleListRule` kurucusuna `rules.DefaultEscalation()` (veya `rules.NewEscalation`) verin: hızlı aralıklarla istek göndermeye devam eden yasaklı bir ziyaretçi (her biri bir öncekinden en fazla 5 saniye sonra gelen 10 istek; 1.800 saniyelik bir duraklama sayacı sıfırlar) kalıcı olarak yasaklanır. Yasaklı bir ziyaretçinin her isteği için bir yazma işlemine mal olur. Bunu dikkatle açın: insanlar da bunu tetikleyebilir (doğrulama sayfasını yenileyen biri, görünüm başına birkaç istek gönderen tek sayfalık bir uygulama, tek bir adresin arkasındaki birçok kullanıcı).
- **Manuel yasaklamalar** `actions.BanIP` ile yapılır; CAPTCHA bunları kaldıramaz. `actions.UnbanIP` bir yasaklamayı kaldırır, `actions.AllowIP` bir adrese izin verir.
- **Bir aşamanın istediği yasaklamalar**. [Honeypot](honeypot.md) ve [tarayıcı yoklamaları](scanner-probes.md) istemciyi kendileri yasaklar; kendi yazdığınız bir aşama da `inspection.Deny(reason, detail, ctx, inspection.BanFor(3600))` (veya `inspection.BanForGood()`) döndürerek bunu yapabilir. Bu yasaklamalar, `shieldon.WithRequestedBans` ile verdiğiniz `rules.RequestedBans` tarafından saklanır.

Yasaklamalar kural listesi aşaması tarafından okunur. O olmadan geçici yasaklamalar yine saklanır ancak hiçbir şey bunları uygulamaz. Kalıcı yasaklamalar [uç güvenlik duvarlarına](edge-firewalls.md) gönderilebilir.

## Olaylar {#events}

Güvenlik duvarı ve eylemler olaylar yayınlar (`events` paketi): `VisitorBlocked`, `IPBanned`, `BanEscalated`, `CaptchaPassed`, `IPUnbanned`, `IPAllowed`, `AllowRevoked`, `CountersReset`, `ExpiredPruned`, `SettingsUpdated` ve `EdgeSynced`. `shieldon.WithEvents` ile bir `dispatch.EventDispatcher` verin ve `dispatch.On` ile dinleyin:

```go
logBlocked := dispatch.On(func(ctx context.Context, e *events.VisitorBlocked) error {
	slog.InfoContext(ctx, "blocked", "ip", e.Visitor.IP(), "reason", e.Verdict.Reason())
	return nil
})
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatch.New(logBlocked)))
```

PHP panelinin yaptığı gibi engellenen isteklerin günlüğünü tutmak için, böyle bir dinleyiciden bunları bir `logs.Repository` ile yazın (SQL sürümü `sqlstore.NewLogRepository`'dir).

## Ayrıca bkz. {#see-also}

- [Middleware](middleware.md) ve [Framework'ler](frameworks.md).
- [Yapılandırma](configuration.md): çalışma zamanı ayarları ve eylemler.
