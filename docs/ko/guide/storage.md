# 저장소 {#storage}

[전체 문서](README.md)

Shieldon은 네 가지 상태를 보관합니다. 규칙(차단 및 허용), 카운터(필터의 카운트, 사용된 CAPTCHA 토큰, 알림 빈도 제한), 로그, 설정입니다. 각 상태에는 하나의 계약(인터페이스)과 여러 저장소가 있습니다.

| 상태 | 계약 | 저장소 |
|---|---|---|
| 규칙 | `rules.RuleRepository` | `sqlstore.NewRuleRepository`, `storage.NewInMemoryRuleRepository` |
| 카운터 | `contracts.CounterStore` | `sqlstore.NewCounterStore`, 임의의 `contracts.Cache` 위에서 동작하는 `cachestore.NewCounterStore`, `storage.NewInMemoryCounterStore` |
| 로그 | `logs.Repository` | `sqlstore.NewLogRepository`, `storage.NewInMemoryLogRepository` |
| 설정 | `contracts.SettingsRepository` | `sqlstore.NewSettingsRepository`, `storage.NewInMemorySettingsRepository` |
| 엣지 동기화 상태 | `edge.StateRepository` | `sqlstore.NewEdgeStateRepository`, `storage.NewInMemoryEdgeStateRepository` |

## SQL {#sql}

`storage/sqlstore` 패키지는 `database/sql`을 통해 MySQL(및 MariaDB), PostgreSQL, SQLite에서 동작합니다. 원하는 드라이버를 직접 임포트하세요. 이 모듈은 어떤 드라이버도 임포트하지 않습니다.

```go
conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL")) // github.com/jackc/pgx/v5/stdlib
if err != nil {
	log.Fatal(err)
}
db, err := sqlstore.NewDatabase(conn, enums.DialectPostgreSQL, "shieldon_")
if err != nil {
	log.Fatal(err)
}
if err := sqlstore.NewSchema(db).Create(ctx); err != nil { // once, and after an upgrade
	log.Fatal(err)
}
```

테이블은 PHP 프로젝트의 테이블과 이름 및 컬럼이 같으므로 PHP 서비스와 Go 서비스가 테이블을 공유할 수 있습니다. 단, 한 가지 예외가 있습니다. 설정 테이블의 자격 증명은 각 측의 `SecretBox`(PHP에서는 Laravel의 encrypter, Go에서는 보통 `settings.AESGCMBox`)로 봉인되며, 봉인한 측만 열 수 있고 다른 측은 `settings.ErrUnreadableSecret`을 받습니다. 두 서비스가 설정 테이블을 공유한다면 양쪽 모두 열 수 있는 시크릿 박스(secretbox)를 지정하거나, 자격 증명을 정적 구성에 두세요([구성](configuration.md#run-time-settings)). 직접 사용하는 마이그레이션 도구가 있다면 `Schema.Statements()`로 SQL을 얻을 수 있습니다.

## 캐시 {#caches}

`storage/cachestore`는 `contracts.Cache`(`Get`, TTL을 받는 `Set`, `Delete`)를 구현한 어떤 캐시에든 카운터를 보관합니다. Redis나 Memcached를 감싸는 작은 어댑터만 있으면 충분합니다. 캐시에는 원자적 증가 연산이 없으므로 두 서버가 동시에 카운트하면 가끔 카운트가 누락될 수 있습니다. SQL 카운터 저장소는 정확합니다. `storage/filecache`는 로컬 디렉터리를 사용하는 `contracts.Cache`로, 한 머신의 여러 프로세스가 공유합니다.

## 인메모리 {#in-memory}

`storage.NewInMemory*` 저장소는 프로세스 안에 존재하므로 테스트나 단일 프로세스 환경에 적합합니다. 프로세스가 종료되면 규칙과 로그가 사라집니다.

## 여러 서버 {#several-servers}

로드 밸런서 뒤에서는 모든 서버가 규칙 저장소, 카운터 저장소, CAPTCHA 시크릿을 공유해야 합니다. 그렇지 않으면 각 서버가 따로 카운트하므로, 요청을 여러 서버에 분산하는 클라이언트가 제한을 빠져나갈 수 있습니다. [여러 서버에서 실행하기](several-servers.md)에서 어떤 상태가 어디에 있는지, 공유하지 않으면 무엇이 깨지는지 확인하세요.

## 예약 정리 {#scheduled-clean-up}

만료된 규칙, 오래된 로그, 만료된 카운터는 요청 처리 중이 아니라 예약된 작업에서 정리됩니다. 규칙과 로그는 `actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &days)`로, 카운터는 SQL 카운터 저장소의 `Prune(ctx)`로 정리합니다(인메모리 저장소는 스스로 정리하고, 캐시는 항목을 자동으로 만료시킵니다). [미들웨어 없이 사용하기](without-middleware.md#scheduled-clean-up)를 참고하세요.

## 참고 {#see-also}

- [여러 서버에서 실행하기](several-servers.md).
- [구성](configuration.md#run-time-settings): 설정 저장소.
- [확장하기](extending.md#other-stores-and-channels): 직접 만드는 저장소.
