# CAPTCHA sürücüleri {#captcha-drivers}

[Tüm dokümantasyon](README.md)

Kendisine doğrulama (challenge) sunulan ziyaretçi, CAPTCHA içeren bir sayfa görür. Ziyaretçi bunu çözdüğünde geçici yasaklaması kalkar ve filtre sayımları sıfırlanır; böylece bir sonraki isteği geçer. Bu sayfa sürücüleri karşılaştırır, kendi sunucunuzda barındırılan sürücülerin token'larını nasıl tuttuğunu açıklar ve iş kanıtı (proof of work) ile kaydırmalı bulmacayı ele alır: her birinin neyi kanıtladığını, neyi durdurmadığını ve maliyetini.

## Sürücü seçimi {#choosing-a-driver}

Her sürücü `captcha.Captcha` arayüzünü uygular. Kullanacağınız sürücüyü [middleware'e (ara yazılım)](middleware.md) `Options.Captcha` olarak verin.

| Sürücü | Yapıcı | Ziyaretçinin yaptığı | Üçüncü taraf |
|---|---|---|---|
| Görsel | `captcha.NewImageCaptcha` | Sunucuda çizilen bir görseldeki karakterleri yazar. | Yok. |
| İş kanıtı | `captcha.NewProofOfWorkCaptcha` | Hiçbir şey: tarayıcı kısa bir süre çalışır ve formu kendisi gönderir. | Yok. |
| Kaydırmalı bulmaca | `captcha.NewSliderCaptcha` | Bir yapboz parçasını resimdeki boşluğa sürükler (veya ok tuşlarını kullanır). | Yok. |
| reCAPTCHA v2, v3 | `captcha.NewReCaptcha`, `captcha.NewReCaptchaV3` | Google'ın onay kutusunu işaretler ya da hiçbir şey yapmaz (v3 arka planda puanlar). | Google. |
| Turnstile | `captcha.NewTurnstile` | Genellikle hiçbir şey; kararı Cloudflare verir. | Cloudflare. |

- Kendi sunucunuzda barındırılan sürücüler en az 16 baytlık bir gizli anahtar (bunu kodunuzun dışında tutun), sayaç deposu, bir saat ve `DefaultImageOptions()`, `DefaultProofOfWorkOptions()` ya da `DefaultSliderOptions()` temel alınarak oluşturulan seçenekler alır. Görseller standart kütüphane ile çizilir; herhangi bir C kütüphanesine veya yazı tipi dosyasına gerek yoktur.
- reCAPTCHA ve Turnstile; site anahtarınızı, gizli anahtarınızı ve cevabı sağlayıcıyla doğrulayan bir `contracts.FormPoster` alır. `captcha.NewHTTPFormPoster(nil)` isteği 5 saniyelik bir zaman aşımıyla gönderir ve yönlendirmeleri izlemez; bunlardan herhangi birini değiştirmek için kendi `*http.Client` nesnenizi verin.
- reCAPTCHA v3'te `MinScore` (0,5) değerinin altında puan alan bir ziyaretçinin başvurabileceği bir bulmaca yoktur; bu ziyaretçi yasaklama sona erene kadar başarısız olmaya devam eder. Bu nedenle insanların mutlaka ulaşması gereken sayfalarda yalnızca buna güvenmeyin.
- Sağlayıcıların betiklerine Content-Security-Policy'nizin izin vermesi gerekir; sayfanın nonce değerini `captcha.FormOptions.Nonce` içinde (middleware'in `FormOptions` seçeneği) iletin.

Kendi yazacağınız bir sürücü de `captcha.Captcha` arayüzünü uygular: `Form` forma konacak alanları döndürür, `Verify` ise gönderilen alanları denetler. Sürücünüz bir stil dosyasına ihtiyaç duyuyorsa `captcha.HasStyles` arayüzünü de uygulayın.

## Kendi sunucunuzda barındırılan token'lar {#self-hosted-tokens}

Kendi sunucunuzda barındırılan üç sürücü de oturum tutmaz: form, ziyaretçinin IP adresine bağlı, tek bir deneme için geçerli, sayaç deposunda harcanan ve verdiğiniz gizli anahtarla imzalanan bir token taşır. Birden fazla sunucu kullanıyorsanız hepsinin aynı gizli anahtara ve aynı sayaç deposuna ihtiyacı vardır; bkz. [Depolama](storage.md). Token'lar ve cevaplar sabit zamanda karşılaştırılır.

## İş kanıtı {#proof-of-work}

İş kanıtı, [ALTCHA](https://altcha.org/) yaklaşımını izler: sayfa, rastgele bir tuz ile gizli bir sayının SHA-256 özetini yayımlar; tarayıcıdaki bir betik bu sayıyı bulana kadar sayıları tek tek dener ve ardından formu gönderir. Sunucu cevabı tek bir hash hesaplamasıyla denetler. Betik sayfaya gömülüdür ve HTTP sayfalarında da çalışır; harici dosya, çerez veya izleme yoktur.

- Kanıtladığı şey istemcinin JavaScript çalıştırdığıdır; amaç CPU harcatmak değildir. Betikle çalışan bir çözücü (aynı aramayı yerel kodla yapan) token başına yalnızca birkaç milisaniye harcar. Çözmek doğrulamayı kaldırıp sayımları sıfırladığından böyle bir istemciyi yalnızca cevaplara uygulanan bir hız sınırı yavaşlatabilir; yükseltme de onu yakalamaz. Kazıyıcıları durdurmak için görsel CAPTCHA, Turnstile veya reCAPTCHA kullanın.
- Zorluğu `MaxNumber` belirler: tarayıcının deneyeceği en fazla sayı adedi (1.000 ile 10.000.000 arası). Varsayılan değer olan 250.000'de en kötü durum şöyledir: masaüstü Chrome'da yaklaşık 0,3 saniye, orta segment bir telefonda 1 ile 1,5 saniye, eski ve düşük segment bir telefonda ise yaklaşık 3 saniye; ortalama süre bunun yarısıdır. `MaxNumber` değerini iki katına çıkarmak bu sürelerin hepsini iki katına çıkarır.
- Content-Security-Policy kullanıyorsanız sayfa nonce değerini iletmelidir, aksi halde betik engellenir. Görsel CAPTCHA ise hiçbir betik gerektirmez.

## Kaydırmalı bulmaca {#slider-puzzle}

Kaydırmalı bulmaca, [rc-slider-captcha](https://github.com/caijf/rc-slider-captcha) etkileşimini örnek alır: bir resimden yapboz biçiminde bir boşluk kesilir; ziyaretçi parçayı fare, parmak veya kalemle bu boşluğa sürükler ya da ok tuşlarıyla hareket ettirip Enter tuşuna veya düğmeye basar.

### Neyi durdurmaz {#what-it-does-not-stop}

Görsel CAPTCHA'ya göre tek üstünlüğü dokunmatik ekranlardaki kullanım kolaylığıdır:

- **Körlemesine tahmin**. Resme hiç bakmadan, erişim aralığındaki herhangi bir x değerini gönderen bir betik, denemelerinin (2 × tolerans + 1) / konum sayısı kadarında başarılı olur: varsayılan değerlerle yaklaşık %5. Yapıcı, %6'nın üzerine çıkan seçenekleri reddeder.
- **Boşluğu bulma**. Boşluk resimde açıkça görülür. Şablon eşleştirme, kenar algılama veya bir görü modeli onu kolayca bulur.
- **Sahte sürüklemeler**. Sürükleme denetimleri (en az `MinDuration` ms; cetvelle çizilmiş gibi düz ve sabit hızda ilerlemeyen bir işaretçi izi) ziyaretçinin tarayıcısında yapılır; dolayısıyla bir bot bu denetimleri geçecek her veriyi gönderebilir.

### Iskalama sınırı {#the-miss-limit}

Bir betiği yavaşlatan şey **ıskalama sınırı**: `MaxMisses` (3) yanlış cevaptan sonra istemci (filtrelerin saydığı biçimde, yani bir IPv4 adresi ya da `IPv6Prefix` bitlik bir IPv6 ağı) en fazla `MissWindow` saniye (600) bekler ve formu ne kadar dakika beklemesi gerektiğini gösterir. Yalnızca geçerli bir token taşıyan cevaplar sayılır; bu sayede kimse başka bir adresi kilitleyemez.

Bunun bedeli: **tek bir adresin arkasındaki herkes tek bir istemcidir**. Bir mobil operatörün NAT'ı arkasındaki, bir ofisteki veya bir okulun /64 ağındaki ziyaretçiler aynı adresi paylaşır; bunlardan biri üç kez ıskaladığında o adreste doğrulama sunulan tüm ziyaretçiler bekler. `MaxMisses` değerini artırın, `MissWindow` değerini kısaltın, sınırı tamamen kapatmak için `MaxMisses` değerini 0 yapın ya da paylaşılan adresler arkasında çok sayıda ziyaretçisi olan bir site için başka bir sürücü seçin.

### Boyut, resimler ve maliyet {#size-pictures-and-cost}

Resim `Width` × `Height` (320 × 160), parça ise `PieceSize` (50) boyutundadır. Her form, `data:` URI'leri olarak sayfaya gömülen iki görsel çizer (yaklaşık 30 KB'lık bir sayfa). `Backgrounds`, kendi resimlerinizi (JPEG, PNG veya GIF dosyalarının yolları) alır ve bunları sığacak şekilde kırpar. Büyük bir resim ilk kullanıldığında çözülür; bulmacanın iki katı boyutuna ölçeklenmiş bir kopyası süreç içinde, `CacheDirectory` ayarlanmışsa diğer süreçler için diskte de tutulur.

### Stiller ve erişilebilirlik {#styles-and-accessibility}

Kaydırıcı `captcha.HasStyles` arayüzünü uygular: middleware, `Styles()` çıktısını sayfanın `<head>` bölümüne ekler (`middleware.Page.Styles`); kendi sayfanızı kullanıyorsanız aynısını yapmanız gerekir. Tutamaç, değerini taşıyan bir `role="slider"` öğesidir ve odaklandığında klavye talimatları sesli okunur. Resmi göremeyen bir ziyaretçi bulmacayı çözemez: doğrulama sayfanızda bir iletişim bağlantısı ya da başka bir sürücü sunun.

## Ayrıca bkz. {#see-also}

- [Nasıl çalışır](how-it-works.md#bans): bir CAPTCHA'nın kaldırdığı geçici yasaklama.
- [Middleware (ara yazılım)](middleware.md#the-pages): doğrulama sayfası.
