# 엣지 방화벽 {#edge-firewalls}

[전체 문서](README.md)

Shieldon은 누구를 차단할지 결정하고, 엣지 방화벽(Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF)은 그렇게 차단된 클라이언트를 서버에 도달하기 전에 드롭할 수 있습니다. `edge` 패키지는 영구 차단을 엣지로 푸시합니다. 클라우드 SDK는 필요하지 않습니다. 드라이버는 임의의 `*http.Client`를 통해 각 프로바이더의 REST API와 통신하며, 요청 서명도 직접 처리합니다(AWS SigV4, Google 서비스 계정 JWT, Azure 클라이언트 자격 증명).

- [푸시되는 대상](#what-is-pushed)
- [동기화 실행](#running-the-sync)
- [프로바이더](#providers)
- [엣지 뒤에서의 실제 클라이언트 IP](#the-real-client-ip-behind-an-edge)

## 푸시되는 대상 {#what-is-pushed}

- **영구 차단과 수동 차단**: 모든 수동 차단(만료 기한 유무와 관계없음), 영구 차단으로 격상된 임시 차단, 단계가 요청한 무기한 차단이 푸시됩니다. 단계가 만료 기한을 두고 요청한 차단은 푸시되지 않습니다.
- **임시 차단은 애플리케이션에 남습니다**. 방화벽은 이러한 방문자에게 챌린지를 보내고, 방문자가 CAPTCHA를 풀면 차단이 해제됩니다. 엣지에서 드롭된 클라이언트는 결코 이렇게 할 수 없습니다.
- **수동 차단이 먼저, 그다음 최근 차단 순으로 상한까지** (`NewDesiredBlocklist`의 `maxEntries`) 푸시되므로 자동 차단이 수동 차단의 자리를 차지하는 일은 없습니다. 상한은 프로바이더의 한도 이내로 유지하세요.

항목의 주소가 특수 용도 대역(사설, 루프백, 링크 로컬, CGNAT, 문서용, 멀티캐스트, 예약), `edge.NewSafety`에 전달한 `neverBlock` 목록(서버, 로드 밸런서, 사무실), IP 허용 목록(`allowed`), 또는 신뢰할 수 있는 크롤러 단계가 검증한 크롤러(`trustedBotRule.IsVerified`를 `NewSafety`의 세 번째 인수로 전달)와 하나라도 겹치면 그 항목은 절대 푸시되지 않습니다.

## 동기화 실행 {#running-the-sync}

매 실행마다 프로바이더의 목록을 읽어 그곳에 있어야 할 차단과 비교한 뒤 차이를 적용합니다. 따라서 해제되거나 만료된 차단은 목록에서 빠지고, 실패한 실행이나 장애, 수동 편집도 다음 실행에서 바로잡힙니다. Shieldon은 자신이 넣지 않은 항목을 모두 제거하므로 **Shieldon 전용 목록을 따로 마련하고**, 하나의 WAF 규칙으로 이 목록을 차단하세요. 동기화는 cron에서 예를 들어 5분마다 실행하고, 요청 경로에서는 절대 실행하지 마세요:

```go
ctx := context.Background()
var ruleStore rules.RuleRepository // your rule store

safety, err := edge.NewSafety([]string{"198.51.100.10", "2001:db8::10"}, []string{"127.0.0.1"}, nil)
if err != nil {
	log.Fatal(err)
}
desired, err := edge.NewDesiredBlocklist(ruleStore, safety, 5000)
if err != nil {
	log.Fatal(err)
}
providers := edge.FromSettings(edge.NewHTTPSender(nil), map[string]any{
	"cloudflare_api_token":  os.Getenv("SHIELDON_CLOUDFLARE_API_TOKEN"),
	"cloudflare_account_id": os.Getenv("SHIELDON_CLOUDFLARE_ACCOUNT_ID"),
	"cloudflare_list_id":    os.Getenv("SHIELDON_CLOUDFLARE_LIST_ID"),
}, nil, nil)
sync, err := edge.NewSync(desired, providers)
if err != nil {
	log.Fatal(err)
}
dryRun := len(os.Args) > 1 && os.Args[1] == "--dry-run"
for _, result := range sync.Run(ctx, dryRun) {
	fmt.Println(result.Summary())
}
```

- `Run`은 전체가 실패하는 일이 없습니다. 각 프로바이더의 `edge.SyncResult`가 무엇이 변경되었는지, 실패했다면 그 이유를 알려 주며, 자격 증명은 가려집니다. `dryRun`(드라이 런)은 차이를 계산만 하고 아무것도 변경하지 않습니다.
- 목록 하나당 동기화는 한 번에 하나만 실행하세요.
- `actions.SyncEdge`는 같은 동기화를 실행하고, 각 결과를 엣지 상태 저장소(`sqlstore.NewEdgeStateRepository`)에 기록한 뒤 `events.EdgeSynced`를 디스패치합니다. `actions.KeepOffEdge`는 저장된 `edge.never_block` 설정에 대역을 추가합니다.

## 프로바이더 {#providers}

`edge.FromSettings`는 환경 변수에서 넘어오는 형태 그대로의 평면 설정으로 드라이버를 만듭니다. 설정이 모두 비어 있는 프로바이더는 제외되고, 설정은 되어 있지만 형식이 잘못된 프로바이더는 제외된 뒤 보고됩니다. 아래의 설정 단계와 한도는 각 프로바이더의 것이며, 관련 링크는 PHP 프로젝트의 [엣지 방화벽 가이드](https://terrylinooo.github.io/shieldon/3.x/edge-firewalls.html#providers)에 있습니다.

### Cloudflare {#cloudflare}

계정 수준의 **IP 목록** 하나를 사용하며, 각 존(zone)의 **WAF 사용자 지정 규칙** 하나가 이 목록을 참조합니다.

1. 계정에 IP 유형의 사용자 지정 목록을 만듭니다(예: `shieldon_bans`). 다른 용도로는 사용하지 마세요.
2. 존에 WAF 사용자 지정 규칙을 추가합니다. 표현식은 `ip.src in $shieldon_bans`, 액션은 Block입니다.
3. 해당 계정에 대해 **Account Filter Lists Edit** 권한 하나만 가진 API 토큰을 만듭니다.
4. `cloudflare_api_token`, `cloudflare_account_id`, `cloudflare_list_id`를 설정합니다.

IP 목록은 IPv4는 /8부터 /32까지, IPv6는 /12부터 /128까지의 대역을 받습니다. 모든 사용자 지정 목록을 합친 목록 항목 수 한도는 Free, Pro, Business 플랜에서 10,000개, Enterprise 플랜에서 500,000개입니다.

### AWS WAF {#aws-waf}

**IP 세트** 두 개(`IPV4` 하나, `IPV6` 하나)를 사용하며, 각 세트는 웹 ACL의 Block 규칙이 참조합니다.

1. 웹 ACL이 있는 리전에 IP 세트를 만듭니다(CloudFront의 경우 `us-east-1`에서 범위 `CLOUDFRONT`). 다른 용도로는 사용하지 마세요.
2. 웹 ACL에 규칙을 추가합니다. 각 세트에 대한 "IP set" 일치 조건, 액션은 Block입니다.
3. 두 세트의 ARN에 대해 `wafv2:GetIPSet`과 `wafv2:UpdateIPSet`만 허용된 동기화용 IAM 자격(identity)을 만듭니다.
4. `aws_access_key_id`, `aws_secret_access_key`, `aws_region`, `aws_ipv4_set_name`과 `aws_ipv4_set_id`, `aws_ipv6_set_name`과 `aws_ipv6_set_id`, 그리고 `aws_scope`(기본값인 `REGIONAL` 또는 `CLOUDFRONT`)를 설정합니다. 임시 자격 증명을 사용한다면 `aws_session_token`도 설정합니다.

IP 세트당 주소는 10,000개까지이므로 상한은 IP 버전별로 10,000개 이내로 유지하세요. 중국 리전과 격리 리전은 거부됩니다.

### Google Cloud Armor {#google-cloud-armor}

Network Security **주소 그룹**(IPv4 하나, IPv6 하나)을 사용하며, 전역 백엔드 보안 정책의 거부 규칙 하나가 이를 참조합니다. Cloud Armor Enterprise가 필요합니다.

1. Network Security API를 사용 설정합니다.
2. `gcloud network-security address-groups create`로 그룹을 만듭니다(`--type IPv4` 또는 `IPv6`, `--purpose CLOUD_ARMOR`, 그리고 `--capacity` 지정).
3. 거부 규칙을 추가합니다: `evaluateAddressGroup('shieldon-v4', origin.ip) || evaluateAddressGroup('shieldon-v6', origin.ip)`.
4. `networksecurity.addressGroups.get`, `networksecurity.addressGroups.update`, `networksecurity.operations.get` 권한만 가진 커스텀 역할로 서비스 계정과 JSON 키를 만듭니다.
5. `google_credentials`(JSON 키 또는 키가 담긴 파일의 경로), `google_ipv4_group` 및/또는 `google_ipv6_group`, 그리고 선택적으로 `google_project_id`와 `google_location`(`global`)을 설정합니다.

### Azure WAF {#azure-waf}

**Front Door** 또는 **Application Gateway** WAF 정책에서 `IPMatch` 조건을 사용하는 사용자 지정 규칙입니다. 드라이버는 우선순위 90부터 시작하는 `ShieldonBans1`, `ShieldonBans2`, ... 이름의 규칙을 관리하며, 정책의 나머지 규칙은 모두 읽은 그대로 둡니다.

1. 정책에서 `azure_first_priority`부터 `azure_first_priority + azure_max_rules - 1`까지의 우선순위를 비워 두세요.
2. Entra ID에 클라이언트 시크릿과 함께 앱을 등록하고, 해당 서비스 주체(service principal)에 이 정책에 한해서만 정책 유형의 `read` 및 `write` 권한을 부여합니다.
3. `azure_tenant_id`, `azure_client_id`, `azure_client_secret`, `azure_subscription_id`, `azure_resource_group`, `azure_policy_name`, `azure_policy_type`(기본값인 `front_door` 또는 `application_gateway`)을 설정합니다.

Front Door에서 드라이버는 클라이언트가 위조할 수 없는 주소인 `SocketAddr`를 기준으로 일치시킵니다. 클라이언트 주소는 `X-Azure-SocketIP`를 읽는 `httpx.ForEdge(enums.TrustedEdgeAzure, ...)`로 읽어서 규칙과 방화벽이 같은 주소를 보도록 하세요. Application Gateway의 `IPMatch`는 IPv4만 받습니다.

## 엣지 뒤에서의 실제 클라이언트 IP {#the-real-client-ip-behind-an-edge}

엣지 뒤에서는 연결이 엣지에서 들어오므로 모든 차단이 엣지의 주소에 걸리게 됩니다. 방문자는 `httpx.ForEdge`로 만드세요([미들웨어](middleware.md#behind-a-cdn-or-a-load-balancer) 참고). 엣지의 헤더는 연결이 엣지의 공개 대역이나 직접 지정한 프록시에서 들어올 때만 읽히며, `X-Forwarded-For`는 오른쪽부터 차례로 따라갑니다.

대역 목록은 공개 날짜와 함께 모듈에 포함되어 배포됩니다. 더 최신 대역을 쓰려면 예약 작업에서 가져온 뒤(Cloudflare와 AWS는 대역을 공개합니다. `httpx.EdgeSource`가 URL을 제공하고 `httpx.ParseEdgeRanges`가 응답을 읽습니다), `httpx.WriteEdgeRanges`로 모든 서버가 읽는 디렉터리에 기록하고 `httpx.LoadEdgeRanges`로 불러오세요. AWS Application Load Balancer는 공개된 대역이 없으므로 해당 서브넷을 프록시 목록에 추가하세요.
