<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://pkg.go.dev/github.com/terrylinooo/shieldon.go"><img src="https://pkg.go.dev/badge/github.com/terrylinooo/shieldon.go.svg" alt="Go Reference"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/terrylinooo/shieldon.go" alt="Go Version"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License"></a>
</p>

<p>
  <a href="../README.md">English</a> ·
  <a href="README.zh-tw.md">繁體中文</a> ·
  <a href="README.zh-cn.md">简体中文</a> ·
  <a href="README.ja.md">日本語</a> ·
  <strong>한국어</strong> ·
  <a href="README.fr.md">Français</a> ·
  <a href="README.de.md">Deutsch</a> ·
  <a href="README.es.md">Español</a> ·
  <a href="README.pt.md">Português</a> ·
  <a href="README.it.md">Italiano</a> ·
  <a href="README.ru.md">Русский</a> ·
  <a href="README.tr.md">Türkçe</a> ·
  <a href="README.vi.md">Tiếng Việt</a> ·
  <a href="README.id.md">Bahasa Indonesia</a> ·
  <a href="README.ar.md">العربية</a>
</p>

Go용 웹 애플리케이션 방화벽(WAF)입니다. 표준 라이브러리 외에는 외부 의존성이 없는 `net/http` 미들웨어입니다.

Shieldon은 모든 요청을 핸들러보다 먼저 살펴봅니다. 원치 않는 주소와 크롤러를 거부하고, 검색 엔진을 DNS로 검증하며, 각 클라이언트가 얼마나 빠르게, 얼마나 이상하게 사이트를 탐색하는지 집계하여 스크립트처럼 보이는 클라이언트에게 CAPTCHA를 표시합니다. CAPTCHA를 푼 방문자는 계속 사이트를 이용할 수 있고, 요청을 끈질기게 퍼붓는 스크립트는 영구 차단될 수 있으며, 영구 차단은 엣지 방화벽으로 푸시할 수 있습니다.

이 모듈은 PHP 프로젝트에서 프레임워크에 의존하지 않는 부분인 [Shieldon](https://github.com/terrylinooo/shieldon) 3.x Core의 Go 포팅 버전입니다. 탐지 규칙, 기본값, 임계값이 같고 데이터베이스 테이블도 같으므로 PHP 서비스와 Go 서비스가 이를 공유할 수 있습니다. 미들웨어는 `net/http`, Chi, Gorilla에서는 그대로 동작하며, Gin, Echo, Fiber에서는 각 어댑터를 통해 동작합니다.

## 방어 방식

![Shieldon의 계층: 요청은 차단된 클라이언트를 드롭하는 엣지 차단 목록(Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF)을 거친 뒤, Go 앱의 방화벽 미들웨어와 검사 파이프라인으로 들어가 allow, deny 403, challenge CAPTCHA 또는 queue 503을 반환합니다. 만료되는 차단은 앱에 머무르는 반면, 영구 차단(기본적으로 꺼져 있는 차단 격상에 의한 차단)과 수동 차단은 엣지로 푸시됩니다.](../docs/images/layers.svg)

모든 요청은 앱 안에서 여러 단계로 이루어진 파이프라인을 거칩니다. 규칙은 요청의 형태를 보고 결정하고, 필터는 클라이언트의 행동을 보고 결정합니다. 의심스러운 클라이언트는 CAPTCHA와 임시 차단을 받으며, 그래도 계속 시도하면 영구 차단될 수 있습니다. 영구 차단은 엣지 방화벽으로 푸시되므로 해당 클라이언트는 서버에 도달하기 전에 드롭됩니다. [작동 방식](https://terrylinooo.github.io/shieldon.go/ko/guide/how-it-works.html)을 참고하세요.

## 기능

- **[규칙](https://terrylinooo.github.io/shieldon.go/ko/guide/how-it-works.html#rules)**: IP 허용 목록과 거부 목록, 저장된 차단, 사용자 에이전트, 헤더, 역방향 DNS.
- **[신뢰할 수 있는 크롤러](https://terrylinooo.github.io/shieldon.go/ko/guide/how-it-works.html#rules)**: Google, Bing 등을 DNS로 검증하며, 이를 사칭하는 클라이언트는 거부합니다.
- **[행동 필터](https://terrylinooo.github.io/shieldon.go/ko/guide/how-it-works.html#filters)**: 요청 빈도, JavaScript 쿠키, referer, 클라이언트당 세션 수, 동시 접속 방문자 수.
- **[CAPTCHA](https://terrylinooo.github.io/shieldon.go/ko/guide/captcha.html)**: 외부 서비스 없이 동작하는 이미지, 작업 증명(Proof of Work), 슬라이더 퍼즐 또는 reCAPTCHA와 Turnstile.
- **[허니팟](https://terrylinooo.github.io/shieldon.go/ko/guide/honeypot.html)**: JavaScript 안에 숨겨 둔 미끼 URL을 요청하는 스캐너를 차단합니다.
- **[스캐너 프로브](https://terrylinooo.github.io/shieldon.go/ko/guide/scanner-probes.html)**: `/.env`, `/wp-login.php` 등 스캐너가 시도하는 경로를 거부하고, 계속 시도하는 스캐너를 차단합니다.
- **[규칙 컴포넌트](https://terrylinooo.github.io/shieldon.go/ko/guide/rule-components.html)**: 런타임에 단계의 순서를 바꾸고 켜고 끌 수 있으며, 순서 검사를 제공하고, 코드 없이 규칙을 만들 수 있습니다.
- **[엣지 방화벽](https://terrylinooo.github.io/shieldon.go/ko/guide/edge-firewalls.html)**: 클라우드 SDK 없이 영구 차단을 Cloudflare, AWS WAF, Google Cloud Armor 또는 Azure WAF로 푸시합니다.
- **[알림](https://terrylinooo.github.io/shieldon.go/ko/guide/alerts.html)**: Slack, Discord, Telegram으로 보내며, 폭주 방지 기능을 갖추고 응답 이후에 전송됩니다.
- **[런타임 설정과 액션](https://terrylinooo.github.io/shieldon.go/ko/guide/configuration.html)**: 사이트가 실행 중인 동안 주소를 차단, 허용, 차단 해제하고, 제한값을 바꾸고, 단계의 순서를 바꿉니다.
- **[저장소](https://terrylinooo.github.io/shieldon.go/ko/guide/storage.html)**: `database/sql`을 통한 MySQL, PostgreSQL 또는 SQLite, 카운터용으로는 어떤 캐시든 사용할 수 있고, 단일 프로세스라면 메모리를 사용할 수 있습니다. [여러 서버](https://terrylinooo.github.io/shieldon.go/ko/guide/several-servers.html)가 이를 공유할 수 있습니다.
- **[프레임워크](https://terrylinooo.github.io/shieldon.go/ko/guide/frameworks.html)**: `net/http`, Chi, Gorilla, Echo, Gin, Fiber.

## 요구 사항

- Go 1.24 이상.
- 서드파티 모듈이 필요 없습니다. SQL 저장소에는 직접 import하는 `database/sql` 드라이버가 필요합니다(예: `modernc.org/sqlite`, `github.com/go-sql-driver/mysql`, `github.com/jackc/pgx/v5/stdlib`).

자세한 내용은 [설치](https://terrylinooo.github.io/shieldon.go/ko/guide/installation.html#requirements)를 참고하세요.

## 빠른 시작

모듈을 설치합니다.

```sh
go get github.com/terrylinooo/shieldon.go
```

시작 시점에 단계와 방화벽을 한 번만 생성하고, 라우터 전체를 미들웨어로 감쌉니다.

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/captcha"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

func main() {
	ctx := context.Background()
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	db, err := sqlstore.NewDatabase(conn, enums.DialectSQLite, "shieldon_")
	if err != nil {
		log.Fatal(err)
	}
	// Once, when installing, and again after an update (it adds what is
	// missing).
	if err := sqlstore.NewSchema(db).Create(ctx); err != nil {
		log.Fatal(err)
	}

	clk := clock.System{}
	ruleStore := sqlstore.NewRuleRepository(db, clk)
	counters := sqlstore.NewCounterStore(db, clk)

	ipRule, err := checks.NewIPRule([]string{"127.0.0.1"}, nil, false)
	if err != nil {
		log.Fatal(err)
	}
	userAgents, err := checks.NewUserAgentRule([]string{"Ahrefs", "MJ12bot"}, false)
	if err != nil {
		log.Fatal(err)
	}
	perSecond, perMinute := 5, 60
	limits := filters.DefaultFrequencyConfig()
	limits.PerSecond, limits.PerMinute = &perSecond, &perMinute
	frequency, err := filters.NewFrequencyFilter(counters, clk, limits)
	if err != nil {
		log.Fatal(err)
	}
	pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), userAgents, frequency)

	bans, err := rules.NewTemporaryBans(ruleStore, clk, 3600)
	if err != nil {
		log.Fatal(err)
	}
	firewall := shieldon.NewFirewall(pipeline, shieldon.WithTemporaryBans(bans))

	// A random secret of at least 16 bytes, kept out of your code.
	image, err := captcha.NewImageCaptcha(os.Getenv("SHIELDON_CAPTCHA_SECRET"), counters, clk, captcha.DefaultImageOptions())
	if err != nil {
		log.Fatal(err)
	}
	shield, err := middleware.New(firewall, middleware.Options{
		Captcha:    image,
		Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
	})
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })
	log.Fatal(http.ListenAndServe(":8080", shield(mux)))
}
```

CDN 또는 로드 밸런서 뒤에서는 `httpx.NewVisitorFactory`(직접 운영하는 프록시) 또는 `httpx.ForEdge`(Cloudflare, AWS, Google, Azure)로 만든 `Options.Visitors`를 전달하세요. 그렇지 않으면 모든 방문자가 프록시의 주소로 보이게 되어 프록시 자체가 차단됩니다. [설치](https://terrylinooo.github.io/shieldon.go/ko/guide/installation.html#behind-a-cdn-or-a-load-balancer)를 참고하세요. 만료된 차단과 카운터의 정리는 작업(job)으로 예약해 두세요. [저장소](https://terrylinooo.github.io/shieldon.go/ko/guide/storage.html#scheduled-clean-up)를 참고하세요.

## 문서

[문서 목차](https://terrylinooo.github.io/shieldon.go/ko/guide/)에서 각 가이드를 소개합니다. API 레퍼런스는 [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go)에 있습니다.

- **시작하기**: [설치](https://terrylinooo.github.io/shieldon.go/ko/guide/installation.html), [작동 방식](https://terrylinooo.github.io/shieldon.go/ko/guide/how-it-works.html), [구성](https://terrylinooo.github.io/shieldon.go/ko/guide/configuration.html), [미들웨어](https://terrylinooo.github.io/shieldon.go/ko/guide/middleware.html), [프레임워크](https://terrylinooo.github.io/shieldon.go/ko/guide/frameworks.html).
- **보호**: [규칙 컴포넌트](https://terrylinooo.github.io/shieldon.go/ko/guide/rule-components.html), [허니팟](https://terrylinooo.github.io/shieldon.go/ko/guide/honeypot.html), [스캐너 프로브](https://terrylinooo.github.io/shieldon.go/ko/guide/scanner-probes.html), [다른 사이트를 위해 보낸 요청 차단하기](https://terrylinooo.github.io/shieldon.go/ko/guide/cross-site-bans.html), [JavaScript 쿠키](https://terrylinooo.github.io/shieldon.go/ko/guide/javascript-cookie.html), [CAPTCHA 드라이버](https://terrylinooo.github.io/shieldon.go/ko/guide/captcha.html).
- **운영**: [알림](https://terrylinooo.github.io/shieldon.go/ko/guide/alerts.html), [엣지 방화벽](https://terrylinooo.github.io/shieldon.go/ko/guide/edge-firewalls.html), [저장소](https://terrylinooo.github.io/shieldon.go/ko/guide/storage.html), [여러 서버에서 실행하기](https://terrylinooo.github.io/shieldon.go/ko/guide/several-servers.html), [알려진 제한 사항](https://terrylinooo.github.io/shieldon.go/ko/guide/known-limitations.html).
- **미들웨어 너머**: [확장하기](https://terrylinooo.github.io/shieldon.go/ko/guide/extending.html), [미들웨어 없이 사용하기](https://terrylinooo.github.io/shieldon.go/ko/guide/without-middleware.html).
- **포팅**: [PORTING.md](../PORTING.md)는 모든 PHP 파일을 대응하는 Go 파일과 연결하고, PHP와 의도적으로 다르게 만든 부분을 모두 나열합니다.

## 다른 언어 버전

- **PHP**: 원조인 [Shieldon](https://github.com/terrylinooo/shieldon)으로, Laravel 통합과 관리자 패널을 제공합니다([문서](https://terrylinooo.github.io/shieldon/)).
- **JavaScript**: [shieldon.js](https://github.com/terrylinooo/shieldon.js).
- **Python**: [shieldon.py](https://github.com/terrylinooo/shieldon.py).

## 개발

```sh
scripts/check.sh
```

위 명령은 모든 검사를 실행합니다. gofmt, go vet, staticcheck, 아키텍처 테스트, `-race`를 사용한 테스트 스위트, 그리고 구문 커버리지 100.0% 검사입니다. 모든 변경 사항은 반영되기 전에 이를 통과해야 합니다. 툴체인 버전은 `mise.toml`에 고정되어 있습니다. [CHANGELOG.md](../CHANGELOG.md)에서 릴리스별 변경 사항을 확인할 수 있습니다.

## 저자

**Terry Lin** 제작 — [terryl.in](https://terryl.in) · [Blog (한국어)](https://terryl.in/ko/blog) · [X (@terrylinooo)](https://x.com/terrylinooo) · [PCDIY](https://pcdiy.com/ko/)

## 라이선스

MIT
