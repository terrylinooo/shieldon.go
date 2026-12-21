# JavaScript 쿠키 {#the-javascript-cookie}

[전체 문서](README.md)

`filters.CookieFilter`는 JavaScript를 실행하지 않는 클라이언트에 챌린지를 보냅니다. 이 페이지에서는 필터를 켜는 방법, 쿠키를 설정하는 스크립트, 쿠키가 함께 전송되는 요청(AJAX, 싱글 페이지 앱, 다른 호스트, API 클라이언트), 그리고 이 필터로 막을 수 없는 것을 다룹니다. PHP 프로젝트의 기본 설정에서는 꺼져 있습니다.

## 켜기 {#turning-it-on}

1. 필터를 생성한 뒤 다른 필터들과 함께 규칙 뒤에 오도록 파이프라인에 넣습니다.

   ```go
   cookieFilter, err := filters.NewCookieFilter(counters, clk, filters.DefaultCookieConfig())
   if err != nil {
   	log.Fatal(err)
   }
   pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), frequency, cookieFilter)
   ```

2. 필터가 보호하는 모든 페이지의 `<head>`에서 직접 작성한 스크립트보다 앞에 `cookieFilter.Script(nonce)`를 출력합니다. `html/template`을 사용한다면 `template.HTML`로 전달합니다.

   ```go
   var page = template.Must(template.New("page").Parse(
   	`<!doctype html><html><head>{{.Cookie}}<script src="/app.js"></script></head><body>Hello</body></html>`))

   mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
   	// Pass your Content-Security-Policy nonce instead of "", if you have one.
   	page.Execute(w, map[string]any{"Cookie": template.HTML(cookieFilter.Script(""))})
   })
   ```

   이렇게 하면 인라인 스크립트 하나가 출력되며, 이 스크립트가 30일 동안 유지되는 쿠키를 설정합니다.

   ```html
   <script>document.cookie="ssjd=1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>
   ```

이후 브라우저는 같은 호스트로 보내는 모든 요청에 이 쿠키를 함께 전송하며, 페이지에서 보내는 `fetch` 및 XHR 호출도 마찬가지이므로 이러한 요청은 통과합니다. 쿠키가 없는 요청은 클라이언트별로 집계됩니다. 첫 방문에는 아직 쿠키가 없으므로 `Window`초(1시간) 안에 `Limit`개(5개)까지는 통과하지만, 그다음 요청은 챌린지를 받고 해당 클라이언트는 챌린지를 받은 다른 방문자와 똑같이 차단됩니다. `CookieConfig.Name`과 `Value`로 쿠키를 바꿀 수 있습니다(영문자, 숫자, `_`, `-`로만 이루어진 단순 토큰).

## AJAX와 API {#ajax-and-apis}

중요한 것은 요청이 AJAX인지가 아니라 클라이언트가 스크립트를 실행했는지입니다.

| 요청 | 쿠키 포함 여부 |
|---|---|
| 스크립트를 출력한 페이지에서 보낸 `fetch` / XHR | 예(같은 호스트일 때). |
| 같은 호스트에 있지만 HTML을 Go 코드가 렌더링하지 않는 싱글 페이지 앱 | 앱이 직접 쿠키를 설정하는 경우에만(아래 참고). |
| 다른 호스트에 있는 프런트엔드(`app.example.com`에서 `api.example.com` 호출) | 아니요. 쿠키는 페이지의 호스트에만 설정됩니다. |
| curl, 모바일 앱, 웹훅, 다른 서버, API 클라이언트 | 아니요. |

쿠키가 없는 클라이언트는 `Limit`개의 요청 이후 챌린지를 받아 챌린지 페이지를 보게 되는데, API 클라이언트는 이를 풀 수 없습니다. 단계는 미들웨어가 실행되는 모든 요청에 적용되므로, 이러한 클라이언트용 라우트에는 쿠키 필터를 뺀 파이프라인으로 만든 별도의 방화벽을 지정하세요.

```go
apiShield, err := middleware.New(shieldon.NewFirewall(apiPipeline, shieldon.WithTemporaryBans(bans)), middleware.Options{})
if err != nil {
	log.Fatal(err)
}
root := http.NewServeMux()
root.Handle("/api/", apiShield(api))
root.Handle("/", shield(site))
log.Fatal(http.ListenAndServe(":8080", root))
```

## Go가 렌더링하지 않는 프런트엔드 {#a-front-end-not-rendered-by-go}

HTML을 Go 코드가 렌더링하지 않는 프런트엔드는 첫 요청을 보내기 전에 `CookieConfig`의 이름과 값으로 같은 쿠키를 직접 설정합니다.

```js
document.cookie = 'ssjd=1; path=/; max-age=2592000; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');
```

## 막을 수 없는 것 {#what-it-does-not-stop}

이 쿠키에는 비밀 값이 담겨 있지 않으며, JavaScript가 쓰는 쿠키이므로 `HttpOnly`로 설정할 수도 없습니다. 직접 쿠키를 설정하는 봇은 통과합니다. 이 필터는 스크립트를 전혀 실행하지 않는 클라이언트만 걸러 낼 뿐이며, 빈도 필터는 여전히 모든 클라이언트를 집계합니다.

## 참고 {#see-also}

- [작동 방식](how-it-works.md#filters): 다른 필터.
- [CAPTCHA 드라이버](captcha.md): 챌린지를 받은 클라이언트에게 표시되는 화면.
