# Uç güvenlik duvarları {#edge-firewalls}

[Tüm dokümantasyon](README.md)

Kimin yasaklanacağına Shieldon karar verir; bir uç güvenlik duvarı (Cloudflare, AWS WAF, Google Cloud Armor, Azure WAF) bu istemcileri sunucunuza ulaşmadan düşürebilir. `edge` paketi kalıcı yasaklamaları oraya gönderir. Hiçbir bulut SDK'sı gerekmez: sürücüler sağlayıcıların REST API'leriyle herhangi bir `*http.Client` üzerinden konuşur ve isteklerini kendileri imzalar (AWS SigV4, Google'ın hizmet hesabı JWT'si, Azure'un istemci kimlik bilgileri).

- [Neler gönderilir](#what-is-pushed)
- [Senkronizasyonu çalıştırma](#running-the-sync)
- [Sağlayıcılar](#providers)
- [Bir ucun arkasında istemcinin gerçek IP adresi](#the-real-client-ip-behind-an-edge)

## Neler gönderilir {#what-is-pushed}

- **Kalıcı yasaklamalar ve manuel yasaklamalar**: süreli ya da süresiz her manuel yasaklama, kalıcıya yükseltilmiş geçici yasaklamalar ve bir aşamanın süresiz olarak istediği yasaklamalar. Bir aşamanın süreli olarak istediği yasaklama gönderilmez.
- **Geçici yasaklamalar uygulamada kalır.** Güvenlik duvarı bu ziyaretçilere doğrulama (challenge) sunar ve CAPTCHA'yı çözmek yasaklamayı kaldırır; uçta düşürülen bir istemci ise bunu hiçbir zaman yapamaz.
- **Önce manuel yasaklamalar, ardından en yenileri, bir üst sınıra kadar** (`NewDesiredBlocklist` fonksiyonunun `maxEntries` değeri); böylece otomatik yasaklamalar hiçbir zaman manuel bir yasaklamanın yerini almaz. Üst sınırı sağlayıcının limiti içinde tutun.

Bir girdi; özel amaçlı bir aralıkla (özel, loopback, link-local, CGNAT, dokümantasyon, multicast, ayrılmış), `edge.NewSafety` fonksiyonuna verdiğiniz `neverBlock` listesiyle (sunucularınız, yük dengeleyicileriniz, ofisiniz), IP izin listesiyle (`allowed`) ya da güvenilir tarayıcılar aşamasının doğruladığı bir tarayıcıyla herhangi bir adresi paylaşıyorsa asla gönderilmez (`trustedBotRule.IsVerified` değerini `NewSafety` fonksiyonuna üçüncü argüman olarak verin).

## Senkronizasyonu çalıştırma {#running-the-sync}

Her çalıştırma sağlayıcının listesini okur, orada olması gereken yasaklamalarla karşılaştırır ve farkı uygular; böylece kaldırılan ve süresi dolan yasaklamalar listeden çıkar, başarısız bir çalıştırma, bir kesinti ya da elle yapılan bir düzenleme de bir sonraki çalıştırmada düzeltilir. Shieldon listeye kendisinin koymadığı her şeyi kaldırır, bu yüzden **Shieldon'a kendine ait bir liste verin** ve bu listeyi tek bir WAF kuralıyla engelleyin. Senkronizasyonu hiçbir zaman istek yolunda değil, cron'dan, örneğin beş dakikada bir çalıştırın:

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

- `Run` hiçbir zaman bütünüyle başarısız olmaz: her sağlayıcının `edge.SyncResult` değeri neyin değiştiğini ve hata durumunda nedenini, kimlik bilgileri gizlenmiş olarak bildirir. `dryRun` (deneme çalıştırması) farkı hesaplar ve hiçbir şeyi değiştirmez.
- Her liste için aynı anda yalnızca bir senkronizasyon çalıştırın.
- `actions.SyncEdge` aynı senkronizasyonu çalıştırır, her sonucu bir uç durum deposuna (`sqlstore.NewEdgeStateRepository`) kaydeder ve `events.EdgeSynced` olayını gönderir. `actions.KeepOffEdge`, kayıtlı `edge.never_block` ayarına aralıklar ekler.

## Sağlayıcılar {#providers}

`edge.FromSettings`, sürücüleri ortamdan geldikleri biçimdeki düz ayarlardan oluşturur; ayarlarının tümü boş olan bir sağlayıcı dışarıda bırakılır, ayarlanmış ancak hatalı biçimlendirilmiş olan bir sağlayıcı ise dışarıda bırakılır ve raporlanır. Aşağıdaki kurulum adımları ve limitler her sağlayıcının kendisine aittir; bunların bağlantıları PHP projesinin [uç güvenlik duvarları kılavuzunda](https://terrylinooo.github.io/shieldon/3.x/edge-firewalls.html#providers) yer alır.

### Cloudflare {#cloudflare}

Her bölgede (zone) tek bir **WAF özel kuralı** tarafından kullanılan, hesap düzeyinde tek bir **IP listesi**.

1. Hesapta IP türünde özel bir liste oluşturun, örneğin `shieldon_bans`. Bu listeyi başka hiçbir şey için kullanmayın.
2. Bölgeye, ifadesi `ip.src in $shieldon_bans` ve eylemi Block olan bir WAF özel kuralı ekleyin.
3. O hesap için yalnızca **Account Filter Lists Edit** iznine sahip bir API token oluşturun.
4. `cloudflare_api_token`, `cloudflare_account_id` ve `cloudflare_list_id` değerlerini ayarlayın.

Bir IP listesi /8 ile /32 arasındaki IPv4 aralıklarını ve /12 ile /128 arasındaki IPv6 aralıklarını kabul eder. Tüm özel listelerdeki toplam liste öğesi sayısı: Free, Pro ve Business planlarında 10.000, Enterprise'da 500.000.

### AWS WAF {#aws-waf}

Biri `IPV4`, diğeri `IPV6` olmak üzere, her biri web ACL'nin bir Block kuralı tarafından referans verilen iki **IP kümesi** (IP set).

1. IP kümelerini web ACL'nin bölgesinde (Region) oluşturun (CloudFront için `us-east-1` içinde `CLOUDFRONT` kapsamı). Bu kümeleri başka hiçbir şey için kullanmayın.
2. Web ACL'ye bir kural ekleyin: her küme üzerinde "IP set" eşleşmesi, eylem Block.
3. Senkronizasyon için, iki kümenin ARN'leri üzerinde yalnızca `wafv2:GetIPSet` ve `wafv2:UpdateIPSet` izinlerine sahip bir IAM kimliği oluşturun.
4. `aws_access_key_id`, `aws_secret_access_key`, `aws_region`, `aws_ipv4_set_id` ile birlikte `aws_ipv4_set_name`, `aws_ipv6_set_id` ile birlikte `aws_ipv6_set_name` ve `aws_scope` (varsayılan olan `REGIONAL` ya da `CLOUDFRONT`) değerlerini ayarlayın. Geçici kimlik bilgileri kullanıyorsanız `aws_session_token` değerini de ayarlayın.

IP kümesi başına 10.000 adres: üst sınırı her IP sürümü için 10.000 içinde tutun. Çin ve izole bölgeler reddedilir.

### Google Cloud Armor {#google-cloud-armor}

Global bir backend güvenlik politikasının tek bir deny kuralı tarafından referans verilen Network Security **adres grupları** (biri IPv4, biri IPv6). Bu gruplar Cloud Armor Enterprise gerektirir.

1. Network Security API'yi etkinleştirin.
2. Grupları `gcloud network-security address-groups create` ile oluşturun (`--type IPv4` veya `IPv6`, `--purpose CLOUD_ARMOR`, bir `--capacity`).
3. Bir deny kuralı ekleyin: `evaluateAddressGroup('shieldon-v4', origin.ip) || evaluateAddressGroup('shieldon-v6', origin.ip)`.
4. Yalnızca `networksecurity.addressGroups.get`, `networksecurity.addressGroups.update` ve `networksecurity.operations.get` izinlerini içeren özel bir rolle bir hizmet hesabı ve bir JSON anahtarı oluşturun.
5. `google_credentials` (JSON anahtarı ya da onu içeren dosyanın yolu), `google_ipv4_group` ve/veya `google_ipv6_group` değerlerini, isteğe bağlı olarak da `google_project_id` ve `google_location` (`global`) değerlerini ayarlayın.

### Azure WAF {#azure-waf}

Bir **Front Door** ya da **Application Gateway** WAF politikasında `IPMatch` koşuluna sahip özel kurallar. Sürücü, 90'dan başlayan önceliklere sahip `ShieldonBans1`, `ShieldonBans2`, ... adlı kuralları yönetir ve politikadaki diğer tüm kuralları okuduğu haliyle bırakır.

1. Politikada `azure_first_priority` ile `azure_first_priority + azure_max_rules - 1` arasındaki öncelikleri boş tutun.
2. Entra ID'de istemci sırrına (client secret) sahip bir uygulama kaydedin ve bu uygulamanın hizmet sorumlusuna (service principal), yalnızca politika üzerinde, politika türünün `read` ve `write` izinlerini verin.
3. `azure_tenant_id`, `azure_client_id`, `azure_client_secret`, `azure_subscription_id`, `azure_resource_group`, `azure_policy_name` ve `azure_policy_type` (varsayılan olan `front_door` ya da `application_gateway`) değerlerini ayarlayın.

Front Door'da sürücü, istemcinin sahteleyemeyeceği adres olan `SocketAddr` ile eşleştirme yapar; istemciyi `X-Azure-SocketIP` başlığını okuyan `httpx.ForEdge(enums.TrustedEdgeAzure, ...)` ile okuyun, böylece kural ve güvenlik duvarı aynı adreste buluşur. Application Gateway'in `IPMatch` koşulu yalnızca IPv4 kabul eder.

## Bir ucun arkasında istemcinin gerçek IP adresi {#the-real-client-ip-behind-an-edge}

Bir ucun arkasında bağlantı uçtan gelir: her yasaklama ucun adresine düşerdi. Ziyaretçileri `httpx.ForEdge` ile oluşturun (bkz. [Middleware (ara yazılım)](middleware.md#behind-a-cdn-or-a-load-balancer)): ucun başlığı yalnızca bağlantı ucun yayımlanmış aralıklarından ya da listelediğiniz proxy'lerden geldiğinde okunur ve `X-Forwarded-For` sağdan başlanarak taranır.

Aralıklar, yayımlanma tarihleriyle birlikte modülle gelir. Daha güncel aralıklar kullanmak için bunları zamanlanmış bir görevden çekin (Cloudflare'in ve AWS'nin aralıkları yayımlanır; `httpx.EdgeSource` URL'yi verir, `httpx.ParseEdgeRanges` yanıtı okur), `httpx.WriteEdgeRanges` ile her sunucunun okuduğu bir dizine yazın ve `httpx.LoadEdgeRanges` ile yükleyin. Bir AWS Application Load Balancer'ın yayımlanmış aralıkları yoktur: alt ağlarını proxy'lere ekleyin.
