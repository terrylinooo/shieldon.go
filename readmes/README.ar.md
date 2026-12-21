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
  <a href="README.tr.md">Türkçe</a> ·
  <a href="README.vi.md">Tiếng Việt</a> ·
  <a href="README.id.md">Bahasa Indonesia</a> ·
  <strong>العربية</strong>
</p>

جدار حماية تطبيقات الويب (WAF) لـ Go: برمجية وسيطة (Middleware) لـ `net/http` دون أي اعتماديات خارج المكتبة القياسية.

يفحص Shieldon كل طلب قبل أن يصل إلى المعالِج (Handler) الخاص بك. فهو يرفض العناوين والزواحف التي لا تريدها، ويتحقق من محركات البحث عبر DNS، ويرصد سرعة تصفح كل عميل ومدى غرابة سلوكه، ويعرض اختبار CAPTCHA على من يبدو منهم أنه سكربت. يواصل الزائر الذي يحل الاختبار تصفحه، أما السكربت الذي يواصل إغراق الموقع بالطلبات فيمكن حظره نهائيًا، ويمكن دفع حالات الحظر الدائم إلى جدار الحماية الطرفي لديك.

هذه الوحدة هي نسخة Go من [Shieldon](https://github.com/terrylinooo/shieldon) 3.x Core، وهو الجزء المستقل عن أطر العمل في مشروع PHP. وهي تستخدم قواعد الكشف نفسها والقيم الافتراضية والعتبات نفسها وجداول قاعدة البيانات نفسها، لذا يمكن لخدمة PHP وخدمة Go أن تتشاركاها. تعمل البرمجية الوسيطة مع `net/http` وChi وGorilla كما هي، ومع Gin وEcho وFiber عبر المحوّلات (Adapters) الخاصة بها.

## كيف يدافع

![طبقات Shieldon: تمر الطلبات بقائمة الحظر الطرفية (Cloudflare وAWS WAF وGoogle Cloud Armor وAzure WAF) التي تُسقط العملاء المحظورين، ثم بالبرمجية الوسيطة لجدار الحماية في تطبيق Go وخط أنابيب الفحص الذي يُرجع السماح أو الرفض 403 أو التحدي باختبار CAPTCHA أو الطابور 503. تبقى حالات الحظر التي تنتهي داخل التطبيق، بينما يُدفع الحظر الدائم (عبر التصعيد، وهو معطّل افتراضيًا) والحظر اليدوي إلى الحافة.](../docs/images/layers.svg)

يمر كل طلب عبر خط أنابيب من المراحل داخل تطبيقك. تقرر القواعد بناءً على شكل الطلب، وتقرر المرشّحات بناءً على سلوك العميل. يحصل العميل المشبوه على اختبار CAPTCHA وحظر مؤقت، ويمكن حظر من يواصل المحاولة نهائيًا. وتُدفع حالات الحظر الدائم إلى جدار الحماية الطرفي لديك، فيُسقَط العميل قبل أن يصل إلى خوادمك. راجع [كيف يعمل](https://terrylinooo.github.io/shieldon.go/ar/guide/how-it-works.html).

## الميزات

- **[القواعد](https://terrylinooo.github.io/shieldon.go/ar/guide/how-it-works.html#rules)**: قوائم السماح والرفض لعناوين IP، وحالات الحظر المخزنة، ووكلاء المستخدم (User Agents)، والترويسات، وDNS العكسي.
- **[الزواحف الموثوقة](https://terrylinooo.github.io/shieldon.go/ar/guide/how-it-works.html#rules)**: يُتحقق من Google وBing وغيرهما عبر DNS، ويُرفض المنتحلون.
- **[مرشّحات السلوك](https://terrylinooo.github.io/shieldon.go/ar/guide/how-it-works.html#filters)**: معدلات الطلبات، وملف تعريف الارتباط بـ JavaScript، وترويسة المُحيل (Referer)، والجلسات لكل عميل، والزوار المتصلون حاليًا.
- **[اختبار CAPTCHA](https://terrylinooo.github.io/shieldon.go/ar/guide/captcha.html)**: صورة، أو إثبات العمل (Proof of Work)، أو لغز منزلق، دون أي طرف ثالث، أو reCAPTCHA وTurnstile.
- **[مصيدة المخترقين (Honeypot)](https://terrylinooo.github.io/shieldon.go/ar/guide/honeypot.html)**: عناوين URL وهمية مخفية في كود JavaScript لديك تحظر الماسحات التي تطلبها.
- **[مسابر الفحص](https://terrylinooo.github.io/shieldon.go/ar/guide/scanner-probes.html)**: تُرفض المسارات `/.env` و`/wp-login.php` وغيرها من المسارات التي تجربها الماسحات، ويُحظر الماسح الذي يواصل المحاولة.
- **[مكوّنات القواعد](https://terrylinooo.github.io/shieldon.go/ar/guide/rule-components.html)**: أعد ترتيب المراحل وبدّل تفعيلها في وقت التشغيل مع فحص الترتيب، وابنِ قواعد دون كتابة كود.
- **[جدران الحماية الطرفية](https://terrylinooo.github.io/shieldon.go/ar/guide/edge-firewalls.html)**: تُدفع حالات الحظر الدائم إلى Cloudflare أو AWS WAF أو Google Cloud Armor أو Azure WAF، دون الحاجة إلى أي SDK سحابي.
- **[التنبيهات](https://terrylinooo.github.io/shieldon.go/ar/guide/alerts.html)**: عبر Slack وDiscord وTelegram، مع الحماية من إغراق التنبيهات، وتُرسل بعد إرسال الاستجابة.
- **[إعدادات وقت التشغيل وإجراءاته](https://terrylinooo.github.io/shieldon.go/ar/guide/configuration.html)**: احظر العناوين واسمح بها وارفع الحظر عنها، وغيّر الحدود، وأعد ترتيب المراحل والموقع يعمل.
- **[التخزين](https://terrylinooo.github.io/shieldon.go/ar/guide/storage.html)**: MySQL أو PostgreSQL أو SQLite عبر `database/sql`، وأي ذاكرة مؤقتة (Cache) للعدّادات، أو التخزين في الذاكرة لعملية واحدة؛ ويمكن [لعدة خوادم](https://terrylinooo.github.io/shieldon.go/ar/guide/several-servers.html) أن تتشاركها.
- **[أطر العمل](https://terrylinooo.github.io/shieldon.go/ar/guide/frameworks.html)**: `net/http` وChi وGorilla وEcho وGin وFiber.

## المتطلبات

- Go 1.24 أو أحدث.
- لا حاجة إلى أي وحدة من طرف ثالث. تحتاج مخازن SQL إلى برنامج تشغيل لـ `database/sql` تستورده بنفسك (مثل `modernc.org/sqlite` أو `github.com/go-sql-driver/mysql` أو `github.com/jackc/pgx/v5/stdlib`).

تجد التفاصيل في صفحة [التثبيت](https://terrylinooo.github.io/shieldon.go/ar/guide/installation.html#requirements).

## البدء السريع

ثبّت الوحدة:

```sh
go get github.com/terrylinooo/shieldon.go
```

ابنِ المراحل وجدار الحماية مرة واحدة عند بدء التشغيل، ثم غلّف الموجّه (Router) بأكمله بالبرمجية الوسيطة:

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

إذا كان تطبيقك خلف شبكة CDN أو موازِن أحمال، فمرّر `Options.Visitors` مبنيًا باستخدام `httpx.NewVisitorFactory` (للوكلاء الخاصين بك) أو `httpx.ForEdge` (لـ Cloudflare وAWS وGoogle وAzure)، وإلا فسيظهر كل زائر بعنوان الوكيل، وسيُحظر الوكيل نفسه؛ راجع [التثبيت](https://terrylinooo.github.io/shieldon.go/ar/guide/installation.html#behind-a-cdn-or-a-load-balancer). وجدوِل تنظيف حالات الحظر والعدّادات المنتهية عبر مهمة مجدولة؛ راجع [التخزين](https://terrylinooo.github.io/shieldon.go/ar/guide/storage.html#scheduled-clean-up).

## التوثيق

يصف [فهرس التوثيق](https://terrylinooo.github.io/shieldon.go/ar/guide/) كل دليل. ويتوفر مرجع API على [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **البدء**: [التثبيت](https://terrylinooo.github.io/shieldon.go/ar/guide/installation.html)، [كيف يعمل](https://terrylinooo.github.io/shieldon.go/ar/guide/how-it-works.html)، [الإعدادات](https://terrylinooo.github.io/shieldon.go/ar/guide/configuration.html)، [البرمجية الوسيطة](https://terrylinooo.github.io/shieldon.go/ar/guide/middleware.html)، [أطر العمل](https://terrylinooo.github.io/shieldon.go/ar/guide/frameworks.html).
- **الحماية**: [مكوّنات القواعد](https://terrylinooo.github.io/shieldon.go/ar/guide/rule-components.html)، [مصيدة المخترقين](https://terrylinooo.github.io/shieldon.go/ar/guide/honeypot.html)، [مسابر الفحص](https://terrylinooo.github.io/shieldon.go/ar/guide/scanner-probes.html)، [حظر الطلبات الموجّهة إلى مواقع أخرى](https://terrylinooo.github.io/shieldon.go/ar/guide/cross-site-bans.html)، [ملف تعريف الارتباط بـ JavaScript](https://terrylinooo.github.io/shieldon.go/ar/guide/javascript-cookie.html)، [برامج تشغيل اختبار CAPTCHA](https://terrylinooo.github.io/shieldon.go/ar/guide/captcha.html).
- **التشغيل**: [التنبيهات](https://terrylinooo.github.io/shieldon.go/ar/guide/alerts.html)، [جدران الحماية الطرفية](https://terrylinooo.github.io/shieldon.go/ar/guide/edge-firewalls.html)، [التخزين](https://terrylinooo.github.io/shieldon.go/ar/guide/storage.html)، [التشغيل على عدة خوادم](https://terrylinooo.github.io/shieldon.go/ar/guide/several-servers.html)، [القيود المعروفة](https://terrylinooo.github.io/shieldon.go/ar/guide/known-limitations.html).
- **ما بعد البرمجية الوسيطة**: [التوسيع](https://terrylinooo.github.io/shieldon.go/ar/guide/extending.html)، [الاستخدام دون البرمجية الوسيطة](https://terrylinooo.github.io/shieldon.go/ar/guide/without-middleware.html).
- **النقل إلى Go**: يربط [PORTING.md](../PORTING.md) كل ملف PHP بنظيره في Go، ويسرد كل اختلاف مقصود عن PHP.

## متوفر أيضًا لـ

- **PHP**: [Shieldon](https://github.com/terrylinooo/shieldon)، المشروع الأصلي، مع تكامل لـ Laravel ولوحة تحكم ([التوثيق](https://terrylinooo.github.io/shieldon/)).
- **JavaScript**: [shieldon.js](https://github.com/terrylinooo/shieldon.js).
- **Python**: [shieldon.py](https://github.com/terrylinooo/shieldon.py).

## التطوير

```sh
scripts/check.sh
```

يشغّل هذا الأمر جميع بوابات الفحص: gofmt وgo vet وstaticcheck واختبار البنية المعمارية ومجموعة الاختبارات مع `-race` وفحصًا يشترط تغطية التعليمات بنسبة 100.0%. ويجب أن تجتاز أي تغييرات هذه البوابات قبل دمجها. إصدار سلسلة الأدوات مثبّت في `mise.toml`. ويسرد [CHANGELOG.md](../CHANGELOG.md) التغييرات في كل إصدار.

## المؤلف

من تطوير **Terry Lin** — [terryl.in](https://terryl.in) · [Blog (العربية)](https://terryl.in/ar/blog) · [X (@terrylinooo)](https://x.com/terrylinooo) · [PCDIY](https://pcdiy.com)

## الترخيص

MIT
