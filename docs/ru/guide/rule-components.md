# Компоненты правил {#rule-components}

[Вся документация](README.md)

В панели администратора проекта на PHP есть страница **Компоненты правил**: на ней задаётся порядок этапов проверки, этапы включаются и выключаются, каждый порядок оценивается перед сохранением, создаются компоненты без кода и проверяется пробный запрос. Сама панель не портирована, но всё, с чем она работает, перенесено. Раскладка, проверка порядка и пробный режим (dry run) находятся в пакете `pipeline`, а компоненты в пакете `components`. На этой странице показано, как использовать их из собственной страницы администрирования, CLI или проверки при развёртывании. Описание самих этапов см. в разделе [Как это работает](how-it-works.md).

## Откуда берётся порядок {#where-the-order-comes-from}

Этапы создаёт ваш код, по умолчанию в нужном вам порядке. Поверх этого `pipeline.Layout` накладывает то, что сохранено во время выполнения. Для этого служат три настройки, которые хранят только отличия от вашего кода:

- `pipeline.order` (`pipeline.SettingOrder`): порядок; сохраняется, только когда он отличается от порядка по умолчанию.
- `pipeline.enabled` и `pipeline.disabled` (`SettingEnabled`, `SettingDisabled`): этапы, включённые или выключенные вопреки их состоянию по умолчанию. Этап, который ни разу не переключали, по-прежнему следует вашему коду.

```go
// The stages your code builds, in the order you want by default.
configured := []inspection.Stage{ipRule, ruleList, userAgents, frequency}

entryOf := func(s inspection.Stage, enabled bool) pipeline.Entry {
	name := inspection.TypeName(s)
	source := enums.StageSourceApp
	if pipeline.IsBuiltin(name) {
		source = enums.StageSourceBuiltin
	}
	return pipeline.Entry{Stage: inspection.Describe(s), Source: source, Enabled: enabled, TypeName: name}
}
var entries, builtins []pipeline.Entry
for _, s := range configured {
	entries = append(entries, entryOf(s, true))
}
for _, s := range pipeline.BuiltinStages() {
	builtins = append(builtins, entryOf(s, false))
}
// What your admin page stored over it (pipeline.SettingOrder,
// SettingEnabled and SettingDisabled); the zero Stored is nothing.
layout, err := pipeline.Arrange(entries, builtins, nil, pipeline.Stored{})
if err != nil {
	log.Fatal(err)
}
fmt.Println(layout.IDs())
```

Будут выведены все этапы. Этапы, которые ваш код не задаёт, выводятся выключенными, каждый после встроенного этапа, идущего перед ним в порядке по умолчанию:

```text
[ip rule_list trusted_bots honeypot probes user_agent header rdns frequency cookie referer multi_session session_limit]
```

- Если ничего не сохранено, настроенные этапы выполняются в своём порядке.
- Сохранённый порядок соблюдается. Этап, добавленный позже, ставится после этапа, предшествующего ему в порядке по умолчанию. Исчезнувший этап пропускается и попадает в список `layout.Unknown()`.
- Этап из `pipeline.disabled` выключен, а этап из `pipeline.enabled` включён. Любой другой этап включён, если его настраивает ваш код.

Считайте сохранённые значения геттером `Strings` ваших настроек в `pipeline.Stored` и постройте конвейер из включённых этапов:

```go
// Build the pipeline from the stages switched on, in their order.
byID := map[string]inspection.Stage{}
for _, s := range configured {
	byID[inspection.Describe(s).ID] = s
}
var stages []inspection.Stage
for _, entry := range layout.Enabled() {
	if stage, ok := byID[entry.ID()]; ok {
		stages = append(stages, stage)
	}
}
p := inspection.NewInspectionPipeline(stages...)
```

Включённый этап, который ваш код не создал (встроенный этап, не попавший в `configured`), тоже нужно создать в этом месте; какой именно, указывает `entry.TypeName`. `layout.Reset()` возвращает раскладку, которую задаёт сам ваш код, а `layout.ToSettings()` возвращает настройки, в которых сохраняется раскладка.

## Проверка порядка {#the-order-check}

`pipeline.Judge(layout, temporaryBans)` оценивает порядок перед сохранением. Порядок с ошибкой следует отклонить, а предупреждение показывается, но сохранению не мешает. Оцениваются только этапы, которые сообщают о себе ([`inspection.DescribedStage`](extending.md#describing-your-stage)).

```go
// Move the frequency filter above the IP rule: refused.
order := []string{"frequency", "ip", "rule_list", "user_agent"}
for _, id := range layout.IDs() {
	if !layout.IsEnabled(id) {
		order = append(order, id)
	}
}
next, err := layout.Rearranged(order, []string{"trusted_bots", "honeypot", "probes", "header", "rdns", "cookie", "referer", "multi_session", "session_limit"})
if err != nil {
	log.Fatal(err)
}
for _, finding := range pipeline.Judge(next, true) {
	fmt.Println(finding.Severity(), finding.Problem, finding.Stage, finding.Other)
}
```

```text
error allow_after_filter ip frequency
error allow_after_filter rule_list frequency
warning deny_after_filter user_agent frequency
```

Некоторые правила применяются к любому этапу, исходя из того, что он сообщает о себе:

| Результат | Тип | Почему |
|---|---|---|
| `allow_after_filter`, `custom_allow_after_filter`: этап, способный разрешать, выполняется после фильтра | ошибка для собственных этапов Shieldon, предупреждение для компонента или вашего этапа | Посетитель, которого он пропускает, сначала учитывается и может получить проверку. |
| `deny_after_filter`: этап, который выносит отказ или отправляет на проверку (не фильтр и не способный разрешать), выполняется после фильтра | предупреждение | Запрос сначала учитывается, и фильтр может вместо этого отправить его на проверку или заблокировать. |
| `costly_before_cheap`: этап с DNS-запросом, не способный разрешать, выполняется перед более дешёвым этапом, который выносит отказ | предупреждение | Запрос, который отклонил бы дешёвый этап, обходится в DNS-запрос. |
| `nothing_enabled`: все этапы выключены | предупреждение | Пропускается каждый запрос. |

Другие правила обращаются к собственным этапам Shieldon по их id и защищают то, чего администратор от этих этапов ожидает:

| Результат | Тип | Почему |
|---|---|---|
| `manual_rules_shadowed`: сохранённые правила (`rule_list`) выполняются после блокирующего этапа (не фильтра), отличного от правила IP | ошибка | Разрешённый адрес всё равно может быть заблокирован. |
| `bans_skipped`, `custom_bans_skipped`: этап, способный разрешать, кроме правила IP, выполняется перед сохранёнными правилами | ошибка для доверенных краулеров, предупреждение для компонента или вашего этапа | Тот, кого он пропускает, обходит ручные и временные блокировки. |
| `allow_list_shadowed`: правило IP (`ip`) выполняется после блокирующего этапа, кроме сохранённых правил | ошибка | Его список разрешённых больше не имеет приоритета. |
| `bans_over_allow_list`: сохранённые правила выполняются перед правилом IP | предупреждение | Блокировка имеет приоритет над списком разрешённых IP. |
| `custom_allow_before_ip`: компонент или ваш этап, способный разрешать, выполняется перед правилом IP | предупреждение | Тот, кого он пропускает, обходит список запрещённых IP. |
| `crawlers_blocked`: блокирующий этап (не фильтр), кроме правила IP, сохранённых правил и этапа, запрашивающего блокировки, выполняется перед доверенными краулерами | предупреждение | Настоящая поисковая система, на которую он срабатывает, блокируется ещё до подтверждения. |
| `ban_before_allow`: этап, запрашивающий блокировки (ханипот, запросы сканеров), выполняется перед этапом, способным разрешать, кроме правила IP и сохранённых правил | предупреждение | Тот, кого пропустил бы второй этап, например доверенный краулер, вместо этого блокируется. |
| `session_limit_unguarded`: лимит посетителей онлайн работает без фильтра частоты перед ним | предупреждение | Бот, отбрасывающий cookie, занимает новое место при каждом запросе. |
| `stored_rules_off`: сохранённые правила выключены, а временные блокировки включены | предупреждение | Блокировки сохраняются, но ничто на них не реагирует. |

Предупреждения, ослабляющие файрвол (`custom_bans_skipped`, `custom_allow_before_ip`, `stored_rules_off`, `nothing_enabled`), возвращают `NeedsConfirmation()` в своём `enums.OrderProblem`. Панель на PHP перед сохранением такого порядка повторно запрашивает пароль, и ваша страница администрирования тоже должна запрашивать подтверждение.

Поэтому держите [ханипот](honeypot.md) и [запросы сканеров](scanner-probes.md#hits-that-do-not-ban) после правила IP, сохранённых правил и доверенных краулеров, как это сделано по умолчанию.

## Сохранение порядка {#saving-an-order}

`actions.NewArrangePipeline(update).Arrange(ctx, layout, order, disabled, temporaryBans)` оценивает новый порядок, сохраняет его через `actions.UpdateSettings` ([Конфигурация](configuration.md#run-time-settings)) и возвращает действующую теперь раскладку вместе с предупреждениями. Для порядка с ошибкой возвращается `*pipeline.RefusedError` со списком всех результатов. Если в порядке не каждый этап назван ровно один раз, возвращается ошибка, оборачивающая `pipeline.ErrInvalidArgument`. Действие отправляет событие `events.SettingsUpdated`, поэтому ваш слушатель событий может перестроить конвейер.

Два человека, сохраняющие порядок одновременно, могут вместе сохранить то, чего не пропустила бы ни одна из проверок. Если сохранять одновременно могут несколько администраторов или серверов, вызывайте `Arrange` под собственным механизмом блокировки (lock), например в базе данных или в Redis.

## Компоненты без кода {#components-built-without-code}

Компонент — это этап, построенный из данных. Он состоит из имени, назначения, от одного до 20 условий, указания, должен ли запрос соответствовать всем условиям или любому из них, и действия с запросом (разрешение, отказ или проверка). Условие проверяет путь, метод, заголовок (отправлен, равен, содержит), User-Agent (содержит, равен) или адрес (входит в диапазон IPv4 или IPv6) и может быть инвертировано.

```go
condition, err := components.NewCondition(enums.ConditionFieldPath, enums.ConditionOperatorPrefix, "/admin", "", false)
if err != nil {
	log.Fatal(err)
}
office, err := components.NewCondition(enums.ConditionFieldIP, enums.ConditionOperatorInRange, "198.51.100.0/24", "", true)
if err != nil {
	log.Fatal(err)
}
component, err := components.NewComponent("Admin from the office only", "Denies /admin to everyone outside the office.",
	enums.ComponentMatchAll, enums.ComponentActionDeny, []*components.Condition{condition, office})
if err != nil {
	log.Fatal(err)
}
component, err = component.WithID(1) // the id your store gave it
if err != nil {
	log.Fatal(err)
}
adminOnly := components.NewStage(component) // stage id "component:1"
```

- `components.FromValues` считывает компонент из декодированного JSON в том виде, в каком его отправляет форма администрирования. При ошибке возвращается `*components.InvalidComponentError` с указанием ошибочного поля (`conditions.2.value`).
- Храните компоненты в собственном хранилище, реализующем `components.Repository`; модуль не поставляет для них таблицу. Передавайте их в `pipeline.Arrange` третьим аргументом как записи с `Source: enums.StageSourcePanel` и их `Component`. Тогда их можно упорядочивать и переключать, как любой этап. Новый компонент изначально выключен.
- Запрос, заблокированный компонентом, записывается в журнал с причиной `custom_rule`, а в подробностях указывается имя компонента.

### Как сопоставляется путь {#how-a-path-is-matched}

- Путь запроса читается двумя способами: в том виде, в каком его сопоставляет роутер (`Visitor.RouterPath`), и в разрешённом виде (`Visitor.NormalizedPath`), где свёрнуты `//`, `.` и `..`. Компонент, который выносит отказ или отправляет на проверку, срабатывает, если его условия выполняются хотя бы для одного из вариантов. Поэтому `/x/../admin` по-прежнему блокируется отказом для `/admin`. Компонент, который разрешает, срабатывает, только если условия выполняются для обоих вариантов. Поэтому `/x/../webhooks` не может воспользоваться разрешением, написанным для `/webhooks`. Инвертированное условие на путь подчиняется тому же правилу.
- Путь в условии записывается в разрешённом виде: `%`-экранирование, `//`, `.`, `..` и завершающий `/` отклоняются.
- «Равен» сравнивает путь целиком. «Начинается с» учитывает границы сегментов, поэтому `/webhooks` соответствует `/webhooks` и `/webhooks/github`, но не `/webhooksevil`. Символ `*` в шаблоне обозначает любую последовательность символов, включая `/`.
- Метод `GET` также соответствует `HEAD`.

Регулярные выражения не поддерживаются, поэтому медленное условие написать нельзя; шаблон содержит не более 8 символов `*`.

Компоненты не могут читать строку запроса (query string) или тело запроса (`Visitor` не хранит ни то, ни другое). Для всего, что нельзя выразить условием, напишите [собственный этап](extending.md#your-own-stage).

## Пробный запрос {#try-a-request}

`pipeline.NewTrial` прогоняет пробный запрос через раскладку и сообщает, какой этап вынес бы решение и почему:

```go
trial := pipeline.NewTrial(func(entry pipeline.Entry) (inspection.Stage, error) {
	if entry.Component != nil {
		return components.NewStage(entry.Component), nil
	}
	return byID[entry.ID()], nil
})
sample, err := inspection.NewVisitor(inspection.VisitorParams{IP: "192.0.2.10", Method: "GET", Path: "/", UserAgent: "curl/8.5"})
if err != nil {
	log.Fatal(err)
}
result, err := trial.Run(ctx, layout, sample)
if err != nil {
	log.Fatal(err)
}
fmt.Println(result.Stage, result.Verdict.Action(), result.Skipped)
```

Если правило User-Agent отклоняет `curl`, будет выведено `user_agent deny [rule_list]`. Выполняются только этапы, которые проверяются в памяти: правила IP, User-Agent и заголовков, ханипот, запросы сканеров и компоненты. Сохранённые правила, доверенные краулеры, правило обратного DNS и фильтры пропускаются, поэтому проба ничего не подсчитывает, не сохраняет и не запрашивает. `result.Skipped` перечисляет этапы, пропущенные до вынесения решения, поскольку на них настоящий запрос мог бы получить решение.

## См. также {#see-also}

- [Как это работает](how-it-works.md): этапы и их вердикты.
- [Расширение](extending.md): собственные этапы, которые проверка порядка оценивает, как только они начинают сообщать о себе.
