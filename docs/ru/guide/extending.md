# Расширение {#extending}

[Вся документация](README.md)

Shieldon спроектирован так, чтобы его можно было расширять в нескольких чётко определённых точках. На этой странице описано, как написать собственный этап и описать его для проверки порядка, как запросить блокировку из этапа, добавить драйвер CAPTCHA, добавить настройки, а также заменить хранилища и каналы уведомлений.

## Собственный этап {#your-own-stage}

Реализуйте `inspection.Stage` (единственный метод `Inspect`) и передайте его в `inspection.NewInspectionPipeline` вместе с остальными этапами. Если этап ведёт подсчёт по каждому посетителю, реализуйте также `inspection.Resettable`, чтобы после решения CAPTCHA подсчёт начинался заново. Назначайте его вердиктам причину `enums.ReasonCustomRule`, а в подробностях указывайте, какое правило сработало: в журналы попадёт и то и другое, а встроенные причины останутся за встроенными этапами.

```go
// BlockWpLoginProbes denies requests for WordPress's login page on a site
// that runs no WordPress.
type BlockWpLoginProbes struct{}

func (BlockWpLoginProbes) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	if strings.HasPrefix(visitor.NormalizedPath(), "/wp-login.php") {
		return inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, nil), nil
	}
	return nil, nil
}
```

Возвращайте `nil, nil`, чтобы решение принял следующий этап, а ошибку только при сбое (хранилища, поиска, завершённого контекста): ошибка останавливает конвейер, и middleware отвечает 503. Если ни один этап не вынес решения, вердиктом конвейера становится `inspection.Undecided()`, действие которого означает разрешение: проверяйте вердикт с помощью `IsAllowed()` или его `Action()` и никогда не сравнивайте его с собственным вердиктом. Получайте путь через `NormalizedPath()` (декодированный, с разрешёнными `//`, `.` и `..`), чтобы запрос вида `/x/../wp-login.php` не проскользнул мимо проверки.

Простой этап отображается в [компоновке](rule-components.md) под именем своего типа (`inspection.TypeName`); там его можно перемещать и выключать, а проверка порядка его никогда не оценивает.

### Описание этапа {#describing-your-stage}

Чтобы задать этапу идентификатор, название, описание, параметры и указать, какие решения он принимает, реализуйте вместо этого `inspection.DescribedStage`: `Describe` не должен обращаться к своему получателю (receiver), чтобы выключенный этап можно было описать, не создавая его. Идентификатор — это то, на что ссылается сохранённый порядок (строчная латинская буква, затем строчные буквы, цифры, `_`, `.` и `-`, не более 64 символов), поэтому после выпуска не меняйте его; [проверка порядка](rule-components.md#the-order-check) оценивает этап по его виду, вердиктам и стоимости.

```go
// BlockCountries denies the countries Cloudflare names in CF-IPCountry.
// Trust that header only behind Cloudflare (httpx.ForEdge).
type BlockCountries struct {
	Blocked []string // ISO codes, such as "XX"
}

func (*BlockCountries) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:           "app.countries",
		Name:         "Countries",
		Description:  "Denies requests from the blocked countries, by Cloudflare's CF-IPCountry header.",
		Kind:         enums.StageKindRule,
		Verdicts:     []enums.Action{enums.ActionDeny},
		Cost:         enums.StageCostMemory,
		Settings:     []string{"app.countries."},
		Translations: map[string]inspection.Translation{"zh_TW": {Name: "國家"}},
	}
}

func (s *BlockCountries) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	country, _ := visitor.Header("CF-IPCountry")
	if slices.Contains(s.Blocked, strings.ToUpper(country)) {
		return inspection.Deny(enums.ReasonCustomRule, "country "+country, nil, nil), nil
	}
	return nil, nil
}
```

На обещания описания полагаются: `Verdicts` перечисляет все действия, которые может вернуть `Inspect`, а `enums.StageCostMemory` гарантирует, что `Inspect` только читает запрос и не имеет побочных эффектов (никаких хранилищ, счётчиков и сетевых обращений), поскольку [пробный режим (dry run)](rule-components.md#try-a-request) запускает его на вымышленном запросе. `Settings` перечисляет префиксы ключей настроек, служащих его параметрами (добавьте их в [свою схему](#your-own-settings)). `inspection.NewStageDescription` проверяет описание и возвращает ошибку, к которой привело бы некорректное описание.

### Запрос блокировки {#asking-for-a-ban}

Этап может попросить файрвол заблокировать посетителя, как это делают ханипот (honeypot) и ловушка для сканеров: верните отказ с `inspection.BanRequest` и опишите этап с `Bans: true`, чтобы проверка порядка предупреждала, если он стоит выше этапа, пропускающего посетителей.

```go
ban, err := inspection.BanFor(3600)
if err != nil {
	log.Fatal(err)
}
ban, err = ban.WaitingFor(3, 600) // the third such request within 600 seconds
if err != nil {
	log.Fatal(err)
}
verdict := inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, &ban)
```

`inspection.BanForGood()` блокирует навсегда. Файрвол сохраняет блокировку через `rules.RequestedBans`, переданный с помощью `shieldon.WithRequestedBans`; при наличии хранилища счётчиков он подсчитывает запросы, которые должны поступить, прежде чем блокировка вступит в силу. Внутренний адрес никогда не блокируется. О блокировке отправляется [уведомление](alerts.md) `stage_ban`; постоянная блокировка передаётся на [пограничные файрволы](edge-firewalls.md).

## Собственная CAPTCHA {#your-own-captcha}

Реализуйте `captcha.Captcha`: `Form(ctx, visitor, options)` возвращает поля и скрипты, которые размещаются внутри формы проверки, причём каждое значение экранировано, а `Verify(ctx, visitor, input)` сообщает, решают ли отправленные поля задачу; любая ошибка означает неудачу и никогда не засчитывается как прохождение. Не храните состояние между этими двумя вызовами, поскольку форма и ответ могут попасть на разные серверы. Передайте драйвер в middleware как `Options.Captcha`.

Драйвер, форме которого нужны стили, реализует также `captcha.HasStyles`; middleware вставляет их в `<head>` страницы вместе с nonce CSP (см. [Middleware](middleware.md#the-pages)). Для текстов драйвера используйте `options.TextOr(key, def)` с ключами под собственным префиксом, чтобы страница могла их перевести.

## Собственные настройки {#your-own-settings}

Добавьте собственные настройки в схему, чтобы их можно было изменять во время выполнения и они проверялись так же, как настройки Shieldon:

```go
blocked, err := settings.NewSetting("app.countries.blocked", enums.SettingTypeStrings, settings.Bounds{})
if err != nil {
	log.Fatal(err)
}
schema := settings.DefaultSchema().With(blocked)
```

`settings.Bounds` принимает минимум и максимум для целого числа, шаблон для строк или список допустимых вариантов.

## Другие хранилища и каналы {#other-stores-and-channels}

- Каждое хранилище представляет собой интерфейс: `rules.RuleRepository`, `contracts.CounterStore`, `logs.Repository`, `contracts.SettingsRepository`, `edge.StateRepository` и `components.Repository`. Реализуйте нужный, чтобы хранить это состояние в другом месте; поставляемые реализации перечислены на странице [Хранилище](storage.md). `cachestore.NewCounterStore` принимает любой `contracts.Cache` (`Get`, `Set` с TTL, `Delete`), и обычно это проще, чем писать собственное хранилище счётчиков.
- Для другого канала уведомлений реализуйте `alerts.Sender` и передайте его в `alerts.NewChannels` как `alerts.Channel{Name: "...", Sender: ...}`; чтобы отправлять сообщения через другой HTTP-клиент, реализуйте `alerts.WebhookPoster`. См. [Уведомления](alerts.md#channels).
- События (пакет `events`) передаются любому `contracts.EventDispatcher`; поставляемая реализация — `dispatch.New`. См. [Как это работает](how-it-works.md#events).

## См. также {#see-also}

- [Как это работает](how-it-works.md): конвейер, в который встраивается ваш этап.
- [Компоненты правил](rule-components.md): проверка порядка и пробный режим.
- [Без middleware](without-middleware.md): самостоятельная обработка вердикта.
