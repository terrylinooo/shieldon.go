# 허니팟 {#honeypot}

[전체 문서](README.md)

스캐너는 사이트의 스크립트에서 API 엔드포인트를 추출해 시도해 봅니다. 허니팟은 이런 스캐너가 찾아낼 먹잇감을 마련해 둡니다. 결제, 주문, 계정 엔드포인트처럼 보이는 미끼 URL을 빌드된 JavaScript 안에 숨겨 두는 것으로, 실제 사람은 이 URL을 절대 요청하지 않습니다.

![허니팟: TrapGenerator가 미끼 경로를 shieldon-honeypot.json에 기록하고, 빌드 과정에서 이 경로를 담은 미끼 코드를 빌드된 JavaScript에 넣습니다. 미끼를 요청한 스캐너는 거부되고 차단되는 반면, 크로스 사이트 브라우저 요청은 거부되고 기록되지만 기본적으로 차단되지는 않습니다.](../../images/honeypot.svg)

## 설정하기 {#setting-it-up}

`honeypot.TrapGenerator`로 트랩 파일을 한 번 만들고 `honeypot.TrapFile`로 저장합니다. 파이프라인에서 `checks.HoneypotRule`을 IP 규칙, 저장된 규칙, 신뢰할 수 있는 크롤러 뒤에 두고, 이 단계가 요청하는 차단을 저장할 수 있도록 방화벽에 `rules.RequestedBans`를 지정합니다.

```go
traps := honeypot.NewTrapFile("/var/lib/myapp/shieldon-honeypot.json")
if !traps.Exists() {
	// 12 traps from the default keywords, drawn with crypto/rand.
	set, err := honeypot.NewTrapGenerator(nil).Generate(12, honeypot.DefaultKeywords(), nil, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	if err := traps.Write(set); err != nil {
		log.Fatal(err)
	}
}

day := int64(86400) // nil bans for good
trapRule, err := checks.NewHoneypotRule(traps, checks.HoneypotConfig{BanSeconds: &day})
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), trapRule /* ... */)
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, nil, 64)))
```

빌드 과정에서 이 경로들을 스크립트에 넣어야 합니다. `traps.Load().Traps()`가 경로 목록을 반환합니다(`Load`는 파일이 없거나 사용할 수 없으면 nil을 반환하며, 그 이유는 `Problem()`으로 확인할 수 있습니다). 생성기의 세 번째 인수를 사용하면 앱이 실제로 제공하는 경로를 제외할 수 있습니다. 라우팅 여부와 관계없이 모든 요청이 방화벽을 거쳐야 하므로 라우터 전체를 [미들웨어](middleware.md)로 감싸세요.

## 트랩의 동작 {#what-a-trap-does}

트랩에 대한 요청은 메서드와 관계없이 거부되며, 해당 주소는 `BanSeconds` 동안 차단됩니다(기본값은 하루이며, nil이면 영구 차단되고 [엣지 방화벽](edge-firewalls.md)으로도 푸시됩니다). 이 요청은 `honeypot` 사유로 기록되고 `honeypot_ban`으로 [알림](alerts.md)이 전송됩니다.

## 차단하지 않는 요청 {#hits-that-do-not-ban}

어떤 요청은 거부되지만 차단되지는 않습니다. 누구도 허니팟을 악용해 여러분의 방문자를 차단하게 만들 수 없도록 하기 위해서입니다.

- 사이트 자체 스크립트의 fetch 요청이 아닌 브라우저 요청: `Sec-Fetch-Site`가 `same-origin`(또는 `none`), `Sec-Fetch-Dest`가 `empty`, `Sec-Fetch-Mode`가 `cors`(또는 `same-origin`)이고 `Sec-Purpose`가 없는 요청만 차단됩니다. 다른 사이트에서 트랩을 가리키는 `<img>`, 트랩으로 연결되는 링크, 사용자가 게시한 HTML 속의 `<a ping>`이나 `<link rel=prefetch>`로는 아무도 차단되지 않습니다. 이러한 헤더가 전혀 없는 요청(스캐너, 스크립트, 명령줄 클라이언트)은 `Sec-Purpose`를 보내지 않는 한 차단됩니다.

  이 헤더들은 클라이언트가 스스로 밝히는 값일 뿐입니다. 모든 요청에 `Sec-Fetch-Site: cross-site`를 보내는 스캐너는 차단을 피할 수 있습니다(트랩에 대한 각 요청은 여전히 거부됩니다). `BanCrossSite: true`로 설정하면 이러한 요청도 차단하지만, 그 대가로 기본 설정이 막아 주던 공격에 노출됩니다. 방문자가 여는 어떤 페이지든 `<img>`에 트랩을 넣어 방문자를 차단당하게 만들 수 있게 됩니다. [다른 사이트를 위해 보낸 요청 차단하기](cross-site-bans.md)를 참고하세요.
- 내부 주소(루프백, 사설, CGNAT): 미들웨어에 알려 주지 않은 프록시 뒤에서는 모든 클라이언트가 프록시처럼 보이므로, 이를 차단하면 모든 사용자가 차단됩니다. 먼저 신뢰할 수 있는 프록시를 설정하세요.
- 신뢰할 수 있는 크롤러 단계가 검증하지 못한 크롤러 사용자 에이전트를 내세우는 클라이언트는 최대 10분 동안만 차단됩니다(`Crawlers`에 크롤러를 전달하고, 해당 단계를 허니팟보다 앞에 두세요).

## 트랩 관리하기 {#managing-the-traps}

트랩을 교체하려면 새 파일을 작성하고 프런트엔드를 다시 빌드한 뒤 둘을 함께 배포하세요. 이 단계는 새로 만들거나 수정한 트랩 파일을 다음 요청 때 읽어 들입니다. 모든 서버가 같은 트랩을 갖도록 파일을 배포물과 함께 관리하세요.

## 참고 {#see-also}

- [스캐너 프로브](scanner-probes.md): 스캐너를 차단하는 또 다른 단계.
- [작동 방식](how-it-works.md#bans).
