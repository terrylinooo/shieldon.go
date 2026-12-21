# Пограничные файрволы {#edge-firewalls}

[Вся документация](README.md)

Shieldon решает, кого заблокировать, а пограничный файрвол (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) может отбрасывать этих клиентов ещё до того, как они доберутся до вашего сервера. Пакет `edge` отправляет туда постоянные блокировки. Облачные SDK не нужны: драйверы обращаются к REST API провайдеров через любой `*http.Client` и сами подписывают свои запросы (AWS SigV4, JWT сервисного аккаунта Google, клиентские учётные данные Azure).

- [Что отправляется](#what-is-pushed)
- [Запуск синхронизации](#running-the-sync)
- [Провайдеры](#providers)
- [Реальный IP-адрес клиента за пограничным файрволом](#the-real-client-ip-behind-an-edge)

## Что отправляется {#what-is-pushed}

- **Постоянные и ручные блокировки**: все ручные блокировки (со сроком действия или без него), временные блокировки, ставшие постоянными в результате эскалации, и бессрочные блокировки, запрошенные этапом. Блокировка со сроком действия, запрошенная этапом, не отправляется.
- **Временные блокировки остаются в приложении**. Файрвол выдаёт таким посетителям проверку, и прохождение CAPTCHA снимает блокировку, а клиент, отброшенный на пограничном уровне, сделать этого никогда бы не смог.
- **Сначала ручные блокировки, затем самые свежие, в пределах лимита** (`maxEntries` в `NewDesiredBlocklist`), поэтому автоматические блокировки никогда не вытесняют ручные. Не превышайте этим лимитом ограничение провайдера.

Запись никогда не отправляется, если хотя бы один её адрес пересекается с диапазоном специального назначения (частные, loopback, link-local, CGNAT, документационные, multicast, зарезервированные), со списком `neverBlock`, переданным в `edge.NewSafety` (ваши серверы, балансировщики нагрузки, офис), со списком разрешённых IP (`allowed`) или с краулером, подтверждённым этапом доверенных краулеров (передайте `trustedBotRule.IsVerified` третьим аргументом `NewSafety`).

## Запуск синхронизации {#running-the-sync}

При каждом запуске синхронизация считывает список провайдера, сравнивает его с блокировками, которые должны в нём быть, и применяет разницу. Поэтому снятые и истёкшие блокировки исчезают из списка, а последствия неудачного запуска, сбоя или ручной правки исправляет следующий запуск. Shieldon удаляет всё, что внёс в список не он сам, поэтому **выделите Shieldon отдельный список**, который блокируется одним правилом WAF. Запускайте синхронизацию из cron, например каждые пять минут, но никогда не в ходе обработки запроса:

```go
ctx := context.Background()
var ruleStore rules.RuleRepository // your rule store

safety, err := edge.NewSafety([]string{"198.51.100.10", "2001:db8::10"}, []string{"127.0.0.1"}, nil)
if err != nil {
	log.Fatal(err)
}
desired, err := edge.NewDesiredBlocklist(ruleStore, safety, 5000)
if err != nil {
	log.Fatal(err)
}
providers := edge.FromSettings(edge.NewHTTPSender(nil), map[string]any{
	"cloudflare_api_token":  os.Getenv("SHIELDON_CLOUDFLARE_API_TOKEN"),
	"cloudflare_account_id": os.Getenv("SHIELDON_CLOUDFLARE_ACCOUNT_ID"),
	"cloudflare_list_id":    os.Getenv("SHIELDON_CLOUDFLARE_LIST_ID"),
}, nil, nil)
sync, err := edge.NewSync(desired, providers)
if err != nil {
	log.Fatal(err)
}
dryRun := len(os.Args) > 1 && os.Args[1] == "--dry-run"
for _, result := range sync.Run(ctx, dryRun) {
	fmt.Println(result.Summary())
}
```

- `Run` никогда не завершается ошибкой целиком: `edge.SyncResult` каждого провайдера сообщает, что изменилось, а при сбое — почему, причём учётные данные в сообщении скрыты. В пробном режиме (`dryRun`) разница вычисляется, но ничего не меняется.
- Для каждого списка одновременно должна выполняться только одна синхронизация.
- `actions.SyncEdge` выполняет ту же синхронизацию, записывает каждый результат в хранилище состояния синхронизации (`sqlstore.NewEdgeStateRepository`) и отправляет событие `events.EdgeSynced`. `actions.KeepOffEdge` добавляет диапазоны в сохранённую настройку `edge.never_block`.

## Провайдеры {#providers}

`edge.FromSettings` создаёт драйверы из плоских настроек в том виде, в каком они приходят из окружения. Провайдер, у которого все настройки пусты, пропускается; провайдер с заданными, но некорректными настройками тоже пропускается, а ошибка попадает в отчёт. Приведённые ниже шаги настройки и ограничения взяты из документации самих провайдеров; ссылки на неё собраны в [руководстве по пограничным файрволам](https://terrylinooo.github.io/shieldon/ru/3.x/edge-firewalls.html#providers) проекта на PHP.

### Cloudflare {#cloudflare}

Один **список IP** на уровне аккаунта, который используется одним **пользовательским правилом WAF** в каждой зоне.

1. Создайте в аккаунте пользовательский список типа IP, например `shieldon_bans`. Больше ни для чего его не используйте.
2. Добавьте в зону пользовательское правило WAF с выражением `ip.src in $shieldon_bans` и действием Block.
3. Создайте для этого аккаунта API-токен с единственным разрешением **Account Filter Lists Edit**.
4. Задайте `cloudflare_api_token`, `cloudflare_account_id` и `cloudflare_list_id`.

Список IP принимает диапазоны IPv4 от /8 до /32 и IPv6 от /12 до /128. Общее число элементов во всех пользовательских списках: 10 000 на тарифах Free, Pro и Business, 500 000 на Enterprise.

### AWS WAF {#aws-waf}

Два **набора IP** (IP sets), один `IPV4` и один `IPV6`, на каждый из которых ссылается правило Block в web ACL.

1. Создайте наборы IP в регионе web ACL (для CloudFront — с областью `CLOUDFRONT` в `us-east-1`). Больше ни для чего их не используйте.
2. Добавьте в web ACL правило с условием «IP set» для каждого набора и действием Block.
3. Создайте для синхронизации IAM-идентичность, которой разрешены только `wafv2:GetIPSet` и `wafv2:UpdateIPSet` для ARN этих двух наборов.
4. Задайте `aws_access_key_id`, `aws_secret_access_key`, `aws_region`, `aws_ipv4_set_name` вместе с `aws_ipv4_set_id`, `aws_ipv6_set_name` вместе с `aws_ipv6_set_id`, а также `aws_scope` (`REGIONAL`, значение по умолчанию, или `CLOUDFRONT`). При временных учётных данных задайте также `aws_session_token`.

В наборе IP может быть до 10 000 адресов, поэтому лимит не должен превышать 10 000 для каждой версии протокола. Регионы Китая и изолированные регионы не поддерживаются.

### Google Cloud Armor {#google-cloud-armor}

**Группы адресов** (address groups) Network Security (одна для IPv4, одна для IPv6), на которые ссылается одно запрещающее правило глобальной политики безопасности бэкенда. Для них требуется Cloud Armor Enterprise.

1. Включите Network Security API.
2. Создайте группы командой `gcloud network-security address-groups create` (`--type IPv4` или `IPv6`, `--purpose CLOUD_ARMOR`, а также `--capacity`).
3. Добавьте запрещающее правило: `evaluateAddressGroup('shieldon-v4', origin.ip) || evaluateAddressGroup('shieldon-v6', origin.ip)`.
4. Создайте сервисный аккаунт и JSON-ключ с пользовательской ролью, в которую входят только `networksecurity.addressGroups.get`, `networksecurity.addressGroups.update` и `networksecurity.operations.get`.
5. Задайте `google_credentials` (JSON-ключ или путь к файлу с ним), `google_ipv4_group` и/или `google_ipv6_group`, а при необходимости также `google_project_id` и `google_location` (`global`).

### Azure WAF {#azure-waf}

Пользовательские правила с условием `IPMatch` в политике WAF для **Front Door** или **Application Gateway**. Драйвер управляет правилами с именами `ShieldonBans1`, `ShieldonBans2`, ... и приоритетами начиная с 90, а все остальные правила политики оставляет в том виде, в каком их прочитал.

1. Оставьте в политике свободными приоритеты от `azure_first_priority` до `azure_first_priority + azure_max_rules - 1`.
2. Зарегистрируйте приложение в Entra ID с секретом клиента и выдайте его субъекту-службе (service principal) разрешения `read` и `write` для соответствующего типа политики, причём только на эту политику.
3. Задайте `azure_tenant_id`, `azure_client_id`, `azure_client_secret`, `azure_subscription_id`, `azure_resource_group`, `azure_policy_name` и `azure_policy_type` (`front_door`, значение по умолчанию, или `application_gateway`).

Во Front Door драйвер сопоставляет `SocketAddr` — адрес, который клиент не может подделать. Определяйте клиента через `httpx.ForEdge(enums.TrustedEdgeAzure, ...)`, который считывает `X-Azure-SocketIP`: так правило и файрвол будут видеть один и тот же адрес. `IPMatch` в Application Gateway принимает только IPv4.

## Реальный IP-адрес клиента за пограничным файрволом {#the-real-client-ip-behind-an-edge}

За пограничным файрволом соединение приходит от него самого, и любая блокировка пришлась бы на его адрес. Создавайте посетителей с помощью `httpx.ForEdge` (см. [Middleware](middleware.md#behind-a-cdn-or-a-load-balancer)): заголовок пограничного файрвола считывается, только если соединение пришло из опубликованных им диапазонов или от перечисленных вами прокси, а `X-Forwarded-For` разбирается справа налево.

Диапазоны поставляются вместе с модулем и сопровождаются датой публикации. Чтобы использовать более свежие, загружайте их задачей по расписанию (Cloudflare и AWS публикуют свои диапазоны; `httpx.EdgeSource` возвращает URL, а `httpx.ParseEdgeRanges` разбирает ответ), записывайте с помощью `httpx.WriteEdgeRanges` в каталог, доступный для чтения всем серверам, и загружайте с помощью `httpx.LoadEdgeRanges`. У AWS Application Load Balancer опубликованных диапазонов нет: добавьте его подсети в список прокси.
