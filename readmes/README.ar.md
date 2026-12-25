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

إذا كان تطبيقك خلف شبكة CDN أو موازِن أحمال، فمرّر `Options.Visitors` مبنيًا باستخدام `httpx.NewVisitorFactory` (للوكلاء الخاصين بك) أو `httpx.ForEdge` (لـ Cloudflare وAWS وGoogle وAzure)، أو مرّر، عند استخدام `setup`، قيمة `Shieldon.Visitors` التي يبنيها `trusted_proxies`، وإلا فسيظهر كل زائر بعنوان الوكيل، وسيُحظر الوكيل نفسه؛ راجع [التثبيت](https://terrylinooo.github.io/shieldon.go/ar/guide/installation.html#behind-a-cdn-or-a-load-balancer). وجدوِل تنظيف حالات الحظر والعدّادات المنتهية عبر مهمة مجدولة؛ راجع [التخزين](https://terrylinooo.github.io/shieldon.go/ar/guide/storage.html#scheduled-clean-up).

## اختيار التخزين

ينشئ قسم البدء السريع كل مخزن ويربطه يدويًا، وتظل هذه هي الطريقة المتبعة لأي حالة غير معتادة. أما الحزمة `setup` فتبني الكائنات نفسها من إعداد واحد، كما يفعل `config/shieldon.php` في حزمة PHP (`database.connection` و`counters.cache_store`): أين توجد الجداول، وأين توجد العدّادات، وأين تحفظ لوحة التحكم جلساتها.

| المفتاح | القيم | ما يحفظه |
| --- | --- | --- |
| `database.driver` | `memory` و`sqlite` و`mysql` و`pgsql` و`file` | قواعد جدار الحماية وسجلاته وإعداداته وحالة الحافة، وحسابات لوحة التحكم وسياسة المصادقة الثنائية فيها |
| `database.path` | مجلد | ملفات برنامج التشغيل `file` |
| `database.connection` | كائن `*sql.DB` الخاص بالتطبيق (عبر الكود فقط) | مطلوب مع `sqlite` و`mysql` و`pgsql`: لا تتضمن الوحدة أي برنامج تشغيل SQL، لذا يفتح التطبيق قاعدة البيانات ببرنامج التشغيل الذي يستورده |
| `database.prefix` | `shieldon_` افتراضيًا | بادئة جداول SQL |
| `counters.driver` | `database` (الافتراضي) و`cache` و`memory` | عدّادات المرشّحات واختبار CAPTCHA وعدّادات تسجيل الدخول في لوحة التحكم؛ يأخذ `cache` القيمة `counters.cache`، وهي `contracts.Cache` (عبر الكود فقط) |
| `panel.sessions.driver` | `database` (الافتراضي) و`cache` و`memory` | جلسات لوحة التحكم؛ يأخذ `cache` القيمة `panel.sessions.cache` |
| `panel.*` | `path` و`secret_key` و`session_minutes` و`secure_cookie` و`cookie_name` و`app_name` و`locale` | خيارات لوحة التحكم |

يحفظ `memory` كل شيء داخل العملية: وهو للاختبارات والعروض التجريبية فقط، إذ تُنسى عند إعادة التشغيل جميع حالات الحظر والسجلات والحسابات (ومعه تصبح العدّادات والجلسات أيضًا `memory` افتراضيًا). ولا يحتاج `file` إلى أي برنامج تشغيل: حسابات لوحة التحكم وسياسة المصادقة الثنائية ملفات JSON في المجلد، والعدّادات والجلسات ذاكرة مؤقتة على شكل ملفات فيه؛ أما قواعد جدار الحماية وسجلاته وإعداداته وحالة الحافة فلا مخزن ملفات لها وتبقى في الذاكرة، لذا امنحها قاعدة بيانات SQL حيث يجب أن تبقى حالات الحظر بعد إعادة التشغيل.

أي برنامج تشغيل يناسب أي نوع من النشر:

| النشر | `database.driver` | العدّادات والجلسات |
| --- | --- | --- |
| الاختبارات والعروض التجريبية | `memory` | `memory` (الافتراضي معه) |
| خادم واحد | `file` (حالات الحظر والسجلات في الذاكرة) أو `sqlite` | `database` (الافتراضي) |
| عدة خوادم خلف موازِن أحمال | `mysql` أو `pgsql` يصل إليه كل خادم | `database`، أو `cache` فوق خادم Redis تتشاركه جميع الخوادم |

يقتصر `file` و`sqlite` على مضيف واحد: مع عدة خوادم سيحتفظ كل منها بحالات الحظر والسجلات والإعدادات والعدّادات والجلسات الخاصة به (ومع `file` بحساباته الخاصة أيضًا). ويوضح [التشغيل على عدة خوادم](https://terrylinooo.github.io/shieldon.go/ar/guide/several-servers.html) ما الذي يجب مشاركته أيضًا.

يأتي الإعداد من JSON (`setup.LoadConfig`، بمفاتيح snake_case)، أو من الكود (`setup.Config`، وهو الطريق الوحيد لتمرير اتصال أو ذاكرة مؤقتة)، أو من متغيرات البيئة: `SHIELDON_DB_DRIVER` و`SHIELDON_DB_PATH` و`SHIELDON_DB_PREFIX` و`SHIELDON_COUNTERS_DRIVER` و`SHIELDON_PANEL_SESSIONS_DRIVER` و`SHIELDON_PANEL_PATH` و`SHIELDON_PANEL_SECRET_KEY` و`SHIELDON_PANEL_SESSION_MINUTES`. المفتاح الذي يحدده الإعداد يتقدّم على متغيره، والمتغير يتقدّم على القيمة الافتراضية (`cfg.WithEnv(os.Getenv)`): ما يقوله الكود هو المعتمد، وبيئة النشر تحدد الباقي. يتحقق `setup.Build` من الإعداد، ويسمّي المفتاح المخطئ (`database.connection is required for driver mysql: ...`)، ويُرجع المخازن وFirewall ولوحة التحكم المبنية فوقها؛ ولا شيء عام (global). ينشئ `Migrate` كل الجداول التي تحتاجها، بما فيها جداول لوحة التحكم، ويمكن تشغيله في كل عملية نشر. يسمّي `database.prefix` جداول SQL فقط، لذا يُرفض مع `memory` و`file`؛ وتُعدّ قيمة `SHIELDON_DB_PREFIX` الفارغة كأنها غير محددة، لذا يُحدَّد الاستغناء عن البادئة تمامًا في JSON (`"prefix": ""`) أو في الكود. والقيمة 0 لـ `panel.session_minutes` (أو تركه دون تحديد) تعني القيمة الافتراضية، أي 30.

ملف SQLite يُفتح ببرنامج التشغيل الخاص بالتطبيق:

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

### المراحل التي يشغّلها جدار الحماية

يشغّل `Shieldon.Firewall()` مراحل `Config.Firewall.Stages` (عبر الكود فقط)، كما تشغّل حزمة PHP إعداد `shieldon.stages`: بترتيبها وهي مفعّلة، مع عرض كل مرحلة مدمجة أخرى وهي معطّلة، والمكوّنات المبنية في لوحة التحكم معطّلة كذلك، ثم يُطبَّق فوقها الترتيب وحالات التفعيل التي تحفظها صفحة مكوّنات القواعد في لوحة التحكم. لا يُبنى شيء مسبقًا:

- `pipeline.Builtin(pipeline.IDIP)` وبقية المعرّفات المدمجة يبنيها Shieldon من الإعدادات السارية (`rules.ip.deny` و`filters.frequency.per_minute` و...) ومن المخازن المهيأة، فتعمل المرحلة المدمجة التي تُفعَّل في لوحة التحكم دون أي كود من التطبيق. والمراحل `nil` هي `pipeline.DefaultStages()`، أي مراحل حزمة PHP: قاعدة IP، والقواعد المخزنة، والزواحف الموثوقة، ومصيدة المخترقين، ومسابر الفحص، وقواعد وكيل المستخدم والترويسات، ومرشّح التكرار.
- `pipeline.Instance(stage)` مرحلة بناها التطبيق؛ و`pipeline.Lazy((*GeoRule)(nil), factory)` مرحلة لا يبنيها `factory` إلا ما دامت مفعّلة، ويُوصف نوعها في الأثناء. وتبني `Overrides` (حسب المعرّف) مرحلة مدمجة بطريقة التطبيق.
- `Traps` (ملف الفخاخ الخاص بمصيدة المخترقين) و`Routes` و`ProbeGroups` و`TrustedBots` و`TrustedBotLimits` (عدد استعلامات DNS في الدقيقة للزواحف الموثوقة ومدة تذكّر النتيجة) و`HeaderDeny` و`Resolver` هي ما تحتاجه المراحل المدمجة إلى جانب الإعدادات.

يقرأ جدار الحماية التخطيط والإعدادات المخزنة مع كل طلب (قراءة واحدة من جدول الإعدادات؛ ولا تُخزَّن الإعدادات مؤقتًا)، ولا يعيد بناء المراحل المفعّلة إلا عند تغيّر أحد الإعدادات أو أحد المكوّنات المفعّلة: يسري المفتاح الذي يُقلب في لوحة التحكم ابتداءً من الطلب التالي، في كل عملية تتشارك قاعدة البيانات، دون إعادة تشغيل، ولا تُبنى المرحلة المعطّلة أبدًا. تكلفة كل طلب هي تلك القراءة، وقراءة للمكوّنات المفعّلة (إن وُجدت)، وبصمة SHA-256 للإعدادات بوصفها ختم الإصدار؛ ولا يأخذ الطلب الذي يصادف المراحل السارية أي قفل، أما الطلبات التي تصادف إصدارًا جديدًا فتنتظر بناءه الوحيد (وتحتجزها دالة factory بطيئة لدى التطبيق طوال تشغيلها). يبني التشغيل التجريبي (dry run) في صفحة مكوّنات القواعد المراحل التي يجربها كما يفعل جدار الحماية، فيستدعي دالة factory الخاصة بـ `pipeline.Lazy` في كل تجربة: لذا يجب ألا تُحدث دالة factory أي أثر خارجي.

تتشارك لوحة التحكم وجدار الحماية المخازن: عند تمرير `Rules` و`Logs` و`Settings` و`EdgeState` في `Config.Panel.Firewall` فإنها تحل محل المخازن المهيأة في كل مكان (حقول `Shieldon`، والكتالوج، وجدار الحماية)، ويرفض `setup.Build` قيمة `Panel.Firewall.Catalog` أو `Panel.Firewall.Pipeline` (مرّر مراحل التطبيق في `Config.Firewall.Stages`، و`pipeline.Instance` لمرحلة مبنية مسبقًا). وبالمثل يقرأ `panel.New` الإعدادات عبر أداة التحميل في `Firewall.Catalog`، ويرفض أي `Firewall.Settings` أو `Firewall.Rules` أو `Firewall.Defaults` أو `Firewall.Schema` غير التي في الكتالوج. (تعرض صفحة مكوّنات القواعد في هذه المعاينة التخطيط وتفحصه وتجربه؛ أما حفظه فيأتي مع تعديلات لوحة التحكم، وحتى ذلك الحين يحفظ `actions.ArrangePipeline` التخطيط كما ستحفظه الصفحة.) وتُحفظ المكوّنات المبنية في لوحة التحكم في الذاكرة حاليًا (`Config.Firewall.Components`، أي `components.Repository`): ويأتي المخزن الذي تتشاركه جميع الخوادم مع محرر المكوّنات في لوحة التحكم.

ما زال خط الأنابيب المبني يدويًا (`inspection.NewInspectionPipeline`، كما في البدء السريع) يعمل كما بُني (مع `shieldon.NewFirewall`، لا `Shieldon.Firewall`): لا يصل إليه ترتيب لوحة التحكم ولا مفاتيحها، وتنبّه صفحة النظام إلى ذلك عندما يُمرَّر إلى `panel.New` (`panel.Firewall.Pipeline`، دون `PanelOptions` الخاص بـ `setup` الذي يرفضه). أما خط أنابيب الكتالوج (`Shieldon.Pipeline()`) فليس كذلك: مرّر إلى لوحة التحكم الكتالوج نفسه (`panel.Firewall.Catalog`)، وهو ما يفعله `Shieldon.PanelOptions`.

MySQL باتصال التطبيق، والباقي في ملف JSON (`{"database": {"driver": "mysql"}, "panel": {"secure_cookie": true}}`):

```go
conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN")) // go-sql-driver/mysql
data, err := os.ReadFile("/etc/myapp/shieldon.json")
cfg, err := setup.LoadConfig(data)
cfg.Database.Connection = conn
cfg, err = cfg.WithEnv(os.Getenv)
s, err := setup.Build(cfg)
```

العدّادات وجلسات لوحة التحكم في خادم Redis تتشاركه جميع الخوادم (أي `contracts.Cache`: Get، وSet مع TTL، وDelete)، والجداول في PostgreSQL:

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

ودون أي برنامج تشغيل SQL على الإطلاق، برنامج التشغيل `file` من متغيرات البيئة وحدها: `SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon`.

يقرأ سطر الأوامر الإعداد نفسه (`--config <file.json>` والمتغيرات): ينشئ `shieldon migrate` الجداول، ويدير `shieldon admin` حسابات لوحة التحكم حيث يحفظها الإعداد. ولا يربط أي برنامج تشغيل SQL، لذا لا يفتح إلا برنامجي التشغيل `memory` و`file`؛ أما لقاعدة بيانات SQL فشغّل `setup.Command` من برنامج صغير خاص بالتطبيق يربط برنامج التشغيل ويمرّر الاتصال:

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

مع `Config` لا يقرأ الأمر أي متغير بيئة بنفسه: مرّر إليه ما يبني منه الخادم إعداده. وفي الطرفية (`os.Stdin`) تُطلب كلمة المرور مرتين دون إظهار الأحرف، كما في `shieldon admin`؛ وإذا مُرّرت عبر أنبوب (pipe) فهي السطر الأول.

## لوحة التحكم (معاينة)

تقدّم الحزمة `panel` لوحة التحكم الخاصة بحزمة PHP: واجهة React الأمامية نفسها (مبنية ومضمّنة في الحزمة، فلا تحتاج إلى Node أبدًا)، ومرحلةً بعد مرحلة واجهة API نفسها كما يصفها [contracts/panel](../contracts/panel/README.md). تقدّم هذه المعاينة الصفحات، وتسجيل الدخول (كلمة مرور، ثم رمز TOTP أو رمز استرداد عند تفعيل المصادقة الثنائية، مع تقييد محاولات تسجيل الدخول المنصوص عليه في العقد)، ووضع sudo، وصفحة الحساب (كلمة المرور، وإعداد المصادقة الثنائية، ورموز الاسترداد)، وللقراءة فقط: صفحات لوحة المعلومات، والقواعد، والسجلات، وسجل التدقيق، والمستخدمين، والإعدادات، والنظام، وجدران الحماية الطرفية (مع قائمة الحظر لدى كل مزوّد، واختبار الاتصال، ونطاقات عناوين شبكات الحافة)، ومكوّنات القواعد (خط الأنابيب، وفحص الترتيب، وتشغيل تجريبي لطلب نموذجي، ومسابر الفحص وأداة اختبارها). أما تعديل القواعد والإعدادات والمكوّنات والحسابات من لوحة التحكم، والصفحات الأخرى، فتأتي في المراحل التالية. تتحدث الصفحات عن هذا الإصدار لا عن حزمة PHP: عن إعداده وكوده، ومتغيرات `SHIELDON_*`، و`shieldon migrate`، باللغات الخمس عشرة كلها ([PANEL.md](../PANEL.md)، "The frontend's own words")؛ وخادم MCP وواجهة REST API غير متوفرين في هذا الإصدار بعد، وتنبّه الصفحات إلى ذلك.

ما زالت صفحة تسجيل الدخول، قبل وجود أول Owner، تعرض أمر حزمة PHP (`php artisan shieldon:admin create`)، لأن الواجهة الأمامية تكتب هذا النص بنفسها؛ أما أمر هذا الإصدار فهو `shieldon admin create`، أدناه.

للوحة التحكم حسابات خاصة بها، تُحفظ في ملف (`panel.FileAccountStore`)، أو في قاعدة بيانات SQL الخاصة بالتطبيق (`panel.SQLAccountStore`، الجدول `shieldon_panel_users`)، أو في أي `panel.AccountStore`. أنشئ أول Owner من سطر الأوامر، وليس من الويب أبدًا:

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --config /etc/myapp/shieldon.json # where the configuration keeps them
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

(يعيّن `shieldon admin password alice` كلمة مرور جديدة، ويعطّل `reset-2fa` المصادقة الثنائية، ويعرض `list` الحسابات؛ والحسابات موجودة حيث يحفظها الإعداد ("اختيار التخزين")، أو في ملف `--accounts`، وقيمته الافتراضية `$SHIELDON_PANEL_ACCOUNTS`.) يبني التابع `Panel` في القيمة التي يُرجعها `setup.Build` لوحة التحكم فوق المخازن المهيأة؛ ويدويًا:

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

تقرأ الصفحات جدار الحماية من `panel.Options.Firewall`: مرّر إليه `Rules` و`Logs` و`Settings` و`EdgeState` نفسها التي تستخدمها البرمجية الوسيطة، و`Catalog` الخاص بالمراحل التي يشغّلها جدار الحماية، كي تعرض لوحة التحكم ما يفعله جدار الحماية ويسري ترتيبها ومفاتيحها. يملأ `PanelOptions` الخاص بـ `setup.Build` المخازن الأربعة، و`Catalog` (`Shieldon.Catalog`، الكتالوج الذي يشغّله `Shieldon.Firewall`)، و`Environment` (كل حقل يتركه التطبيق فارغًا؛ وتعمل `Environment.Checks` الخاصة بالتطبيق بعد فحوص الإعداد) من الإعداد. ويأتي `TrustedEdge` ونطاقات عناوين الحافة من مُنشئ الزوار (`trusted_proxies`، `Shieldon.Visitors`)، و`TrustedBots` من مرحلة الزواحف الموثوقة التي يشغّلها الكتالوج. أما الباقي فيضبطه التطبيق، لأنه وحده يعرفه: `Disabled` و`LogsDisabled` و`CaptchaDrivers` و`EdgeHTTP`:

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

تصف صفحة النظام التثبيت بمصطلحات Go: إصدار Go والمنصة، ومتغيرات البيئة `SHIELDON_*`، وأين يُحفظ كل نوع من البيانات، وفحوص السلامة (هل تستجيب قاعدة البيانات، وهل يُقرأ كل مخزن، وهل تُفتح بيانات الاعتماد المخزنة، وترتيب خط الأنابيب، وجدران الحماية الطرفية، وهل يستطيع Owner تسجيل الدخول). يسجّل سجل التدقيق كل تسجيل دخول وكل تغيير في الحسابات، في الذاكرة (أحدث 10000 إدخال) أو في الجدول `shieldon_panel_audit` (`panel.SQLAuditStore`، للوحة تحكم يمكن الوصول إليها من الإنترنت)؛ ويحذف `Prune(ctx, before)` الإدخالات الأقدم.

إذا كانت لوحة التحكم خلف وكيل أو موازِن أحمال، فمرّر إليها مُنشئ الزوار الخاص بالبرمجية الوسيطة (`Options.Visitors`)، كي يرى تقييد تسجيل الدخول وآخر تسجيل دخول عنوان العميل الحقيقي. ومع عدة خوادم، احفظ الحسابات والجلسات حيث يراها كل خادم، في قاعدة بيانات التطبيق، وشارك العدّادات (`Options.Counters`):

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

يفتح `shieldon admin` برنامجي التشغيل `file` و`memory` وملفات الحسابات؛ أما للحسابات المخزنة في SQL فشغّل `setup.Command` (أعلاه) أو `panel.AdminCommand` فوق `SQLAccountStore` من برنامج يربط برنامج التشغيل الخاص بك. ويشرح [PANEL.md](../PANEL.md) كيف تُنسخ الواجهة الأمامية من مستودع PHP وتُبنى وتُفحص، وما الذي يختلف عن PHP، وكيف تُعاد حالات العقد ولقطات الشاشة الخاصة به.

## التوثيق

يصف [فهرس التوثيق](https://terrylinooo.github.io/shieldon.go/ar/guide/) كل دليل. ويتوفر مرجع API على [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **البدء**: [التثبيت](https://terrylinooo.github.io/shieldon.go/ar/guide/installation.html)، [كيف يعمل](https://terrylinooo.github.io/shieldon.go/ar/guide/how-it-works.html)، [الإعدادات](https://terrylinooo.github.io/shieldon.go/ar/guide/configuration.html)، [البرمجية الوسيطة](https://terrylinooo.github.io/shieldon.go/ar/guide/middleware.html)، [أطر العمل](https://terrylinooo.github.io/shieldon.go/ar/guide/frameworks.html).
- **الحماية**: [مكوّنات القواعد](https://terrylinooo.github.io/shieldon.go/ar/guide/rule-components.html)، [مصيدة المخترقين](https://terrylinooo.github.io/shieldon.go/ar/guide/honeypot.html)، [مسابر الفحص](https://terrylinooo.github.io/shieldon.go/ar/guide/scanner-probes.html)، [حظر الطلبات المُرسَلة لصالح مواقع أخرى](https://terrylinooo.github.io/shieldon.go/ar/guide/cross-site-bans.html)، [ملف تعريف الارتباط بـ JavaScript](https://terrylinooo.github.io/shieldon.go/ar/guide/javascript-cookie.html)، [مشغّلات اختبار CAPTCHA](https://terrylinooo.github.io/shieldon.go/ar/guide/captcha.html).
- **التشغيل**: [التنبيهات](https://terrylinooo.github.io/shieldon.go/ar/guide/alerts.html)، [جدران الحماية الطرفية](https://terrylinooo.github.io/shieldon.go/ar/guide/edge-firewalls.html)، [التخزين](https://terrylinooo.github.io/shieldon.go/ar/guide/storage.html)، [التشغيل على عدة خوادم](https://terrylinooo.github.io/shieldon.go/ar/guide/several-servers.html)، [القيود المعروفة](https://terrylinooo.github.io/shieldon.go/ar/guide/known-limitations.html).
- **ما بعد البرمجية الوسيطة**: [التوسيع](https://terrylinooo.github.io/shieldon.go/ar/guide/extending.html)، [الاستخدام دون البرمجية الوسيطة](https://terrylinooo.github.io/shieldon.go/ar/guide/without-middleware.html).
- **النقل إلى Go**: يربط [PORTING.md](../PORTING.md) كل ملف PHP بنظيره في Go، ويسرد كل اختلاف مقصود عن PHP، ويفعل [PANEL.md](../PANEL.md) الشيء نفسه للوحة التحكم.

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
