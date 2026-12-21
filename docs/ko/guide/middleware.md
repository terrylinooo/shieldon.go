# 미들웨어 {#the-middleware}

[전체 문서](README.md)

`github.com/terrylinooo/shieldon.go/middleware` 패키지는 모든 `net/http` 핸들러 앞에서 방화벽을 실행합니다. `middleware.New`는 `func(http.Handler) http.Handler`를 반환하며, 이는 모든 Go 라우터가 받는 형태입니다. [프레임워크](frameworks.md)를 참고하세요. 이 페이지에서는 다음 내용을 다룹니다. 미들웨어가 각 판정에 따라 하는 일, 옵션, 프록시 뒤에서 클라이언트 주소를 얻는 방법, 세션, 페이지와 그 디자인, 그리고 저장소에 장애가 생겼을 때의 동작입니다.

- [동작 방식](#what-it-does)
- [옵션](#options)
- [CDN 또는 로드 밸런서 뒤에서](#behind-a-cdn-or-a-load-balancer)
- [세션](#sessions)
- [페이지](#the-pages)
- [방화벽이 판정을 내릴 수 없을 때](#when-the-firewall-cannot-decide)
- [응답 후 알림 전송](#alerts-after-the-response)

## 동작 방식 {#what-it-does}

방화벽은 시작 시 한 번만 생성하고([설치](installation.md#protect-your-routes)에 전체 프로그램 예제가 있습니다), 핸들러를 감쌉니다.

```go
shield, err := middleware.New(firewall, middleware.Options{
	Captcha:    image,
	Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
})
if err != nil {
	log.Fatal(err)
}
http.ListenAndServe(":8080", shield(mux))
```

미들웨어는 요청마다 `Visitor`를 만들고, 이를 방화벽에 통과시킨 뒤 판정에 따라 동작합니다.

| 판정 | 응답 |
|---|---|
| 허용(allow) | 여러분의 핸들러가 요청을 처리합니다. |
| 챌린지(challenge) | 403과 함께 CAPTCHA 양식이 담긴 페이지를 보냅니다. 양식은 같은 URL로 다시 제출됩니다. 정답을 입력하면 방문자의 임시 차단이 해제되고 카운트가 초기화된 뒤, 원래 요청한 URL로 리디렉션(303)됩니다. 오답이면 틀렸다는 안내와 함께 양식을 다시 표시합니다. |
| 거부(deny) | 403과 함께 차단 페이지를 보냅니다. 차단이 끝나는 시점이 있으면 `Retry-After`도 보냅니다. |
| 대기열(queue) | 503과 함께 차단 페이지("사이트가 혼잡합니다")를 보냅니다. |

CAPTCHA가 없으면(`Options.Captcha`가 nil) 챌린지 판정을 받은 방문자에게는 차단 페이지가 표시됩니다. 모든 페이지는 `Cache-Control: no-store` 및 `X-Content-Type-Options: nosniff` 헤더와 함께 전송됩니다.

판정의 공개 컨텍스트에 `retry_after`(`inspection.ContextRetryAfter`, 정수 타입이면 무엇이든 가능)가 있으면 항상 `Retry-After`를 보냅니다. 기한이 있는 차단은 이 값을 제공하므로 403 페이지에도 의도적으로 함께 전송됩니다. 임시 차단은 끝나는 시점이 있고, 이 헤더는 클라이언트가 "나중에 다시 오세요"를 판단하기 위해 이미 읽고 있는 헤더이기 때문입니다. 기본 제공되는 동시 접속 제한(`filters.SessionLimitFilter`)은 대기열 판정에 방문자의 대기 순번만 담으므로 이때의 503에는 `Retry-After`가 없습니다. 직접 만든 대기열 단계에서는 이 값을 추가할 수 있습니다. 내부 사유 코드(`minutely_limit` 등)는 절대 표시되지 않습니다. 스크래퍼에게 어떤 제한에 걸렸는지 알려 주게 되기 때문입니다.

## 옵션 {#options}

필수 항목은 방화벽뿐입니다. 방화벽이 nil이거나 `Challenges` 없이 CAPTCHA만 지정하면 `New`는 `middleware.ErrInvalidOptions`를 감싼 오류를 반환합니다.

| 옵션 | 기본값 | 역할 |
|---|---|---|
| `Visitors` | 신뢰할 수 있는 프록시 없음 | 방문자를 생성합니다. [아래](#behind-a-cdn-or-a-load-balancer)를 참고하세요. |
| `SessionID` | 세션 없음 | 세션 필터에서 사용할 요청의 세션 ID를 반환합니다. |
| `Captcha` | 없음 | 챌린지 판정을 받은 방문자가 풀어야 하는 CAPTCHA입니다. [CAPTCHA 드라이버](captcha.md)를 참고하세요. |
| `Challenges` | 없음 | 답을 확인하는 `middleware.ChallengeResolver`로, `actions.NewResolveChallenge(...)` 또는 이를 감싼 직접 구현을 지정합니다. `Captcha`를 사용할 때 필수입니다. |
| `FormOptions` | 영어, nonce 없음 | 요청별로 CAPTCHA의 언어, 페이지의 CSP nonce, 번역된 문구를 지정합니다. |
| `Render` | `middleware.DefaultRender` | 차단 페이지와 챌린지 페이지를 출력합니다. |
| `Alerts` | 없음 | `alerts.DeferredAlerts`를 지정하면 요청에서 발생한 차단 알림을 핸들러가 반환되고 응답이 플러시된 뒤에 전송합니다. |
| `Skip` | 없음 | true를 반환하면 해당 요청을 검사하지 않고 통과시킵니다(헬스 체크, 자체 관리자 페이지 등). |
| `FailOpen` | false | 검사할 수 없는 요청을 통과시킵니다. [아래](#when-the-firewall-cannot-decide)를 참고하세요. |
| `MaxFormBytes` | 64 KiB | 읽어 들일 답변 본문의 최대 크기입니다. |
| `Logger` | `slog.Default()` | 저장소, CAPTCHA, 페이지에서 발생한 문제를 기록합니다. |

미들웨어는 고루틴을 시작하지 않으며 자체 상태도 보관하지 않습니다. 카운트, 차단, 사용된 CAPTCHA 토큰은 모두 각 단계에 전달한 저장소에 보관됩니다. 따라서 동시에 사용해도 안전하며, 같은 저장소를 공유하는 여러 서버에서도 똑같이 동작합니다([저장소](storage.md)).

## CDN 또는 로드 밸런서 뒤에서 {#behind-a-cdn-or-a-load-balancer}

기본적으로 클라이언트는 `r.RemoteAddr`로 식별됩니다. 프록시 뒤에서는 모든 요청이 프록시에서 오는 것으로 보이므로 모든 차단이 프록시에 걸리고, 결국 모든 사용자가 차단됩니다. 미들웨어에 신뢰할 프록시를 알려 주세요.

```go
// Your own load balancers (addresses or CIDR ranges): the client is read
// from X-Forwarded-For, walking from the right past the trusted hops.
visitors, err := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})

// Behind an edge: its published ranges (shipped with the module) and your
// own proxies are trusted, and the client is read from the edge's header.
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})

shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

| 엣지 | 읽는 헤더 |
|---|---|
| `TrustedEdgeCloudflare` | `CF-Connecting-IP` |
| `TrustedEdgeAWS` | `X-Forwarded-For`(CloudFront의 오리진 연결용 대역) |
| `TrustedEdgeGoogle` | `X-Forwarded-For`(로드 밸런서 자체 주소는 제외) |
| `TrustedEdgeAzure` | `X-Azure-SocketIP`(클라이언트가 조작할 수 있는 `X-Azure-ClientIP`는 절대 읽지 않음) |

헤더는 연결이 신뢰할 수 있는 주소에서 왔을 때만 읽습니다. 따라서 서버에 직접 접속한 클라이언트가 자신의 주소를 임의로 지정할 수 없습니다. 기본 제공되는 엣지 대역보다 최신 대역을 사용하려면 예약 작업에서 `httpx.WriteEdgeRanges`로 대역을 기록하고, `ranges := httpx.LoadEdgeRanges(edge, directory)`로 읽은 다음 `&ranges`를 `ForEdge`의 두 번째 인수로 전달하세요. 자세한 내용은 [엣지 방화벽](edge-firewalls.md#the-real-client-ip-behind-an-edge)을 참고하세요.

라우터의 "실제 IP" 미들웨어(Chi의 `middleware.RealIP` 등)를 Shieldon 앞에 두지 마세요. 이러한 미들웨어는 어떤 클라이언트든 보낼 수 있는 헤더로 `r.RemoteAddr`를 덮어씁니다.

## 세션 {#sessions}

세션 필터(`filters.MultiSessionFilter`, `filters.SessionLimitFilter`)는 세션 ID 단위로 집계합니다. 세션 라이브러리나 쿠키에서 세션 ID를 읽는 함수를 미들웨어에 전달하세요.

```go
SessionID: func(r *http.Request) string {
	if c, err := r.Cookie("session_id"); err == nil {
		return c.Value
	}
	return ""
},
```

세션 미들웨어가 쿠키를 설정한다면 Shieldon 미들웨어보다 먼저 실행되어야 합니다. 세션이 없는 요청은 매번 새 세션으로 집계되므로 빈도 필터를 세션 필터 앞에 두세요.

## 페이지 {#the-pages}

`DefaultRender`는 `html/template`으로 간단한 영어 페이지를 출력합니다. 사이트의 디자인과 언어에 맞추려면 `RenderFunc`를 전달하세요.

```go
var pages = template.Must(template.ParseFS(templates, "shieldon/*.html"))

Render: func(w io.Writer, page middleware.Page) error {
	if page.Challenge {
		return pages.ExecuteTemplate(w, "challenge.html", page)
	}
	return pages.ExecuteTemplate(w, "blocked.html", page)
},
```

`Page`에는 상태 코드, 판정, 방문자, `Retry`(직전 답변이 틀림), `RetryAfter`(초 단위, 없으면 0), `Lang`, `Nonce`가 담기며, 챌린지 페이지에서는 CAPTCHA의 `Form`과 `Styles`도 담깁니다.

- `Form`은 `<form method="post">` 안에 숨겨진 `middleware.ChallengeField`(`shieldon_challenge`) 입력 필드 및 제출 버튼과 함께 넣습니다. CAPTCHA가 이미 이스케이프한 HTML이므로 `html/template`에서는 `template.HTML(page.Form)`으로 변환하세요.
- `Styles`(슬라이더용)는 페이지 `<head>`의 `<style>` 안에 넣고, nonce가 있으면 함께 지정합니다(`template.CSS(page.Styles)`).
- 방문자에게는 `page.Verdict.VisibleContext()`(대기 시간, 대기열 순번)만 보여 주세요. `Context()`나 `Detail()`은 규칙의 내용을 드러낼 수 있으므로 절대 표시하지 마세요.

`FormOptions`는 요청별로 CAPTCHA의 언어(`zh_TW` 같은 `Locale`), 페이지의 CSP nonce, CAPTCHA의 문구를 지정합니다. 같은 언어와 nonce가 페이지에도 전달됩니다. 렌더링에 실패하면 오류가 기록되고, 같은 상태 코드의 일반 텍스트 페이지로 대체됩니다.

## 방화벽이 판정을 내릴 수 없을 때 {#when-the-firewall-cannot-decide}

요청을 검사할 수 없으면(데이터베이스 장애, 방문자 생성 실패 등) 오류가 기록되고 방문자는 503을 받습니다. PHP 버전이 오류로 요청을 중단시키는 것처럼, 방화벽은 실패 시 차단(fail closed)합니다. `FailOpen: true`로 설정하면 이러한 요청을 대신 핸들러로 통과시킵니다. 저장소 장애 중에도 사이트를 유지할 수 있지만, 장애가 이어지는 동안에는 보호를 받을 수 없습니다.

`FailOpen`은 챌린지에는 적용되지 않습니다. CAPTCHA가 양식을 생성하지 못하거나 답변을 확인하는 중에 규칙 저장소가 실패하면, `FailOpen` 설정과 관계없이 오류를 기록하고 503으로 응답합니다. 이때 실패 시 허용(fail open)하면 챌린지 판정을 받은 방문자가 챌린지를 건너뛸 수 있기 때문입니다. 답변을 확인하는 중에 CAPTCHA 프로바이더(reCAPTCHA, Turnstile)에 연결할 수 없으면 오답으로 처리되므로, 방문자는 403과 함께 양식을 다시 보게 됩니다.

## 응답 후 알림 전송 {#alerts-after-the-response}

`Options.Alerts`에 방화벽 디스패처의 리스너를 갖는 `alerts.DeferredAlerts`를 지정하면, 요청에서 발생한 차단 알림은 보류되었다가 핸들러가 반환된 뒤 전송됩니다. 요청에 전송할 알림이 있으면 미들웨어가 응답을 먼저 플러시하므로, 차단을 일으킨 방문자는 Slack이나 Telegram이 호출되기 전에 페이지를 받습니다(PHP가 `fastcgi_finish_request()`를 호출하는 것도 같은 이유입니다). 플러시할 수 없는 `ResponseWriter`(`http.Flusher`를 감추고 `Unwrap`이 없는 래퍼) 뒤에서는 클라이언트가 알림 채널 전송이 끝날 때까지 기다리게 됩니다. [알림](alerts.md)을 참고하세요.

## 참고 {#see-also}

- [프레임워크](frameworks.md): Gin, Echo, Chi 등에서 미들웨어 사용하기.
- [미들웨어 없이 사용하기](without-middleware.md): 직접 만든 핸들러.
- [작동 방식](how-it-works.md): 단계와 판정.
