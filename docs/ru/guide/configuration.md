# Конфигурация {#configuration}

[Вся документация](README.md)

У Shieldon for Go нет файла конфигурации: каждый этап, хранилище и параметр задаётся аргументом конструктора или структурой конфигурации, поэтому всё проверяет компилятор. На этой странице перечислены параметры каждого этапа и их значения по умолчанию. Затем описаны настройки времени выполнения, которые ваша страница администрирования может менять во время работы сайта, и действия, блокирующие и разрешающие адреса. В конце рассказано о страницах для посетителей и их переводах.

## Этапы {#the-stages}

Каждый этап получает параметры в конструкторе. Функция `Default...Config()` возвращает значения по умолчанию из проекта на PHP, которые вы можете менять поле за полем. Этап, который вы не создаёте, ничего не стоит.

| Этап | Конструктор | Параметры и значения по умолчанию |
|---|---|---|
| Правило IP | `checks.NewIPRule(allow, deny, denyAll)` | Адреса и диапазоны CIDR, IPv4 и IPv6. Список разрешённых имеет приоритет; `denyAll` запрещает доступ всем, кто не разрешён явно. |
| Список правил | `checks.NewRuleListRule(ruleStore, clk, escalation)` | `escalation`, равный nil: эскалации нет. Указатель на `rules.DefaultEscalation()` блокирует навсегда после 10 запросов, каждый из которых пришёл не позднее чем через 5 секунд после предыдущего; пауза в 1 800 секунд начинает отсчёт заново. |
| Доверенные краулеры | `checks.NewTrustedBotRule(resolver, counters, clk, cfg)` | `checks.DefaultTrustedBotConfig()`: Google, Bing, Yahoo, Yandex, Facebook и Twitter; самозванцы получают отказ. В минуту допускается 10 DNS-запросов на клиента и 100 в целом. Подтверждённые клиенты запоминаются на час, самозванцы — на 5 минут. |
| Ханипот (honeypot) | `checks.NewHoneypotRule(traps, cfg)` | `checks.DefaultHoneypotConfig()`: блокировка на сутки, межсайтовые запросы не блокируются. См. [Ханипот (honeypot)](honeypot.md). |
| Запросы сканеров | `checks.NewProbeRule(catalogue, cfg)` | `checks.DefaultProbeConfig()`: блокировка на сутки при третьем запросе сканера в течение 10 минут, межсайтовые запросы не блокируются. См. [Запросы сканеров](scanner-probes.md). |
| User-Agent | `checks.NewUserAgentRule(deny, denyEmpty)` | Фрагменты User-Agent, при которых выносится отказ, и признак того, отклоняется ли пустой User-Agent. |
| Заголовки | `checks.NewHeaderRule(deny, require)` | `[]checks.HeaderFragments`, при которых выносится отказ, и имена заголовков, которые обязательно должны быть в запросе. |
| Обратный DNS | `checks.NewRDNSRule(resolver, deny, requireHostname, requireForwardMatch)` | Домены, при которых выносится отказ, и признак того, нужно ли клиенту имя хоста, разрешающееся обратно в его адрес. В значениях по умолчанию PHP выключено. |
| Частота запросов | `filters.NewFrequencyFilter(counters, clk, cfg)` | `filters.DefaultFrequencyConfig()` отключает все лимиты; задайте `PerSecond`, `PerMinute`, `PerHour` и `PerDay` (`*int`). В PHP по умолчанию используются 5, 60, 1 000 и 5 000. |
| Cookie | `filters.NewCookieFilter(counters, clk, cfg)` | `filters.DefaultCookieConfig()`: cookie `ssjd=1`, не более 5 запросов без неё в час. См. [JavaScript-cookie](javascript-cookie.md). |
| Referer | `filters.NewRefererFilter(counters, clk, cfg)` | `filters.DefaultRefererConfig()`: не более 10 запросов без `Referer` в час. |
| Сессии на клиента | `filters.NewMultiSessionFilter(counters, cfg)` | `filters.DefaultMultiSessionConfig()`: не более 5 сессий в час на клиента. |
| Посетители онлайн | `filters.NewSessionLimitFilter(counters, cfg)` | `filters.DefaultSessionLimitConfig()`: 1 000 посетителей; каждый считается онлайн в течение 300 секунд после последнего запроса. |

Все фильтры, доверенные краулеры и блокировки, срабатывающие лишь после нескольких запросов, определяют клиента IPv6 по его сети. Для фильтров и доверенных краулеров это задаётся полем `IPv6Prefix` в их конфигурации, а для таких блокировок — последним аргументом `rules.NewRequestedBans`. По умолчанию используется `/64`.

Блокировки, которые следуют за вердиктом, файрвол получает в виде опций:

```go
bans, err := rules.NewTemporaryBans(ruleStore, clk, rules.DefaultTemporaryBanSeconds) // an hour
if err != nil {
	log.Fatal(err)
}
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithTemporaryBans(bans),
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)),
)
```

`WithEvents` добавляет диспетчер событий ([Как это работает](how-it-works.md#events)), а `WithClock` — часы для тестов (`clock.NewFrozenAt`).

## Настройки времени выполнения {#run-time-settings}

Панель администратора проекта на PHP изменяет поведение файрвола во время работы сайта: блокировки, разрешения, лимиты, порядок этапов. Сама панель — это функция Laravel, но вызывает она Core, и этот модуль переносит его целиком. Пакет `settings` хранит то, что редактируется на странице «Настройки» (Settings), а пакет `actions` выполняет то же, что и кнопки панели. Поверх них вы можете построить собственные страницы администрирования, CLI или API.

`settings.DefaultSchema()` перечисляет все настройки, которые редактирует панель PHP (`filters.frequency.per_minute`, `bans.temporary_seconds`, `rules.ip.allow`, `captcha.driver`, поля пограничных провайдеров, ...), и для каждой задаёт тип и допустимые границы. `With` добавляет собственные настройки. `settings.Resolve` накладывает сохранённые значения поверх вашей статической конфигурации, а результат читается типизированными геттерами:

```go
ctx := context.Background()
var db *sqlstore.Database // your database
store := sqlstore.NewSettingsRepository(db)
schema := settings.DefaultSchema()
static := map[string]any{"filters": map[string]any{"frequency": map[string]any{"per_minute": 60}}}

box, err := settings.NewAESGCMBox([]byte(os.Getenv("SHIELDON_SETTINGS_KEY"))) // 32 bytes
if err != nil {
	log.Fatal(err)
}
update := actions.NewUpdateSettings(store, schema, actions.UpdateSettingsConfig{Static: static, Secrets: box})
current, err := update.Update(ctx, map[string]any{"filters.frequency.per_minute": 30}, nil)
if err != nil {
	log.Fatal(err) // an *settings.InvalidSettingError names the setting
}
perMinute, err := current.NullableInt("filters.frequency.per_minute", nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(*perMinute)
```

- Если схема отвергает значение, возвращается `*settings.InvalidSettingError`: её поле `Key` указывает на настройку, а сама ошибка оборачивает `settings.ErrInvalidSetting`.
- Учётные данные (секреты пограничных провайдеров) хранятся только в виде зашифрованных учётных данных, запечатанных с помощью `settings.SecretBox`. `settings.NewAESGCMBox` шифрует их алгоритмом AES-256-GCM с 32-байтным ключом, который вы храните вне базы данных; `Settings.Secret` расшифровывает значение. Значение, зашифрованное другим ключом, читается как ошибка `settings.ErrUnreadableSecret`, а не как мусор.
- Сервисы на PHP и на Go, использующие общую таблицу настроек, не могут расшифровать учётные данные друг друга: PHP шифрует их шифровальщиком Laravel, а `AESGCMBox` — в формате `aesgcm1:` + AES-256-GCM. Дайте обоим сервисам `SecretBox`, который сможет открыть каждый из них (например, обращающийся к одному и тому же KMS), или храните учётные данные в статической конфигурации. Обычные настройки используются совместно без изменений.
- `UpdateSettingsConfig.Check` выполняет вашу собственную проверку настроек перед их сохранением и может их отклонить.
- Когда настройки меняются, пересоздавайте этапы на основе итоговых настроек: сам файрвол настроек не хранит.

## Действия {#actions}

Каждое действие получает свои хранилища в конструкторе, отправляет своё событие (nil вместо диспетчера, если события не нужны) и проверяет входные данные (ошибки оборачивают `actions.ErrInvalidArgument`):

| Действие | Что делает | Событие |
|---|---|---|
| `NewBanIP(...).Ban(ctx, ip)`, `.BanFor(ctx, ip, seconds)` | Блокирует адрес навсегда или на время. | `IPBanned` |
| `NewUnbanIP(...).Unban(ctx, ip)` | Снимает блокировку. | `IPUnbanned` |
| `NewAllowIP(...).Allow(ctx, ip)`, `.AllowFor(...)` | Пропускает адрес мимо всех этапов. | `IPAllowed` |
| `NewRevokeAllow(...).Revoke(ctx, ip)` | Отзывает разрешение. | `AllowRevoked` |
| `NewResetCounters(...).Reset(ctx, ip)` | Обнуляет счётчики клиента. | `CountersReset` |
| `NewResolveChallenge(...).Resolve(...)` | Проверяет ответ на CAPTCHA и снимает временную блокировку. | `CaptchaPassed` |
| `NewPruneExpired(...).Prune(ctx, &days)` | Удаляет истёкшие правила и старые журналы. | `ExpiredPruned` |
| `NewUpdateSettings(...).Update(ctx, values, forget)` | Проверяет и сохраняет настройки. | `SettingsUpdated` |
| `NewArrangePipeline(...).Arrange(...)` | Сохраняет порядок этапов и их включение после проверки порядка. | `SettingsUpdated` |
| `NewKeepOffEdge(...).Keep(ctx, ranges)` | Исключает диапазоны из пограничных списков блокировки. | `SettingsUpdated` |
| `NewSyncEdge(...).Sync(ctx, dryRun)` | Выполняет синхронизацию с пограничным файрволом и записывает её результат. | `EdgeSynced` |

Ручная блокировка никогда не снимается прохождением CAPTCHA и, независимо от наличия срока действия, отправляется на [пограничные файрволы](edge-firewalls.md).

## Страницы и переводы {#pages-and-translations}

[Middleware](middleware.md#the-pages) выводит страницу блокировки (403 или 503 для очереди) и страницу проверки с помощью `middleware.DefaultRender` — это простые страницы на английском языке. Чтобы привести их к оформлению и языкам вашего сайта:

- `Options.Render` принимает функцию `middleware.RenderFunc`, которая формирует страницы по вашим шаблонам на основе `middleware.Page`.
- `Options.FormOptions` возвращает для каждого запроса язык CAPTCHA (`Locale`, например `zh_TW`), CSP nonce страницы и тексты CAPTCHA по ключам (`image.label`, `pow.working`, `slider.hint`, ...); если ключа нет, используется английский текст драйвера. Те же язык и nonce передаются и странице.
- [Уведомления](alerts.md#wording) берут формулировки из `alerts.ComposerConfig.Messages` или `MessagesFunc`.

## См. также {#see-also}

- [Как это работает](how-it-works.md): что решает каждый этап.
- [Компоненты правил](rule-components.md): порядок этапов во время работы.
- [Расширение](extending.md#your-own-settings): собственные настройки.
