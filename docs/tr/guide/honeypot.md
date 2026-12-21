# Honeypot {#honeypot}

[Tüm dokümantasyon](README.md)

Zafiyet tarayıcıları bir sitenin betiklerinden API uç noktalarını çıkarır ve bunları dener. Honeypot (bal küpü) onlara bulacak bir şeyler sunar: derlenmiş JavaScript'inize gizlenmiş, ödeme, sipariş ve hesap uç noktalarına benzeyen ve hiçbir insanın istemediği tuzak URL'ler.

![Honeypot: bir TrapGenerator tuzak yolları shieldon-honeypot.json dosyasına yazar; derleme süreciniz bu yolları içeren tuzak kodunu derlenmiş JavaScript'inize yerleştirir; bir tuzağı isteyen zafiyet tarayıcısı reddedilir ve yasaklanır, siteler arası (cross-site) bir web tarayıcısı isteği ise reddedilip günlüğe kaydedilir ancak varsayılan olarak yasaklanmaz.](../../images/honeypot.svg)

## Kurulum {#setting-it-up}

Tuzak dosyasını bir kez `honeypot.TrapGenerator` ile oluşturun ve `honeypot.TrapFile` ile kaydedin. `checks.HoneypotRule` aşamasını denetim hattında IP kuralının, kayıtlı kuralların ve güvenilir tarayıcıların altına yerleştirin ve aşamanın istediği yasaklamaları saklaması için güvenlik duvarına bir `rules.RequestedBans` verin:

```go
traps := honeypot.NewTrapFile("/var/lib/myapp/shieldon-honeypot.json")
if !traps.Exists() {
	// 12 traps from the default keywords, drawn with crypto/rand.
	set, err := honeypot.NewTrapGenerator(nil).Generate(12, honeypot.DefaultKeywords(), nil, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	if err := traps.Write(set); err != nil {
		log.Fatal(err)
	}
}

day := int64(86400) // nil bans for good
trapRule, err := checks.NewHoneypotRule(traps, checks.HoneypotConfig{BanSeconds: &day})
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), trapRule /* ... */)
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, nil, 64)))
```

Derleme süreciniz yolları betiklerinize yerleştirmelidir: `traps.Load().Traps()` bunları listeler (`Load`, dosya eksik veya kullanılamaz olduğunda nil döndürür; nedenini `Problem()` söyler). Üretecin üçüncü argümanı, uygulamanızın sunduğu yolları reddedebilir. Bir route'a eşlenmiş olsun ya da olmasın her istek güvenlik duvarına ulaşmalıdır, bu yüzden router'ınızın tamamını [middleware (ara yazılım)](middleware.md) ile sarın.

## Bir tuzak ne yapar {#what-a-trap-does}

Bir tuzağa herhangi bir yöntemle yapılan istek reddedilir ve adres `BanSeconds` süresince yasaklanır (varsayılan olarak bir gün; nil süresiz yasaklar ve bu da yasaklamayı [uç güvenlik duvarlarına](edge-firewalls.md) gönderir). İstek `honeypot` nedeniyle günlüğe kaydedilir ve `honeypot_ban` olarak [uyarı gönderilir](alerts.md).

## Yasaklamaya yol açmayan isabetler {#hits-that-do-not-ban}

Bazı isabetler yasaklama olmadan reddedilir; böylece kimse honeypot'u kendi ziyaretçilerinize karşı kullanamaz:

- Sitenin kendi betiğinin yaptığı bir getirme (fetch) olmayan web tarayıcısı istekleri: yalnızca `Sec-Fetch-Site` değeri `same-origin` (veya `none`), `Sec-Fetch-Dest` değeri `empty`, `Sec-Fetch-Mode` değeri `cors` (veya `same-origin`) olan ve `Sec-Purpose` içermeyen istekler yasaklanır. Başka bir sitede bir tuzağı gösteren bir `<img>`, bir tuzağa verilen bağlantı ve kullanıcılarınızın gönderdiği HTML'deki bir `<a ping>` veya `<link rel=prefetch>` kimsenin yasaklanmasına yol açmaz. Bu başlıkların hiçbirini içermeyen bir istek (zafiyet tarayıcıları, betikler, komut satırı istemcileri), `Sec-Purpose` göndermediği sürece yasaklanır.

  Bu başlıklar istemcinin kendi beyanıdır: her istekle `Sec-Fetch-Site: cross-site` gönderen bir zafiyet tarayıcısı yasaklamadan kurtulur (tuzağa yaptığı her istek yine de reddedilir). `BanCrossSite: true` bu tür istekleri de yasaklar, ancak bunun bedeli varsayılan ayarın önlediği saldırıdır: ziyaretçilerinizin açtığı herhangi bir sayfa, bir `<img>` içine tuzak koyarak onların yasaklanmasına yol açabilir. Bkz. [Başka siteler için yapılan istekleri yasaklama](cross-site-bans.md).
- Dahili bir adres (loopback, özel, CGNAT). Middleware'e bildirmediğiniz bir proxy'nin arkasında her istemci o proxy gibi görünür; onu yasaklamak herkesi yasaklamak olur. Önce güvenilir proxy'lerinizi tanımlayın.
- Güvenilir tarayıcılar aşamasının doğrulayamadığı bir arama motoru tarayıcısının user agent'ını kullandığını iddia eden istemci en fazla 10 dakika yasaklanır (tarayıcıları `Crawlers` içinde verin ve o aşamayı honeypot'un üstünde tutun).

## Tuzakları yönetme {#managing-the-traps}

Tuzakları değiştirmek için yeni bir dosya yazın, ön yüzünüzü yeniden derleyin ve ikisini birlikte dağıtın. Aşama, yeni veya düzenlenmiş bir tuzak dosyasını bir sonraki istekte okur. Her sunucuda aynı tuzakların bulunması için dosyayı dağıtımınızla birlikte tutun.

## Ayrıca bkz. {#see-also}

- [Tarayıcı yoklamaları](scanner-probes.md): zafiyet tarayıcılarını yasaklayan diğer aşama.
- [Nasıl çalışır](how-it-works.md#bans).
