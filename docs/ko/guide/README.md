# Shieldon for Go 문서 {#shieldon-for-go-documentation}

Go 애플리케이션용 웹 애플리케이션 방화벽(WAF)인 Shieldon for Go의 설치, 구성, 운영 가이드입니다. Shieldon for Go는 표준 라이브러리 외에 외부 의존성이 없는 `net/http` 미들웨어입니다. [설치](installation.md)와 [작동 방식](how-it-works.md)부터 읽으세요. 나머지 문서는 순서에 상관없이 읽어도 됩니다. 프로젝트 첫 페이지는 [README](../../../readmes/README.ko.md)이며, API 레퍼런스는 [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go)에 있습니다.

이 모듈은 Shieldon 3.x에서 프레임워크에 종속되지 않는 부분인 PHP 프로젝트의 Core를 Go로 포팅한 버전입니다. PHP 프로젝트의 관리자 패널, REST API, MCP 서버, Artisan 명령은 Laravel 통합에 속하므로 포팅하지 않았습니다. 다만 이들이 호출하는 액션과 설정은 포팅되어 있습니다.

## 시작하기 {#getting-started}

| 문서 | 다루는 내용 |
|---|---|
| [설치](installation.md) | 요구 사항, 모듈, 테이블, 라우터 감싸기, CDN 또는 로드 밸런서 뒤에서 클라이언트 주소 확인하기, 예약된 정리 작업, 업데이트. |
| [작동 방식](how-it-works.md) | 용어, 검사 파이프라인, 판정, 규칙, 필터, 차단, 이벤트. |
| [구성](configuration.md) | 각 단계의 옵션과 기본값, 런타임 설정, 액션, 페이지와 페이지 번역. |
| [미들웨어](middleware.md) | 미들웨어 옵션, 세션, 페이지, 실패 시 차단(fail closed) 또는 실패 시 허용(fail open), 응답 후 알림 전송. |
| [프레임워크](frameworks.md) | `net/http`, Chi, Gorilla, Echo, Gin, Fiber. |

## 보호 {#protection}

| 문서 | 다루는 내용 |
|---|---|
| [규칙 컴포넌트](rule-components.md) | 런타임에 단계 순서를 바꾸고 켜고 끄기, 순서 검사, 코드 없이 만든 컴포넌트, 요청 시험해 보기. |
| [허니팟](honeypot.md) | JavaScript 안에 숨겨 두고, 요청하는 클라이언트를 차단하는 미끼 URL. |
| [스캐너 프로브](scanner-probes.md) | 취약점 스캐너가 시도하는 경로를 거부하고, 계속 시도하는 클라이언트를 차단하기. |
| [다른 사이트를 위해 보낸 요청 차단하기](cross-site-bans.md) | 브라우저가 다른 사이트를 위해 보낸 요청을 기본적으로 차단하지 않는 이유와 이를 차단하도록 바꾸는 스위치. |
| [JavaScript 쿠키](javascript-cookie.md) | JavaScript를 실행하지 않는 클라이언트에 챌린지를 보내면서 AJAX 및 API 클라이언트는 계속 동작하게 하기. |
| [CAPTCHA 드라이버](captcha.md) | 이미지, 작업 증명(Proof of Work), 슬라이더 퍼즐, reCAPTCHA, Turnstile: 각각 무엇을 증명하며 어떤 비용이 드는지. |

## 운영 {#operations}

| 문서 | 다루는 내용 |
|---|---|
| [알림](alerts.md) | Slack, Discord, Telegram으로 보내는 차단 알림, 폭주 방지, 응답 후 전송. |
| [엣지 방화벽](edge-firewalls.md) | 영구 차단을 Cloudflare, AWS WAF, Google Cloud Armor 또는 Azure WAF로 푸시하기, 엣지 뒤에서 클라이언트 주소 읽기. |
| [저장소](storage.md) | SQL, 캐시, 인메모리 저장소와 예약된 정리 작업. |
| [여러 서버에서 실행하기](several-servers.md) | 어떤 상태가 어디에 저장되며 모든 서버가 무엇을 공유해야 하는지. |
| [알려진 제한 사항](known-limitations.md) | 알아 두어야 할 트레이드오프. |

## 미들웨어 너머 {#beyond-the-middleware}

| 문서 | 다루는 내용 |
|---|---|
| [확장하기](extending.md) | 직접 만드는 단계, CAPTCHA 드라이버, 설정, 저장소. |
| [미들웨어 없이 사용하기](without-middleware.md) | 직접 작성한 핸들러에서 판정을 직접 처리하고, 알림, 엣지 동기화, 정리 작업을 수동으로 연결하기. |

## 포팅 {#the-port}

[PORTING.md](../../../PORTING.md)는 PHP 프로젝트 Core의 모든 파일을 대응하는 Go 파일과 연결하고, PHP와 의도적으로 다르게 만든 점을 빠짐없이 나열합니다. [CHANGELOG.md](../../../CHANGELOG.md)에는 릴리스별 변경 사항이 정리되어 있습니다. Laravel 통합과 관리자 패널을 다루는 PHP 프로젝트 자체의 문서는 <https://terrylinooo.github.io/shieldon/3.x/>에 있습니다.
