# Genişletme {#extending}

[Tüm dokümantasyon](README.md)

Shieldon, iyi tanımlanmış birkaç noktadan genişletilebilecek şekilde tasarlanmıştır. Bu sayfa şu konuları ele alır: kendi aşamanızı yazmak ve onu sıra denetimi için tanımlamak, bir aşamadan yasaklama istemek, CAPTCHA sürücüsü eklemek, ayar eklemek, depoları ve uyarı kanallarını değiştirmek.

## Kendi aşamanız {#your-own-stage}

`inspection.Stage` arayüzünü (tek bir metot: `Inspect`) uygulayın ve aşamanızı diğerleriyle birlikte `inspection.NewInspectionPipeline` fonksiyonuna verin. Aşamanız ziyaretçi başına sayım yapıyorsa `inspection.Resettable` arayüzünü de uygulayın; böylece çözülen bir CAPTCHA sayımı sıfırdan başlatır. Kararlarında `enums.ReasonCustomRule` kullanın ve hangi kuralın eşleştiğini ayrıntı alanında belirtin. Böylece günlüklerinizde ikisi birden yer alır, yerleşik nedenler de yerleşik aşamalara ayrılmış kalır.

```go
// BlockWpLoginProbes denies requests for WordPress's login page on a site
// that runs no WordPress.
type BlockWpLoginProbes struct{}

func (BlockWpLoginProbes) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	if strings.HasPrefix(visitor.NormalizedPath(), "/wp-login.php") {
		return inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, nil), nil
	}
	return nil, nil
}
```

Kararı sonraki aşamaya bırakmak için `nil, nil` döndürün. Hata yalnızca bir şey başarısız olduğunda döndürülmelidir (bir depo, bir sorgu ya da sona ermiş bir context): hata denetim hattını durdurur ve middleware (ara yazılım) 503 ile yanıt verir. Hiçbir aşama karar vermezse denetim hattının kararı `inspection.Undecided()` olur ve bu kararın eylemi izin ver (allow) olur. Bir kararı `IsAllowed()` veya `Action()` ile sınayın; asla kendi oluşturduğunuz bir kararla karşılaştırmayın. Yolu `NormalizedPath()` ile okuyun (kodu çözülmüş; `//`, `.` ve `..` çözümlenmiş hâli). Böylece `/x/../wp-login.php` gibi bir istek gözden kaçamaz.

Sade bir aşama, bir [yerleşimde](rule-components.md) tür adıyla (`inspection.TypeName`) görünür. Orada taşınabilir ve kapatılabilir, ancak sıra denetimi tarafından hiçbir zaman değerlendirilmez.

### Aşamanızı tanımlama {#describing-your-stage}

Aşamanıza bir kimlik, bir ad, bir açıklama, seçenekler ve neye karar verdiği bilgisini kazandırmak için bunun yerine `inspection.DescribedStage` arayüzünü uygulayın. `Describe` alıcısını (receiver) okumamalıdır; böylece kapalı bir aşama oluşturulmadan tanımlanabilir. Kimlik, kaydedilmiş bir sıranın aşamayı adlandırmak için kullandığı değerdir: bir küçük harfle başlar, ardından küçük harfler, rakamlar, `_`, `.` ve `-` gelebilir ve en fazla 64 karakter olabilir. Bu yüzden yayımladıktan sonra kimliği değiştirmeyin. [Sıra denetimi](rule-components.md#the-order-check) aşamayı türüne, kararlarına ve maliyetine göre değerlendirir.

```go
// BlockCountries denies the countries Cloudflare names in CF-IPCountry.
// Trust that header only behind Cloudflare (httpx.ForEdge).
type BlockCountries struct {
	Blocked []string // ISO codes, such as "XX"
}

func (*BlockCountries) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:           "app.countries",
		Name:         "Countries",
		Description:  "Denies requests from the blocked countries, by Cloudflare's CF-IPCountry header.",
		Kind:         enums.StageKindRule,
		Verdicts:     []enums.Action{enums.ActionDeny},
		Cost:         enums.StageCostMemory,
		Settings:     []string{"app.countries."},
		Translations: map[string]inspection.Translation{"zh_TW": {Name: "國家"}},
	}
}

func (s *BlockCountries) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	country, _ := visitor.Header("CF-IPCountry")
	if slices.Contains(s.Blocked, strings.ToUpper(country)) {
		return inspection.Deny(enums.ReasonCustomRule, "country "+country, nil, nil), nil
	}
	return nil, nil
}
```

Tanımın verdiği taahhütlere güvenilir. `Verdicts`, `Inspect` metodunun döndürebileceği her eylemi listelemelidir. `enums.StageCostMemory` ise `Inspect` metodunun yalnızca isteği okuduğunu ve hiçbir yan etkisi olmadığını (depo, sayaç veya ağ erişimi yok) taahhüt eder, çünkü [deneme çalıştırması (dry run)](rule-components.md#try-a-request) bu aşamayı uydurma bir istek üzerinde çalıştırır. `Settings`, aşamanın seçeneklerini oluşturan ayarların anahtar öneklerini listeler (bunları [şemanıza](#your-own-settings) ekleyin). `inspection.NewStageDescription` bir tanımı denetler ve hatalı bir tanımın yol açacağı hatayı döndürür.

### Yasaklama isteme {#asking-for-a-ban}

Bir aşama, honeypot (bal küpü) ve tarayıcı yoklamalarının yaptığı gibi, güvenlik duvarından ziyaretçiyi yasaklamasını isteyebilir. Bunun için bir `inspection.BanRequest` ile birlikte reddet (deny) kararı döndürün ve aşamayı `Bans: true` ile tanımlayın. Böylece aşama, ziyaretçileri geçiren bir aşamanın üstünde çalıştığında sıra denetimi uyarı verir.

```go
ban, err := inspection.BanFor(3600)
if err != nil {
	log.Fatal(err)
}
ban, err = ban.WaitingFor(3, 600) // the third such request within 600 seconds
if err != nil {
	log.Fatal(err)
}
verdict := inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, &ban)
```

`inspection.BanForGood()` kalıcı yasaklama uygular. Güvenlik duvarı, yasaklamayı `shieldon.WithRequestedBans` ile verdiğiniz `rules.RequestedBans` aracılığıyla saklar. Bir sayaç deposu tanımlıysa, bir yasaklamanın uygulanmadan önce beklediği istekleri de sayar. Dahili bir adres asla yasaklanmaz. Yasaklama `stage_ban` olarak [uyarı ile bildirilir](alerts.md); kalıcı bir yasaklama ise [uç güvenlik duvarlarına](edge-firewalls.md) gönderilir.

## Kendi CAPTCHA'nız {#your-own-captcha}

`captcha.Captcha` arayüzünü uygulayın. `Form(ctx, visitor, options)`, doğrulama (challenge) formunun içine giren alanları ve betikleri her değeri kaçışlanmış (escaped) olarak döndürür. `Verify(ctx, visitor, input)` ise gönderilen alanların bulmacayı çözüp çözmediğini bildirir; herhangi bir hata her zaman başarısızlık sayılır, asla geçiş sayılmaz. İki çağrı arasında hiçbir durum tutmayın, çünkü form ile cevap farklı sunuculara ulaşabilir. Sürücüyü middleware'e `Options.Captcha` olarak verin.

Formu stil gerektiren bir sürücü `captcha.HasStyles` arayüzünü de uygular. Middleware bu stilleri CSP nonce ile birlikte sayfanın `<head>` öğesine yerleştirir (bkz. [Middleware](middleware.md#the-pages)). Sürücünün metinleri için kendine ait bir önek altındaki anahtarlarla `options.TextOr(key, def)` kullanın; böylece bir sayfa bu metinleri çevirebilir.

## Kendi ayarlarınız {#your-own-settings}

Kendi ayarlarınızı şemaya ekleyerek onları çalışma zamanında düzenlenebilir hâle getirebilirsiniz. Bu ayarlar Shieldon'un kendi ayarları gibi doğrulanır:

```go
blocked, err := settings.NewSetting("app.countries.blocked", enums.SettingTypeStrings, settings.Bounds{})
if err != nil {
	log.Fatal(err)
}
schema := settings.DefaultSchema().With(blocked)
```

`settings.Bounds`, tamsayılar için bir en küçük ve en büyük değer, dizeler için bir desen ya da bir seçenek listesi alır.

## Diğer depolar ve kanallar {#other-stores-and-channels}

- Her depo bir arayüzdür: `rules.RuleRepository`, `contracts.CounterStore`, `logs.Repository`, `contracts.SettingsRepository`, `edge.StateRepository` ve `components.Repository`. İlgili durumu başka bir yerde tutmak için bunlardan birini uygulayın. Hazır gelenler [Depolama](storage.md) sayfasında listelenmiştir. `cachestore.NewCounterStore` herhangi bir `contracts.Cache` (`Get`, TTL ile `Set`, `Delete`) kabul eder; bu genellikle kendi sayaç deponuzu yazmaktan daha az iş gerektirir.
- Başka bir uyarı kanalı için `alerts.Sender` arayüzünü uygulayın ve onu `alerts.Channel{Name: "...", Sender: ...}` biçiminde `alerts.NewChannels` fonksiyonuna verin. Gönderimleri başka bir HTTP istemcisi üzerinden yapmak için `alerts.WebhookPoster` arayüzünü uygulayın. Bkz. [Uyarılar](alerts.md#channels).
- Olaylar (`events` paketi) herhangi bir `contracts.EventDispatcher` uygulamasına iletilebilir; hazır gelen uygulama `dispatch.New`'dir. Bkz. [Nasıl çalışır](how-it-works.md#events).

## Ayrıca bkz. {#see-also}

- [Nasıl çalışır](how-it-works.md): aşamanızın katıldığı denetim hattı.
- [Kural bileşenleri](rule-components.md): sıra denetimi ve deneme çalıştırması.
- [Middleware olmadan](without-middleware.md): karara göre eylemi kendiniz gerçekleştirme.
