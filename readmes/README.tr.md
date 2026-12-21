<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://pkg.go.dev/github.com/terrylinooo/shieldon.go"><img src="https://pkg.go.dev/badge/github.com/terrylinooo/shieldon.go.svg" alt="Go Reference"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/terrylinooo/shieldon.go" alt="Go Version"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License"></a>
</p>

<p>
  <a href="../README.md">English</a> ·
  <a href="README.zh-tw.md">繁體中文</a> ·
  <a href="README.zh-cn.md">简体中文</a> ·
  <a href="README.ja.md">日本語</a> ·
  <a href="README.ko.md">한국어</a> ·
  <a href="README.fr.md">Français</a> ·
  <a href="README.de.md">Deutsch</a> ·
  <a href="README.es.md">Español</a> ·
  <a href="README.pt.md">Português</a> ·
  <a href="README.it.md">Italiano</a> ·
  <a href="README.ru.md">Русский</a> ·
  <strong>Türkçe</strong> ·
  <a href="README.vi.md">Tiếng Việt</a> ·
  <a href="README.id.md">Bahasa Indonesia</a> ·
  <a href="README.ar.md">العربية</a>
</p>

Go için bir web uygulama güvenlik duvarı (WAF): standart kütüphane dışında hiçbir bağımlılığı olmayan bir `net/http` middleware'i (ara yazılım).

Shieldon her isteği sizin handler'ınızdan (işleyici) önce inceler. İstemediğiniz adresleri ve tarayıcıları reddeder, arama motorlarını DNS ile doğrular, her istemcinin ne kadar hızlı ve ne kadar alışılmadık biçimde gezindiğini sayar ve betik gibi görünenlere CAPTCHA gösterir. CAPTCHA'yı çözen ziyaretçi gezinmeye devam eder; istek yağdırmayı sürdüren bir betik ise kalıcı olarak yasaklanabilir ve kalıcı yasaklamalar uç güvenlik duvarınıza gönderilebilir.

Bu modül, PHP projesinin framework'ten bağımsız parçası olan [Shieldon](https://github.com/terrylinooo/shieldon) 3.x Core'un Go sürümüdür: tespit kuralları, varsayılanlar ve eşikler aynıdır, veritabanı tabloları da aynıdır; böylece bir PHP servisi ile bir Go servisi bunları paylaşabilir. Middleware, `net/http`, Chi ve Gorilla ile olduğu gibi, Gin, Echo ve Fiber ile ise adaptörleri aracılığıyla çalışır.

## Nasıl savunur

![Shieldon'un katmanları: istekler önce yasaklanan istemcileri düşüren uç engelleme listesinden (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF), ardından Go uygulamanızdaki güvenlik duvarı middleware'i ve denetim hattından geçer; bu hat izin verir, 403 ile reddeder, CAPTCHA ile doğrulama (challenge) ister veya 503 ile kuyruğa alır; süresi dolan yasaklamalar uygulamada kalırken kalıcı yasaklamalar (varsayılan olarak kapalı olan yükseltme yoluyla) ve manuel yasaklamalar uca gönderilir.](../docs/images/layers.svg)

Her istek, uygulamanızda aşamalardan oluşan bir denetim hattından geçer. Kurallar isteğin nasıl göründüğüne, filtreler ise istemcinin nasıl davrandığına göre karar verir. Şüpheli bir istemciye CAPTCHA ve geçici yasaklama verilir; devam eden bir istemci kalıcı olarak yasaklanabilir ve kalıcı yasaklamalar uç güvenlik duvarınıza gönderilir, böylece istemci sunucularınıza ulaşmadan düşürülür. Bkz. [Nasıl çalışır](https://terrylinooo.github.io/shieldon.go/tr/guide/how-it-works.html).

## Özellikler

- **[Kurallar](https://terrylinooo.github.io/shieldon.go/tr/guide/how-it-works.html#rules)**: IP izin ve red listeleri, saklanan yasaklamalar, user agent'lar, başlıklar ve ters DNS.
- **[Güvenilir tarayıcılar](https://terrylinooo.github.io/shieldon.go/tr/guide/how-it-works.html#rules)**: DNS ile doğrulanan Google, Bing ve diğerleri; taklitçiler reddedilir.
- **[Davranış filtreleri](https://terrylinooo.github.io/shieldon.go/tr/guide/how-it-works.html#filters)**: istek hızları, bir JavaScript çerezi, referer, istemci başına oturumlar ve çevrimiçi ziyaretçiler.
- **[CAPTCHA](https://terrylinooo.github.io/shieldon.go/tr/guide/captcha.html)**: üçüncü taraf gerektirmeyen bir görsel, iş kanıtı (proof of work) veya kaydırmalı bulmaca ya da reCAPTCHA ve Turnstile.
- **[Honeypot](https://terrylinooo.github.io/shieldon.go/tr/guide/honeypot.html)**: JavaScript kodunuza gizlenmiş tuzak URL'ler, bunları isteyen zafiyet tarayıcılarını yasaklar.
- **[Tarayıcı yoklamaları](https://terrylinooo.github.io/shieldon.go/tr/guide/scanner-probes.html)**: `/.env`, `/wp-login.php` ve zafiyet tarayıcılarının denediği diğer yollar reddedilir; denemeye devam eden tarayıcı yasaklanır.
- **[Kural bileşenleri](https://terrylinooo.github.io/shieldon.go/tr/guide/rule-components.html)**: aşamaları çalışma zamanında sıra denetimiyle yeniden sıralayın ve açıp kapatın; kod yazmadan kurallar oluşturun.
- **[Uç güvenlik duvarları](https://terrylinooo.github.io/shieldon.go/tr/guide/edge-firewalls.html)**: kalıcı yasaklamalar, herhangi bir bulut SDK'sı gerektirmeden Cloudflare, AWS WAF, Google Cloud Armor veya Azure WAF'a gönderilir.
- **[Uyarılar](https://terrylinooo.github.io/shieldon.go/tr/guide/alerts.html)**: taşma korumalı ve yanıttan sonra gönderilen Slack, Discord ve Telegram uyarıları.
- **[Çalışma zamanı ayarları ve eylemler](https://terrylinooo.github.io/shieldon.go/tr/guide/configuration.html)**: site çalışırken adresleri yasaklayın, izin verin ve yasaklamalarını kaldırın, sınırları değiştirin ve aşamaları yeniden sıralayın.
- **[Depolama](https://terrylinooo.github.io/shieldon.go/tr/guide/storage.html)**: `database/sql` üzerinden MySQL, PostgreSQL veya SQLite, sayaçlar için herhangi bir önbellek ya da tek bir süreç için bellek; [birden fazla sunucu](https://terrylinooo.github.io/shieldon.go/tr/guide/several-servers.html) bunları paylaşır.
- **[Framework'ler](https://terrylinooo.github.io/shieldon.go/tr/guide/frameworks.html)**: `net/http`, Chi, Gorilla, Echo, Gin ve Fiber.

## Gereksinimler

- Go 1.24 veya daha yeni bir sürüm.
- Hiçbir üçüncü taraf modül gerekmez. SQL depoları, kendiniz içe aktardığınız bir `database/sql` sürücüsüne ihtiyaç duyar (örneğin `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` veya `github.com/jackc/pgx/v5/stdlib`).

Ayrıntılar [Kurulum](https://terrylinooo.github.io/shieldon.go/tr/guide/installation.html#requirements) sayfasındadır.

## Hızlı başlangıç

Modülü kurun:

```sh
go get github.com/terrylinooo/shieldon.go
```

Aşamaları ve güvenlik duvarını başlangıçta bir kez oluşturun ve tüm router'ınızı (yönlendirici) middleware ile sarın:

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/captcha"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

func main() {
	ctx := context.Background()
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	db, err := sqlstore.NewDatabase(conn, enums.DialectSQLite, "shieldon_")
	if err != nil {
		log.Fatal(err)
	}
	// Once, when installing, and again after an update (it adds what is
	// missing).
	if err := sqlstore.NewSchema(db).Create(ctx); err != nil {
		log.Fatal(err)
	}

	clk := clock.System{}
	ruleStore := sqlstore.NewRuleRepository(db, clk)
	counters := sqlstore.NewCounterStore(db, clk)

	ipRule, err := checks.NewIPRule([]string{"127.0.0.1"}, nil, false)
	if err != nil {
		log.Fatal(err)
	}
	userAgents, err := checks.NewUserAgentRule([]string{"Ahrefs", "MJ12bot"}, false)
	if err != nil {
		log.Fatal(err)
	}
	perSecond, perMinute := 5, 60
	limits := filters.DefaultFrequencyConfig()
	limits.PerSecond, limits.PerMinute = &perSecond, &perMinute
	frequency, err := filters.NewFrequencyFilter(counters, clk, limits)
	if err != nil {
		log.Fatal(err)
	}
	pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), userAgents, frequency)

	bans, err := rules.NewTemporaryBans(ruleStore, clk, 3600)
	if err != nil {
		log.Fatal(err)
	}
	firewall := shieldon.NewFirewall(pipeline, shieldon.WithTemporaryBans(bans))

	// A random secret of at least 16 bytes, kept out of your code.
	image, err := captcha.NewImageCaptcha(os.Getenv("SHIELDON_CAPTCHA_SECRET"), counters, clk, captcha.DefaultImageOptions())
	if err != nil {
		log.Fatal(err)
	}
	shield, err := middleware.New(firewall, middleware.Options{
		Captcha:    image,
		Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
	})
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })
	log.Fatal(http.ListenAndServe(":8080", shield(mux)))
}
```

Bir CDN veya yük dengeleyici arkasında, `httpx.NewVisitorFactory` (kendi proxy'leriniz) ya da `httpx.ForEdge` (Cloudflare, AWS, Google, Azure) ile oluşturulmuş bir `Options.Visitors` iletin; aksi halde her ziyaretçi proxy'nin adresinden geliyormuş gibi görünür ve proxy'nin kendisi yasaklanır; bkz. [Kurulum](https://terrylinooo.github.io/shieldon.go/tr/guide/installation.html#behind-a-cdn-or-a-load-balancer). Süresi dolan yasaklamaların ve sayaçların temizlenmesini bir zamanlanmış görevle çalıştırın; bkz. [Depolama](https://terrylinooo.github.io/shieldon.go/tr/guide/storage.html#scheduled-clean-up).

## Dokümantasyon

[Dokümantasyon dizini](https://terrylinooo.github.io/shieldon.go/tr/guide/) her kılavuzu açıklar. API başvurusu [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go) üzerindedir.

- **Başlarken**: [Kurulum](https://terrylinooo.github.io/shieldon.go/tr/guide/installation.html), [Nasıl çalışır](https://terrylinooo.github.io/shieldon.go/tr/guide/how-it-works.html), [Yapılandırma](https://terrylinooo.github.io/shieldon.go/tr/guide/configuration.html), [Middleware](https://terrylinooo.github.io/shieldon.go/tr/guide/middleware.html), [Framework'ler](https://terrylinooo.github.io/shieldon.go/tr/guide/frameworks.html).
- **Koruma**: [Kural bileşenleri](https://terrylinooo.github.io/shieldon.go/tr/guide/rule-components.html), [Honeypot](https://terrylinooo.github.io/shieldon.go/tr/guide/honeypot.html), [Tarayıcı yoklamaları](https://terrylinooo.github.io/shieldon.go/tr/guide/scanner-probes.html), [Başka siteler için yapılan istekleri yasaklama](https://terrylinooo.github.io/shieldon.go/tr/guide/cross-site-bans.html), [JavaScript çerezi](https://terrylinooo.github.io/shieldon.go/tr/guide/javascript-cookie.html), [CAPTCHA sürücüleri](https://terrylinooo.github.io/shieldon.go/tr/guide/captcha.html).
- **Operasyonlar**: [Uyarılar](https://terrylinooo.github.io/shieldon.go/tr/guide/alerts.html), [Uç güvenlik duvarları](https://terrylinooo.github.io/shieldon.go/tr/guide/edge-firewalls.html), [Depolama](https://terrylinooo.github.io/shieldon.go/tr/guide/storage.html), [Birden fazla sunucuda çalıştırma](https://terrylinooo.github.io/shieldon.go/tr/guide/several-servers.html), [Bilinen sınırlamalar](https://terrylinooo.github.io/shieldon.go/tr/guide/known-limitations.html).
- **Middleware'in ötesinde**: [Genişletme](https://terrylinooo.github.io/shieldon.go/tr/guide/extending.html), [Middleware olmadan](https://terrylinooo.github.io/shieldon.go/tr/guide/without-middleware.html).
- **Go sürümü**: [PORTING.md](../PORTING.md) her PHP dosyasını Go karşılığıyla eşleştirir ve PHP'den bilerek yapılan her farkı listeler.

## Diğer diller için de mevcut

- **PHP**: Laravel entegrasyonu ve yönetim paneli içeren orijinal sürüm [Shieldon](https://github.com/terrylinooo/shieldon) ([dokümantasyon](https://terrylinooo.github.io/shieldon/)).
- **JavaScript**: [shieldon.js](https://github.com/terrylinooo/shieldon.js).
- **Python**: [shieldon.py](https://github.com/terrylinooo/shieldon.py).

## Geliştirme

```sh
scripts/check.sh
```

komutu tüm kontrolleri çalıştırır: gofmt, go vet, staticcheck, mimari testi, `-race` ile test paketi ve %100,0 deyim kapsamı denetimi. Herhangi bir değişiklik birleştirilmeden önce bu komut başarıyla geçmelidir. Araç zinciri sürümü `mise.toml` içinde sabitlenmiştir. [CHANGELOG.md](../CHANGELOG.md) her sürümdeki değişiklikleri listeler.

## Yazar

**Terry Lin** tarafından oluşturuldu — [terryl.in](https://terryl.in) · [Blog (Türkçe)](https://terryl.in/tr/blog) · [X (@terrylinooo)](https://x.com/terrylinooo) · [PCDIY](https://pcdiy.com)

## Lisans

MIT
