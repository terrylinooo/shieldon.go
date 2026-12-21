# 작동 방식 {#how-it-works}

[전체 문서](README.md)

이 페이지는 Shieldon이 요청을 어떻게 처리하는지 설명합니다. 사용하는 용어, 방어 계층, 모든 요청이 거치는 검사 파이프라인, 내릴 수 있는 판정, 판정을 내리는 규칙과 필터, 그리고 그에 따른 차단을 다룹니다.

## 용어 {#terms}

| 용어 | 의미 |
|---|---|
| 단계(Stage) | 검사 파이프라인의 한 단계로, 규칙 또는 필터입니다(`inspection.Stage`). |
| 규칙(Rule) | 요청의 형태(주소, 사용자 에이전트, 헤더, 경로)를 보고 결정하는 단계입니다. `inspection/checks` 패키지에 있습니다. |
| 필터(Filter) | 시간에 따른 클라이언트의 행동(카운트)을 보고 결정하는 단계입니다. `inspection/filters` 패키지에 있습니다. |
| 판정(Verdict) | 단계가 내리는 결정으로, 허용, 거부, 챌린지 또는 대기열 중 하나입니다(`inspection.Verdict`). |
| 차단됨(Blocked) | 허용 외의 판정을 받은 요청입니다. |
| 신뢰할 수 있는 크롤러(Trusted crawler) | DNS로 검증된 검색 엔진 크롤러(Google, Bing 등)입니다. |
| 임시 차단(Temporary ban) | 단계(보통 필터)가 방문자에게 챌린지를 표시할 때 시작되는 차단입니다. 일정 시간이 지나거나 방문자가 CAPTCHA를 풀면 해제됩니다. |
| 영구 차단(Permanent ban) | 자동으로 끝나지 않고 CAPTCHA로도 해제할 수 없는 차단입니다. 차단 격상으로 인한 차단, 만료 기한 없는 수동 차단, 만료 기한 없이 단계가 요청한 차단이 해당합니다. 이러한 차단과 만료 기한이 있는 수동 차단은 [엣지 방화벽](edge-firewalls.md)으로 푸시됩니다. |
| 수동 차단(Manual ban) | `actions.BanIP`로 만든 차단으로, 만료 기한이 있을 수도 있고 없을 수도 있습니다. CAPTCHA로 해제할 수 없습니다. |
| 단계 요청 차단(Stage-requested ban) | 허니팟처럼 단계가 거부할 때 요청하는 차단입니다. 기본적으로 하루 동안 유지되거나 만료 기한 없이 설정됩니다. |

## 계층 {#the-layers}

![Shieldon의 계층: 요청은 차단된 클라이언트를 드롭하는 엣지 차단 목록(Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF)을 거친 뒤, Go 앱의 방화벽 미들웨어와 검사 파이프라인으로 들어가 allow, deny 403, challenge CAPTCHA 또는 queue 503을 반환합니다. 만료되는 차단은 앱에 머무르는 반면, 영구 차단(기본적으로 꺼져 있는 차단 격상에 의한 차단)과 수동 차단은 엣지로 푸시됩니다.](../../images/layers.svg)

Shieldon은 앱 내부에서 핸들러 앞에 위치해 실행됩니다. 의심스러운 클라이언트는 CAPTCHA와 임시 차단을 받고, 계속 시도를 이어가는 클라이언트는 영구 차단될 수 있습니다. 영구 차단은 [엣지 방화벽](edge-firewalls.md)으로 푸시할 수 있으므로, 해당 클라이언트는 서버에 도달하기 전에 드롭됩니다.

## 검사 파이프라인 {#the-inspection-pipeline}

![검사 파이프라인을 통과하는 요청 흐름: 단계들은 순서대로 실행되며 IP 규칙과 저장된 규칙이 먼저, 그다음 신뢰할 수 있는 크롤러, 허니팟, 스캐너 프로브 및 기타 규칙, 마지막으로 필터가 실행됩니다. 판정을 반환하는 첫 번째 단계가 결과를 결정합니다. allow는 요청을 앱으로 통과시키고, deny는 403을 응답하며, challenge는 CAPTCHA를 표시하고 임시 차단을 시작하고, queue는 503을 응답합니다. 어떤 단계도 결정하지 않은 요청은 허용됩니다.](../../images/pipeline.svg)

각 요청은 `httpx.VisitorFactory`가 만드는 `inspection.Visitor`(주소, 사용자 에이전트, 헤더, 세션, 메서드, 경로)가 됩니다. `shieldon.Firewall`은 이를 `inspection.InspectionPipeline`, 즉 직접 구성한 단계들을 지정한 순서대로 통과시킵니다. 판정을 반환하는 첫 번째 단계가 결과를 결정하며, 모든 단계를 통과한 방문자는 허용됩니다(`Verdict.Undecided()`가 이 경우를 나타냅니다).

PHP 프로젝트가 기본으로 제공하는 순서는 다음과 같으며, 시작점으로 삼기에 좋습니다.

| 단계 | 생성자 | 결정 기준 |
|---|---|---|
| IP 규칙 | `checks.NewIPRule` | IP 허용 및 거부 목록(주소와 CIDR 대역). |
| 규칙 목록 | `checks.NewRuleListRule` | 규칙 저장소에 저장된 허용 및 차단 항목. |
| 신뢰할 수 있는 크롤러 | `checks.NewTrustedBotRule` | 역방향 및 정방향 DNS로 검증한 검색 엔진. |
| 허니팟 | `checks.NewHoneypotRule` | [미끼 URL](honeypot.md)에 대한 요청. |
| 스캐너 프로브 | `checks.NewProbeRule` | [취약점 스캐너](scanner-probes.md)가 시도하는 경로. |
| 사용자 에이전트 | `checks.NewUserAgentRule` | 거부할 사용자 에이전트 문자열 조각. |
| 헤더 | `checks.NewHeaderRule` | 거부할 헤더 값과 요청에 반드시 있어야 하는 헤더. |
| 역방향 DNS | `checks.NewRDNSRule` | 클라이언트의 역방향 DNS 이름. PHP 기본값에서는 꺼져 있습니다. |
| 빈도 | `filters.NewFrequencyFilter` | 초, 분, 시, 일당 요청 수. |
| 쿠키 | `filters.NewCookieFilter` | 클라이언트가 쿠키를 설정하는 스크립트를 실행했는지 여부. |
| 리퍼러 | `filters.NewRefererFilter` | `Referer`가 없는 요청. |
| 클라이언트당 세션 | `filters.NewMultiSessionFilter` | 클라이언트당 고유 세션 수. |
| 동시 접속 방문자 | `filters.NewSessionLimitFilter` | 동시에 접속 중인 방문자 수. |

규칙은 필터 앞에 두세요. 허용된 IP나 신뢰할 수 있는 크롤러는 해당 규칙 이후의 모든 단계를 건너뜁니다. 구성하지 않은 단계는 비용이 들지 않습니다. `pipeline.Judge`는 단계 배치를 검사하여 PHP 패널이 경고하는 실수(예: 차단하는 단계를 허용하는 단계보다 위에 둔 경우)를 경고합니다. [규칙 컴포넌트](rule-components.md)를 참고하세요.

## 판정 {#verdicts}

| 판정 | 생성자 | 방문자가 [미들웨어](middleware.md)로부터 받는 응답 |
|---|---|---|
| allow | `inspection.Allow` | 여러분의 핸들러. |
| deny | `inspection.Deny` | 403 페이지. |
| challenge | `inspection.Challenge` | [CAPTCHA](captcha.md)가 포함된 403 페이지. 이를 풀면 방문자의 임시 차단이 해제되고 카운트가 초기화되며 요청했던 페이지로 돌아갑니다. |
| queue | `inspection.Queue` | 사이트가 혼잡하다는 503 페이지(동시 접속 제한). |

`Verdict.VisibleContext()`는 방문자에게 보여 줘도 되는 정보(`retry_after`, 대기열의 `position`)입니다. `Context()`와 `Detail()`은 규칙 내용을 드러낼 수 있으므로 로그에만 사용하세요. 판정은 직접 만든 값과 비교하지 말고 `IsAllowed()`로 확인하세요. 어떤 단계도 결정하지 않은 요청은 사유가 비어 있는 허용 판정이기 때문입니다.

## 규칙 {#rules}

- **IP 규칙**: IPv4 및 IPv6 주소와 CIDR 대역입니다. 허용 목록이 우선하며, `denyAll`은 허용되지 않은 모든 대상을 거부합니다.
- **규칙 목록**: 규칙 저장소에 있는 허용 및 차단 항목입니다(수동 허용 및 차단, 임시 차단, 단계가 요청한 차단).
- **신뢰할 수 있는 크롤러**: Google, Bing, Yahoo, Yandex, Facebook, Twitter(`checks.DefaultTrustedBots()`)와 직접 추가한 크롤러를 역방향 및 정방향 DNS로 검증합니다. 신뢰할 수 있는 크롤러는 허용되고, 그 사용자 에이전트를 사칭하는 클라이언트는 거부됩니다. 각 결과는 주소별로 기억되며, 새 주소는 클라이언트별 및 전체 조회 예산 내에서 검증되므로 가짜 크롤러가 몰려와도 모든 요청이 DNS 조회에 묶이지 않습니다. `dns.SystemResolver`를 감싼 `dns.CachedResolver`를 전달하세요.
- **허니팟**: 미끼 URL을 요청하는 클라이언트를 차단합니다. [허니팟](honeypot.md)을 참고하세요.
- **스캐너 프로브**: `/.env`나 `/wp-login.php`처럼 스캐너가 시도하는 경로를 거부하고, 계속 시도하는 클라이언트를 차단합니다. [스캐너 프로브](scanner-probes.md)를 참고하세요.
- **사용자 에이전트**: 거부할 사용자 에이전트 문자열 조각(예: SEO 크롤러와 아카이버)이며, 선택적으로 빈 사용자 에이전트도 거부합니다.
- **헤더**: 거부할 헤더 값과, 모든 브라우저가 보내므로 요청에 반드시 있어야 하는 헤더입니다.
- **역방향 DNS**: 나열한 도메인 하위의 호스트명을 거부하며, 선택적으로 호스트명이 없거나 호스트명이 원래 주소로 다시 조회되지 않는 클라이언트도 거부합니다. 조회 예산 없이 새 주소마다 DNS를 조회하므로, CDN이나 프록시의 속도 제한처럼 조회량을 제한해 주는 환경 뒤에서만 사용하세요.

## 필터 {#filters}

필터는 각 클라이언트의 행동을 집계하여 제한을 넘은 클라이언트에 챌린지를 보냅니다.

- **빈도**: 초, 분, 시, 일당 요청 수입니다. 각 제한은 `filters.FrequencyConfig`의 `*int` 값이며, nil이면 해당 제한이 꺼집니다. `DefaultFrequencyConfig()`는 아무 제한도 설정하지 않으므로 원하는 제한을 직접 설정하세요. PHP 프로젝트의 기본값은 5, 60, 1,000, 5,000입니다.
- **쿠키**: JavaScript로 설정한 쿠키입니다. 페이지의 `<head>`에 `CookieFilter.Script(nonce)`를 출력하세요. 이를 실행하지 않는 클라이언트는 챌린지를 받습니다. [JavaScript 쿠키](javascript-cookie.md)를 참고하세요.
- **리퍼러**: `Referer`가 없는 요청입니다.
- **클라이언트당 세션**: 클라이언트당 고유 세션 수입니다(미들웨어의 `SessionID` 옵션).
- **동시 접속 방문자**: 동시에 접속 중인 방문자 수입니다. 제한을 넘은 방문자는 챌린지 대신 대기열(503)로 보내집니다. 방문자는 세션 단위로 계산되므로 세션 쿠키를 버리는 봇은 요청마다 새 자리를 차지합니다. 따라서 빈도 필터를 앞에 두세요.

클라이언트는 IPv4 주소 또는 IPv6 네트워크(기본값 `/64`, 각 필터 구성의 `IPv6Prefix`) 단위로 식별됩니다. 카운트는 카운터 저장소에 보관되며, 모든 서버가 이 저장소를 공유해야 합니다([저장소](storage.md)).

## 차단 {#bans}

- **임시 차단**(`rules.NewTemporaryBans`, `shieldon.WithTemporaryBans`로 전달). 단계가 챌린지를 보낸 방문자는 지정한 시간(초) 동안 차단되며(PHP 기본값은 1시간), CAPTCHA를 풀거나 차단이 끝날 때까지 모든 요청에서 CAPTCHA를 보게 됩니다. 임시 차단을 사용하지 않으면 챌린지는 제한에 걸린 시간 창 동안만 지속됩니다.
- **차단 격상**(PHP와 마찬가지로 기본적으로 꺼져 있음). `rules.DefaultEscalation()`(또는 `rules.NewEscalation`)을 `checks.NewRuleListRule`에 전달하세요. 차단된 방문자가 짧은 간격으로 요청을 계속 보내면(10회의 요청이 각각 직전 요청 후 최대 5초 이내에 들어올 때이며, 1,800초 동안 공백이 있으면 처음부터 다시 셉니다) 영구 차단됩니다. 차단된 방문자의 요청마다 쓰기가 1회 발생합니다. 일반 사용자도 걸릴 수 있으므로 주의해서 켜세요(챌린지 페이지를 새로고침하는 사람, 화면당 여러 요청을 보내는 싱글 페이지 앱, 하나의 주소 뒤에 있는 다수의 사용자 등).
- **수동 차단**은 `actions.BanIP`로 만들며, CAPTCHA로 해제할 수 없습니다. `actions.UnbanIP`로 차단을 해제하고, `actions.AllowIP`로 주소를 허용합니다.
- **단계가 요청하는 차단**. [허니팟](honeypot.md)과 [스캐너 프로브](scanner-probes.md)는 자체적으로 클라이언트를 차단하며, 직접 만든 단계도 `inspection.Deny(reason, detail, ctx, inspection.BanFor(3600))`(또는 `inspection.BanForGood()`)를 반환하여 차단을 요청할 수 있습니다. 이러한 차단은 `shieldon.WithRequestedBans`로 전달한 `rules.RequestedBans`에 저장됩니다.

차단 항목은 규칙 목록 단계가 읽습니다. 이 단계가 없으면 임시 차단이 저장되더라도 아무것도 이를 적용하지 않습니다. 영구 차단은 [엣지 방화벽](edge-firewalls.md)으로 푸시할 수 있습니다.

## 이벤트 {#events}

방화벽과 액션은 이벤트(`events` 패키지)를 발생시킵니다. 이벤트 종류는 `VisitorBlocked`, `IPBanned`, `BanEscalated`, `CaptchaPassed`, `IPUnbanned`, `IPAllowed`, `AllowRevoked`, `CountersReset`, `ExpiredPruned`, `SettingsUpdated`, `EdgeSynced`입니다. `shieldon.WithEvents`로 `dispatch.EventDispatcher`를 전달하고 `dispatch.On`으로 리스닝하세요.

```go
logBlocked := dispatch.On(func(ctx context.Context, e *events.VisitorBlocked) error {
	slog.InfoContext(ctx, "blocked", "ip", e.Visitor.IP(), "reason", e.Verdict.Reason())
	return nil
})
firewall := shieldon.NewFirewall(pipeline, shieldon.WithEvents(dispatch.New(logBlocked)))
```

PHP 패널처럼 차단된 요청의 로그를 남기려면, 이러한 리스너에서 `logs.Repository`(SQL 구현은 `sqlstore.NewLogRepository`)로 기록하세요.

## 참고 {#see-also}

- [미들웨어](middleware.md) 및 [프레임워크](frameworks.md).
- [구성](configuration.md): 런타임 설정과 액션.
