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

Если приложение работает за CDN или балансировщиком нагрузки, передайте `Options.Visitors`, созданный с помощью `httpx.NewVisitorFactory` (для ваших прокси) или `httpx.ForEdge` (Cloudflare, AWS, Google, Azure). Иначе каждый посетитель будет выглядеть как адрес прокси, и заблокирован окажется сам прокси; см. [Установка](https://terrylinooo.github.io/shieldon.go/ru/guide/installation.html#behind-a-cdn-or-a-load-balancer). Настройте периодическую очистку истёкших блокировок и счётчиков в фоновом задании; см. [Хранилище](https://terrylinooo.github.io/shieldon.go/ru/guide/storage.html#scheduled-clean-up).

## Документация

В [оглавлении документации](https://terrylinooo.github.io/shieldon.go/ru/guide/) описано каждое руководство. Справочник по API доступен на [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

- **Начало работы**: [Установка](https://terrylinooo.github.io/shieldon.go/ru/guide/installation.html), [Принцип работы](https://terrylinooo.github.io/shieldon.go/ru/guide/how-it-works.html), [Конфигурация](https://terrylinooo.github.io/shieldon.go/ru/guide/configuration.html), [Middleware](https://terrylinooo.github.io/shieldon.go/ru/guide/middleware.html), [Фреймворки](https://terrylinooo.github.io/shieldon.go/ru/guide/frameworks.html).
- **Защита**: [Компоненты правил](https://terrylinooo.github.io/shieldon.go/ru/guide/rule-components.html), [Ханипот (honeypot)](https://terrylinooo.github.io/shieldon.go/ru/guide/honeypot.html), [Запросы сканеров](https://terrylinooo.github.io/shieldon.go/ru/guide/scanner-probes.html), [Блокировка запросов, отправленных по инициативе других сайтов](https://terrylinooo.github.io/shieldon.go/ru/guide/cross-site-bans.html), [JavaScript-cookie](https://terrylinooo.github.io/shieldon.go/ru/guide/javascript-cookie.html), [Драйверы CAPTCHA](https://terrylinooo.github.io/shieldon.go/ru/guide/captcha.html).
- **Эксплуатация**: [Уведомления](https://terrylinooo.github.io/shieldon.go/ru/guide/alerts.html), [Пограничные файрволы](https://terrylinooo.github.io/shieldon.go/ru/guide/edge-firewalls.html), [Хранилище](https://terrylinooo.github.io/shieldon.go/ru/guide/storage.html), [Работа на нескольких серверах](https://terrylinooo.github.io/shieldon.go/ru/guide/several-servers.html), [Известные ограничения](https://terrylinooo.github.io/shieldon.go/ru/guide/known-limitations.html).
- **За пределами middleware**: [Расширение](https://terrylinooo.github.io/shieldon.go/ru/guide/extending.html), [Без middleware](https://terrylinooo.github.io/shieldon.go/ru/guide/without-middleware.html).
- **Порт**: в [PORTING.md](../PORTING.md) для каждого файла PHP указан соответствующий файл на Go и перечислены все намеренные отличия от PHP.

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
