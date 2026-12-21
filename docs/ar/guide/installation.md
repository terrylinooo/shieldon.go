# التثبيت {#installation}

[كل التوثيق](README.md)

تشرح هذه الصفحة تثبيت Shieldon في تطبيق Go: المتطلبات، والوحدة (Module)، وجداولها، والبرمجية الوسيطة (Middleware) التي تحيط بالموجّه (Router)، وعنوان العميل خلف شبكة CDN أو موازِن أحمال، والتنظيف المجدول، وفحصًا سريعًا للتأكد من أن كل شيء يعمل، وما ينبغي فعله بعد التحديث.

## المتطلبات {#requirements}

- Go 1.24 أو أحدث.
- لا حاجة إلى أي وحدة خارجية: يعمل Shieldon دون أي اعتماديات سوى المكتبة القياسية.
- قاعدة بيانات للقواعد (حالات الحظر والسماح) والعدّادات والسجلات: MySQL (أو MariaDB) أو PostgreSQL أو SQLite، عبر `database/sql` ومشغّل (Driver) تستورده بنفسك، مثل `modernc.org/sqlite` أو `github.com/go-sql-driver/mysql` أو `github.com/jackc/pgx/v5/stdlib`. ويمكن لعملية واحدة بدلًا من ذلك أن تحتفظ بكل شيء في الذاكرة ([التخزين](storage.md#in-memory)).
- عند العمل على عدة خوادم، مخازن يتشاركها كل خادم؛ راجع [التشغيل على عدة خوادم](several-servers.md).

## تثبيت الوحدة {#install-the-module}

```sh
go get github.com/terrylinooo/shieldon.go
```

مسار الاستيراد هو `github.com/terrylinooo/shieldon.go`، واسم حزمته الجذرية `shieldon`. ويوجد مرجع الواجهة البرمجية على [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

## إنشاء الجداول {#create-the-tables}

ينشئ `sqlstore.NewSchema(db).Create(ctx)` الجداول ببادئة الجداول التي تمرّرها إلى `sqlstore.NewDatabase`. شغّله عند التثبيت، ثم مرة أخرى بعد كل تحديث: فهو يضيف ما ينقص ويترك الباقي كما هو. والجداول هي نفسها جداول مشروع PHP، بالأسماء والأعمدة ذاتها، لذا يمكن لخدمة PHP وخدمة Go أن تتشاركاها. ويُرجع `Schema.Statements()` أوامر SQL لمن يستخدم أداة ترحيل (Migration) خاصة به.

## حماية المسارات {#protect-your-routes}

ابنِ المخازن والمراحل وجدار الحماية مرة واحدة عند بدء التشغيل، وغلّف الموجّه بأكمله بالبرمجية الوسيطة:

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

- يشغّل خط أنابيب الفحص المراحل بالترتيب الذي تمرّرها به: القواعد أولًا، ثم المرشّحات. وتسرد صفحة [كيف يعمل](how-it-works.md#the-inspection-pipeline) كل المراحل بالترتيب الذي يأتي به مشروع PHP، وتسرد صفحة [الإعدادات](configuration.md) خيارات كل منها.
- أُدرج `127.0.0.1` هنا في قائمة السماح لعناوين IP، فلا تخضع الطلبات التي ترسلها من الجهاز نفسه لأي فحص إضافي. احذفه إن أردت تجربة الحدود محليًا.
- غلّف الموجّه بأكمله لا مسارات منفردة: فكل من [مسابر الفحص](scanner-probes.md) و[مصيدة المخترقين](honeypot.md) يلتقط طلبات لمسارات لا يخدمها أي مسار معرَّف. وتعرض صفحة [أُطر العمل](frameworks.md) أمثلة لـ Chi وGorilla وEcho وGin وFiber.
- يعتمد جدار الحماية مبدأ الفشل بالإغلاق (fail-closed): فإذا تعطّل أحد المخازن، يحصل الزائر على 503 ([البرمجية الوسيطة](middleware.md#when-the-firewall-cannot-decide)).

## خلف شبكة CDN أو موازِن أحمال {#behind-a-cdn-or-a-load-balancer}

العميل افتراضيًا هو `r.RemoteAddr`. أما خلف وكيل (Proxy)، فكل طلب يأتي من الوكيل، فيقع كل حظر عليه، وبالتالي على الجميع. لذا قبل الإطلاق خلف وكيل، مرّر `Options.Visitors` مبنيًّا بـ `httpx.NewVisitorFactory` (لوكلائك الخاصين) أو `httpx.ForEdge` (لـ Cloudflare وAWS وGoogle وAzure):

```go
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
if err != nil {
	log.Fatal(err)
}
shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

تسرد صفحة [البرمجية الوسيطة](middleware.md#behind-a-cdn-or-a-load-balancer) كل حافة والترويسة التي يقرؤها Shieldon منها.

## جدولة التنظيف {#schedule-the-clean-up}

لا تُحذف حالات الحظر المنتهية والسجلات القديمة والعدّادات المنتهية أثناء معالجة الطلبات أبدًا. شغّل التنظيف من مهمة مجدولة على خادم واحد، يوميًا مثلًا:

```go
retention := 30 // days of logs to keep; nil keeps them all
if _, err := actions.NewPruneExpired(ruleStore, logStore, clk, nil).Prune(ctx, &retention); err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
```

`logStore` هو `sqlstore.NewLogRepository(db)`؛ راجع [التخزين](storage.md#scheduled-clean-up).

## التحقق من الإعداد {#check-the-setup}

شغّل البرنامج دون `127.0.0.1` في قائمة السماح، مع سرّ في `SHIELDON_CAPTCHA_SECRET`، ثم أرسل ستة طلبات خلال ثانية واحدة:

```sh
for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/; done
```

تُجاب الطلبات الخمسة الأولى بـ `200`، ويحصل السادس على `403` وصفحة اختبار CAPTCHA، وكذلك كل طلب خلال الساعة التالية، إلى أن يُحلّ اختبار CAPTCHA في متصفح. ويظهر العنوان في جدول القواعد بوصفه حظرًا مؤقتًا.

## بعد تحديث Shieldon {#after-updating-shieldon}

اقرأ [CHANGELOG.md](../../../CHANGELOG.md) الخاص بالإصدار، ثم شغّل `sqlstore.NewSchema(db).Create(ctx)` مرة أخرى (فهو يضيف ما يحتاجه الإصدار الجديد). ويجب أن تشغّل كل الخوادم الإصدار نفسه: لأنها تتشارك الجداول والعدّادات.

## انظر أيضًا {#see-also}

- [كيف يعمل](how-it-works.md): المراحل والأحكام وحالات الحظر.
- [البرمجية الوسيطة](middleware.md): خياراتها والجلسات والصفحات.
- [الإعدادات](configuration.md): خيارات كل مرحلة وإعدادات وقت التشغيل.
