# 스캐너 프로브 {#scanner-probes}

[전체 문서](README.md)

취약점 스캐너는 모든 사이트에서 같은 경로를 시도합니다. `/.env`, `/.git/config`, `/wp-login.php`, `/phpmyadmin/`, `/backup.sql`, 웹 셸의 이름 등이 그렇습니다. `checks.ProbeRule`은 이러한 요청을 거부하고 계속 시도하는 클라이언트를 차단합니다.

## 설정하기 {#setting-it-up}

```go
// The shipped groups without those you switch off, your own first.
groups := append([]probes.ProbeGroup{{Name: "custom", Patterns: []string{"/old-admin/"}}},
	probes.Groups([]string{probes.PHPFilesGroup, "devices"})...)
catalogue, err := probes.NewProbeCatalogue(groups, []string{"/blog/wp-content/"}) // exceptions
if err != nil {
	log.Fatal(err)
}
routes, err := probes.NewStaticAppRoutes([]string{"/info.php", "/admin/"}) // paths your app serves
if err != nil {
	log.Fatal(err)
}
config := checks.DefaultProbeConfig() // a day's ban at the third probe within 10 minutes
config.Routes = routes
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), probeRule /* ... */)
// The counter store counts the probes before the ban, an IPv6 client by its /64.
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)))
```

![스캐너 프로브가 방화벽에 도달하는 방식: 미들웨어가 라우터 전체를 감싸므로 라우팅 여부와 관계없이 모든 요청이 라우팅 전에 검사됩니다. 스캐너 프로브 단계는 카탈로그에 있는 경로를 403으로 거부하고 10분 안에 세 번째 프로브가 들어오면 차단하며, ProbeConfig.Routes에 나열된 경로는 항상 핸들러에 도달합니다.](../../images/probes.svg)

이 단계는 자신에게 도달한 요청만 볼 수 있는데, 대부분의 프로브는 어떤 라우트도 처리하지 않는 경로를 노립니다. 따라서 개별 라우트가 아니라 라우터 전체를 [미들웨어](middleware.md)로 감싸세요.

## 동작 방식 {#what-it-does}

프로브 경로에 대한 요청은 메서드와 관계없이 거부되며(사유 `scan_probe`), 클라이언트가 `BanWindow`초 안에 이러한 요청을 `BanAfter`회 보내면(기본값은 10분 안에 3회) `BanSeconds` 동안 차단됩니다(기본값은 하루이며, nil이면 영구 차단되고 이 경우 [엣지 방화벽](edge-firewalls.md)으로도 푸시됩니다). 이 횟수 기준은 오래된 링크를 한 번 따라온 사람만 봐주기 위한 것으로, 스캐너는 수십 번씩 시도합니다.

- 횟수는 `RequestedBans`에 전달한 카운터 저장소에 보관되므로, 저장소를 공유하면 여러 서버가 횟수도 공유합니다. 카운터 저장소가 없으면 첫 번째 프로브에서 바로 차단이 저장됩니다.
- 현재 윈도우와 직전 윈도우를 합산하므로, 윈도우 경계에 맞춰 프로브 속도를 조절하는 스캐너도 집계됩니다.
- 빈도 필터와 마찬가지로 IPv6 클라이언트는 네트워크 단위로 집계합니다.
- 차단은 `probe_ban`으로 [알림](alerts.md)이 전송됩니다.

## 카탈로그 {#the-catalogue}

`probes.DefaultGroups()`에는 그룹들이 들어 있으며 모듈과 함께 업데이트됩니다.

| 그룹 | 예시 |
|---|---|
| `dotfiles` | 모든 깊이의 `.env`, `.env.*`, `.git/`, `.svn/`, `.aws/`, `.ssh/`, `.htpasswd`, `.DS_Store`, `.idea/` |
| `wordpress` | `wp-login.php`, `xmlrpc.php`, `wp-config.php*`, `wp-admin/`, `wp-includes/`, `wp-content/plugins/` |
| `db_admin` | 모든 깊이의 `phpmyadmin*/`, `adminer*.php`, 루트 기준의 `/pma/`, `/adminer/` |
| `server_info` | `phpinfo.php`, `info.php`, `server-status` |
| `cms` | Drupal, Joomla, Magento, TYPO3 및 기타 CMS 경로 |
| `frameworks` | `_ignition/`, `telescope/`, `horizon/`, `_debugbar/`, `vendor/phpunit/`, 루트 기준의 `/actuator/` |
| `config_files` | `config.json`, `config.php.bak`, `web.config`, `docker-compose.yml`, `composer.json` |
| `backups` | `*.sql`과 그 압축 파일, `backup.zip`, `site.tar.gz`, 편집기 사본, 루트 기준의 `/backup/`, `/backups/` |
| `webshells` | `shell*.php`, `c99.php`, `wso*.php`, `alfa*.php` |
| `devices` | 라우터, VPN 게이트웨이, Exchange, Tomcat, WebLogic, Solr 경로 |
| `php_files` | 모든 `.php`, `.asp`, `.aspx`, `.jsp` URL. 기본적으로 꺼져 있음(`probes.DefaultOff()`) |

`probes.Groups(off)`는 지정한 그룹을 제외한 나머지 그룹을 반환합니다. Go 사이트는 `.php`를 제공하지 않으므로 보통 `php_files`를 켜도 됩니다. 이 경우 `probes.DefaultGroups()`를 그대로 전달하세요.

## 패턴 작성하기 {#writing-a-pattern}

| 패턴 | 일치 대상 |
|---|---|
| `/wp-login.php` | 루트 기준의 해당 경로. |
| `/wp-admin/` | 끝의 `/`: 해당 경로와 그 하위 전체. |
| `/*.sql` | `*`는 한 세그먼트 안의 임의 문자를 뜻합니다. |
| `**/.env` | 첫 세그먼트의 `**`는 모든 깊이에서 일치합니다. `/.env`와 `/api/.env` 모두 해당합니다. |

대소문자는 구분하지 않습니다. 패턴은 어떤 패턴도 모든 경로를 차지할 수 없도록 `*`와 `/`를 제외하고 최소 3자 이상이어야 하며 별표는 최대 8개까지 쓸 수 있습니다. 경로는 디코딩하고 정규화한 뒤 비교하므로 `/%2eenv`, `//.env`, `/x/../.env`, `/.ENV`, `/.env.`는 모두 `/.env`로 취급됩니다. `probes.NewProbeCatalogue`는 허용하지 않는 패턴에 대해 `*probes.InvalidProbePatternError`를 반환합니다.

## 앱의 라우트가 항상 우선합니다 {#a-route-of-your-app-always-wins}

앱이 제공하는 경로는 패턴과 관계없이 절대 프로브로 간주되지 않습니다. 라우트를 `probes.AppRoutes`(메서드 하나로, 경로에 응답하는 라우트가 있으면 그것을 반환) 형태로 `ProbeConfig.Routes`에 전달하세요. `probes.NewStaticAppRoutes`는 패턴으로 작성한 경로 목록을 받습니다. 무엇이든 응답하는 라우트(싱글 페이지 앱의 catch-all 등)는 목록에 넣으면 안 됩니다. 그러면 모든 프로브 경로가 "내 경로"가 되어 버리기 때문입니다. 내 경로이지만 앱의 어떤 라우트도 응답하지 않는 경로(앞단의 웹 서버가 제공하는 페이지, 유지하고 있는 오래된 링크 등)는 카탈로그의 예외에 넣으세요.

## 차단으로 이어지지 않는 요청 {#hits-that-do-not-ban}

[허니팟](honeypot.md#hits-that-do-not-ban)과 마찬가지입니다. 내부 주소는 거부되지만 차단되지는 않고, 수동 차단은 그대로 유지되며, 검증되지 않은 채 신뢰할 수 있는 크롤러의 사용자 에이전트를 사칭하는 클라이언트는 최대 10분 동안만 차단됩니다. 또한 다른 사이트를 위해 브라우저가 보낸 요청(누군가의 페이지에 있는, `/.env`를 가리키는 `<img>` 등)은 거부되지만 `BanCrossSite`가 true가 아니면 차단되지 않습니다([다른 사이트를 위한 요청 차단](cross-site-bans.md) 참고).

이 단계는 IP 규칙, 저장된 규칙, 신뢰할 수 있는 크롤러보다 뒤에 두세요. 자체 보안 스캐너로 사이트를 검사하기 전에는 먼저 해당 스캐너를 허용하세요.
