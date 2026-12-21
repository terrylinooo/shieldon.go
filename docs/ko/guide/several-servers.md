# 여러 서버에서 실행하기 {#running-on-several-servers}

[전체 문서](README.md)

Shieldon은 단일 프로세스에서도, 로드 밸런서 뒤에 있는 여러 앱 서버, VM 또는 컨테이너에서도 똑같이 동작합니다. 단, 아래에 설명하는 상태를 서로 공유해야 합니다. 이 페이지에서는 각 상태가 어디에 저장되는지, 무엇을 공유해야 하는지, 공유하지 않으면 어떤 문제가 생기는지, 그리고 여러 서버에서 예약 작업을 실행하고 프록시를 신뢰하도록 설정하는 방법을 설명합니다.

단일 프로세스에서는 이 중 아무것도 필요하지 않으며 인메모리 저장소로 충분합니다([저장소](storage.md#in-memory)).

## 요약 {#in-short}

로드 밸런서 뒤에서는 모든 서버가 규칙 저장소, 카운터 저장소, CAPTCHA 시크릿, 트랩 파일을 공유해야 합니다. 그렇지 않으면 각 서버가 따로 카운트하므로, 요청을 여러 서버에 분산하는 클라이언트는 제한에 걸리지 않고 빠져나갈 수 있습니다. 예약 작업(정리, 엣지 동기화, 알림 요약)은 한 서버에서만 실행하세요.

미들웨어는 고루틴을 시작하지 않고 자체 상태도 보관하지 않으며, 단계는 여러분이 전달한 저장소에 상태를 보관하므로 그 밖에 공유할 것은 없습니다.

## 상태별 저장 위치 {#what-state-lives-where}

| 상태 | 저장 위치 | 공유 방법 |
|---|---|---|
| 규칙(차단, 허용, 임시 차단과 그 차단 격상 시도 횟수) | 규칙 저장소 `sqlstore.NewRuleRepository`(`<prefix>rules`) | 데이터베이스 |
| 로그 | 로그를 기록하는 경우 로그 저장소 `sqlstore.NewLogRepository`(`<prefix>logs`) | 데이터베이스 |
| 런타임 설정, 단계 순서와 켜기/끄기 상태 | 설정 저장소 `sqlstore.NewSettingsRepository`(`<prefix>settings`) | 데이터베이스. 설정이 바뀌면 각 서버가 단계를 다시 구성해야 합니다 |
| 엣지 동기화 상태(마지막 실행, 보관 중인 항목) | `sqlstore.NewEdgeStateRepository`(`<prefix>edge_syncs`, `<prefix>edge_entries`) | 데이터베이스 |
| 필터 카운터(빈도, 쿠키, 리퍼러, 세션), 차단 전까지 집계한 프로브, 동시 접속 방문자, 사용된 CAPTCHA 토큰, 슬라이더의 실패 한도, 신뢰할 수 있는 크롤러의 조회 예산, 알림 빈도 제한 | 카운터 저장소(`contracts.CounterStore`): `sqlstore.NewCounterStore` 또는 `cachestore.NewCounterStore` | 데이터베이스 또는 공유 캐시 |
| 신뢰할 수 있는 크롤러 규칙과 rDNS 규칙의 DNS 응답 | 임의의 `contracts.Cache` 위에서 동작하는 `dns.CachedResolver` | 필요 없음. 서버별 캐시는 다시 조회할 뿐입니다 |
| 세션 ID(세션 필터가 이를 기준으로 카운트) | 여러분의 세션 쿠키. 카운트는 카운터 저장소에 있습니다 | 모든 서버가 같은 방식으로 읽는 세션 ID |
| CAPTCHA 토큰 | 드라이버의 시크릿으로 서명되어 방문자의 폼에 포함 | 모든 서버에서 같은 시크릿 |
| 슬라이더 배경 이미지의 축소본 | 프로세스 내부 및 각 서버 로컬 디스크의 `SliderOptions.CacheDirectory` | 필요 없음. 각 서버가 이미지를 한 번씩 디코딩합니다 |
| 허니팟 트랩 파일 | `honeypot.NewTrapFile`이 읽는 파일로, 앱과 함께 배포 | 배포. 모든 서버가 같은 파일을 받습니다 |

이미지, 작업 증명(Proof of Work), 슬라이더 CAPTCHA는 세션에 아무것도 저장하지 않습니다. 토큰은 방문자의 IP에 대해 서명되고 카운터 저장소에 사용됨으로 표시되므로, 한 서버가 발급한 토큰을 다른 서버가 받아들이려면 모든 서버가 같은 시크릿과 같은 카운터 저장소를 사용해야 합니다. reCAPTCHA와 Turnstile은 프로바이더 측에서 검증합니다.

## 공유해야 하는 항목 {#what-must-be-shared}

- 규칙, 설정, 엣지 상태를 위한 **하나의 데이터베이스**. `sqlstore.NewSchema(db).Create(ctx)`는 모든 서버가 시작할 때마다 실행하지 말고, 배포 단계에서 릴리스당 한 번만 실행하세요.
- **하나의 카운터 저장소**. 공유 데이터베이스 위의 `sqlstore.NewCounterStore`는 정확합니다. 공유 Redis나 Memcached 위의 `cachestore.NewCounterStore`(작은 `contracts.Cache` 어댑터 사용)는 더 빠르지만, 캐시에는 원자적 증가 연산이 없으므로 두 서버가 동시에 카운트하면 가끔 카운트가 누락될 수 있습니다. `storage/filecache`는 한 머신의 프로세스끼리만 공유됩니다.
- 모든 서버에서 **같은 CAPTCHA 시크릿**(`captcha.NewImageCaptcha(secret, ...)` 및 그 밖의 자체 호스팅 드라이버). 시크릿은 코드에 넣지 말고 별도로 보관하세요.
- 엣지 자격 증명을 설정 테이블에 저장하는 경우 **같은 `SecretBox` 키**(`settings.NewAESGCMBox`).

## 공유하지 않으면 생기는 문제 {#what-breaks-when-it-is-not}

- **서버별 카운터**(`storage.NewInMemoryCounterStore` 또는 서버마다 따로 둔 캐시). 각 서버가 따로 카운트합니다. 요청을 N대의 서버에 분산하는 공격자는 필터에 걸리기 전까지 제한의 N배를 보낼 수 있습니다. 또한 한 서버에서 이미 사용된 CAPTCHA 토큰이 다른 서버에서 다시 받아들여지고, 각 서버가 신뢰할 수 있는 크롤러 조회 예산을 따로 소비합니다.
- **서버별 규칙**(`storage.NewInMemoryRuleRepository`). 한 서버에서 만든 차단은 그 서버에서만 유지되고, CAPTCHA를 풀어도 한 서버에서만 차단이 해제됩니다.
- **서버마다 다른 CAPTCHA 시크릿**. 한 서버에서 서명한 토큰을 다른 서버가 거부하므로, 답이 다른 서버에 도달한 방문자는 챌린지에 실패합니다.
- **다시 구성하지 않은 채 변경된 설정**. 방화벽은 설정을 보관하지 않으므로, 설정이 바뀌어도 단계를 다시 구성하지 않는 서버는 이전 설정을 계속 사용합니다. 변경을 수행한 서버에서는 `events.SettingsUpdated`를 수신하고, 나머지 서버는 타이머나 직접 구현한 메시지로 다시 불러오도록 하세요.

## 예약 작업 {#scheduling}

각 예약 작업은 cron, Kubernetes CronJob 또는 직접 구현한 리더 선출 방식을 통해 한 서버에서만 실행하세요.

- 정리(`actions.PruneExpired`, SQL 카운터 저장소의 `Prune`): 예를 들어 매일 실행합니다. [저장소](storage.md#scheduled-clean-up)를 참고하세요.
- 엣지 동기화(`edge.Sync` 또는 `actions.SyncEdge`): 예를 들어 5분마다 실행합니다. 목록당 한 번에 하나의 동기화만 실행하세요. [엣지 방화벽](edge-firewalls.md#running-the-sync)을 참고하세요.
- 알림 요약(`send.Flush(ctx)`): 빈도 제한 윈도우마다 최소 한 번 실행하며, 요청 처리 시와 같은 방식으로 구성합니다. [알림](alerts.md#the-throttle)을 참고하세요.

## 로드 밸런서와 엣지 뒤에서의 신뢰할 수 있는 프록시 {#trusted-proxies-behind-a-load-balancer-and-an-edge}

로드 밸런서 뒤에서는 모든 요청이 로드 밸런서에서 오는 것으로 보입니다. `Options.Visitors`에서 `httpx.NewVisitorFactory`로 로드 밸런서(그 주소 또는 서브넷)를 신뢰하도록 설정하세요. 로드 밸런서 앞에 Cloudflare 같은 엣지도 있다면 `httpx.ForEdge`를 사용하세요. 그러면 클라이언트 주소를 엣지의 헤더에서 읽고 로드 밸런서는 건너뜁니다. AWS Application Load Balancer는 공개된 주소 대역이 없으므로 서브넷을 직접 나열하세요. 자세한 내용은 [미들웨어](middleware.md#behind-a-cdn-or-a-load-balancer)를 참고하세요.

## 참고 {#see-also}

- [저장소](storage.md): 저장소와 그 계약(contract).
- [설치](installation.md#behind-a-cdn-or-a-load-balancer).
