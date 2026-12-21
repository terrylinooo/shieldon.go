# 설치 {#installation}

[전체 문서](README.md)

이 페이지는 Go 애플리케이션에 Shieldon을 설치하는 방법을 설명합니다. 요구 사항, 모듈 설치, 테이블 생성, 라우터를 감싸는 미들웨어, CDN 또는 로드 밸런서 뒤에서의 클라이언트 주소, 예약된 정리 작업, 동작을 빠르게 확인하는 방법, 그리고 업데이트 후 할 일을 다룹니다.

## 요구 사항 {#requirements}

- Go 1.24 이상.
- 서드파티 모듈 불필요: Shieldon은 표준 라이브러리에만 의존합니다.
- 규칙(차단 및 허용), 카운터, 로그를 저장할 데이터베이스: `database/sql`과 직접 임포트한 드라이버(예: `modernc.org/sqlite`, `github.com/go-sql-driver/mysql`, `github.com/jackc/pgx/v5/stdlib`)를 통해 MySQL(또는 MariaDB), PostgreSQL 또는 SQLite를 사용합니다. 단일 프로세스라면 대신 모든 데이터를 인메모리로 보관할 수 있습니다([저장소](storage.md#in-memory)).
- 여러 서버에서 실행한다면 모든 서버가 공유하는 저장소가 필요합니다. [여러 서버에서 실행하기](several-servers.md)를 참고하세요.

## 모듈 설치 {#install-the-module}

```sh
go get github.com/terrylinooo/shieldon.go
```

임포트 경로는 `github.com/terrylinooo/shieldon.go`이며, 루트 패키지 이름은 `shieldon`입니다. API 레퍼런스는 [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go)에 있습니다.

## 테이블 생성 {#create-the-tables}

`sqlstore.NewSchema(db).Create(ctx)`는 `sqlstore.NewDatabase`에 지정한 테이블 접두사로 테이블을 생성합니다. 설치할 때 실행하고, 업데이트 후에도 다시 실행하세요. 누락된 부분만 추가하고 나머지는 그대로 둡니다. 테이블은 PHP 프로젝트와 이름과 컬럼이 같으므로 PHP 서비스와 Go 서비스가 테이블을 공유할 수 있습니다. 자체 마이그레이션 도구를 사용한다면 `Schema.Statements()`가 SQL을 반환합니다.

## 라우트 보호 {#protect-your-routes}

저장소, 단계, 방화벽은 시작 시 한 번만 생성하고, 라우터 전체를 미들웨어로 감싸세요.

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

- 파이프라인은 지정한 순서대로 단계를 실행합니다. 규칙을 먼저, 그다음 필터를 두세요. [작동 방식](how-it-works.md#the-inspection-pipeline)에 PHP 프로젝트가 제공하는 순서대로 모든 단계가 나열되어 있으며, [구성](configuration.md)에서 각 단계의 옵션을 확인할 수 있습니다.
- 이 예제에서는 `127.0.0.1`이 IP 허용 목록에 있으므로 해당 머신 자체에서 보낸 요청은 더 이상 검사되지 않습니다. 로컬에서 제한을 시험해 보려면 이 항목을 빼세요.
- 개별 라우트가 아니라 라우터 전체를 감싸세요. [스캐너 프로브](scanner-probes.md)와 [허니팟](honeypot.md)은 어떤 라우트도 처리하지 않는 경로에 대한 요청을 잡아냅니다. [프레임워크](frameworks.md)에서 Chi, Gorilla, Echo, Gin, Fiber 예제를 볼 수 있습니다.
- 방화벽은 실패 시 차단(fail closed)합니다. 저장소가 다운되면 방문자는 503을 받습니다([미들웨어](middleware.md#when-the-firewall-cannot-decide)).

## CDN 또는 로드 밸런서 뒤에서 {#behind-a-cdn-or-a-load-balancer}

기본적으로 클라이언트는 `r.RemoteAddr`입니다. 프록시 뒤에서는 모든 요청이 프록시에서 오므로 모든 차단이 프록시에, 즉 모든 사용자에게 적용됩니다. 프록시 뒤에서 서비스를 공개하기 전에 `httpx.NewVisitorFactory`(자체 프록시) 또는 `httpx.ForEdge`(Cloudflare, AWS, Google, Azure)로 만든 `Options.Visitors`를 전달하세요.

```go
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
if err != nil {
	log.Fatal(err)
}
shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

[미들웨어](middleware.md#behind-a-cdn-or-a-load-balancer)에 각 엣지와 해당 엣지에서 읽는 헤더가 나열되어 있습니다.

## 정리 작업 예약 {#schedule-the-clean-up}

만료된 차단, 오래된 로그, 만료된 카운터는 요청 처리 중에 삭제되지 않습니다. 예약 작업을 통해 한 서버에서 정리 작업을 실행하세요. 예를 들어 매일 실행합니다.

```go
retention := 30 // days of logs to keep; nil keeps them all
if _, err := actions.NewPruneExpired(ruleStore, logStore, clk, nil).Prune(ctx, &retention); err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
```

`logStore`는 `sqlstore.NewLogRepository(db)`입니다. [저장소](storage.md#scheduled-clean-up)를 참고하세요.

## 설정 확인 {#check-the-setup}

허용 목록에서 `127.0.0.1`을 빼고 `SHIELDON_CAPTCHA_SECRET`에 시크릿을 지정한 상태로 프로그램을 시작한 다음, 1초 안에 요청을 여섯 번 보내세요.

```sh
for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/; done
```

처음 다섯 번은 `200`을 응답하고, 여섯 번째 요청은 `403`과 CAPTCHA 페이지를 받습니다. 이후 1시간 동안 모든 요청이 같은 응답을 받으며, 브라우저에서 CAPTCHA를 풀면 해제됩니다. 해당 주소는 규칙 테이블에 임시 차단으로 기록됩니다.

## Shieldon 업데이트 후 {#after-updating-shieldon}

해당 릴리스의 [CHANGELOG.md](../../../CHANGELOG.md)를 읽은 다음 `sqlstore.NewSchema(db).Create(ctx)`를 다시 실행하세요(새 릴리스에 필요한 부분을 추가합니다). 모든 서버는 같은 버전을 실행해야 합니다. 테이블과 카운터를 공유하기 때문입니다.

## 참고 {#see-also}

- [작동 방식](how-it-works.md): 단계, 판정, 차단.
- [미들웨어](middleware.md): 옵션, 세션, 페이지.
- [구성](configuration.md): 각 단계의 옵션과 런타임 설정.
