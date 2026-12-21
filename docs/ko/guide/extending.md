# 확장하기 {#extending}

[전체 문서](README.md)

Shieldon은 잘 알려진 몇 가지 지점에서 확장할 수 있도록 만들어졌습니다. 이 페이지에서는 직접 단계를 작성하고 순서 검사를 위해 그 단계를 기술하는 방법, 단계에서 차단을 요청하는 방법, CAPTCHA 드라이버를 추가하는 방법, 설정을 추가하는 방법, 그리고 저장소와 알림 채널을 교체하는 방법을 다룹니다.

## 직접 만드는 단계 {#your-own-stage}

`inspection.Stage`(메서드 하나, `Inspect`)를 구현하고 다른 단계들과 함께 `inspection.NewInspectionPipeline`에 전달하세요. 방문자별로 카운트하는 단계라면 `inspection.Resettable`도 구현하여 CAPTCHA를 풀었을 때 카운트가 처음부터 다시 시작되도록 하세요. 판정에는 `enums.ReasonCustomRule`을 지정하고 어떤 규칙에 걸렸는지는 상세 정보(detail)에 적으세요. 그러면 로그에 두 가지가 모두 남고, 기본 제공 사유는 기본 제공 단계 전용으로 유지됩니다.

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

다음 단계가 결정하게 하려면 `nil, nil`을 반환하고, 오류는 무언가 실패했을 때(저장소, 조회, 종료된 컨텍스트)에만 반환하세요. 오류는 파이프라인을 멈추고 미들웨어는 503으로 응답합니다. 어떤 단계도 결정하지 않으면 파이프라인의 판정은 `inspection.Undecided()`이며, 그 액션은 허용입니다. 판정은 `IsAllowed()`나 `Action()`으로 확인하고, 직접 만든 판정과 비교하는 방식으로는 절대 확인하지 마세요. 경로는 `NormalizedPath()`(디코딩되고 `//`, `.`, `..`이 해석된 경로)로 읽어야 `/x/../wp-login.php` 같은 요청이 빠져나가지 못합니다.

일반 단계는 [레이아웃](rule-components.md)에 타입 이름(`inspection.TypeName`)으로 표시되며, 그곳에서 위치를 옮기거나 끌 수 있고, 순서 검사의 판단 대상이 되지 않습니다.

### 단계 기술하기 {#describing-your-stage}

단계에 ID, 이름, 설명, 옵션, 그리고 무엇을 결정하는지를 부여하려면 대신 `inspection.DescribedStage`를 구현하세요. `Describe`는 리시버를 읽어서는 안 됩니다. 그래야 꺼져 있는 단계를 생성하지 않고도 기술할 수 있습니다. ID는 저장된 순서에서 단계를 가리키는 이름입니다(소문자 하나로 시작하고 이어서 소문자, 숫자, `_`, `.`, `-`를 쓸 수 있으며 최대 64자). 따라서 한 번 배포한 뒤에는 바꾸지 마세요. [순서 검사](rule-components.md#the-order-check)는 단계의 종류, 판정, 비용으로 단계를 판단합니다.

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

기술 내용에서 약속한 사항은 그대로 신뢰됩니다. `Verdicts`에는 `Inspect`가 반환할 수 있는 모든 액션을 나열해야 하며, `enums.StageCostMemory`는 `Inspect`가 요청만 읽고 부수 효과가 없음(저장소, 카운터, 네트워크 사용 없음)을 약속합니다. [드라이 런(dry run)](rule-components.md#try-a-request)이 이런 단계를 가상의 요청으로 실행하기 때문입니다. `Settings`에는 해당 단계의 옵션인 설정들의 키 접두사를 나열합니다([스키마](#your-own-settings)에도 추가하세요). `inspection.NewStageDescription`은 기술 내용을 검사하고, 잘못된 기술 내용이 일으킬 오류를 반환합니다.

### 차단 요청하기 {#asking-for-a-ban}

단계는 허니팟과 스캐너 프로브처럼 방화벽에 방문자 차단을 요청할 수 있습니다. `inspection.BanRequest`와 함께 거부를 반환하고, 단계를 `Bans: true`로 기술하세요. 그러면 이 단계가 방문자를 통과시키는 단계보다 앞에서 실행될 때 순서 검사가 경고합니다.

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

`inspection.BanForGood()`는 영구 차단합니다. 방화벽은 `shieldon.WithRequestedBans`로 전달한 `rules.RequestedBans`를 통해 차단을 저장하며, 카운터 저장소가 있으면 차단 전까지 기다리는 요청 수를 셉니다. 내부 주소는 절대 차단되지 않습니다. 차단은 `stage_ban`으로 [알림](alerts.md)이 전송되며, 영구 차단은 [엣지 방화벽](edge-firewalls.md)으로 푸시됩니다.

## 직접 만드는 CAPTCHA {#your-own-captcha}

`captcha.Captcha`를 구현하세요. `Form(ctx, visitor, options)`는 챌린지 폼 안에 들어갈 필드와 스크립트를 모든 값을 이스케이프하여 반환하고, `Verify(ctx, visitor, input)`는 제출된 필드가 챌린지를 풀었는지 보고합니다. 오류는 모두 실패로 처리되며 절대 통과로 처리되지 않습니다. 폼과 답변이 서로 다른 서버에 도달할 수 있으므로 두 호출 사이에 상태를 보관하지 마세요. 드라이버는 `Options.Captcha`로 미들웨어에 전달합니다.

폼에 스타일이 필요한 드라이버는 `captcha.HasStyles`도 구현합니다. 미들웨어가 CSP nonce와 함께 이를 페이지의 `<head>`에 넣습니다([미들웨어](middleware.md#the-pages) 참고). 드라이버의 텍스트에는 `options.TextOr(key, def)`를 사용하고 드라이버 고유의 접두사 아래에 키를 두세요. 그래야 페이지에서 텍스트를 번역할 수 있습니다.

## 직접 만드는 설정 {#your-own-settings}

스키마에 직접 만든 설정을 추가하면 런타임에 편집할 수 있으며, Shieldon의 설정과 똑같이 검증됩니다.

```go
blocked, err := settings.NewSetting("app.countries.blocked", enums.SettingTypeStrings, settings.Bounds{})
if err != nil {
	log.Fatal(err)
}
schema := settings.DefaultSchema().With(blocked)
```

`settings.Bounds`는 정수의 경우 최솟값과 최댓값, 문자열의 경우 패턴, 또는 선택지 목록을 받습니다.

## 다른 저장소와 채널 {#other-stores-and-channels}

- 각 저장소는 인터페이스입니다: `rules.RuleRepository`, `contracts.CounterStore`, `logs.Repository`, `contracts.SettingsRepository`, `edge.StateRepository`, `components.Repository`. 해당 상태를 다른 곳에 보관하려면 이 중 하나를 구현하세요. 기본 제공 구현은 [저장소](storage.md)에 나열되어 있습니다. `cachestore.NewCounterStore`는 어떤 `contracts.Cache`(`Get`, TTL을 받는 `Set`, `Delete`)든 받으며, 보통 카운터 저장소를 직접 만드는 것보다 손이 덜 갑니다.
- 다른 알림 채널을 추가하려면 `alerts.Sender`를 구현하고 `alerts.Channel{Name: "...", Sender: ...}` 형태로 `alerts.NewChannels`에 전달하세요. 다른 HTTP 클라이언트로 전송하려면 `alerts.WebhookPoster`를 구현하세요. [알림](alerts.md#channels)을 참고하세요.
- 이벤트(`events` 패키지)는 어떤 `contracts.EventDispatcher`로든 전달됩니다. 기본 제공 구현은 `dispatch.New`입니다. [작동 방식](how-it-works.md#events)을 참고하세요.

## 참고 {#see-also}

- [작동 방식](how-it-works.md): 직접 만든 단계가 합류하는 파이프라인.
- [규칙 컴포넌트](rule-components.md): 순서 검사와 드라이 런(dry run).
- [미들웨어 없이 사용하기](without-middleware.md): 판정에 따른 처리를 직접 수행하기.
