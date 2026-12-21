# JavaScript-cookie {#the-javascript-cookie}

[Вся документация](README.md)

`filters.CookieFilter` отправляет на проверку клиентов, которые не выполняют JavaScript. На этой странице описано, как включить фильтр, какой скрипт устанавливает cookie, в каких запросах она передаётся (AJAX, одностраничные приложения, другие хосты, API-клиенты) и от чего фильтр не защищает. В настройках по умолчанию проекта на PHP он выключен.

## Включение {#turning-it-on}

1. Создайте фильтр и добавьте его в конвейер вместе с остальными фильтрами, после правил:

   ```go
   cookieFilter, err := filters.NewCookieFilter(counters, clk, filters.DefaultCookieConfig())
   if err != nil {
   	log.Fatal(err)
   }
   pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), frequency, cookieFilter)
   ```

2. Выводите `cookieFilter.Script(nonce)` в `<head>` каждой страницы, которую защищает фильтр, перед вашими собственными скриптами. При использовании `html/template` передавайте его как `template.HTML`:

   ```go
   var page = template.Must(template.New("page").Parse(
   	`<!doctype html><html><head>{{.Cookie}}<script src="/app.js"></script></head><body>Hello</body></html>`))

   mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
   	// Pass your Content-Security-Policy nonce instead of "", if you have one.
   	page.Execute(w, map[string]any{"Cookie": template.HTML(cookieFilter.Script(""))})
   })
   ```

   Он выводит один встроенный скрипт, который устанавливает cookie на 30 дней:

   ```html
   <script>document.cookie="ssjd=1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>
   ```

После этого браузер отправляет cookie с каждым запросом к тому же хосту, включая вызовы `fetch` и XHR со страницы, поэтому они проходят. Запросы без неё подсчитываются для каждого клиента: `Limit` таких запросов (5) в течение `Window` секунд (один час) пропускаются, поскольку при первом визите cookie ещё нет; следующий запрос отправляется на проверку, и клиент блокируется так же, как любой другой посетитель, получивший проверку. `CookieConfig.Name` и `Value` задают имя и значение cookie (простые токены из букв, цифр, `_` и `-`).

## AJAX и API {#ajax-and-apis}

Важно, выполнил ли клиент скрипт, а не является ли запрос AJAX-запросом:

| Запрос | Передаётся ли cookie? |
|---|---|
| `fetch` / XHR со страницы, которая вывела скрипт | Да, на том же хосте. |
| Одностраничное приложение на том же хосте, HTML которого не формирует ваш код на Go | Только если приложение само устанавливает cookie (см. ниже). |
| Фронтенд на другом хосте (`app.example.com` обращается к `api.example.com`) | Нет: cookie устанавливается только для хоста страницы. |
| curl, мобильные приложения, вебхуки, другие серверы, API-клиенты | Нет. |

Клиенты без cookie после `Limit` запросов отправляются на проверку и получают страницу проверки, которую API-клиент пройти не может. Этапы применяются ко всем запросам, через которые проходит middleware, поэтому выделите маршрутам для таких клиентов отдельный файрвол, собранный из конвейера без фильтра cookie:

```go
apiShield, err := middleware.New(shieldon.NewFirewall(apiPipeline, shieldon.WithTemporaryBans(bans)), middleware.Options{})
if err != nil {
	log.Fatal(err)
}
root := http.NewServeMux()
root.Handle("/api/", apiShield(api))
root.Handle("/", shield(site))
log.Fatal(http.ListenAndServe(":8080", root))
```

## Фронтенд, который не формирует Go {#a-front-end-not-rendered-by-go}

Фронтенд, HTML которого не формирует ваш код на Go, устанавливает ту же cookie перед своим первым запросом, с именем и значением из `CookieConfig`:

```js
document.cookie = 'ssjd=1; path=/; max-age=2592000; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');
```

## От чего фильтр не защищает {#what-it-does-not-stop}

Cookie не содержит никакого секрета и не может быть `HttpOnly`, поскольку её записывает JavaScript. Бот, установивший её вручную, проходит: фильтр отсеивает лишь клиентов, которые вообще не выполняют скрипты, а фильтр частоты запросов по-прежнему учитывает всех.

## См. также {#see-also}

- [Как это работает](how-it-works.md#filters): остальные фильтры.
- [Драйверы CAPTCHA](captcha.md): что видит клиент, отправленный на проверку.
