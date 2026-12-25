<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=alert_status" alt="Quality Gate Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=security_rating" alt="Security Rating"></a>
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

CDN 또는 로드 밸런서 뒤에서는 `httpx.NewVisitorFactory`(직접 운영하는 프록시) 또는 `httpx.ForEdge`(Cloudflare, AWS, Google, Azure)로 만든 `Options.Visitors`를, `setup`을 쓴다면 `trusted_proxies`로 만들어지는 `Shieldon.Visitors`를 전달하세요. 그렇지 않으면 모든 방문자가 프록시의 주소로 보이게 되어 프록시 자체가 차단됩니다. [설치](https://terrylinooo.github.io/shieldon.go/ko/guide/installation.html#behind-a-cdn-or-a-load-balancer)를 참고하세요. 만료된 차단과 카운터의 정리는 작업(job)으로 예약해 두세요. [저장소](https://terrylinooo.github.io/shieldon.go/ko/guide/storage.html#scheduled-clean-up)를 참고하세요.

## 저장소 선택하기

빠른 시작에서는 저장소를 하나씩 만들고 직접 연결했으며, 특수한 구성이라면 지금도 이 방법을 쓰면 됩니다. `setup` 패키지는 PHP 패키지의 `config/shieldon.php`(`database.connection`, `counters.cache_store`)처럼 하나의 구성에서 같은 객체들을 만듭니다. 구성에서 정하는 것은 테이블을 둘 곳, 카운터를 둘 곳, 그리고 관리자 패널이 세션을 보관할 곳입니다.

| 키 | 값 | 저장하는 내용 |
| --- | --- | --- |
| `database.driver` | `memory`, `sqlite`, `mysql`, `pgsql`, `file` | 방화벽의 규칙, 로그, 설정, 엣지 상태, 그리고 패널의 계정과 2단계 인증 정책 |
| `database.path` | 디렉터리 | `file` 드라이버의 파일 |
| `database.connection` | 앱의 `*sql.DB`(코드 전용) | `sqlite`, `mysql`, `pgsql`에 필수입니다. 이 모듈은 SQL 드라이버를 포함하지 않으므로 앱이 직접 import한 드라이버로 데이터베이스를 엽니다 |
| `database.prefix` | 기본값 `shieldon_` | SQL 테이블의 접두사 |
| `counters.driver` | `database`(기본값), `cache`, `memory` | 필터, CAPTCHA, 패널 로그인의 카운터. `cache`는 `counters.cache`(`contracts.Cache`, 코드 전용)를 받습니다 |
| `panel.sessions.driver` | `database`(기본값), `cache`, `memory` | 패널의 세션. `cache`는 `panel.sessions.cache`를 받습니다 |
| `panel.*` | `path`, `secret_key`, `session_minutes`, `secure_cookie`, `cookie_name`, `app_name`, `locale` | 패널의 옵션 |

`memory`는 모든 것을 프로세스 안에 보관하므로 테스트와 데모 전용입니다. 재시작하면 모든 차단, 로그, 계정이 사라집니다(이 드라이버를 쓰면 카운터와 세션의 기본값도 `memory`가 됩니다). `file`은 드라이버가 필요 없습니다. 패널의 계정과 2단계 인증 정책은 디렉터리 안의 JSON 파일에, 카운터와 세션은 그 안의 파일 캐시에 저장됩니다. 다만 방화벽의 규칙, 로그, 설정, 엣지 상태에는 파일 저장소가 없어 메모리에 남으므로, 재시작 후에도 차단이 유지되어야 한다면 SQL 데이터베이스를 사용하세요.

배포 형태별로 알맞은 드라이버는 다음과 같습니다.

| 배포 형태 | `database.driver` | 카운터와 세션 |
| --- | --- | --- |
| 테스트, 데모 | `memory` | `memory`(이 경우의 기본값) |
| 서버 한 대 | `file`(차단과 로그는 메모리) 또는 `sqlite` | `database`(기본값) |
| 로드 밸런서 뒤의 여러 서버 | 모든 서버가 접속할 수 있는 `mysql` 또는 `pgsql` | `database`, 또는 모든 서버가 공유하는 Redis 위의 `cache` |

`file`과 `sqlite`는 한 호스트 전용입니다. 서버가 여러 대이면 각 서버가 차단, 로그, 설정, 카운터, 세션을 따로 갖게 됩니다(`file`이라면 계정도 따로 갖습니다). 그 밖에 무엇을 공유해야 하는지는 [여러 서버에서 실행하기](https://terrylinooo.github.io/shieldon.go/ko/guide/several-servers.html)에서 설명합니다.

구성은 JSON(`setup.LoadConfig`, snake_case 키), 코드(`setup.Config`, 연결이나 캐시를 넘길 수 있는 유일한 방법), 또는 환경 변수에서 가져올 수 있습니다. 환경 변수는 `SHIELDON_DB_DRIVER`, `SHIELDON_DB_PATH`, `SHIELDON_DB_PREFIX`, `SHIELDON_COUNTERS_DRIVER`, `SHIELDON_PANEL_SESSIONS_DRIVER`, `SHIELDON_PANEL_PATH`, `SHIELDON_PANEL_SECRET_KEY`, `SHIELDON_PANEL_SESSION_MINUTES`입니다. 구성에서 지정한 키는 해당 환경 변수보다 우선하고, 환경 변수는 기본값보다 우선합니다(`cfg.WithEnv(os.Getenv)`). 즉 코드에 적은 것은 그대로 따르고, 나머지는 배포 환경이 정합니다. `setup.Build`는 구성을 검사해 문제가 있는 키를 알려 주고(`database.connection is required for driver mysql: ...`), 저장소들과 그 위에 만든 Firewall과 패널을 반환합니다. 전역 상태는 없습니다. `Migrate`는 패널의 테이블을 포함해 필요한 모든 테이블을 만들며, 배포할 때마다 실행해도 됩니다. `database.prefix`는 SQL 테이블 이름에만 쓰이므로 `memory`와 `file`에서는 거부됩니다. 빈 `SHIELDON_DB_PREFIX`는 설정하지 않은 것으로 취급하므로, 접두사를 아예 쓰지 않으려면 JSON(`"prefix": ""`)이나 코드에서 지정하세요. `panel.session_minutes`가 0(또는 미설정)이면 기본값인 30이 적용됩니다.

앱의 드라이버로 연 SQLite 파일의 예입니다.

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/setup"
)

func main() {
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := setup.Config{
		Database: setup.DatabaseConfig{Driver: "sqlite", Connection: conn},
		Panel:    setup.PanelConfig{SecureCookie: true},
	}.WithEnv(os.Getenv) // SHIELDON_PANEL_SECRET_KEY
	if err != nil {
		log.Fatal(err)
	}
	s, err := setup.Build(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if err := s.Migrate(context.Background()); err != nil {
		log.Fatal(err)
	}

	// The stages of the PHP package's config/shieldon.php (cfg.Firewall.Stages
	// nil), as the panel's Rule components page orders and switches them:
	// read for every request, so a change there is in force at once.
	shield, err := middleware.New(s.Firewall(), middleware.Options{})
	if err != nil {
		log.Fatal(err)
	}
	admin, err := s.Panel() // the configured accounts, sessions, policy and counters
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(admin.Path()+"/", admin)
	mux.Handle(admin.Path(), admin)
	mux.Handle("/", shield(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })))
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

### 방화벽이 실행하는 단계

`Shieldon.Firewall()`은 PHP 패키지가 `shieldon.stages`를 실행하듯 `Config.Firewall.Stages`(코드 전용)의 단계를 실행합니다. 지정한 단계는 그 순서대로 켜진 상태가 되고, 나머지 내장 단계는 꺼진 상태로 목록에 오르며, 패널에서 만든 컴포넌트도 꺼진 상태로 추가됩니다. 그 위에 패널의 규칙 컴포넌트 페이지가 저장한 순서와 켜기/끄기가 적용됩니다. 미리 만들어 두는 것은 없습니다.

- `pipeline.Builtin(pipeline.IDIP)` 등의 내장 ID는 현재 적용 중인 설정(`rules.ip.deny`, `filters.frequency.per_minute` 등)과 구성된 저장소로 Shieldon이 만듭니다. 따라서 패널에서 내장 단계를 켜면 앱 쪽 코드 없이도 동작합니다. 단계가 `nil`이면 `pipeline.DefaultStages()`, 즉 PHP 패키지의 기본 구성입니다. IP 규칙, 저장된 규칙, 신뢰할 수 있는 크롤러, 허니팟, 스캐너 프로브, 사용자 에이전트와 헤더 규칙, 빈도 필터입니다.
- `pipeline.Instance(stage)`는 앱이 만든 단계이고, `pipeline.Lazy((*GeoRule)(nil), factory)`는 켜져 있는 동안에만 `factory`가 만드는 단계로, 그 전까지는 해당 타입으로 표시됩니다. `Overrides`(ID별)를 쓰면 내장 단계를 앱의 방식으로 만들 수 있습니다.
- `Traps`(허니팟의 트랩 파일), `Routes`, `ProbeGroups`, `TrustedBots`, `TrustedBotLimits`(신뢰할 수 있는 크롤러의 분당 DNS 조회 수와 결과를 기억하는 기간), `HeaderDeny`, `Resolver`는 내장 단계가 설정 외에 필요로 하는 것들입니다.

방화벽은 요청마다 저장된 레이아웃과 설정을 읽고(설정 테이블을 한 번 읽으며, 설정은 캐시하지 않습니다), 설정이나 켜진 컴포넌트가 바뀌었을 때만 켜진 단계를 다시 만듭니다. 패널에서 바꾼 스위치는 재시작 없이 같은 데이터베이스를 공유하는 모든 프로세스에서 다음 요청부터 적용되며, 꺼진 단계는 절대 만들어지지 않습니다. 요청당 비용은 이 읽기, 켜진 컴포넌트 읽기(있는 경우), 그리고 버전 스탬프로 쓰는 설정의 SHA-256입니다. 현재 단계를 만나는 요청은 락을 잡지 않으며, 새 버전을 만나는 요청은 그 버전의 단 한 번의 빌드를 기다립니다(앱의 factory가 느리면 실행되는 동안 요청이 대기합니다). 규칙 컴포넌트 페이지의 드라이 런은 시험하는 단계를 방화벽과 같은 방식으로 만들기 때문에 시험할 때마다 `pipeline.Lazy`의 factory를 호출합니다. 따라서 factory는 외부에 어떤 작용도 해서는 안 됩니다.

패널과 방화벽은 저장소를 공유합니다. `Config.Panel.Firewall`의 `Rules`, `Logs`, `Settings`, `EdgeState`를 지정하면 구성된 저장소를 모든 곳(`Shieldon`의 필드, 카탈로그, 방화벽)에서 대체하며, `setup.Build`는 `Panel.Firewall.Catalog`나 `Panel.Firewall.Pipeline`을 거부합니다(앱의 단계는 `Config.Firewall.Stages`에 넣고, 이미 만든 단계는 `pipeline.Instance`로 넘기세요). `panel.New`도 마찬가지로 `Firewall.Catalog`의 로더를 통해 설정을 읽으며, 카탈로그의 것과 다른 `Firewall.Settings`, `Firewall.Rules`, `Firewall.Defaults`, `Firewall.Schema`를 거부합니다. (이 프리뷰의 규칙 컴포넌트 페이지는 레이아웃을 보여 주고, 검사하고, 시험해 볼 수 있습니다. 저장 기능은 패널의 변경 기능과 함께 제공될 예정이며, 그때까지는 `actions.ArrangePipeline`이 이 페이지와 같은 방식으로 레이아웃을 저장합니다.) 패널에서 만든 컴포넌트는 현재 메모리에 보관됩니다(`Config.Firewall.Components`, 임의의 `components.Repository`). 모든 서버가 공유하는 저장소는 패널의 컴포넌트 편집기와 함께 제공될 예정입니다.

직접 만든 파이프라인(빠른 시작의 `inspection.NewInspectionPipeline`)은 만든 그대로 실행됩니다(`Shieldon.Firewall`이 아니라 `shieldon.NewFirewall`과 함께 씁니다). 패널의 순서와 스위치는 여기에 반영되지 않으며, `panel.New`에 이 파이프라인을 넘기면(`panel.Firewall.Pipeline`. 이를 거부하는 `setup`의 `PanelOptions`는 거치지 않습니다) 시스템 페이지에 그 사실이 표시됩니다. 카탈로그의 파이프라인(`Shieldon.Pipeline()`)은 여기에 해당하지 않습니다. 패널에는 카탈로그를 넘기세요(`panel.Firewall.Catalog`). `Shieldon.PanelOptions`가 그렇게 합니다.

앱의 연결로 MySQL을 쓰고 나머지는 JSON 파일(`{"database": {"driver": "mysql"}, "panel": {"secure_cookie": true}}`)로 구성하는 예입니다.

```go
conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN")) // go-sql-driver/mysql
data, err := os.ReadFile("/etc/myapp/shieldon.json")
cfg, err := setup.LoadConfig(data)
cfg.Database.Connection = conn
cfg, err = cfg.WithEnv(os.Getenv)
s, err := setup.Build(cfg)
```

카운터와 패널의 세션은 모든 서버가 공유하는 Redis(임의의 `contracts.Cache`: Get, TTL을 받는 Set, Delete)에, 테이블은 PostgreSQL에 두는 예입니다.

```go
s, err := setup.Build(setup.Config{
	Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn},
	Counters: setup.StoreConfig{Driver: "cache", Cache: redisCache},
	Panel: setup.PanelConfig{
		SecretKey: os.Getenv("SHIELDON_PANEL_SECRET_KEY"),
		Sessions:  setup.StoreConfig{Driver: "cache", Cache: redisCache},
	},
})
```

SQL 드라이버를 전혀 쓰지 않고 환경 변수만으로 `file` 드라이버를 쓸 수도 있습니다: `SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon`.

명령줄 도구도 같은 구성(`--config <file.json>`과 환경 변수)을 읽습니다. `shieldon migrate`는 테이블을 만들고, `shieldon admin`은 구성이 정한 위치에서 패널의 계정을 관리합니다. 이 도구는 SQL 드라이버를 링크하지 않으므로 `memory`와 `file` 드라이버만 열 수 있습니다. SQL 데이터베이스라면 드라이버를 링크하고 연결을 넘겨 주는 작은 프로그램을 앱 쪽에 만들어 그 안에서 `setup.Command`를 실행하세요.

```go
func main() { // myapp-shieldon migrate; myapp-shieldon admin create alice
	conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	// The configuration the app's server builds, the same variables
	// included (SHIELDON_DB_PREFIX names the same tables).
	cfg, err := setup.Config{Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn}}.WithEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	command := &setup.Command{Config: &cfg, Name: "myapp-shieldon", Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	os.Exit(command.Run(context.Background(), os.Args[1:]))
}
```

`Config`를 지정하면 명령은 환경 변수를 직접 읽지 않습니다. 서버가 빌드에 쓰는 것을 그대로 넘겨 주세요. 터미널(`os.Stdin`)에서는 `shieldon admin`과 마찬가지로 에코를 끈 채 비밀번호를 두 번 묻고, 파이프로 넘기면 첫 줄이 비밀번호가 됩니다.

## 관리자 패널(프리뷰)

`panel` 패키지는 PHP 패키지의 관리자 패널을 제공합니다. 같은 React 프런트엔드(빌드되어 패키지에 컴파일되어 있으므로 Node가 전혀 필요 없습니다)와, 단계적으로 갖춰 가는 같은 API이며, 그 내용은 [contracts/panel](../contracts/panel/README.md)에 설명되어 있습니다. 이 프리뷰가 제공하는 것은 각 페이지, 로그인(비밀번호를 입력한 뒤, 2단계 인증이 켜져 있으면 TOTP 코드나 복구 코드를 입력하며, 계약에 정해진 로그인 제한이 적용됩니다), sudo 모드, 계정 페이지(비밀번호, 2단계 인증 설정, 복구 코드), 그리고 읽기 전용인 대시보드, 규칙, 로그, 감사 로그, 사용자, 설정, 시스템, 엣지 방화벽(제공자별 차단 목록, 연결 테스트, 엣지 네트워크의 주소 범위), 규칙 컴포넌트 페이지(파이프라인, 순서 검사, 샘플 요청의 드라이 런, 스캐너 프로브와 그 테스터)입니다. 패널에서 규칙, 설정, 컴포넌트, 계정을 변경하는 기능과 나머지 페이지는 다음 단계에서 제공됩니다. 페이지는 PHP 패키지가 아니라 이 포트를 설명합니다. 이 포트의 구성과 코드, `SHIELDON_*` 변수와 `shieldon migrate`를 15개 언어 모두로 안내합니다([PANEL.md](../PANEL.md)의 "The frontend's own words" 참고). MCP 서버와 REST API는 아직 이 포트에 없으며, 페이지에도 그렇게 표시됩니다.

첫 Owner가 생기기 전까지 로그인 페이지에는 PHP 패키지의 명령(`php artisan shieldon:admin create`)이 그대로 표시됩니다. 이 문구는 프런트엔드가 직접 쓰는 것이며, 이 포트의 명령은 아래의 `shieldon admin create`입니다.

패널에는 자체 계정이 있으며, 파일(`panel.FileAccountStore`), 앱의 SQL 데이터베이스(`panel.SQLAccountStore`, `shieldon_panel_users` 테이블), 또는 임의의 `panel.AccountStore`에 보관합니다. 첫 Owner는 웹이 아니라 반드시 명령줄에서 만드세요.

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --config /etc/myapp/shieldon.json # where the configuration keeps them
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

(`shieldon admin password alice`는 새 비밀번호를 설정하고, `reset-2fa`는 2단계 인증을 끄며, `list`는 계정 목록을 보여 줍니다. 계정은 구성이 정한 위치("저장소 선택하기" 참고)나 `--accounts`로 지정한 파일에 있으며, 후자의 기본값은 `$SHIELDON_PANEL_ACCOUNTS`입니다.) `setup.Build`가 반환하는 값의 `Panel` 메서드는 구성된 저장소 위에 패널을 만듭니다. 직접 만드는 방법은 다음과 같습니다.

```go
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/terrylinooo/shieldon.go/panel"
)

func main() {
	p, err := panel.New(panel.Options{
		SecretKey:    []byte(os.Getenv("SHIELDON_PANEL_KEY")), // 32 random bytes or more
		Accounts:     panel.NewFileAccountStore("/var/lib/myapp/panel-accounts.json"),
		CookieSecure: true, // served over HTTPS
	})
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(p.Path()+"/", p) // /shieldon/...
	mux.Handle(p.Path(), p)     // /shieldon
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

페이지들은 `panel.Options.Firewall`에서 방화벽 정보를 읽습니다. 미들웨어가 쓰는 것과 같은 `Rules`, `Logs`, `Settings`, `EdgeState`, 그리고 방화벽이 실행하는 단계의 `Catalog`를 넘기세요. 그래야 패널이 방화벽의 실제 동작을 보여 주고, 패널의 순서와 스위치도 적용됩니다. `setup.Build`의 `PanelOptions`는 이 네 저장소, `Catalog`(`Shieldon.Firewall`이 실행하는 `Shieldon.Catalog`), `Environment`(앱이 비워 둔 각 필드. 앱 자체의 `Environment.Checks`는 구성의 검사 다음에 실행됩니다)를 구성에서 채웁니다. `TrustedEdge`와 엣지의 주소 범위는 방문자 팩토리(`trusted_proxies`, `Shieldon.Visitors`)에서, `TrustedBots`는 카탈로그가 실행하는 신뢰할 수 있는 크롤러 단계에서 가져옵니다. 나머지는 앱만 알 수 있으므로 앱이 설정합니다: `Disabled`, `LogsDisabled`, `CaptchaDrivers`, `EdgeHTTP`.

```go
cfg.TrustedProxies.Preset = enums.TrustedEdgeCloudflare // or SHIELDON_TRUSTED_PROXY_PRESET
s, err := setup.Build(cfg) // cfg.Firewall.Stages: the stages, see "The stages the firewall runs"
shield, err := middleware.New(s.Firewall(), middleware.Options{Visitors: s.Visitors})
admin, err := s.Panel() // the same visitor factory: the Edge firewalls page shows its preset

// The edge sync: soon after each ban while edge.sync_on_change is on
// (give events to the actions and the firewall), and from the app's
// scheduled job.
onChange := admin.EdgeSyncOnChange(0) // panel.DefaultEdgeSyncDelay
events := dispatch.New(dispatch.On(onChange.Handle))
onChange.Events = events
results, err := admin.SyncEdge(ctx, events)
```

시스템 페이지는 설치 환경을 Go의 관점에서 설명합니다. Go 버전과 플랫폼, `SHIELDON_*` 환경 변수, 데이터 종류별 보관 위치, 그리고 상태 점검(데이터베이스가 응답하는지, 각 저장소를 읽을 수 있는지, 저장된 자격 증명을 열 수 있는지, 파이프라인의 순서, 엣지 방화벽, 로그인할 수 있는 Owner가 있는지)입니다. 감사 로그는 모든 로그인과 계정 변경을 기록하며, 메모리(최신 10000건) 또는 `shieldon_panel_audit` 테이블(`panel.SQLAuditStore`, 인터넷에서 접근할 수 있는 패널용)에 보관합니다. `Prune(ctx, before)`는 오래된 항목을 삭제합니다.

프록시나 로드 밸런서 뒤에서는 미들웨어의 방문자 팩토리를 패널에도 넘기세요(`Options.Visitors`). 그래야 로그인 제한과 마지막 로그인 기록에 클라이언트의 주소가 남습니다. 서버가 여러 대라면 계정과 세션을 모든 서버가 볼 수 있는 곳, 즉 앱의 데이터베이스에 두고 카운터도 공유하세요(`Options.Counters`).

```go
d, err := sqlstore.NewDatabase(db, enums.DialectMySQL, sqlstore.DefaultPrefix) // db: your *sql.DB and driver
err = panel.SQLSchema(d).Create(ctx) // shieldon_panel_users, _sessions, _files, _audit
p, err := panel.New(panel.Options{
	SecretKey:       key, // the same on every server
	Accounts:        panel.NewSQLAccountStore(d),
	Sessions:        panel.NewSQLSessionStore(d, nil), // or panel.NewCacheSessionStore over a shared cache
	TwoFactorPolicy: panel.NewSQLTwoFactorPolicy(d),
	Audit:           panel.NewSQLAuditStore(d),
})
```

`shieldon admin`은 `file`과 `memory` 드라이버, 그리고 계정 파일을 열 수 있습니다. 계정을 SQL에 둔다면 드라이버를 링크한 프로그램에서 `setup.Command`(위 참고)를 실행하거나, `SQLAccountStore` 위에서 `panel.AdminCommand`를 실행하세요. [PANEL.md](../PANEL.md)는 프런트엔드를 PHP 저장소에서 복사하고 빌드하고 검사하는 방법, PHP와 다른 점, 그리고 계약의 테스트 케이스와 스크린샷을 재현하는 방법을 설명합니다.

## 문서

[문서 목차](https://terrylinooo.github.io/shieldon.go/ko/guide/)에서 각 가이드를 소개합니다. API 레퍼런스는 [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go)에 있습니다.

- **시작하기**: [설치](https://terrylinooo.github.io/shieldon.go/ko/guide/installation.html), [작동 방식](https://terrylinooo.github.io/shieldon.go/ko/guide/how-it-works.html), [구성](https://terrylinooo.github.io/shieldon.go/ko/guide/configuration.html), [미들웨어](https://terrylinooo.github.io/shieldon.go/ko/guide/middleware.html), [프레임워크](https://terrylinooo.github.io/shieldon.go/ko/guide/frameworks.html).
- **보호**: [규칙 컴포넌트](https://terrylinooo.github.io/shieldon.go/ko/guide/rule-components.html), [허니팟](https://terrylinooo.github.io/shieldon.go/ko/guide/honeypot.html), [스캐너 프로브](https://terrylinooo.github.io/shieldon.go/ko/guide/scanner-probes.html), [다른 사이트를 위해 보낸 요청 차단하기](https://terrylinooo.github.io/shieldon.go/ko/guide/cross-site-bans.html), [JavaScript 쿠키](https://terrylinooo.github.io/shieldon.go/ko/guide/javascript-cookie.html), [CAPTCHA 드라이버](https://terrylinooo.github.io/shieldon.go/ko/guide/captcha.html).
- **운영**: [알림](https://terrylinooo.github.io/shieldon.go/ko/guide/alerts.html), [엣지 방화벽](https://terrylinooo.github.io/shieldon.go/ko/guide/edge-firewalls.html), [저장소](https://terrylinooo.github.io/shieldon.go/ko/guide/storage.html), [여러 서버에서 실행하기](https://terrylinooo.github.io/shieldon.go/ko/guide/several-servers.html), [알려진 제한 사항](https://terrylinooo.github.io/shieldon.go/ko/guide/known-limitations.html).
- **미들웨어 너머**: [확장하기](https://terrylinooo.github.io/shieldon.go/ko/guide/extending.html), [미들웨어 없이 사용하기](https://terrylinooo.github.io/shieldon.go/ko/guide/without-middleware.html).
- **포팅**: [PORTING.md](../PORTING.md)는 모든 PHP 파일을 대응하는 Go 파일과 연결하고, PHP와 의도적으로 다르게 만든 부분을 모두 나열합니다. [PANEL.md](../PANEL.md)는 관리자 패널에 대해 같은 내용을 다룹니다.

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
