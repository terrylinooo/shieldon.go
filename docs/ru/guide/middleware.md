# Middleware {#the-middleware}

[Вся документация](README.md)

Пакет `github.com/terrylinooo/shieldon.go/middleware` запускает файрвол перед любым обработчиком `net/http`. `middleware.New` возвращает `func(http.Handler) http.Handler`: именно такую сигнатуру принимает любой роутер на Go (см. [Фреймворки](frameworks.md)). На этой странице описано, как middleware обрабатывает каждый вердикт, какие у него параметры, как определяется адрес клиента за прокси, как работают сессии, страницы и их оформление, а также что происходит, когда хранилище недоступно.

- [Что делает middleware](#what-it-does)
- [Параметры](#options)
- [За CDN или балансировщиком нагрузки](#behind-a-cdn-or-a-load-balancer)
- [Сессии](#sessions)
- [Страницы](#the-pages)
- [Когда файрвол не может принять решение](#when-the-firewall-cannot-decide)
- [Уведомления после ответа](#alerts-after-the-response)

## Что делает middleware {#what-it-does}

Создайте файрвол один раз при запуске (полный пример программы приведён в разделе [Установка](installation.md#protect-your-routes)), а затем оберните им свой обработчик:

```go
shield, err := middleware.New(firewall, middleware.Options{
	Captcha:    image,
	Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
})
if err != nil {
	log.Fatal(err)
}
http.ListenAndServe(":8080", shield(mux))
```

Для каждого запроса middleware создаёт объект `Visitor`, прогоняет его через файрвол и действует в соответствии с вердиктом:

| Вердикт | Ответ |
|---|---|
| Разрешение (allow) | Запрос обслуживает ваш обработчик. |
| Проверка (challenge) | Код 403 и страница с формой CAPTCHA. Форма отправляется на тот же URL; верный ответ снимает временную блокировку посетителя, обнуляет его счётчики и перенаправляет (303) на запрошенный URL. При неверном ответе форма показывается снова с сообщением об ошибке. |
| Отказ (deny) | Код 403 и страница блокировки, а также заголовок `Retry-After`, если у блокировки есть срок окончания. |
| Очередь (queue) | Код 503 и страница блокировки («сайт перегружен»). |

Если CAPTCHA не задана (`Options.Captcha` равен nil), посетитель, отправленный на проверку, получает страницу блокировки. Страницы отправляются с заголовками `Cache-Control: no-store` и `X-Content-Type-Options: nosniff`.

Заголовок `Retry-After` отправляется всякий раз, когда видимый контекст вердикта содержит `retry_after` (`inspection.ContextRetryAfter`, любой целочисленный тип). Его задаёт блокировка со сроком действия, поэтому он намеренно отправляется и со страницами 403: временная блокировка заканчивается, а клиенты уже умеют понимать этот заголовок как «повторите позже». Встроенный лимит посетителей онлайн (`filters.SessionLimitFilter`) ставит в очередь, указывая только позицию посетителя, поэтому его ответ 503 не содержит `Retry-After`; ваш собственный этап с очередью может его добавить. Внутренние коды причин (например, `minutely_limit`) никогда не показываются: они подсказали бы скраперу, какой именно лимит он превысил.

## Параметры {#options}

Обязателен только файрвол. `New` возвращает ошибку, оборачивающую `middleware.ErrInvalidOptions`, если файрвол равен nil или если CAPTCHA задана без `Challenges`.

| Параметр | По умолчанию | Назначение |
|---|---|---|
| `Visitors` | без доверенных прокси | Создаёт объект посетителя; см. [ниже](#behind-a-cdn-or-a-load-balancer). |
| `SessionID` | без сессии | Возвращает идентификатор сессии запроса для фильтров сессий. |
| `Captcha` | нет | CAPTCHA, которую решает посетитель, отправленный на проверку; см. [Драйверы CAPTCHA](captcha.md). |
| `Challenges` | нет | `middleware.ChallengeResolver`, проверяющий ответы: `actions.NewResolveChallenge(...)` или ваша собственная обёртка над ним. Обязателен вместе с `Captcha`. |
| `FormOptions` | английский язык, без nonce | Язык CAPTCHA, CSP nonce страницы и переведённые тексты для каждого запроса. |
| `Render` | `middleware.DefaultRender` | Формирует страницы блокировки и проверки. |
| `Alerts` | нет | `alerts.DeferredAlerts`: уведомления о блокировках, вызванных запросом, отправляются после того, как ваш обработчик завершился и ответ отправлен клиенту. |
| `Skip` | нет | Пропускает запрос без проверки, если возвращает true (проверка работоспособности, ваши собственные страницы администрирования). |
| `FailOpen` | false | Пропускает запрос, который невозможно проверить; см. [ниже](#when-the-firewall-cannot-decide). |
| `MaxFormBytes` | 64 КиБ | Максимальный размер считываемого тела ответа на проверку. |
| `Logger` | `slog.Default()` | Получает сообщения о сбоях: хранилища, CAPTCHA, страницы. |

Middleware не запускает горутин и не хранит собственного состояния: счётчики, блокировки и использованные токены CAPTCHA находятся в хранилищах, которые вы передаёте этапам. Поэтому middleware безопасно для конкурентного использования и одинаково работает на нескольких серверах с общими хранилищами ([Хранилище](storage.md)).

## За CDN или балансировщиком нагрузки {#behind-a-cdn-or-a-load-balancer}

По умолчанию клиентом считается `r.RemoteAddr`. За прокси все запросы приходят от прокси: каждая блокировка падает на него, а значит, на всех посетителей сразу. Укажите middleware, каким прокси доверять:

```go
// Your own load balancers (addresses or CIDR ranges): the client is read
// from X-Forwarded-For, walking from the right past the trusted hops.
visitors, err := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})

// Behind an edge: its published ranges (shipped with the module) and your
// own proxies are trusted, and the client is read from the edge's header.
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})

shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

| Пограничный узел | Считываемый заголовок |
|---|---|
| `TrustedEdgeCloudflare` | `CF-Connecting-IP` |
| `TrustedEdgeAWS` | `X-Forwarded-For` (диапазоны CloudFront, обращающиеся к источнику) |
| `TrustedEdgeGoogle` | `X-Forwarded-For` без собственного адреса балансировщика нагрузки |
| `TrustedEdgeAzure` | `X-Azure-SocketIP` (никогда не `X-Azure-ClientIP`, который может записать клиент) |

Заголовок считывается, только если соединение пришло с доверенного адреса, поэтому клиент, обращающийся к серверу напрямую, не может подставить собственный адрес. Чтобы использовать более свежие диапазоны пограничных узлов, чем встроенные, записывайте их с помощью `httpx.WriteEdgeRanges` из задания по расписанию, считывайте через `ranges := httpx.LoadEdgeRanges(edge, directory)` и передавайте `&ranges` вторым аргументом `ForEdge`. Подробности — в разделе [Пограничные файрволы](edge-firewalls.md#the-real-client-ip-behind-an-edge).

Не ставьте перед Shieldon middleware роутера для определения «реального IP» (например, `middleware.RealIP` из Chi): оно переписывает `r.RemoteAddr` на основе заголовков, которые может отправить любой клиент.

## Сессии {#sessions}

Фильтры сессий (`filters.MultiSessionFilter`, `filters.SessionLimitFilter`) ведут подсчёт по идентификатору сессии. Передайте middleware функцию, которая считывает его из вашей библиотеки сессий или из cookie:

```go
SessionID: func(r *http.Request) string {
	if c, err := r.Cookie("session_id"); err == nil {
		return c.Value
	}
	return ""
},
```

Если cookie устанавливает middleware сессий, оно должно выполняться раньше middleware Shieldon. Запрос без сессии каждый раз считается новой сессией, поэтому держите фильтр частоты запросов перед фильтрами сессий.

## Страницы {#the-pages}

`DefaultRender` формирует простые страницы на английском языке с помощью `html/template`. Чтобы задать оформление и языки вашего сайта, передайте `RenderFunc`:

```go
var pages = template.Must(template.ParseFS(templates, "shieldon/*.html"))

Render: func(w io.Writer, page middleware.Page) error {
	if page.Challenge {
		return pages.ExecuteTemplate(w, "challenge.html", page)
	}
	return pages.ExecuteTemplate(w, "blocked.html", page)
},
```

Структура `Page` содержит код статуса, вердикт, посетителя, `Retry` (предыдущий ответ был неверным), `RetryAfter` (в секундах или 0), `Lang`, `Nonce`, а для страницы проверки — `Form` и `Styles` от CAPTCHA:

- `Form` размещается внутри `<form method="post">` вместе со скрытым полем `middleware.ChallengeField` (`shieldon_challenge`) и кнопкой отправки. Это HTML, уже экранированный CAPTCHA; в `html/template` преобразуйте его через `template.HTML(page.Form)`.
- `Styles` (стили слайдера) помещаются в `<style>` внутри `<head>` страницы, с nonce, если он задан (`template.CSS(page.Styles)`).
- Показывайте посетителю только `page.Verdict.VisibleContext()` (время ожидания, позицию в очереди), но никогда не `Context()` или `Detail()`: они могут раскрыть ваши правила.

`FormOptions` задаёт язык CAPTCHA (`Locale`, например `zh_TW`), CSP nonce страницы и тексты CAPTCHA для каждого запроса; те же язык и nonce передаются странице. Если отрисовка завершается ошибкой, это записывается в журнал, а вместо страницы отправляется простой текст с тем же кодом статуса.

## Когда файрвол не может принять решение {#when-the-firewall-cannot-decide}

Если запрос невозможно проверить (база данных недоступна, объект посетителя не удаётся создать), ошибка записывается в журнал, а посетитель получает 503: файрвол работает по принципу fail-closed, так же как в проекте на PHP ошибка останавливает запрос. С `FailOpen: true` такие запросы вместо этого передаются вашему обработчику; это сохраняет работоспособность сайта во время сбоя хранилищ ценой отсутствия защиты на всё это время.

`FailOpen` не распространяется на проверку. Если CAPTCHA не может отрисовать форму или хранилище правил даёт сбой во время проверки ответа, это записывается в журнал и возвращается 503 независимо от `FailOpen`: режим fail-open здесь позволил бы посетителю обойти проверку. Если провайдер CAPTCHA (reCAPTCHA, Turnstile) недоступен во время проверки ответа, это засчитывается как неверный ответ, и посетитель снова видит форму с кодом 403.

## Уведомления после ответа {#alerts-after-the-response}

Если в `Options.Alerts` задан `alerts.DeferredAlerts`, слушатели событий которого подключены к диспетчеру файрвола, уведомления о блокировках, вызванных запросом, откладываются и отправляются после завершения вашего обработчика. Когда у запроса есть уведомления для отправки, middleware сначала отправляет ответ клиенту, поэтому посетитель, чей запрос вызвал блокировку, получает страницу до обращения к Slack или Telegram (по той же причине проект на PHP вызывает `fastcgi_finish_request()`). Если `ResponseWriter` не поддерживает сброс буфера (обёртка, скрывающая `http.Flusher` и не имеющая `Unwrap`), клиент ждёт, пока уведомления будут отправлены по каналам. См. [Уведомления](alerts.md).

## См. также {#see-also}

- [Фреймворки](frameworks.md): middleware в Gin, Echo, Chi и других фреймворках.
- [Без middleware](without-middleware.md): собственный обработчик.
- [Как это работает](how-it-works.md): этапы и вердикты.
