# Установка {#installation}

[Вся документация](README.md)

На этой странице описана установка Shieldon в приложение на Go: требования, модуль, его таблицы, middleware вокруг роутера, адрес клиента за CDN или балансировщиком нагрузки, плановая очистка, быстрая проверка работоспособности и действия после обновления.

## Требования {#requirements}

- Go 1.24 или новее.
- Никаких сторонних модулей: Shieldon зависит только от стандартной библиотеки.
- База данных для правил (блокировок и разрешений), счётчиков и журналов: MySQL (или MariaDB), PostgreSQL или SQLite через `database/sql` и драйвер, который вы импортируете сами, например `modernc.org/sqlite`, `github.com/go-sql-driver/mysql` или `github.com/jackc/pgx/v5/stdlib`. Если процесс один, вместо этого всё можно хранить в памяти ([Хранилище](storage.md#in-memory)).
- При работе на нескольких серверах нужны хранилища, общие для всех серверов; см. [Работа на нескольких серверах](several-servers.md).

## Установка модуля {#install-the-module}

```sh
go get github.com/terrylinooo/shieldon.go
```

Путь импорта — `github.com/terrylinooo/shieldon.go`; его корневой пакет называется `shieldon`. Справочник по API доступен на [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go).

## Создание таблиц {#create-the-tables}

`sqlstore.NewSchema(db).Create(ctx)` создаёт таблицы с префиксом таблиц, переданным в `sqlstore.NewDatabase`. Выполните этот вызов при установке и повторно после обновления: он добавляет недостающее и не трогает остальное. Таблицы те же, что и в проекте на PHP, с теми же именами и столбцами, поэтому сервис на PHP и сервис на Go могут использовать их совместно. `Schema.Statements()` возвращает SQL для вашего собственного инструмента миграций.

## Защита маршрутов {#protect-your-routes}

Создайте хранилища, этапы и файрвол один раз при запуске и оберните middleware весь роутер:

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

- Конвейер выполняет этапы в том порядке, в котором вы их передали: сначала правила, затем фильтры. На странице [Как это работает](how-it-works.md#the-inspection-pipeline) перечислены все этапы в том порядке, в котором они поставляются в проекте на PHP, а на странице [Конфигурация](configuration.md) описаны параметры каждого из них.
- Здесь `127.0.0.1` находится в списке разрешённых IP, поэтому запросы, отправленные с самой машины, дальше не проверяются. Уберите его, чтобы опробовать лимиты локально.
- Оборачивайте весь роутер, а не отдельные маршруты: [ловушка для сканеров](scanner-probes.md) и [ханипот (honeypot)](honeypot.md) перехватывают запросы к путям, которые не обслуживает ни один маршрут. На странице [Фреймворки](frameworks.md) показаны Chi, Gorilla, Echo, Gin и Fiber.
- Файрвол работает в режиме fail-closed: если хранилище недоступно, посетитель получает 503 ([Middleware](middleware.md#when-the-firewall-cannot-decide)).

## За CDN или балансировщиком нагрузки {#behind-a-cdn-or-a-load-balancer}

По умолчанию клиентом считается `r.RemoteAddr`. За прокси каждый запрос приходит от самого прокси, поэтому любая блокировка ложится на него, а значит, и на всех посетителей. Прежде чем запускать сайт в работу за прокси, передайте `Options.Visitors`, созданный с помощью `httpx.NewVisitorFactory` (для собственных прокси) или `httpx.ForEdge` (Cloudflare, AWS, Google, Azure):

```go
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
if err != nil {
	log.Fatal(err)
}
shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

На странице [Middleware](middleware.md#behind-a-cdn-or-a-load-balancer) перечислены все пограничные сервисы и заголовки, которые считываются для каждого из них.

## Плановая очистка {#schedule-the-clean-up}

Истёкшие блокировки, старые журналы и устаревшие счётчики никогда не удаляются при обработке запросов. Запускайте очистку из планового задания на одном сервере, например ежедневно:

```go
retention := 30 // days of logs to keep; nil keeps them all
if _, err := actions.NewPruneExpired(ruleStore, logStore, clk, nil).Prune(ctx, &retention); err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
```

`logStore` — это `sqlstore.NewLogRepository(db)`; см. [Хранилище](storage.md#scheduled-clean-up).

## Проверка настройки {#check-the-setup}

Запустите программу без `127.0.0.1` в списке разрешённых и с секретом в `SHIELDON_CAPTCHA_SECRET`, затем отправьте шесть запросов в течение одной секунды:

```sh
for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/; done
```

Первые пять запросов получают `200`; шестой получает `403` и страницу с CAPTCHA, как и все запросы в течение следующего часа, пока CAPTCHA не будет решена в браузере. Адрес появится в таблице правил как временная блокировка.

## После обновления Shieldon {#after-updating-shieldon}

Прочитайте описание выпуска в [CHANGELOG.md](../../../CHANGELOG.md), затем снова выполните `sqlstore.NewSchema(db).Create(ctx)` (он добавит то, что нужно новому выпуску). На всех серверах должна работать одна и та же версия: они используют общие таблицы и счётчики.

## См. также {#see-also}

- [Как это работает](how-it-works.md): этапы, вердикты и блокировки.
- [Middleware](middleware.md): параметры, сессии и страницы.
- [Конфигурация](configuration.md): параметры каждого этапа и настройки времени выполнения.
