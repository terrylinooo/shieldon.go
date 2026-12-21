# 다른 사이트를 위해 보낸 요청 차단하기 {#ban-requests-made-for-other-sites}

[전체 문서](README.md)

[허니팟](honeypot.md)과 [스캐너 프로브](scanner-probes.md)는 사이트 방문자라면 요청할 일이 없는 URL을 요청한 클라이언트를 차단합니다. 이 페이지에서는 브라우저가 다른 사이트 때문에 보낸 요청이 기본적으로 거부만 되고 차단되지는 않는 이유를 설명합니다. 또한 이런 요청까지 차단하는 스위치를 켜면 무엇을 잡아낼 수 있고 어떤 대가가 따르는지도 다룹니다.

## 위험 요소 {#the-risk}

두 URL은 모두 공개되어 있으므로 누구나 페이지에 넣을 수 있습니다. 예를 들어 포럼에 `<img src="https://your-site/.env">`를 올리면, 글을 읽는 모든 사람의 브라우저가 각자의 주소에서 이 URL을 요청합니다. 이런 요청을 차단하면 아무 페이지나 여러분의 방문자를 차단시킬 수 있게 됩니다.

## 브라우저가 보내는 정보 {#what-browsers-send}

브라우저는 요청이 어디에서 시작되었는지를 `Sec-Fetch-Site`로 알려 줍니다.

| 값 | 요청 |
|---|---|
| `same-origin` | 여러분의 페이지에서 보낸 요청. |
| `none` | 주소를 직접 입력했거나 북마크를 연 요청. |
| `same-site` | 같은 사이트의 다른 출처(형제 하위 도메인)에서 보낸 요청. |
| `cross-site` | 그 밖의 다른 사이트에서 보낸 요청. |

기본적으로 다른 사이트나 다른 출처 때문에 발생한 요청(`cross-site` 또는 `same-site`)은 거부되고 기록되지만, 누구도 차단하지 않습니다. 각 단계에는 이런 요청까지 차단하는 스위치가 있습니다. `checks.HoneypotConfig`와 `checks.ProbeConfig`의 `BanCrossSite`(런타임 설정에서는 `honeypot.ban_cross_site`와 `probes.ban_cross_site`)이며, 둘 다 기본값은 false입니다.

```go
config := checks.DefaultProbeConfig()
config.BanCrossSite = true
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
```

## 스위치 {#the-switch}

- **끄기**(기본값): URL을 페이지에 삽입하는 방식으로는 아무도 여러분의 방문자를 차단시킬 수 없습니다. 다만 이 헤더는 클라이언트가 스스로 주장하는 값이므로, 모든 요청에 `Sec-Fetch-Site: cross-site`를 보내는 스캐너는 매번 거부될 뿐 차단되지는 않습니다.
- **켜기**: 이런 스캐너가 차단됩니다. 그러나 어떤 사이트에서든 페이지가 브라우저로 하여금 해당 URL을 요청하게 만든 경우(이미지, 링크 ping, 프리페치, 링크 클릭 등), 그 페이지가 남아 있는 동안 해당 방문자도 차단됩니다.

이 스위치가 잡아내는 것은 `cross-site`를 위조하는 단순한 스캐너뿐입니다. 주소를 직접 입력했을 때와 같은 헤더(`Sec-Fetch-Site: none`과 `Sec-Fetch-Dest: document`)를 보내는 스캐너는 스위치 설정과 관계없이 매번 거부되고 기록되지만 차단되지는 않습니다. URL을 붙여 넣은 사람도 똑같은 헤더를 보내기 때문입니다.

## 스위치가 두 개인 이유 {#why-there-are-two-switches}

스위치를 나눈 것은 위험의 크기가 다르기 때문입니다. 프로브 경로는 누구나 알고 있으므로 어떤 페이지든 이를 삽입할 수 있습니다. 반면 허니팟 트랩은 여러분의 스크립트 안에 숨겨져 있어서, 페이지가 이를 삽입하려면 먼저 번들을 읽고 트랩을 찾아내야 합니다. 따라서 허니팟의 스위치를 켜는 편이 부담이 적습니다. 프로브의 스위치는 이런 스캐너로 인한 피해가 앞서 말한 위험보다 클 때가 아니라면 꺼 두세요.

`Sec-Fetch-*`를 보내지 않는 오래된 브라우저(2023년 이전의 Safari)는 스위치 설정과 관계없이 스캐너와 마찬가지로 차단됩니다.

## 참고 {#see-also}

- [허니팟](honeypot.md#hits-that-do-not-ban): 허니팟이 차단 없이 거부하는 그 밖의 요청.
- [스캐너 프로브](scanner-probes.md#hits-that-do-not-ban).
