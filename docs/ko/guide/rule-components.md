# 규칙 컴포넌트 {#rule-components}

[전체 문서](README.md)

PHP 프로젝트의 관리자 패널에는 **규칙 컴포넌트** 페이지가 있습니다. 이 페이지에서는 검사 단계의 순서를 정하고, 단계를 켜고 끄며, 순서를 저장하기 전에 판정하고, 코드 없이 컴포넌트를 만들고, 샘플 요청을 시험해 볼 수 있습니다. 패널 자체는 포팅되지 않았지만, 패널이 다루는 기능은 모두 `pipeline` 패키지(레이아웃, 순서 검사, 드라이 런(dry run))와 `components` 패키지(컴포넌트)에 포팅되어 있습니다. 이 페이지에서는 직접 만든 관리자 페이지, CLI 또는 배포 검사에서 이 기능을 사용하는 방법을 설명합니다. 단계 자체에 대해서는 [작동 방식](how-it-works.md)을 참고하세요.

## 순서가 정해지는 방식 {#where-the-order-comes-from}

단계는 여러분의 코드가 만들며, 기본적으로 코드에서 지정한 순서를 따릅니다. `pipeline.Layout`은 런타임에 저장된 내용을 그 위에 덧씌웁니다. 저장된 내용은 코드와 다른 부분만 담는 세 가지 설정에 보관됩니다.

- `pipeline.order` (`pipeline.SettingOrder`): 순서입니다. 기본값과 달라졌을 때만 저장됩니다.
- `pipeline.enabled`와 `pipeline.disabled` (`SettingEnabled`, `SettingDisabled`): 기본값과 달리 켜지거나 꺼진 단계입니다. 한 번도 전환하지 않은 단계는 계속 코드를 따릅니다.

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

이 코드는 모든 단계를 출력합니다. 코드에서 빠진 단계는 꺼진 상태로, 기본 순서에서 자신의 앞에 오는 내장 단계 바로 뒤에 표시됩니다.

```text
[ip rule_list trusted_bots honeypot probes user_agent header rdns frequency cookie referer multi_session session_limit]
```

- 저장된 내용이 없으면 구성한 단계가 그 순서대로 실행됩니다.
- 저장된 순서는 유지됩니다. 그 이후에 추가된 단계는 기본 순서에서 자신의 앞에 오는 단계 뒤에 배치되며, 더 이상 존재하지 않는 단계는 제외되고 `layout.Unknown()`에 나열됩니다.
- `pipeline.disabled`에 있는 단계는 꺼지고, `pipeline.enabled`에 있는 단계는 켜지며, 그 밖의 단계는 코드에서 구성한 경우 켜집니다.

설정의 `Strings` 게터로 저장된 값을 읽어 `pipeline.Stored`에 담은 다음, 켜진 단계들로 파이프라인을 구성합니다.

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

켜져 있지만 코드에서 만들지 않은 단계(`configured`에서 빠진 내장 단계)도 그곳에서 만들어야 하며, 어떤 단계인지는 `entry.TypeName`으로 알 수 있습니다. `layout.Reset()`은 코드만으로 정해지는 레이아웃이고, `layout.ToSettings()`는 레이아웃을 저장하는 설정입니다.

## 순서 검사 {#the-order-check}

`pipeline.Judge(layout, temporaryBans)`는 순서를 저장하기 전에 판정합니다. 오류가 있는 순서는 거부해야 하며, 경고는 표시하되 통과시킵니다. 자신이 어떤 단계인지 설명하는 단계([`inspection.DescribedStage`](extending.md#describing-your-stage))만 판정 대상이 됩니다.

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

일부 규칙은 단계가 스스로 설명하는 동작을 근거로 모든 단계에 적용됩니다.

| 발견 사항 | 종류 | 이유 |
|---|---|---|
| `allow_after_filter`, `custom_allow_after_filter`: 허용할 수 있는 단계가 필터 아래에서 실행됨 | Shieldon 자체 단계는 오류, 컴포넌트나 직접 만든 단계는 경고 | 이 단계가 통과시키는 방문자가 먼저 집계되고 챌린지를 받을 수도 있습니다. |
| `deny_after_filter`: 거부하거나 챌린지를 보내는 단계(필터가 아니며 허용할 수 없는 단계)가 필터 아래에서 실행됨 | 경고 | 요청이 먼저 집계되며, 필터가 대신 챌린지를 보내거나 차단할 수 있습니다. |
| `costly_before_cheap`: 허용할 수 없는 DNS 조회 단계가 거부하는 더 가벼운 단계보다 먼저 실행됨 | 경고 | 가벼운 단계가 거부했을 요청에 조회 비용이 듭니다. |
| `nothing_enabled`: 모든 단계가 꺼져 있음 | 경고 | 모든 요청이 통과됩니다. |

그 밖의 규칙은 관리자가 Shieldon 자체 단계에 기대하는 동작을 단계 ID를 기준으로 보호합니다.

| 발견 사항 | 종류 | 이유 |
|---|---|---|
| `manual_rules_shadowed`: 저장된 규칙(`rule_list`)이 IP 규칙이 아닌, 차단하는 단계(필터 제외) 아래에서 실행됨 | 오류 | 허용된 주소가 여전히 차단될 수 있습니다. |
| `bans_skipped`, `custom_bans_skipped`: IP 규칙이 아닌, 허용할 수 있는 단계가 저장된 규칙 위에서 실행됨 | 신뢰할 수 있는 크롤러는 오류, 컴포넌트나 직접 만든 단계는 경고 | 이 단계가 들여보내는 대상은 수동 차단과 임시 차단을 건너뜁니다. |
| `allow_list_shadowed`: IP 규칙(`ip`)이 저장된 규칙이 아닌, 차단하는 단계 아래에서 실행됨 | 오류 | IP 규칙의 허용 목록이 더 이상 우선하지 않습니다. |
| `bans_over_allow_list`: 저장된 규칙이 IP 규칙 위에서 실행됨 | 경고 | 차단이 IP 허용 목록보다 우선합니다. |
| `custom_allow_before_ip`: 허용할 수 있는 컴포넌트나 직접 만든 단계가 IP 규칙 위에서 실행됨 | 경고 | 이 단계가 들여보내는 대상은 IP 거부 목록을 건너뜁니다. |
| `crawlers_blocked`: IP 규칙, 저장된 규칙, 차단을 요청하는 단계를 제외한, 차단하는 단계(필터 제외)가 신뢰할 수 있는 크롤러 위에서 실행됨 | 경고 | 이 단계에 걸린 실제 검색 엔진이 검증되기 전에 차단됩니다. |
| `ban_before_allow`: 차단을 요청하는 단계(허니팟, 스캐너 프로브)가 IP 규칙과 저장된 규칙을 제외한, 허용할 수 있는 단계 위에서 실행됨 | 경고 | 신뢰할 수 있는 크롤러처럼 그 단계가 들여보냈을 대상이 대신 차단됩니다. |
| `session_limit_unguarded`: 동시 접속 제한이 그 위에 빈도 필터 없이 실행됨 | 경고 | 쿠키를 버리는 봇이 매 요청마다 자리를 하나씩 차지합니다. |
| `stored_rules_off`: 임시 차단이 켜져 있는데 저장된 규칙이 꺼져 있음 | 경고 | 차단이 저장되지만 이를 적용하는 단계가 없습니다. |

방화벽을 느슨하게 만드는 경고(`custom_bans_skipped`, `custom_allow_before_ip`, `stored_rules_off`, `nothing_enabled`)는 `enums.OrderProblem`의 `NeedsConfirmation()`으로 확인이 필요함을 알립니다. PHP 패널은 이런 순서를 저장하기 전에 비밀번호를 다시 묻으며, 직접 만든 관리자 페이지에서도 확인을 요청해야 합니다.

따라서 [허니팟](honeypot.md)과 [스캐너 프로브](scanner-probes.md#hits-that-do-not-ban)는 기본값처럼 IP 규칙, 저장된 규칙, 신뢰할 수 있는 크롤러 아래에 두세요.

## 순서 저장하기 {#saving-an-order}

`actions.NewArrangePipeline(update).Arrange(ctx, layout, order, disabled, temporaryBans)`는 새 순서를 판정하고 `actions.UpdateSettings`([구성](configuration.md#run-time-settings))를 통해 저장한 뒤, 현재 적용 중인 레이아웃을 경고와 함께 반환합니다. 오류가 있는 순서는 모든 발견 사항을 나열한 `*pipeline.RefusedError`를 반환하고, 모든 단계를 정확히 한 번씩 지정하지 않은 순서는 `pipeline.ErrInvalidArgument`를 감싼 오류를 반환합니다. 이 액션은 `events.SettingsUpdated`를 디스패치하므로 직접 만든 리스너에서 파이프라인을 다시 구성할 수 있습니다.

두 사람이 동시에 저장하면 각자의 검사로는 허용되지 않았을 상태가 함께 저장될 수 있습니다. 여러 관리자나 서버가 동시에 저장할 수 있다면 `Arrange`를 직접 마련한 잠금(데이터베이스 잠금 또는 Redis 잠금) 안에서 실행하세요.

## 코드 없이 만드는 컴포넌트 {#components-built-without-code}

컴포넌트는 데이터로 만든 단계입니다. 이름, 용도, 1~20개의 조건, 요청이 모든 조건을 충족해야 하는지 하나만 충족해도 되는지, 그리고 해당 요청의 처리 방법(허용, 거부 또는 챌린지)으로 구성됩니다. 조건은 경로, 메서드, 헤더(전송됨, 일치, 포함), 사용자 에이전트(포함, 일치) 또는 주소(IPv4 또는 IPv6 대역에 속함)를 읽으며, 부정할 수도 있습니다.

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

- `components.FromValues`는 관리자 폼이 전송하는 형태의 디코딩된 JSON에서 컴포넌트를 읽으며, 문제가 있으면 잘못된 필드(`conditions.2.value`)를 지목하는 `*components.InvalidComponentError`를 반환합니다.
- 컴포넌트는 `components.Repository`를 구현한 자체 저장소에 보관하세요. 이 모듈은 컴포넌트용 테이블을 제공하지 않습니다. 컴포넌트를 `Source: enums.StageSourcePanel`과 해당 `Component`를 지정한 항목으로 만들어 `pipeline.Arrange`의 세 번째 인수로 전달하면, 다른 단계처럼 순서를 정하고 켜고 끌 수 있습니다. 새 컴포넌트는 꺼진 상태로 시작합니다.
- 컴포넌트가 차단한 요청은 사유 `custom_rule`과 함께 컴포넌트 이름을 상세 정보로 하여 기록됩니다.

### 경로 일치 방식 {#how-a-path-is-matched}

- 요청의 경로는 두 가지 형태로 읽힙니다. 라우터가 일치시키는 그대로의 형태(`Visitor.RouterPath`)와, `//`, `.`, `..`를 정리해 해석한 형태(`Visitor.NormalizedPath`)입니다. 거부하거나 챌린지를 보내는 컴포넌트는 두 형태 중 어느 한쪽에서라도 조건이 성립하면 일치하므로, `/x/../admin`도 `/admin`에 대한 거부로 차단됩니다. 허용하는 컴포넌트는 두 형태 모두에서 조건이 성립할 때만 일치하므로, `/x/../webhooks`가 `/webhooks`용으로 작성된 허용을 빌려 쓸 수 없습니다. 부정된 경로 조건도 같은 규칙을 따릅니다.
- 조건의 경로는 해석된 형태로 작성합니다(`%` 이스케이프, `//`, `.`, `..`, 끝의 `/`는 거부됩니다).
- "일치(is)"는 경로 전체를 비교하고, "시작(starts with)"은 세그먼트 단위로 판단하므로 `/webhooks`는 `/webhooks`와 `/webhooks/github`에는 일치하지만 `/webhooksevil`에는 일치하지 않습니다. 패턴의 `*`는 `/`를 포함한 임의의 문자열을 나타냅니다.
- 메서드 `GET`은 `HEAD`에도 일치합니다.

정규 표현식은 지원하지 않으므로 조건 때문에 처리가 느려질 일이 없으며, 패턴 하나에는 `*`를 최대 8개까지 쓸 수 있습니다.

컴포넌트는 쿼리 문자열이나 본문을 읽을 수 없습니다(`Visitor`에 둘 다 담겨 있지 않습니다). 조건으로 표현할 수 없는 내용은 [직접 만든 단계](extending.md#your-own-stage)로 작성하세요.

## 요청 시험하기 {#try-a-request}

`pipeline.NewTrial`은 샘플 요청을 레이아웃에 통과시켜 어떤 단계가 어떤 이유로 판정할지 알려 줍니다.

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

`curl`을 거부하는 사용자 에이전트 규칙이 있으면 이 코드는 `user_agent deny [rule_list]`를 출력합니다. 인메모리로 검사하는 단계(IP, 사용자 에이전트, 헤더 규칙, 허니팟, 프로브, 컴포넌트)만 실행됩니다. 저장된 규칙, 신뢰할 수 있는 크롤러, 역방향 DNS 규칙, 필터는 건너뛰므로 시험 실행은 아무것도 집계하거나 저장하거나 조회하지 않습니다. `result.Skipped`는 판정 전에 건너뛴 단계를 나열합니다. 실제 요청이었다면 그 단계에서 판정되었을 수도 있기 때문입니다.

## 참고 {#see-also}

- [작동 방식](how-it-works.md): 단계와 각 단계의 판정.
- [확장하기](extending.md): 직접 만든 단계. 스스로를 설명하는 단계는 순서 검사의 판정 대상이 됩니다.
