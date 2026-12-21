# Kurulum {#installation}

[Tüm dokümantasyon](README.md)

Bu sayfa Shieldon'u bir Go uygulamasına kurmayı anlatır: gereksinimler, modül, tabloları, router'ınızı (yönlendiricinizi) saran middleware (ara yazılım), bir CDN veya yük dengeleyici arkasında istemcinin adresi, zamanlanmış temizleme, çalıştığını hızlıca doğrulama ve bir güncellemeden sonra yapılması gerekenler.

## Gereksinimler {#requirements}

- Go 1.24 veya daha yeni bir sürüm.
- Üçüncü taraf modül yok: Shieldon yalnızca standart kütüphaneye bağımlıdır.
- Kurallar (yasaklamalar ve izinler), sayaçlar ve günlükler için bir veritabanı: `database/sql` ve kendiniz içe aktardığınız bir sürücü aracılığıyla MySQL (veya MariaDB), PostgreSQL ya da SQLite; örneğin `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` veya `github.com/jackc/pgx/v5/stdlib`. Tek bir süreç bunun yerine her şeyi bellekte tutabilir ([Depolama](storage.md#in-memory)).
- Birden fazla sunucuda, tüm sunucuların paylaştığı depolar; bkz. [Birden fazla sunucuda çalıştırma](several-servers.md).

## Modülü kurun {#install-the-module}

```sh
go get github.com/terrylinooo/shieldon.go
```

İçe aktarma yolu `github.com/terrylinooo/shieldon.go`'dur; kök paketin adı `shieldon`'dur. API başvurusu [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go) adresindedir.

## Tabloları oluşturun {#create-the-tables}

`sqlstore.NewSchema(db).Create(ctx)`, tabloları `sqlstore.NewDatabase`'e verdiğiniz tablo önekiyle oluşturur. Bunu kurulum sırasında ve her güncellemeden sonra yeniden çalıştırın: eksik olanı ekler, gerisine dokunmaz. Tablolar PHP projesininkilerle aynıdır, aynı adları ve sütunları taşır; böylece bir PHP servisi ile bir Go servisi bunları paylaşabilir. `Schema.Statements()`, kendi geçiş (migration) aracınızda kullanmanız için SQL'i döndürür.

## Rotalarınızı koruyun {#protect-your-routes}

Depoları, aşamaları ve güvenlik duvarını başlangıçta bir kez oluşturun ve router'ınızın tamamını middleware ile sarın:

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

- Denetim hattı, aşamaları onları verdiğiniz sırayla çalıştırır: önce kurallar, ardından filtreler. [Nasıl çalışır](how-it-works.md#the-inspection-pipeline) sayfası her aşamayı PHP projesinin sunduğu sırayla listeler, [Yapılandırma](configuration.md) ise her birinin seçeneklerini.
- Burada `127.0.0.1` IP izin listesindedir, bu yüzden makinenin kendisinden gönderdiğiniz istekler daha fazla denetlenmez. Sınırları yerelde denemek için bunu çıkarın.
- Tek tek rotaları değil, router'ın tamamını sarın: [tarayıcı yoklamaları](scanner-probes.md) ve [honeypot](honeypot.md), hiçbir rotanın sunmadığı yollara gelen istekleri yakalar. [Framework'ler](frameworks.md) sayfası Chi, Gorilla, Echo, Gin ve Fiber örneklerini gösterir.
- Güvenlik duvarı kapalı kalır (fail-closed): bir depo erişilemez olduğunda ziyaretçi 503 alır ([Middleware](middleware.md#when-the-firewall-cannot-decide)).

## Bir CDN veya yük dengeleyici arkasında {#behind-a-cdn-or-a-load-balancer}

Varsayılan olarak istemci `r.RemoteAddr`'dir. Bir proxy arkasında her istek proxy'den gelir, dolayısıyla her yasaklama proxy'ye, yani herkese düşer. Bir proxy arkasında yayına geçmeden önce, `httpx.NewVisitorFactory` (kendi proxy'leriniz için) veya `httpx.ForEdge` (Cloudflare, AWS, Google, Azure için) ile oluşturulmuş bir `Options.Visitors` verin:

```go
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
if err != nil {
	log.Fatal(err)
}
shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

[Middleware](middleware.md#behind-a-cdn-or-a-load-balancer) sayfası her ucu ve okuduğu başlığı listeler.

## Temizlemeyi zamanlayın {#schedule-the-clean-up}

Süresi dolmuş yasaklamalar, eski günlükler ve süresi dolmuş sayaçlar istekler sırasında asla silinmez. Temizlemeyi tek bir sunucuda, zamanlanmış bir görevden çalıştırın; örneğin günlük olarak:

```go
retention := 30 // days of logs to keep; nil keeps them all
if _, err := actions.NewPruneExpired(ruleStore, logStore, clk, nil).Prune(ctx, &retention); err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
```

`logStore`, `sqlstore.NewLogRepository(db)`'dir; bkz. [Depolama](storage.md#scheduled-clean-up).

## Kurulumu doğrulayın {#check-the-setup}

Programı `127.0.0.1` izin listesinde olmadan ve `SHIELDON_CAPTCHA_SECRET` içinde bir gizli anahtarla başlatın, ardından bir saniye içinde altı istek gönderin:

```sh
for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/; done
```

İlk beşi `200` döndürür; altıncısı `403` ve CAPTCHA sayfasını alır; CAPTCHA bir tarayıcıda çözülene kadar sonraki bir saat boyunca her istek de aynısını alır. Adres, kurallar tablosunda geçici yasaklama olarak yer alır.

## Shieldon'u güncelledikten sonra {#after-updating-shieldon}

Sürüm için [CHANGELOG.md](../../../CHANGELOG.md) dosyasını okuyun, ardından `sqlstore.NewSchema(db).Create(ctx)` komutunu yeniden çalıştırın (yeni sürümün ihtiyaç duyduğu şeyleri ekler). Tüm sunucular aynı sürümü çalıştırmalıdır: tabloları ve sayaçları paylaşırlar.

## Ayrıca bkz. {#see-also}

- [Nasıl çalışır](how-it-works.md): aşamalar, kararlar ve yasaklamalar.
- [Middleware](middleware.md): seçenekleri, oturumları ve sayfaları.
- [Yapılandırma](configuration.md): her aşamanın seçenekleri ve çalışma zamanı ayarları.
