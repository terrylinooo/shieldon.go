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
  <strong>Русский</strong> ·
  <a href="README.tr.md">Türkçe</a> ·
  <a href="README.vi.md">Tiếng Việt</a> ·
  <a href="README.id.md">Bahasa Indonesia</a> ·
  <a href="README.ar.md">العربية</a>
</p>

Веб-файрвол уровня приложений (WAF) для Go: middleware для `net/http` без зависимостей за пределами стандартной библиотеки.

Shieldon проверяет каждый запрос раньше вашего обработчика. Он отклоняет нежелательные адреса и краулеры, проверяет поисковые системы через DNS, отслеживает, насколько часто и насколько необычно ведёт себя каждый клиент, и показывает CAPTCHA тем, кто похож на скрипт. Посетитель, решивший её, продолжает работать с сайтом; скрипт, который не прекращает поток запросов, можно заблокировать навсегда, а постоянные блокировки можно передавать на ваш пограничный файрвол.

Этот модуль — порт для Go ядра (Core) [Shieldon](https://github.com/terrylinooo/shieldon) 3.x, не зависящей от фреймворков части проекта на PHP. У них одинаковые правила обнаружения, значения по умолчанию и пороги, а также одни и те же таблицы базы данных, поэтому сервис на PHP и сервис на Go могут работать с ними совместно. Middleware работает с `net/http`, Chi и Gorilla без доработок, а с Gin, Echo и Fiber — через их адаптеры.

## Как устроена защита

![Уровни защиты Shieldon: запросы проходят пограничный список блокировки (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF), который отбрасывает заблокированных клиентов, затем middleware файрвола вашего приложения на Go и конвейер проверки, возвращающий allow, deny 403, challenge CAPTCHA или queue 503; блокировки со сроком действия остаются в приложении, а постоянные блокировки (в результате эскалации, отключённой по умолчанию) и ручные блокировки передаются на пограничный уровень.](../docs/images/layers.svg)

Каждый запрос проходит через конвейер этапов внутри вашего приложения. Правила принимают решение по тому, как выглядит запрос, фильтры — по тому, как ведёт себя клиент. Подозрительный клиент получает CAPTCHA и временную блокировку; того, кто продолжает, можно заблокировать навсегда, а постоянные блокировки передаются на ваш пограничный файрвол, так что клиент отбрасывается ещё до того, как доберётся до ваших серверов. Подробнее см. [Принцип работы](https://terrylinooo.github.io/shieldon.go/ru/guide/how-it-works.html).

## Возможности

- **[Правила](https://terrylinooo.github.io/shieldon.go/ru/guide/how-it-works.html#rules)**: списки разрешённых и запрещённых IP-адресов, сохранённые блокировки, User-Agent, заголовки и обратный DNS.
- **[Доверенные краулеры](https://terrylinooo.github.io/shieldon.go/ru/guide/how-it-works.html#rules)**: Google, Bing и другие, подтверждённые через DNS; самозванцы получают отказ.
- **[Поведенческие фильтры](https://terrylinooo.github.io/shieldon.go/ru/guide/how-it-works.html#filters)**: частота запросов, JavaScript-cookie, заголовок Referer, число сессий на клиента и посетители онлайн.
- **[CAPTCHA](https://terrylinooo.github.io/shieldon.go/ru/guide/captcha.html)**: картинка, proof-of-work или слайдер-пазл без сторонних сервисов либо reCAPTCHA и Turnstile.
- **[Ханипот (honeypot)](https://terrylinooo.github.io/shieldon.go/ru/guide/honeypot.html)**: URL-приманки, спрятанные в вашем JavaScript, блокируют запрашивающие их сканеры.
- **[Запросы сканеров](https://terrylinooo.github.io/shieldon.go/ru/guide/scanner-probes.html)**: `/.env`, `/wp-login.php` и другие пути, которые перебирают сканеры, получают отказ, а сканер, продолжающий попытки, блокируется.
- **[Компоненты правил](https://terrylinooo.github.io/shieldon.go/ru/guide/rule-components.html)**: изменение порядка этапов и их включение и выключение во время работы с проверкой порядка, а также создание правил без кода.
- **[Пограничные файрволы](https://terrylinooo.github.io/shieldon.go/ru/guide/edge-firewalls.html)**: постоянные блокировки передаются в Cloudflare, AWS WAF, Google Cloud Armor или Azure WAF без облачных SDK.
- **[Уведомления](https://terrylinooo.github.io/shieldon.go/ru/guide/alerts.html)**: Slack, Discord и Telegram с защитой от флуда; отправляются после ответа.
- **[Настройки времени выполнения и действия](https://terrylinooo.github.io/shieldon.go/ru/guide/configuration.html)**: блокировка, разрешение и разблокировка адресов, изменение лимитов и порядка этапов прямо во время работы сайта.
- **[Хранилище](https://terrylinooo.github.io/shieldon.go/ru/guide/storage.html)**: MySQL, PostgreSQL или SQLite через `database/sql`, любой кэш для счётчиков либо хранение в памяти для одного процесса; [несколько серверов](https://terrylinooo.github.io/shieldon.go/ru/guide/several-servers.html) могут использовать их совместно.
- **[Фреймворки](https://terrylinooo.github.io/shieldon.go/ru/guide/frameworks.html)**: `net/http`, Chi, Gorilla, Echo, Gin и Fiber.

## Требования

- Go 1.24 или новее.
- Никаких сторонних модулей. Для SQL-хранилищ нужен драйвер `database/sql`, который вы импортируете сами (например, `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` или `github.com/jackc/pgx/v5/stdlib`).

Подробности — в разделе [Установка](https://terrylinooo.github.io/shieldon.go/ru/guide/installation.html#requirements).

## Быстрый старт

Установите модуль:

```sh
go get github.com/terrylinooo/shieldon.go
```

Создайте этапы и файрвол один раз при запуске и оберните middleware весь роутер:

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

Если приложение работает за CDN или балансировщиком нагрузки, передайте `Options.Visitors`, созданный с помощью `httpx.NewVisitorFactory` (для ваших прокси) или `httpx.ForEdge` (Cloudflare, AWS, Google, Azure), либо, при использовании `setup`, `Shieldon.Visitors`, который строится из `trusted_proxies`. Иначе каждый посетитель будет выглядеть как адрес прокси, и заблокирован окажется сам прокси; см. [Установка](https://terrylinooo.github.io/shieldon.go/ru/guide/installation.html#behind-a-cdn-or-a-load-balancer). Настройте периодическую очистку истёкших блокировок и счётчиков в фоновом задании; см. [Хранилище](https://terrylinooo.github.io/shieldon.go/ru/guide/storage.html#scheduled-clean-up).

## Выбор хранилища

В «Быстром старте» каждое хранилище создаётся конструктором и подключается вручную, и для нестандартных случаев это по-прежнему правильный путь. Пакет `setup` вместо этого строит те же объекты из одной конфигурации, как это делает `config/shieldon.php` в PHP-пакете (`database.connection`, `counters.cache_store`): где лежат таблицы, где хранятся счётчики и где панель администратора держит свои сессии.

| Ключ | Значения | Что хранит |
| --- | --- | --- |
| `database.driver` | `memory`, `sqlite`, `mysql`, `pgsql`, `file` | правила, журналы, настройки и пограничное состояние файрвола, а также учётные записи панели и её политику двухфакторной аутентификации |
| `database.path` | каталог | файлы драйвера `file` |
| `database.connection` | `*sql.DB` приложения (только в коде) | обязателен для `sqlite`, `mysql` и `pgsql`: модуль не содержит SQL-драйверов, поэтому приложение открывает базу данных тем драйвером, который импортирует само |
| `database.prefix` | по умолчанию `shieldon_` | префикс SQL-таблиц |
| `counters.driver` | `database` (по умолчанию), `cache`, `memory` | счётчики фильтров, CAPTCHA и входов в панель; `cache` принимает `counters.cache` — реализацию `contracts.Cache` (только в коде) |
| `panel.sessions.driver` | `database` (по умолчанию), `cache`, `memory` | сессии панели; `cache` принимает `panel.sessions.cache` |
| `panel.*` | `path`, `secret_key`, `session_minutes`, `secure_cookie`, `cookie_name`, `app_name`, `locale` | параметры панели |

`memory` держит всё в памяти процесса: только для тестов и демо, потому что после перезапуска пропадают все блокировки, журналы и учётные записи (с ним счётчики и сессии по умолчанию тоже используют `memory`). `file` не требует драйвера: учётные записи панели и политика двухфакторной аутентификации хранятся в JSON-файлах в каталоге, а счётчики и сессии — в файловом кэше там же; для правил, журналов, настроек и пограничного состояния файрвола файлового хранилища нет, они остаются в памяти, поэтому, если блокировки должны переживать перезапуск, храните их в SQL-базе.

Какой драйвер подходит для какого развёртывания:

| Развёртывание | `database.driver` | Счётчики и сессии |
| --- | --- | --- |
| тесты, демо | `memory` | `memory` (значение по умолчанию при нём) |
| один сервер | `file` (блокировки и журналы в памяти) или `sqlite` | `database` (по умолчанию) |
| несколько серверов за балансировщиком нагрузки | `mysql` или `pgsql`, доступная каждому серверу | `database` или `cache` поверх общего для всех серверов Redis |

`file` и `sqlite` привязаны к одному хосту: при нескольких серверах у каждого были бы свои блокировки, журналы, настройки, счётчики и сессии (а с `file` — ещё и свои учётные записи). О том, что ещё нужно сделать общим, рассказывает [Работа на нескольких серверах](https://terrylinooo.github.io/shieldon.go/ru/guide/several-servers.html).

Конфигурация берётся из JSON (`setup.LoadConfig`, ключи в snake_case), из кода (`setup.Config` — единственный способ передать соединение или кэш) или из окружения: `SHIELDON_DB_DRIVER`, `SHIELDON_DB_PATH`, `SHIELDON_DB_PREFIX`, `SHIELDON_COUNTERS_DRIVER`, `SHIELDON_PANEL_SESSIONS_DRIVER`, `SHIELDON_PANEL_PATH`, `SHIELDON_PANEL_SECRET_KEY` и `SHIELDON_PANEL_SESSION_MINUTES`. Ключ, заданный в конфигурации, важнее своей переменной, а переменная важнее значения по умолчанию (`cfg.WithEnv(os.Getenv)`): что сказано в коде, то и действует, остальное определяет развёртывание. `setup.Build` проверяет конфигурацию, называя ошибочный ключ (`database.connection is required for driver mysql: ...`), и возвращает хранилища, Firewall и построенную поверх них панель; ничего глобального нет. `Migrate` создаёт все нужные им таблицы, включая таблицы панели, и его можно запускать при каждом развёртывании. `database.prefix` задаёт имена только SQL-таблиц, поэтому с `memory` и `file` он отклоняется; пустой `SHIELDON_DB_PREFIX` считается незаданным, так что полное отсутствие префикса задаётся в JSON (`"prefix": ""`) или в коде. `panel.session_minutes`, равный 0 (или незаданный), означает значение по умолчанию — 30.

Файл SQLite, открытый драйвером приложения:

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

### Этапы, которые выполняет файрвол

`Shieldon.Firewall()` выполняет этапы из `Config.Firewall.Stages` (только в коде) так же, как PHP-пакет выполняет `shieldon.stages`: в заданном порядке и включёнными; все остальные встроенные этапы предлагаются выключенными, компоненты, созданные в панели, тоже выключены, а поверх этого применяются порядок и переключатели, которые сохраняет страница «Компоненты правил» в панели. Заранее ничего не строится:

- `pipeline.Builtin(pipeline.IDIP)` и другие встроенные идентификаторы Shieldon строит сам — из действующих настроек (`rules.ip.deny`, `filters.frequency.per_minute`, ...) и настроенных хранилищ, поэтому встроенный этап, включённый в панели, работает без какого-либо кода приложения. Этапы `nil` — это `pipeline.DefaultStages()`, этапы PHP-пакета: правило IP, сохранённые правила, доверенные краулеры, ханипот, запросы сканеров, правила user agent и заголовков и фильтр частоты.
- `pipeline.Instance(stage)` — этап, построенный приложением; `pipeline.Lazy((*GeoRule)(nil), factory)` — этап, который `factory` строит только пока он включён, а до тех пор он описывается своим типом. `Overrides` (по идентификатору) строят встроенный этап так, как нужно приложению.
- `Traps` (файл ловушек ханипота), `Routes`, `ProbeGroups`, `TrustedBots`, `TrustedBotLimits` (число DNS-запросов доверенных краулеров в минуту и время, в течение которого запоминается результат), `HeaderDeny` и `Resolver` — это то, что нужно встроенным этапам помимо настроек.

Файрвол читает сохранённую раскладку и настройки при каждом запросе (одно чтение таблицы настроек; настройки не кэшируются) и перестраивает включённые этапы, только когда изменилась настройка или включённый компонент: переключатель, изменённый в панели, действует со следующего запроса во всех процессах, которые используют общую базу данных, без перезапуска, а выключенный этап никогда не строится. Каждый запрос обходится в это чтение, чтение включённых компонентов (если они есть) и SHA-256 настроек в качестве метки версии; запрос, который застаёт действующие этапы, не берёт блокировок, а запросы, встретившие новую версию, ждут её единственной сборки (медленная фабрика приложения задерживает их, пока выполняется). Пробный прогон на странице «Компоненты правил» строит проверяемые этапы так же, как файрвол, поэтому вызывает фабрику `pipeline.Lazy` при каждой попытке: фабрика не должна иметь побочных эффектов во внешнем мире.

Панель и файрвол используют общие хранилища: `Rules`, `Logs`, `Settings` и `EdgeState` из `Config.Panel.Firewall`, если они заданы, повсюду заменяют настроенные (поля `Shieldon`, каталог, файрвол), а `setup.Build` отклоняет `Panel.Firewall.Catalog` и `Panel.Firewall.Pipeline` (собственные этапы приложения передавайте в `Config.Firewall.Stages`, а уже построенный — через `pipeline.Instance`). Аналогично `panel.New` читает настройки через загрузчик своего `Firewall.Catalog` и отклоняет `Firewall.Settings`, `Firewall.Rules`, `Firewall.Defaults` или `Firewall.Schema`, отличные от каталожных. (В этой предварительной версии страница «Компоненты правил» показывает, проверяет и испытывает раскладку; сохранение появится вместе с изменениями из панели, а до тех пор `actions.ArrangePipeline` сохраняет раскладку так, как это будет делать страница.) Компоненты, созданные в панели, пока хранятся в памяти (`Config.Firewall.Components`, любой `components.Repository`): общее для всех серверов хранилище появится вместе с редактором компонентов в панели.

Конвейер, собранный вручную (`inspection.NewInspectionPipeline`, как в «Быстром старте»), по-прежнему работает так, как собран (через `shieldon.NewFirewall`, а не `Shieldon.Firewall`): порядок и переключатели панели на него не влияют, и страница «Система» сообщает об этом, когда он передан в `panel.New` (`panel.Firewall.Pipeline`, без `PanelOptions` из `setup`, который такой конвейер отклоняет). Конвейер каталога (`Shieldon.Pipeline()`) к этому случаю не относится: передайте панели её каталог (`panel.Firewall.Catalog`), что и делает `Shieldon.PanelOptions`.

MySQL с соединением приложения, а всё остальное — в JSON-файле (`{"database": {"driver": "mysql"}, "panel": {"secure_cookie": true}}`):

```go
conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN")) // go-sql-driver/mysql
data, err := os.ReadFile("/etc/myapp/shieldon.json")
cfg, err := setup.LoadConfig(data)
cfg.Database.Connection = conn
cfg, err = cfg.WithEnv(os.Getenv)
s, err := setup.Build(cfg)
```

Счётчики и сессии панели — в общем для всех серверов Redis (любая реализация `contracts.Cache`: Get, Set с TTL, Delete), таблицы — в PostgreSQL:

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

Совсем без SQL-драйвера — драйвер `file`, заданный одним лишь окружением: `SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon`.

Командная строка читает ту же конфигурацию (`--config <file.json>` и переменные): `shieldon migrate` создаёт таблицы, `shieldon admin` управляет учётными записями панели там, где их хранит конфигурация. В неё не встроен ни один SQL-драйвер, поэтому она открывает только драйверы `memory` и `file`; для SQL-базы запускайте `setup.Command` из небольшой программы приложения, которая подключает свой драйвер и передаёт соединение:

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

При заданном `Config` команда сама не читает переменные окружения: передайте ей то, из чего строится сервер. В терминале (`os.Stdin`) пароль запрашивается дважды без отображения ввода, как в `shieldon admin`; при передаче через конвейер паролем считается первая строка.

## Панель администратора (предварительная версия)

Пакет `panel` обслуживает панель администратора PHP-пакета: тот же фронтенд на React (собранный и встроенный в пакет, так что Node вам не понадобится) и, этап за этапом, тот же API, как его описывает [contracts/panel](../contracts/panel/README.md). Эта предварительная версия обслуживает страницы, вход (пароль, а затем код TOTP или код восстановления, если включена двухфакторная аутентификация, с ограничением попыток входа по контракту), режим sudo, страницу «Учётная запись» (пароль, настройка двухфакторной аутентификации и коды восстановления), а в режиме чтения — страницы «Панель мониторинга», «Правила», «Журналы», «Журнал аудита», «Пользователи», «Настройки», «Система», «Пограничные файрволы» (со списком блокировок каждого провайдера, проверкой подключения и диапазонами адресов пограничных сетей) и «Компоненты правил» (конвейер, проверка порядка, пробный прогон тестового запроса, запросы сканеров и их тестер). Изменение правил, настроек, компонентов и учётных записей из панели, а также остальные страницы появятся на следующих этапах. Страницы говорят об этом порте, а не о PHP-пакете: о его конфигурации и коде, переменных `SHIELDON_*` и `shieldon migrate`, на всех 15 языках ([PANEL.md](../PANEL.md), раздел «The frontend's own words»); MCP-сервера и REST API в этом порте пока нет, и страницы об этом сообщают.

Страница входа, пока первый Owner не создан, по-прежнему показывает команду PHP-пакета (`php artisan shieldon:admin create`), которую фронтенд выводит сам; в этом порте команда — `shieldon admin create`, см. ниже.

У панели собственные учётные записи, которые хранятся в файле (`panel.FileAccountStore`), в SQL-базе приложения (`panel.SQLAccountStore`, таблица `shieldon_panel_users`) или в любом `panel.AccountStore`. Первого Owner создавайте из командной строки, а не через веб:

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --config /etc/myapp/shieldon.json # where the configuration keeps them
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

(`shieldon admin password alice` задаёт новый пароль, `reset-2fa` отключает двухфакторную аутентификацию, `list` показывает учётные записи; учётные записи находятся там, где их хранит конфигурация (см. «Выбор хранилища»), или в файле из `--accounts`, по умолчанию — `$SHIELDON_PANEL_ACCOUNTS`.) Метод `Panel` у результата `setup.Build` строит панель поверх настроенных хранилищ; вручную это выглядит так:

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

Страницы читают данные файрвола из `panel.Options.Firewall`: передайте туда те же `Rules`, `Logs`, `Settings` и `EdgeState`, что использует middleware, а также `Catalog` этапов, которые выполняет файрвол, — тогда панель показывает, что делает файрвол, а её порядок и переключатели действуют. `PanelOptions` из `setup.Build` заполняет из конфигурации все четыре хранилища, `Catalog` (`Shieldon.Catalog` — тот, который выполняет `Shieldon.Firewall`) и `Environment` (каждое поле, которое приложение оставило пустым; собственные `Environment.Checks` приложения выполняются после проверок из конфигурации). `TrustedEdge` и диапазоны адресов пограничной сети берутся из фабрики посетителей (`trusted_proxies`, `Shieldon.Visitors`), а `TrustedBots` — из этапа доверенных краулеров, который выполняет каталог. Остальное задаёт приложение, потому что только оно это знает: `Disabled`, `LogsDisabled`, `CaptchaDrivers`, `EdgeHTTP`:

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

Страница «Система» описывает установку в терминах Go: версия Go и платформа, переменные окружения `SHIELDON_*`, где хранится каждый вид данных, и проверки работоспособности (база данных отвечает, каждое хранилище читается, сохранённые учётные данные расшифровываются, порядок конвейера, пограничные файрволы, Owner может войти). Журнал аудита фиксирует каждый вход и каждое изменение учётной записи — в памяти (последние 10000 записей) или в таблице `shieldon_panel_audit` (`panel.SQLAuditStore`, для панели, доступной из интернета); `Prune(ctx, before)` удаляет более старые записи.

Если приложение работает за прокси или балансировщиком нагрузки, передайте панели фабрику посетителей middleware (`Options.Visitors`), чтобы ограничение попыток входа и сведения о последнем входе видели адрес клиента. При нескольких серверах храните учётные записи и сессии там, где их видит каждый сервер, — в базе данных приложения, и сделайте счётчики общими (`Options.Counters`):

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

`shieldon admin` открывает драйверы `file` и `memory` и файлы учётных записей; для учётных записей в SQL запускайте `setup.Command` (см. выше) или `panel.AdminCommand` поверх `SQLAccountStore` из программы, в которую подключён ваш драйвер. В [PANEL.md](../PANEL.md) описано, как фронтенд копируется из PHP-репозитория, собирается и проверяется, чем он отличается от PHP-версии и как воспроизводятся сценарии и снимки экрана из контракта.

## Документация

В [оглавлении документации](https://terrylinooo.github.io/shieldon.go/ru/guide/) описано каждое руководство. Справочник по API доступен на [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Начало работы**: [Установка](https://terrylinooo.github.io/shieldon.go/ru/guide/installation.html), [Принцип работы](https://terrylinooo.github.io/shieldon.go/ru/guide/how-it-works.html), [Конфигурация](https://terrylinooo.github.io/shieldon.go/ru/guide/configuration.html), [Middleware](https://terrylinooo.github.io/shieldon.go/ru/guide/middleware.html), [Фреймворки](https://terrylinooo.github.io/shieldon.go/ru/guide/frameworks.html).
- **Защита**: [Компоненты правил](https://terrylinooo.github.io/shieldon.go/ru/guide/rule-components.html), [Ханипот (honeypot)](https://terrylinooo.github.io/shieldon.go/ru/guide/honeypot.html), [Запросы сканеров](https://terrylinooo.github.io/shieldon.go/ru/guide/scanner-probes.html), [Блокировка запросов, отправленных по инициативе других сайтов](https://terrylinooo.github.io/shieldon.go/ru/guide/cross-site-bans.html), [JavaScript-cookie](https://terrylinooo.github.io/shieldon.go/ru/guide/javascript-cookie.html), [Драйверы CAPTCHA](https://terrylinooo.github.io/shieldon.go/ru/guide/captcha.html).
- **Эксплуатация**: [Уведомления](https://terrylinooo.github.io/shieldon.go/ru/guide/alerts.html), [Пограничные файрволы](https://terrylinooo.github.io/shieldon.go/ru/guide/edge-firewalls.html), [Хранилище](https://terrylinooo.github.io/shieldon.go/ru/guide/storage.html), [Работа на нескольких серверах](https://terrylinooo.github.io/shieldon.go/ru/guide/several-servers.html), [Известные ограничения](https://terrylinooo.github.io/shieldon.go/ru/guide/known-limitations.html).
- **За пределами middleware**: [Расширение](https://terrylinooo.github.io/shieldon.go/ru/guide/extending.html), [Без middleware](https://terrylinooo.github.io/shieldon.go/ru/guide/without-middleware.html).
- **Порт**: в [PORTING.md](../PORTING.md) для каждого файла PHP указан соответствующий файл на Go и перечислены все намеренные отличия от PHP; [PANEL.md](../PANEL.md) делает то же самое для панели администратора.

## Также доступно для

- **PHP**: [Shieldon](https://github.com/terrylinooo/shieldon) — оригинальный проект с интеграцией для Laravel и панелью администратора ([документация](https://terrylinooo.github.io/shieldon/)).
- **JavaScript**: [shieldon.js](https://github.com/terrylinooo/shieldon.js).
- **Python**: [shieldon.py](https://github.com/terrylinooo/shieldon.py).

## Разработка

```sh
scripts/check.sh
```

запускает все проверки: gofmt, go vet, staticcheck, архитектурный тест, набор тестов с `-race` и проверку покрытия операторов на уровне 100,0 %. Без их успешного прохождения ни одно изменение не принимается. Версия инструментария зафиксирована в `mise.toml`. Изменения по каждому релизу перечислены в [CHANGELOG.md](../CHANGELOG.md).

## Автор

Создано **Terry Lin** — [terryl.in](https://terryl.in) · [Blog (Русский)](https://terryl.in/ru/blog) · [X (@terrylinooo)](https://x.com/terrylinooo) · [PCDIY](https://pcdiy.com)

## Лицензия

MIT
