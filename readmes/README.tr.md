<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=alert_status" alt="Quality Gate Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=security_rating" alt="Security Rating"></a>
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

Bir CDN veya yük dengeleyici arkasında, `httpx.NewVisitorFactory` (kendi proxy'leriniz) ya da `httpx.ForEdge` (Cloudflare, AWS, Google, Azure) ile oluşturulmuş bir `Options.Visitors` iletin ya da `setup` kullanıyorsanız `trusted_proxies` ayarının oluşturduğu `Shieldon.Visitors` değerini verin; aksi halde her ziyaretçi proxy'nin adresinden geliyormuş gibi görünür ve proxy'nin kendisi yasaklanır; bkz. [Kurulum](https://terrylinooo.github.io/shieldon.go/tr/guide/installation.html#behind-a-cdn-or-a-load-balancer). Süresi dolan yasaklamaların ve sayaçların temizlenmesini bir zamanlanmış görevle çalıştırın; bkz. [Depolama](https://terrylinooo.github.io/shieldon.go/tr/guide/storage.html#scheduled-clean-up).

## Depolamayı seçmek

Hızlı başlangıç her depoyu tek tek oluşturup elle bağlar; alışılmadık her durum için yol hâlâ budur. `setup` paketi ise aynı nesneleri, PHP paketinin `config/shieldon.php` dosyasının yaptığı gibi (`database.connection`, `counters.cache_store`) tek bir yapılandırmadan oluşturur: tabloların nerede olduğunu, sayaçların nerede olduğunu ve yönetim panelinin oturumlarını nerede tuttuğunu.

| Anahtar | Değerler | Ne tutar |
| --- | --- | --- |
| `database.driver` | `memory`, `sqlite`, `mysql`, `pgsql`, `file` | güvenlik duvarının kuralları, günlükleri, ayarları ve uç durumu ile panelin hesapları ve iki faktörlü kimlik doğrulama politikası |
| `database.path` | bir dizin | `file` sürücüsünün dosyaları |
| `database.connection` | uygulamanın `*sql.DB` nesnesi (yalnızca kodla) | `sqlite`, `mysql` ve `pgsql` için zorunludur: modül hiçbir SQL sürücüsü içermez, bu yüzden veritabanını uygulama kendi içe aktardığı sürücüyle açar |
| `database.prefix` | varsayılan olarak `shieldon_` | SQL tablolarının öneki |
| `counters.driver` | `database` (varsayılan), `cache`, `memory` | filtrelerin, CAPTCHA'nın ve panelin oturum açma sayaçları; `cache`, bir `contracts.Cache` olan `counters.cache` değerini alır (yalnızca kodla) |
| `panel.sessions.driver` | `database` (varsayılan), `cache`, `memory` | panelin oturumları; `cache`, `panel.sessions.cache` değerini alır |
| `panel.*` | `path`, `secret_key`, `session_minutes`, `secure_cookie`, `cookie_name`, `app_name`, `locale` | panelin seçenekleri |

`memory` her şeyi süreç içinde tutar: yalnızca testler ve demolar içindir, yeniden başlatma her yasaklamayı, günlüğü ve hesabı unutturur (bu sürücüyle sayaçlar ve oturumlar da varsayılan olarak `memory` olur). `file` hiçbir sürücü gerektirmez: panelin hesapları ve iki faktörlü kimlik doğrulama politikası dizindeki JSON dosyalarıdır, sayaçlar ve oturumlar da aynı dizindeki bir dosya önbelleğidir; güvenlik duvarının kuralları, günlükleri, ayarları ve uç durumu için dosya deposu yoktur ve bunlar bellekte kalır, bu yüzden yasaklamaların yeniden başlatmadan sonra da sürmesi gereken yerde bunlara bir SQL veritabanı verin.

Hangi sürücü hangi dağıtıma uyar:

| Dağıtım | `database.driver` | Sayaçlar ve oturumlar |
| --- | --- | --- |
| testler, demolar | `memory` | `memory` (bu sürücüyle varsayılan) |
| tek sunucu | `file` (yasaklamalar ve günlükler bellekte) veya `sqlite` | `database` (varsayılan) |
| yük dengeleyici arkasında birden fazla sunucu | her sunucunun erişebildiği `mysql` veya `pgsql` | `database` ya da tüm sunucuların paylaştığı bir Redis üzerinde `cache` |

`file` ve `sqlite` tek bir makineye aittir: birden fazla sunucuda her biri kendi yasaklamalarını, günlüklerini, ayarlarını, sayaçlarını ve oturumlarını (`file` ile kendi hesaplarını da) tutar. [Birden fazla sunucuda çalıştırma](https://terrylinooo.github.io/shieldon.go/tr/guide/several-servers.html) başka nelerin paylaşılması gerektiğini anlatır.

Yapılandırma JSON'dan (`setup.LoadConfig`, snake_case anahtarlar), koddan (`setup.Config`; bir bağlantı veya önbellek vermenin tek yolu) ya da ortamdan gelir: `SHIELDON_DB_DRIVER`, `SHIELDON_DB_PATH`, `SHIELDON_DB_PREFIX`, `SHIELDON_COUNTERS_DRIVER`, `SHIELDON_PANEL_SESSIONS_DRIVER`, `SHIELDON_PANEL_PATH`, `SHIELDON_PANEL_SECRET_KEY` ve `SHIELDON_PANEL_SESSION_MINUTES`. Yapılandırmanın belirlediği bir anahtar kendi değişkenine, değişken de varsayılana üstün gelir (`cfg.WithEnv(os.Getenv)`): kod ne diyorsa o geçerlidir, gerisini dağıtım belirler. `setup.Build` yapılandırmayı denetler, hatalı anahtarı adıyla bildirir (`database.connection is required for driver mysql: ...`) ve depoları, Firewall'u ve bunların üzerine kurulan paneli döndürür; hiçbir şey global değildir. `Migrate`, panelinkiler dahil bunların ihtiyaç duyduğu tüm tabloları oluşturur ve her dağıtımda çalıştırılabilir. `database.prefix` yalnızca SQL tablolarını adlandırır, bu yüzden `memory` ve `file` ile reddedilir; boş bir `SHIELDON_DB_PREFIX` ayarlanmamış sayılır, dolayısıyla hiç önek kullanmamak JSON'da (`"prefix": ""`) veya kodda belirtilir. `panel.session_minutes` için 0 (veya ayarlanmamış olması) varsayılan değer olan 30 anlamına gelir.

Uygulamanın sürücüsüyle açılmış bir SQLite dosyası:

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/setup"
)

func main() {
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := setup.Config{
		Database: setup.DatabaseConfig{Driver: "sqlite", Connection: conn},
		Panel:    setup.PanelConfig{SecureCookie: true},
	}.WithEnv(os.Getenv) // SHIELDON_PANEL_SECRET_KEY
	if err != nil {
		log.Fatal(err)
	}
	s, err := setup.Build(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if err := s.Migrate(context.Background()); err != nil {
		log.Fatal(err)
	}

	// The stages of the PHP package's config/shieldon.php (cfg.Firewall.Stages
	// nil), as the panel's Rule components page orders and switches them:
	// read for every request, so a change there is in force at once.
	shield, err := middleware.New(s.Firewall(), middleware.Options{})
	if err != nil {
		log.Fatal(err)
	}
	admin, err := s.Panel() // the configured accounts, sessions, policy and counters
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(admin.Path()+"/", admin)
	mux.Handle(admin.Path(), admin)
	mux.Handle("/", shield(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })))
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

### Güvenlik duvarının çalıştırdığı aşamalar

`Shieldon.Firewall()`, PHP paketinin `shieldon.stages` ayarını çalıştırdığı gibi `Config.Firewall.Stages` (yalnızca kodla) aşamalarını çalıştırır: kendi sıralarında ve açık olarak; sunulan diğer tüm yerleşik aşamalar ve panelde oluşturulan bileşenler kapalı olarak; panelin Kural bileşenleri sayfasının kaydettiği sıra ve anahtarlar da bunların üzerine uygulanır. Hiçbir şey önceden oluşturulmaz:

- `pipeline.Builtin(pipeline.IDIP)` ve diğer yerleşik kimlikler, Shieldon tarafından yürürlükteki ayarlardan (`rules.ip.deny`, `filters.frequency.per_minute`, ...) ve yapılandırılmış depolardan oluşturulur; böylece panelde açılan bir yerleşik aşama, uygulamada tek satır kod gerektirmeden çalışır. `nil` aşamalar `pipeline.DefaultStages()`, yani PHP paketininkilerdir: IP kuralı, saklanan kurallar, güvenilir tarayıcılar, honeypot, tarayıcı yoklamaları, user agent ve başlık kuralları ile frekans filtresi.
- `pipeline.Instance(stage)` uygulamanın oluşturduğu bir aşamadır; `pipeline.Lazy((*GeoRule)(nil), factory)` ise yalnızca açık olduğu sürece `factory` tarafından oluşturulan ve o zamana kadar türüyle tanımlanan bir aşamadır. `Overrides` (kimliğe göre) bir yerleşik aşamayı uygulamanın istediği şekilde oluşturur.
- `Traps` (honeypot'un tuzak dosyası), `Routes`, `ProbeGroups`, `TrustedBots`, `TrustedBotLimits` (güvenilir tarayıcılar için dakikadaki DNS sorgusu sayısı ve bir sonucun ne kadar süre hatırlanacağı), `HeaderDeny` ve `Resolver`, yerleşik aşamaların ayarların ötesinde ihtiyaç duyduklarıdır.

Güvenlik duvarı kaydedilmiş düzeni ve ayarları her istekte okur (ayarlar tablosundan tek bir okuma; ayarlar önbelleğe alınmaz) ve açık aşamaları yalnızca bir ayar veya açık bir bileşen değiştiğinde yeniden oluşturur: panelde değiştirilen bir anahtar, veritabanını paylaşan her süreçte, yeniden başlatma gerekmeden bir sonraki istekten itibaren geçerli olur ve kapalı bir aşama hiç oluşturulmaz. Her isteğin maliyeti bu okuma, açık bileşenlerin okunması (varsa) ve sürüm damgası olarak ayarların SHA-256 özetidir; yürürlükteki aşamalara denk gelen bir istek kilit almaz, yeni bir sürüme denk gelen istekler ise onun tek seferlik oluşturulmasını bekler (uygulamanın yavaş bir factory'si çalıştığı sürece onları bekletir). Kural bileşenleri sayfasının deneme çalıştırması (dry run), denediği aşamaları güvenlik duvarının yaptığı gibi oluşturur, dolayısıyla her deneme için bir `pipeline.Lazy` factory'sini çağırır: bir factory dış dünyada hiçbir etki yaratmamalıdır.

Panel ve güvenlik duvarı depolarını paylaşır: `Config.Panel.Firewall` içindeki `Rules`, `Logs`, `Settings` ve `EdgeState` verildiğinde yapılandırılmış olanların yerini her yerde alır (`Shieldon` alanları, katalog, güvenlik duvarı) ve `setup.Build` bir `Panel.Firewall.Catalog` ya da `Panel.Firewall.Pipeline` değerini reddeder (uygulamanın kendi aşamalarını `Config.Firewall.Stages` içinde verin; önceden oluşturulmuş bir aşama için `pipeline.Instance` kullanın). `panel.New` de ayarları aynı şekilde `Firewall.Catalog` değerinin yükleyicisi üzerinden okur ve kataloğunkinden farklı bir `Firewall.Settings`, `Firewall.Rules`, `Firewall.Defaults` veya `Firewall.Schema` değerini reddeder. (Bu önizlemedeki Kural bileşenleri sayfası düzeni gösterir, denetler ve dener; kaydetme özelliği panelin değişiklikleriyle gelecek, o zamana kadar `actions.ArrangePipeline` bir düzeni sayfanın kaydedeceği şekilde kaydeder.) Panelde oluşturulan bileşenler şimdilik bellekte tutulur (`Config.Firewall.Components`, herhangi bir `components.Repository`): tüm sunucuların paylaştığı depo, panelin bileşen düzenleyicisiyle gelecek.

Elle oluşturulmuş bir pipeline (`inspection.NewInspectionPipeline`, Hızlı başlangıç) yine oluşturulduğu haliyle çalışır (`Shieldon.Firewall` ile değil, `shieldon.NewFirewall` ile): panelin sırası ve anahtarları ona ulaşmaz ve `panel.New` böyle bir pipeline aldığında (`panel.Firewall.Pipeline`; bunu reddeden `setup` `PanelOptions` olmadan) Sistem sayfası bunu belirtir. Bir kataloğun pipeline'ı (`Shieldon.Pipeline()`) böyle değildir: panele kataloğunu verin (`panel.Firewall.Catalog`); `Shieldon.PanelOptions` bunu yapar.

Uygulamanın bağlantısıyla MySQL, gerisi bir JSON dosyasında (`{"database": {"driver": "mysql"}, "panel": {"secure_cookie": true}}`):

```go
conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN")) // go-sql-driver/mysql
data, err := os.ReadFile("/etc/myapp/shieldon.json")
cfg, err := setup.LoadConfig(data)
cfg.Database.Connection = conn
cfg, err = cfg.WithEnv(os.Getenv)
s, err := setup.Build(cfg)
```

Sayaçlar ve panelin oturumları tüm sunucuların paylaştığı bir Redis'te (herhangi bir `contracts.Cache`: Get, TTL ile Set, Delete), tablolar PostgreSQL'de:

```go
s, err := setup.Build(setup.Config{
	Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn},
	Counters: setup.StoreConfig{Driver: "cache", Cache: redisCache},
	Panel: setup.PanelConfig{
		SecretKey: os.Getenv("SHIELDON_PANEL_SECRET_KEY"),
		Sessions:  setup.StoreConfig{Driver: "cache", Cache: redisCache},
	},
})
```

Hiç SQL sürücüsü olmadan, yalnızca ortamla `file` sürücüsü: `SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon`.

Komut satırı aynı yapılandırmayı okur (`--config <file.json>` ve değişkenler): `shieldon migrate` tabloları oluşturur, `shieldon admin` panelin hesaplarını yapılandırmanın tuttuğu yerde yönetir. Hiçbir SQL sürücüsü bağlamadığı için yalnızca `memory` ve `file` sürücülerini açar; bir SQL veritabanı için `setup.Command` komutunu, uygulamanın sürücüsünü bağlayan ve bağlantıyı veren küçük bir programından çalıştırın:

```go
func main() { // myapp-shieldon migrate; myapp-shieldon admin create alice
	conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	// The configuration the app's server builds, the same variables
	// included (SHIELDON_DB_PREFIX names the same tables).
	cfg, err := setup.Config{Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn}}.WithEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	command := &setup.Command{Config: &cfg, Name: "myapp-shieldon", Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	os.Exit(command.Run(context.Background(), os.Args[1:]))
}
```

`Config` ile komut hiçbir ortam değişkenini kendisi okumaz: ona sunucunun yapılandırmayı oluştururken kullandığı değerleri verin. Bir terminalde (`os.Stdin`) parola, `shieldon admin` ile olduğu gibi yankı kapalıyken iki kez sorulur; bir boru (pipe) ile verildiğinde ilk satır paroladır.

## Yönetim paneli (önizleme)

`panel` paketi PHP paketinin yönetim panelini sunar: aynı React ön yüzü (derlenip pakete gömülüdür, bu yüzden Node'a hiç ihtiyacınız olmaz) ve aşama aşama, [contracts/panel](../contracts/panel/README.md) belgesinin tanımladığı aynı API. Bu önizleme şunları sunar: sayfalar, oturum açma (bir parola, ardından iki faktörlü kimlik doğrulama açıksa bir TOTP kodu ya da kurtarma kodu; sözleşmedeki oturum açma kısıtlamasıyla), sudo modu, Hesap sayfası (parola, iki faktörlü kimlik doğrulama kurulumu ve kurtarma kodları) ve salt okunur olarak Pano, Kurallar, Günlükler, Denetim günlüğü, Kullanıcılar, Ayarlar, Sistem, Uç güvenlik duvarları (her sağlayıcının engelleme listesi, bağlantı testi ve uç ağlarının adres aralıklarıyla) ve Kural bileşenleri sayfaları (pipeline, sıra denetimi, örnek bir isteğin deneme çalıştırması, tarayıcı yoklamaları ve bunların test aracı). Kuralları, ayarları, bileşenleri ve hesapları panelden değiştirmek ve diğer sayfalar sonraki aşamalarda gelecek. Sayfalar PHP paketinden değil bu sürümden söz eder: yapılandırmasından ve kodundan, `SHIELDON_*` değişkenlerinden ve `shieldon migrate` komutundan, 15 dilin tamamında ([PANEL.md](../PANEL.md), "The frontend's own words"); MCP sunucusu ve REST API henüz bu sürümde yoktur ve sayfalar bunu belirtir.

İlk Owner oluşturulmadan önce giriş sayfası hâlâ PHP paketinin komutunu (`php artisan shieldon:admin create`) gösterir; bu metni ön yüz kendisi yazar. Bu sürümün komutu aşağıdaki `shieldon admin create` komutudur.

Panelin kendine ait hesapları vardır; bunlar bir dosyada (`panel.FileAccountStore`), uygulamanın SQL veritabanında (`panel.SQLAccountStore`, `shieldon_panel_users` tablosu) ya da herhangi bir `panel.AccountStore` içinde tutulur. İlk Owner'ı web'den değil, her zaman komut satırından oluşturun:

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --config /etc/myapp/shieldon.json # where the configuration keeps them
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

(`shieldon admin password alice` yeni bir parola belirler, `reset-2fa` iki faktörlü kimlik doğrulamayı kapatır, `list` hesapları gösterir; hesaplar yapılandırmanın tuttuğu yerdedir ("Depolamayı seçmek") ya da varsayılanı `$SHIELDON_PANEL_ACCOUNTS` olan `--accounts` dosyasındadır.) `setup.Build` tarafından döndürülen değerin `Panel` yöntemi paneli yapılandırılmış depoların üzerine kurar; elle:

```go
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/terrylinooo/shieldon.go/panel"
)

func main() {
	p, err := panel.New(panel.Options{
		SecretKey:    []byte(os.Getenv("SHIELDON_PANEL_KEY")), // 32 random bytes or more
		Accounts:     panel.NewFileAccountStore("/var/lib/myapp/panel-accounts.json"),
		CookieSecure: true, // served over HTTPS
	})
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(p.Path()+"/", p) // /shieldon/...
	mux.Handle(p.Path(), p)     // /shieldon
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

Sayfalar güvenlik duvarını `panel.Options.Firewall` üzerinden okur: ona middleware'in kullandığı aynı `Rules`, `Logs`, `Settings` ve `EdgeState` değerlerini ve güvenlik duvarının çalıştırdığı aşamaların `Catalog` değerini verin; böylece panel güvenlik duvarının yaptığını gösterir ve paneldeki sıra ve anahtarlar yürürlüğe girer. `setup.Build`'in `PanelOptions` yöntemi dört depoyu, `Catalog` değerini (`Shieldon.Catalog`, `Shieldon.Firewall`'un çalıştırdığı katalog) ve `Environment` değerini (uygulamanın boş bıraktığı her alanı; uygulamanın kendi `Environment.Checks` denetimleri yapılandırmanınkilerden sonra çalışır) yapılandırmadan doldurur. `TrustedEdge` ve uç ağının adres aralıkları ziyaretçi factory'sinden (`trusted_proxies`, `Shieldon.Visitors`), `TrustedBots` ise kataloğun çalıştırdığı güvenilir tarayıcılar aşamasından gelir. Geri kalanını, yalnızca uygulama bildiği için uygulama ayarlar: `Disabled`, `LogsDisabled`, `CaptchaDrivers`, `EdgeHTTP`:

```go
cfg.TrustedProxies.Preset = enums.TrustedEdgeCloudflare // or SHIELDON_TRUSTED_PROXY_PRESET
s, err := setup.Build(cfg) // cfg.Firewall.Stages: the stages, see "The stages the firewall runs"
shield, err := middleware.New(s.Firewall(), middleware.Options{Visitors: s.Visitors})
admin, err := s.Panel() // the same visitor factory: the Edge firewalls page shows its preset

// The edge sync: soon after each ban while edge.sync_on_change is on
// (give events to the actions and the firewall), and from the app's
// scheduled job.
onChange := admin.EdgeSyncOnChange(0) // panel.DefaultEdgeSyncDelay
events := dispatch.New(dispatch.On(onChange.Handle))
onChange.Events = events
results, err := admin.SyncEdge(ctx, events)
```

Sistem sayfası kurulumu Go'nun terimleriyle anlatır: Go sürümü ve platform, `SHIELDON_*` ortam değişkenleri, her veri türünün nerede tutulduğu ve sağlık denetimleri (veritabanı yanıt veriyor mu, her depo okunabiliyor mu, saklanan kimlik bilgileri açılabiliyor mu, pipeline'ın sırası, uç güvenlik duvarları, bir Owner oturum açabiliyor mu). Denetim günlüğü her oturum açmayı ve hesap değişikliğini kaydeder; kayıtlar bellekte (en yeni 10000 kayıt) ya da `shieldon_panel_audit` tablosunda (`panel.SQLAuditStore`, internetten erişilebilen bir panel için) tutulur; `Prune(ctx, before)` daha eski kayıtları siler.

Bir proxy veya yük dengeleyici arkasında, oturum açma kısıtlamasının ve son oturum açma bilgisinin istemcinin adresini görmesi için panele middleware'in ziyaretçi factory'sini (`Options.Visitors`) verin. Birden fazla sunucuyla hesapları ve oturumları her sunucunun görebileceği bir yerde, uygulamanın veritabanında tutun ve sayaçları paylaşın (`Options.Counters`):

```go
d, err := sqlstore.NewDatabase(db, enums.DialectMySQL, sqlstore.DefaultPrefix) // db: your *sql.DB and driver
err = panel.SQLSchema(d).Create(ctx) // shieldon_panel_users, _sessions, _files, _audit
p, err := panel.New(panel.Options{
	SecretKey:       key, // the same on every server
	Accounts:        panel.NewSQLAccountStore(d),
	Sessions:        panel.NewSQLSessionStore(d, nil), // or panel.NewCacheSessionStore over a shared cache
	TwoFactorPolicy: panel.NewSQLTwoFactorPolicy(d),
	Audit:           panel.NewSQLAuditStore(d),
})
```

`shieldon admin`, `file` ve `memory` sürücülerini ve hesap dosyalarını açar; SQL'deki hesaplar için `setup.Command` (yukarıda) ya da `SQLAccountStore` üzerinde `panel.AdminCommand` komutunu, sürücünüzü bağlayan bir programdan çalıştırın. [PANEL.md](../PANEL.md) ön yüzün PHP deposundan nasıl kopyalandığını, nasıl derlenip denetlendiğini, PHP'den nelerin farklı olduğunu ve sözleşmenin vakalarının ve ekran görüntülerinin nasıl yeniden oynatıldığını anlatır.

## Dokümantasyon

[Dokümantasyon dizini](https://terrylinooo.github.io/shieldon.go/tr/guide/) her kılavuzu açıklar. API başvurusu [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go) üzerindedir.

- **Başlarken**: [Kurulum](https://terrylinooo.github.io/shieldon.go/tr/guide/installation.html), [Nasıl çalışır](https://terrylinooo.github.io/shieldon.go/tr/guide/how-it-works.html), [Yapılandırma](https://terrylinooo.github.io/shieldon.go/tr/guide/configuration.html), [Middleware](https://terrylinooo.github.io/shieldon.go/tr/guide/middleware.html), [Framework'ler](https://terrylinooo.github.io/shieldon.go/tr/guide/frameworks.html).
- **Koruma**: [Kural bileşenleri](https://terrylinooo.github.io/shieldon.go/tr/guide/rule-components.html), [Honeypot](https://terrylinooo.github.io/shieldon.go/tr/guide/honeypot.html), [Tarayıcı yoklamaları](https://terrylinooo.github.io/shieldon.go/tr/guide/scanner-probes.html), [Başka siteler için yapılan istekleri yasaklama](https://terrylinooo.github.io/shieldon.go/tr/guide/cross-site-bans.html), [JavaScript çerezi](https://terrylinooo.github.io/shieldon.go/tr/guide/javascript-cookie.html), [CAPTCHA sürücüleri](https://terrylinooo.github.io/shieldon.go/tr/guide/captcha.html).
- **Operasyonlar**: [Uyarılar](https://terrylinooo.github.io/shieldon.go/tr/guide/alerts.html), [Uç güvenlik duvarları](https://terrylinooo.github.io/shieldon.go/tr/guide/edge-firewalls.html), [Depolama](https://terrylinooo.github.io/shieldon.go/tr/guide/storage.html), [Birden fazla sunucuda çalıştırma](https://terrylinooo.github.io/shieldon.go/tr/guide/several-servers.html), [Bilinen sınırlamalar](https://terrylinooo.github.io/shieldon.go/tr/guide/known-limitations.html).
- **Middleware'in ötesinde**: [Genişletme](https://terrylinooo.github.io/shieldon.go/tr/guide/extending.html), [Middleware olmadan](https://terrylinooo.github.io/shieldon.go/tr/guide/without-middleware.html).
- **Go sürümü**: [PORTING.md](../PORTING.md) her PHP dosyasını Go karşılığıyla eşleştirir ve PHP'den bilerek yapılan her farkı listeler; [PANEL.md](../PANEL.md) aynısını yönetim paneli için yapar.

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
