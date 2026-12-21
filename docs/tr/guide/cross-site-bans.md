# Başka siteler için yapılan istekleri yasaklama {#ban-requests-made-for-other-sites}

[Tüm dokümantasyon](README.md)

[Honeypot](honeypot.md) ve [tarayıcı yoklamaları](scanner-probes.md), sitenizin hiçbir ziyaretçisinin istemediği bir URL'yi isteyen istemciyi yasaklar. Bu sayfa, bir web tarayıcısının başka bir site için yaptığı isteğin varsayılan olarak neden reddedilip yasaklanmadığını, bu istekleri de yasaklayan anahtarın neleri yakaladığını ve bunun bedelini açıklar.

## Risk {#the-risk}

Her iki URL de herkese açıktır; dolayısıyla herkes bunlardan birini bir sayfaya koyabilir: bir forumdaki `<img src="https://your-site/.env">`, her okuyucunun web tarayıcısının bu URL'yi okuyucunun kendi adresinden istemesine yol açar. Bu istekleri yasaklamak, herhangi bir sayfanın ziyaretçilerinizi yasaklatabilmesi anlamına gelir.

## Tarayıcıların gönderdikleri {#what-browsers-send}

Tarayıcılar bir isteğin nereden geldiğini `Sec-Fetch-Site` başlığında belirtir:

| Değer | İstek |
|---|---|
| `same-origin` | Kendi sayfalarınızdan. |
| `none` | Elle yazılan bir adres veya bir yer imi. |
| `same-site` | Aynı sitenin başka bir kaynağından (kardeş bir alt alan adı). |
| `cross-site` | Başka herhangi bir siteden. |

Varsayılan olarak, başka bir site veya kaynak için yapılan bir istek (`cross-site` ya da `same-site`) reddedilir ve günlüğe kaydedilir, ancak kimseyi yasaklamaz. Her aşamanın bu istekleri de yasaklamak için bir anahtarı vardır: `checks.HoneypotConfig` ve `checks.ProbeConfig` içindeki `BanCrossSite` (çalışma zamanı ayarlarında `honeypot.ban_cross_site` ve `probes.ban_cross_site`); ikisi de varsayılan olarak false değerindedir:

```go
config := checks.DefaultProbeConfig()
config.BanCrossSite = true
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
```

## Anahtar {#the-switch}

- **Kapalı** (varsayılan): URL'yi bir sayfaya gömerek kimse ziyaretçilerinizi yasaklatamaz. Ancak başlık istemcinin beyanından ibarettir; bu yüzden her istekte `Sec-Fetch-Site: cross-site` gönderen bir zafiyet tarayıcısı her seferinde reddedilir ama hiçbir zaman yasaklanmaz.
- **Açık**: bu zafiyet tarayıcıları yasaklanır; ayrıca herhangi bir sitedeki bir sayfanın, web tarayıcısına URL'yi istettiği her ziyaretçi de (bir resim, bir bağlantı ping'i, bir ön getirme veya takip edilen bir bağlantı yoluyla), o sayfa yayında kaldığı sürece yasaklanır.

Anahtar yalnızca `cross-site` değerini taklit eden saf bir zafiyet tarayıcısını yakalar. Elle yazılmış bir adresin gönderdiklerini (`Sec-Fetch-Dest: document` ile birlikte `Sec-Fetch-Site: none`) gönderen bir zafiyet tarayıcısı, anahtar nasıl ayarlanmış olursa olsun her seferinde reddedilir ve günlüğe kaydedilir ama asla yasaklanmaz: URL'yi yapıştıran bir kişi de aynı başlıkları gönderir.

## Neden iki anahtar var {#why-there-are-two-switches}

Anahtarlar ayrıdır, çünkü göze alınan riskler de farklıdır. Bir yoklama yolunu herkes bilir, bu yüzden herhangi bir sayfa onu gömebilir. Bir honeypot tuzağı ise betiklerinizin içinde gizlidir ve bir sayfanın onu bulabilmesi için önce paketinizi okuması gerekir; honeypot'un anahtarını açmanın bedeli daha düşüktür. Bu tür zafiyet tarayıcıları sizi bu riskten daha fazla rahatsız etmiyorsa yoklamaların anahtarını kapalı bırakın.

`Sec-Fetch-*` gönderemeyecek kadar eski bir web tarayıcısı (2023 öncesi Safari) her iki durumda da bir tarayıcı yoklaması yapan bot gibi yasaklanır.

## Ayrıca bkz. {#see-also}

- [Honeypot](honeypot.md#hits-that-do-not-ban): honeypot'un yasaklamadan reddettiği diğer istekler.
- [Tarayıcı yoklamaları](scanner-probes.md#hits-that-do-not-ban).
