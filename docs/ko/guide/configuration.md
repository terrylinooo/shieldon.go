# 구성 {#configuration}

[전체 문서](README.md)

Shieldon for Go에는 구성 파일이 없습니다. 각 단계, 저장소, 옵션은 생성자 인수나 구성 구조체로 지정하므로 컴파일러가 검사합니다. 이 페이지에서는 먼저 각 단계의 옵션과 기본값을 정리합니다. 이어서 사이트가 실행되는 동안 직접 만든 관리 페이지에서 바꿀 수 있는 런타임 설정, 주소를 차단하고 허용하는 액션, 방문자에게 보이는 페이지와 그 번역을 다룹니다.

## 단계 {#the-stages}

모든 단계는 생성자에서 옵션을 받습니다. `Default...Config()` 함수가 PHP 프로젝트의 기본값을 반환하므로, 필요한 필드만 바꾸면 됩니다. 생성하지 않은 단계는 비용이 들지 않습니다.

| 단계 | 생성자 | 옵션과 기본값 |
|---|---|---|
| IP 규칙 | `checks.NewIPRule(allow, deny, denyAll)` | IPv4 및 IPv6 주소와 CIDR 대역. 허용 목록이 우선하며, `denyAll`은 허용되지 않은 모든 대상을 거부합니다. |
| 규칙 목록 | `checks.NewRuleListRule(ruleStore, clk, escalation)` | `escalation`이 nil이면 차단 격상을 하지 않습니다. `rules.DefaultEscalation()`에 대한 포인터를 넘기면, 각각 직전 요청 후 5초 이내에 들어온 요청이 10회에 이르렀을 때 영구 차단합니다. 1,800초 동안 요청이 없으면 카운트가 처음부터 다시 시작됩니다. |
| 신뢰할 수 있는 크롤러 | `checks.NewTrustedBotRule(resolver, counters, clk, cfg)` | `checks.DefaultTrustedBotConfig()`: Google, Bing, Yahoo, Yandex, Facebook, Twitter를 대상으로 하며, 이를 사칭하는 클라이언트는 거부합니다. 조회는 분당 클라이언트별 10회, 전체 100회로 제한됩니다. 검증된 클라이언트는 1시간, 사칭 클라이언트는 5분 동안 기억합니다. |
| 허니팟 | `checks.NewHoneypotRule(traps, cfg)` | `checks.DefaultHoneypotConfig()`: 하루 동안 차단하며, 크로스 사이트 요청은 차단하지 않습니다. [허니팟](honeypot.md)을 참고하세요. |
| 스캐너 프로브 | `checks.NewProbeRule(catalogue, cfg)` | `checks.DefaultProbeConfig()`: 10분 안에 세 번째 프로브가 들어오면 하루 동안 차단하며, 크로스 사이트 요청은 차단하지 않습니다. [스캐너 프로브](scanner-probes.md)를 참고하세요. |
| 사용자 에이전트 | `checks.NewUserAgentRule(deny, denyEmpty)` | 거부할 사용자 에이전트 문자열 조각과 빈 사용자 에이전트의 거부 여부. |
| 헤더 | `checks.NewHeaderRule(deny, require)` | 거부할 `[]checks.HeaderFragments`와 요청에 반드시 포함되어야 하는 헤더 이름. |
| 역방향 DNS | `checks.NewRDNSRule(resolver, deny, requireHostname, requireForwardMatch)` | 거부할 도메인과, 클라이언트에 정방향 조회 결과가 다시 해당 주소로 일치하는 호스트명이 있어야 하는지 여부. PHP 기본값에서는 꺼져 있습니다. |
| 빈도 | `filters.NewFrequencyFilter(counters, clk, cfg)` | `filters.DefaultFrequencyConfig()`는 모든 제한을 끕니다. `PerSecond`, `PerMinute`, `PerHour`, `PerDay`(`*int`)를 설정하세요. PHP의 기본값은 5, 60, 1,000, 5,000입니다. |
| 쿠키 | `filters.NewCookieFilter(counters, clk, cfg)` | `filters.DefaultCookieConfig()`: 쿠키는 `ssjd=1`이며, 이 쿠키 없이 보낸 요청을 시간당 5회까지 허용합니다. [JavaScript 쿠키](javascript-cookie.md)를 참고하세요. |
| Referer | `filters.NewRefererFilter(counters, clk, cfg)` | `filters.DefaultRefererConfig()`: `Referer` 없이 보낸 요청을 시간당 10회까지 허용합니다. |
| 클라이언트당 세션 | `filters.NewMultiSessionFilter(counters, cfg)` | `filters.DefaultMultiSessionConfig()`: 클라이언트당 시간당 세션 5개. |
| 동시 접속 방문자 | `filters.NewSessionLimitFilter(counters, cfg)` | `filters.DefaultSessionLimitConfig()`: 방문자 1,000명. 각 방문자는 마지막 요청 후 300초 동안 접속 중으로 간주됩니다. |

모든 필터, 신뢰할 수 있는 크롤러, 그리고 여러 요청이 쌓인 뒤에 내려지는 차단은 IPv6 클라이언트를 네트워크 단위로 계산합니다. 네트워크 크기는 각 필터와 신뢰할 수 있는 크롤러의 구성에 있는 `IPv6Prefix`로, 요청이 쌓인 뒤에 내려지는 차단은 `rules.NewRequestedBans`의 마지막 인수로 지정하며, 기본값은 `/64`입니다.

판정에 뒤따르는 차단은 방화벽에 옵션으로 지정합니다.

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

`WithEvents`는 디스패처를 추가하고([작동 방식](how-it-works.md#events)), `WithClock`은 테스트용 시계(`clock.NewFrozenAt`)를 추가합니다.

## 런타임 설정 {#run-time-settings}

PHP 프로젝트의 관리 패널에서는 사이트가 실행되는 동안 차단, 허용, 제한, 단계 순서 등 방화벽 동작을 바꿀 수 있습니다. 패널 자체는 Laravel 기능이지만 패널이 호출하는 것은 Core이며, 이 모듈은 그 전부를 포팅합니다. `settings` 패키지는 Settings 페이지에서 편집하는 값을 담고, `actions` 패키지는 패널의 버튼이 하는 일을 수행합니다. 이를 바탕으로 직접 관리 페이지, CLI 또는 API를 만드세요.

`settings.DefaultSchema()`는 PHP 패널에서 편집하는 모든 설정(`filters.frequency.per_minute`, `bans.temporary_seconds`, `rules.ip.allow`, `captcha.driver`, 엣지 프로바이더의 필드 등)을 나열하며, 각 설정에는 타입과 허용 범위가 정해져 있습니다. 직접 만든 설정은 `With`로 추가합니다. `settings.Resolve`는 저장된 값을 정적 구성 위에 덧씌우며, 그 결과는 타입별 게터로 읽습니다.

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

- 스키마가 거부하는 값을 넣으면 `*settings.InvalidSettingError`가 반환됩니다. 이 오류의 `Key`에는 해당 설정의 이름이 담기며, `settings.ErrInvalidSetting`을 래핑합니다.
- 자격 증명(엣지 프로바이더의 시크릿)은 반드시 `settings.SecretBox`로 봉인된 상태로 저장됩니다. `settings.NewAESGCMBox`는 데이터베이스 밖에 보관하는 32바이트 키를 사용해 AES-256-GCM으로 봉인하며, 봉인된 값은 `Settings.Secret`으로 엽니다. 다른 키로 봉인된 값은 깨진 값으로 읽히는 일 없이 항상 `settings.ErrUnreadableSecret`을 반환합니다.
- 설정 테이블을 공유하는 PHP 서비스와 Go 서비스는 서로의 자격 증명을 열 수 없습니다. PHP는 Laravel의 암호화기로 봉인하고, `AESGCMBox`는 `aesgcm1:` + AES-256-GCM으로 봉인하기 때문입니다. 양쪽 모두 열 수 있는 `SecretBox`(예: 같은 KMS를 호출하는 구현)를 각 서비스에 지정하거나, 자격 증명을 정적 구성에 두세요. 자격 증명이 아닌 일반 설정은 그대로 공유됩니다.
- `UpdateSettingsConfig.Check`는 저장하려는 설정에 직접 작성한 검사를 실행하며, 검사 결과에 따라 저장을 거부할 수 있습니다.
- 설정이 바뀌면 확정된 설정으로 단계를 다시 생성하세요. 방화벽 자체는 설정을 보관하지 않습니다.

## 액션 {#actions}

각 액션은 생성자에서 저장소를 받고, 해당 이벤트를 디스패치하며(디스패처가 nil이면 디스패치하지 않음), 입력을 검증합니다(오류는 `actions.ErrInvalidArgument`를 래핑합니다).

| 액션 | 하는 일 | 이벤트 |
|---|---|---|
| `NewBanIP(...).Ban(ctx, ip)`, `.BanFor(ctx, ip, seconds)` | 주소를 영구적으로 또는 일정 시간 동안 차단합니다. | `IPBanned` |
| `NewUnbanIP(...).Unban(ctx, ip)` | 차단을 해제합니다. | `IPUnbanned` |
| `NewAllowIP(...).Allow(ctx, ip)`, `.AllowFor(...)` | 주소를 허용하여 모든 단계를 건너뛰게 합니다. | `IPAllowed` |
| `NewRevokeAllow(...).Revoke(ctx, ip)` | 허용을 철회합니다. | `AllowRevoked` |
| `NewResetCounters(...).Reset(ctx, ip)` | 클라이언트의 카운트를 초기화합니다. | `CountersReset` |
| `NewResolveChallenge(...).Resolve(...)` | CAPTCHA 답을 확인하고 임시 차단을 해제합니다. | `CaptchaPassed` |
| `NewPruneExpired(...).Prune(ctx, &days)` | 만료된 규칙과 오래된 로그를 정리합니다. | `ExpiredPruned` |
| `NewUpdateSettings(...).Update(ctx, values, forget)` | 설정을 검증하고 저장합니다. | `SettingsUpdated` |
| `NewArrangePipeline(...).Arrange(...)` | 순서 검사를 거친 뒤 단계 순서와 각 단계의 켜짐/꺼짐 상태를 저장합니다. | `SettingsUpdated` |
| `NewKeepOffEdge(...).Keep(ctx, ranges)` | 지정한 대역을 엣지 목록에서 제외합니다. | `SettingsUpdated` |
| `NewSyncEdge(...).Sync(ctx, dryRun)` | 엣지 동기화를 실행하고 그 결과를 기록합니다. | `EdgeSynced` |

수동 차단은 CAPTCHA로 해제되지 않으며, 만료 기한이 있든 없든 [엣지 방화벽](edge-firewalls.md)으로 푸시됩니다.

## 페이지와 번역 {#pages-and-translations}

[미들웨어](middleware.md#the-pages)는 `middleware.DefaultRender`로 차단 페이지(403, 대기열의 경우 503)와 챌린지 페이지를 출력하며, 이 페이지들은 꾸밈없는 영어 페이지입니다. 사이트의 디자인과 언어에 맞추려면 다음을 사용하세요.

- `Options.Render`에는 `middleware.Page`를 받아 직접 만든 템플릿으로 페이지를 출력하는 `middleware.RenderFunc`를 지정합니다.
- `Options.FormOptions`는 요청마다 CAPTCHA의 언어(`zh_TW` 같은 `Locale`), 페이지의 CSP nonce, 키별 CAPTCHA 문구(`image.label`, `pow.working`, `slider.hint` 등)를 반환합니다. 없는 키는 드라이버의 영어 문구로 대체됩니다. 같은 언어와 nonce가 페이지에도 전달됩니다.
- [알림](alerts.md#wording)은 `alerts.ComposerConfig.Messages` 또는 `MessagesFunc`에서 문구를 가져옵니다.

## 참고 {#see-also}

- [작동 방식](how-it-works.md): 각 단계가 무엇을 기준으로 결정하는지.
- [규칙 컴포넌트](rule-components.md): 런타임의 단계 순서.
- [확장하기](extending.md#your-own-settings): 직접 만든 설정.
