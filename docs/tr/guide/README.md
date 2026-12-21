# Shieldon for Go dokümantasyonu {#shieldon-for-go-documentation}

Go uygulamaları için bir web uygulama güvenlik duvarı (WAF) olan Shieldon for Go'nun kurulumu, yapılandırılması ve çalıştırılması için kılavuzlar: standart kütüphane dışında hiçbir bağımlılığı olmayan bir `net/http` middleware'i (ara yazılım). [Kurulum](installation.md) ve [Nasıl çalışır](how-it-works.md) sayfalarıyla başlayın; geri kalanını istediğiniz sırayla okuyabilirsiniz. Projenin ana sayfası [README](../../../readmes/README.tr.md) dosyasıdır, API başvurusu ise [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go) adresindedir.

Bu modül, PHP projesinin Core bölümünün, yani Shieldon 3.x'in framework'ten bağımsız kısmının Go sürümüdür. PHP projesinin yönetim paneli, REST API'si, MCP sunucusu ve Artisan komutları Laravel entegrasyonuna aittir ve Go'ya aktarılmamıştır; ancak bunların çağırdığı eylemler ve ayarlar aktarılmıştır.

## Başlarken {#getting-started}

| Belge | Kapsadığı konular |
|---|---|
| [Kurulum](installation.md) | Gereksinimler, modül, tablolar, router'ınızı (yönlendirici) sarmalama, bir CDN veya yük dengeleyici arkasında istemcinin adresi, zamanlanmış temizleme, güncelleme. |
| [Nasıl çalışır](how-it-works.md) | Terimler, denetim hattı, kararlar, kurallar, filtreler, yasaklamalar ve olaylar. |
| [Yapılandırma](configuration.md) | Her aşamanın seçenekleri ve varsayılanları, çalışma zamanı ayarları, eylemler, sayfalar ve çevirileri. |
| [Middleware](middleware.md) | Seçenekleri, oturumlar, sayfalar, kapalı kalma (fail-closed) veya açık kalma (fail-open), yanıttan sonra gönderilen uyarılar. |
| [Framework'ler](frameworks.md) | `net/http`, Chi, Gorilla, Echo, Gin ve Fiber. |

## Koruma {#protection}

| Belge | Kapsadığı konular |
|---|---|
| [Kural bileşenleri](rule-components.md) | Aşamaları çalışma zamanında sıralama ve açıp kapatma, sıra denetimi, kod yazmadan oluşturulan bileşenler, bir isteği deneme. |
| [Honeypot](honeypot.md) | JavaScript kodunuza gizlenen ve bunlardan birini isteyen herkesi yasaklayan tuzak URL'ler. |
| [Tarayıcı yoklamaları](scanner-probes.md) | Zafiyet tarayıcılarının denediği yolları reddetme ve denemeye devam edenleri yasaklama. |
| [Başka siteler için yapılan istekleri yasaklama](cross-site-bans.md) | Bir tarayıcının başka bir site için yaptığı isteğin neden varsayılan olarak yasaklanmadığı ve onu yasaklayan ayar. |
| [JavaScript çerezi](javascript-cookie.md) | JavaScript çalıştırmayan istemcilere doğrulama (challenge) sunma ve AJAX ile API istemcilerinin çalışmaya devam etmesini sağlama. |
| [CAPTCHA sürücüleri](captcha.md) | Görsel, iş kanıtı (proof of work), kaydırmalı bulmaca, reCAPTCHA ve Turnstile: her birinin neyi kanıtladığı ve maliyeti. |

## Operasyonlar {#operations}

| Belge | Kapsadığı konular |
|---|---|
| [Uyarılar](alerts.md) | Slack, Discord ve Telegram'a gönderilen yasaklama uyarıları, taşma koruması, yanıttan sonra gönderme. |
| [Uç güvenlik duvarları](edge-firewalls.md) | Kalıcı yasaklamaları Cloudflare, AWS WAF, Google Cloud Armor veya Azure WAF'a gönderme ve bir ucun arkasında istemcinin adresini okuma. |
| [Depolama](storage.md) | SQL, önbellek ve bellek içi depolar ile zamanlanmış temizleme. |
| [Birden fazla sunucuda çalıştırma](several-servers.md) | Hangi durumun nerede tutulduğu ve her sunucunun neyi paylaşması gerektiği. |
| [Bilinen sınırlamalar](known-limitations.md) | Bilinmesi gereken ödünleşimler. |

## Middleware'in ötesinde {#beyond-the-middleware}

| Belge | Kapsadığı konular |
|---|---|
| [Genişletme](extending.md) | Kendi aşamalarınız, CAPTCHA sürücüleriniz, ayarlarınız ve depolarınız. |
| [Middleware olmadan](without-middleware.md) | Karara kendi handler'ınızda (işleyici) kendiniz göre davranma; uyarılar, uç senkronizasyonu ve temizleme elle bağlanarak. |

## Go sürümü {#the-port}

[PORTING.md](../../../PORTING.md), PHP projesinin Core bölümündeki her dosyayı Go karşılığıyla eşleştirir ve PHP'den kasıtlı olarak yapılan her farkı listeler; [CHANGELOG.md](../../../CHANGELOG.md) ise sürüm başına değişiklikleri listeler. PHP projesinin Laravel entegrasyonu ve yönetim paneli için kendi dokümantasyonu <https://terrylinooo.github.io/shieldon/3.x/> adresindedir.
