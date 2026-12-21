# Middleware (ara yazılım) {#the-middleware}

[Tüm dokümantasyon](README.md)

`github.com/terrylinooo/shieldon.go/middleware` paketi, güvenlik duvarını herhangi bir `net/http` handler'ının (işleyici) önünde çalıştırır. `middleware.New`, her Go router'ının (yönlendirici) kabul ettiği biçim olan bir `func(http.Handler) http.Handler` döndürür; bkz. [Framework'ler](frameworks.md). Bu sayfa şunları ele alır: middleware'in her kararla ne yaptığı, seçenekleri, bir proxy arkasında istemcinin adresi, oturumlar, sayfalar ve görünümleri ve bir depo çöktüğünde neler olduğu.

- [Ne yapar](#what-it-does)
- [Seçenekler](#options)
- [Bir CDN veya yük dengeleyici arkasında](#behind-a-cdn-or-a-load-balancer)
- [Oturumlar](#sessions)
- [Sayfalar](#the-pages)
- [Güvenlik duvarı karar veremediğinde](#when-the-firewall-cannot-decide)
- [Yanıttan sonra uyarılar](#alerts-after-the-response)

## Ne yapar {#what-it-does}

Güvenlik duvarını başlangıçta bir kez oluşturun ([Kurulum](installation.md#protect-your-routes) sayfası eksiksiz bir program gösterir), ardından handler'ınızı sarın:

```go
shield, err := middleware.New(firewall, middleware.Options{
	Captcha:    image,
	Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
})
if err != nil {
	log.Fatal(err)
}
http.ListenAndServe(":8080", shield(mux))
```

Middleware her istek için `Visitor` nesnesini oluşturur, onu güvenlik duvarından geçirir ve karara göre davranır:

| Karar | Yanıt |
|---|---|
| allow | İsteği handler'ınız karşılar. |
| challenge | 403 ve CAPTCHA formunu içeren bir sayfa. Form aynı URL'ye geri gönderilir; doğru bir cevap ziyaretçinin geçici yasaklamasını kaldırır, sayaçlarını sıfırlar ve ziyaretçiyi istediği URL'ye yönlendirir (303). Yanlış bir cevap, bunu belirterek formu yeniden gösterir. |
| deny | 403 ve engelleme sayfası; engellemenin ne zaman biteceğini bildiren `Retry-After` ile birlikte. |
| queue | 503 ve engelleme sayfası ("site yoğun"). |

CAPTCHA olmadan (`Options.Captcha` nil), doğrulama (challenge) sunulan ziyaretçi engelleme sayfasını alır. Sayfalar `Cache-Control: no-store` ve `X-Content-Type-Options: nosniff` ile gönderilir.

Kararın görünür bağlamında `retry_after` (`inspection.ContextRetryAfter`, herhangi bir tamsayı türü) bulunduğu her durumda `Retry-After` gönderilir: süreli bir yasaklama bu değeri sağlar, dolayısıyla başlık 403 sayfalarıyla da bilerek gönderilir: geçici bir yasaklama sona erer ve bu, istemcilerin "daha sonra tekrar gel" anlamında zaten okuduğu başlıktır. Yerleşik çevrimiçi sınırı (`filters.SessionLimitFilter`) ziyaretçiyi yalnızca sıradaki konumuyla kuyruğa alır, bu nedenle onun 503 yanıtında `Retry-After` yoktur; kuyruğa alan kendi aşamanız bu başlığı ekleyebilir. Dahili neden kodları (`minutely_limit` gibi) asla gösterilmez: bir kazıyıcıya (scraper) hangi sınıra takıldığını söylerler.

## Seçenekler {#options}

Yalnızca güvenlik duvarı zorunludur. Güvenlik duvarı nil olduğunda veya `Challenges` olmadan bir CAPTCHA verildiğinde `New`, `middleware.ErrInvalidOptions` hatasını saran bir hata döndürür.

| Seçenek | Varsayılan | Ne yapar |
|---|---|---|
| `Visitors` | güvenilir proxy yok | Ziyaretçiyi oluşturur; bkz. [aşağıda](#behind-a-cdn-or-a-load-balancer). |
| `SessionID` | oturum yok | Oturum filtreleri için isteğin oturum kimliğini döndürür. |
| `Captcha` | yok | Doğrulama sunulan ziyaretçinin çözdüğü CAPTCHA; bkz. [CAPTCHA sürücüleri](captcha.md). |
| `Challenges` | yok | Cevapları denetleyen bir `middleware.ChallengeResolver`: `actions.NewResolveChallenge(...)` ya da onu saran kendi yazdığınız bir resolver. `Captcha` ile birlikte zorunludur. |
| `FormOptions` | İngilizce, nonce yok | İstek başına CAPTCHA'nın dili, sayfanın CSP nonce'u ve çevrilmiş metinler. |
| `Render` | `middleware.DefaultRender` | Engelleme ve doğrulama sayfalarını yazar. |
| `Alerts` | yok | `alerts.DeferredAlerts`: isteğin yasaklama uyarıları, handler'ınız döndükten ve yanıt boşaltıldıktan (flush) sonra gönderilir. |
| `Skip` | yok | true döndürdüğünde isteği denetlemeden geçirir (bir sağlık denetimi, kendi yönetim sayfalarınız). |
| `FailOpen` | false | Denetlenemeyen bir isteği geçirir; bkz. [aşağıda](#when-the-firewall-cannot-decide). |
| `MaxFormBytes` | 64 KiB | Okunacak en büyük cevap gövdesi. |
| `Logger` | `slog.Default()` | Ters giden her şeyi alır: bir depo, bir CAPTCHA, bir sayfa. |

Middleware hiçbir goroutine başlatmaz ve kendine ait bir durum tutmaz: sayaçlar, yasaklamalar ve kullanılmış CAPTCHA token'ları aşamalara verdiğiniz depolarda bulunur. Bu nedenle eşzamanlı kullanım için güvenlidir ve bu depoları paylaşan birden fazla sunucuda aynı şekilde çalışır ([Depolama](storage.md)).

## Bir CDN veya yük dengeleyici arkasında {#behind-a-cdn-or-a-load-balancer}

Varsayılan olarak istemci `r.RemoteAddr` değeridir. Bir proxy arkasında her istek proxy'den gelir: her yasaklama proxy'ye, dolayısıyla herkese düşer. Middleware'e hangi proxy'lere güveneceğini söyleyin:

```go
// Your own load balancers (addresses or CIDR ranges): the client is read
// from X-Forwarded-For, walking from the right past the trusted hops.
visitors, err := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})

// Behind an edge: its published ranges (shipped with the module) and your
// own proxies are trusted, and the client is read from the edge's header.
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})

shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

| Uç | Okunan başlık |
|---|---|
| `TrustedEdgeCloudflare` | `CF-Connecting-IP` |
| `TrustedEdgeAWS` | `X-Forwarded-For` (CloudFront'un kaynak sunucuya bakan aralıkları) |
| `TrustedEdgeGoogle` | `X-Forwarded-For`, yük dengeleyicinin kendi adresi hariç |
| `TrustedEdgeAzure` | `X-Azure-SocketIP` (istemcinin yazabildiği `X-Azure-ClientIP` asla okunmaz) |

Bir başlık yalnızca bağlantı güvenilir bir adresten geldiğinde okunur; böylece sunucuya doğrudan ulaşan bir istemci kendi adresini kendisi belirleyemez. Paketle gelenlerden daha güncel uç aralıkları kullanmak için bunları zamanlanmış bir görevden `httpx.WriteEdgeRanges` ile yazın, `ranges := httpx.LoadEdgeRanges(edge, directory)` ile okuyun ve `&ranges` değerini `ForEdge`'in ikinci argümanı olarak verin. Ayrıntılar [Uç güvenlik duvarları](edge-firewalls.md#the-real-client-ip-behind-an-edge) sayfasındadır.

Shieldon'un önüne bir router'ın "gerçek IP" middleware'ini (Chi'nin `middleware.RealIP` gibi) koymayın: bu middleware `r.RemoteAddr` değerini herhangi bir istemcinin gönderebileceği başlıklardan yeniden yazar.

## Oturumlar {#sessions}

Oturum filtreleri (`filters.MultiSessionFilter`, `filters.SessionLimitFilter`) oturum kimliğine göre sayar. Middleware'e bu kimliği oturum kütüphanenizden veya bir çerezden okuyan bir fonksiyon verin:

```go
SessionID: func(r *http.Request) string {
	if c, err := r.Cookie("session_id"); err == nil {
		return c.Value
	}
	return ""
},
```

Çerezi oturum middleware'i ayarlıyorsa, bu middleware Shieldon'unkinden önce çalışmalıdır. Oturumu olmayan bir istek her seferinde yeni bir oturum olarak sayılır, bu yüzden frekans filtresini oturum filtrelerinin önünde tutun.

## Sayfalar {#the-pages}

`DefaultRender`, `html/template` ile sade İngilizce sayfalar yazar. Sitenizin görünümü ve dilleri için bir `RenderFunc` verin:

```go
var pages = template.Must(template.ParseFS(templates, "shieldon/*.html"))

Render: func(w io.Writer, page middleware.Page) error {
	if page.Challenge {
		return pages.ExecuteTemplate(w, "challenge.html", page)
	}
	return pages.ExecuteTemplate(w, "blocked.html", page)
},
```

Bir `Page`; durum kodunu, kararı, ziyaretçiyi, `Retry` (son cevap başarısız oldu), `RetryAfter` (saniye cinsinden veya 0), `Lang`, `Nonce` alanlarını ve doğrulama sayfası için CAPTCHA'nın `Form` ve `Styles` alanlarını tutar:

- `Form`, gizli bir `middleware.ChallengeField` (`shieldon_challenge`) input'u ve bir gönder düğmesiyle birlikte `<form method="post">` içine yerleştirilir. CAPTCHA tarafından kaçışlanmış (escape) HTML'dir; `html/template` içinde bunu `template.HTML(page.Form)` ile dönüştürün.
- `Styles` (kaydırmalı bulmacanın stilleri), sayfanın `<head>` bölümündeki bir `<style>` içine, varsa nonce ile birlikte yerleştirilir (`template.CSS(page.Styles)`).
- Ziyaretçiye yalnızca `page.Verdict.VisibleContext()` (beklenecek süre, kuyruktaki konum) değerini gösterin; kurallarınızı açığa çıkarabilecek `Context()` veya `Detail()` değerlerini asla göstermeyin.

`FormOptions`, istek başına CAPTCHA'nın dilini (`zh_TW` gibi `Locale`), sayfanın CSP nonce'unu ve CAPTCHA'nın metinlerini ayarlar; aynı dil ve nonce sayfaya da aktarılır. Başarısız olan bir render günlüğe kaydedilir ve aynı durum koduna sahip düz metin bir sayfayla değiştirilir.

## Güvenlik duvarı karar veremediğinde {#when-the-firewall-cannot-decide}

İstek denetlenemediğinde (veritabanı çöktüğünde, ziyaretçi oluşturulamadığında) hata günlüğe kaydedilir ve ziyaretçi 503 alır: güvenlik duvarı kapalı kalır (fail-closed), tıpkı PHP sürümünün hatanın isteği durdurmasına izin vermesi gibi. `FailOpen: true` ise bu tür istekleri handler'ınıza geçirir; depolar kesintideyken siteyi ayakta tutar, ancak bunun bedeli kesinti süresince hiçbir korumanın olmamasıdır.

`FailOpen` doğrulamayı kapsamaz. Formunu çizemeyen bir CAPTCHA ya da bir cevap denetlenirken başarısız olan bir kural deposu günlüğe kaydedilir ve `FailOpen` ne olursa olsun 503 ile yanıtlanır: orada açık kalmak (fail-open), doğrulama sunulan bir ziyaretçinin doğrulamayı atlamasına izin verirdi. Bir cevap denetlenirken ulaşılamayan bir CAPTCHA sağlayıcısı (reCAPTCHA, Turnstile) yanlış cevap sayılır, bu yüzden ziyaretçi formu 403 ile yeniden görür.

## Yanıttan sonra uyarılar {#alerts-after-the-response}

`Options.Alerts`, dinleyicileri güvenlik duvarının dağıtıcısında (dispatcher) bulunan bir `alerts.DeferredAlerts` olarak ayarlandığında, bir isteğin yasaklama uyarıları bekletilir ve handler'ınız döndükten sonra gönderilir. Bir isteğin gönderilecek uyarıları olduğunda middleware önce yanıtı boşaltır (flush); böylece isteğiyle yasaklamaya yol açan ziyaretçi, Slack veya Telegram çağrılmadan önce sayfasını almış olur (PHP de aynı nedenle `fastcgi_finish_request()` çağırır). Boşaltma yapamayan bir `ResponseWriter` arkasında (`http.Flusher` arayüzünü gizleyen ve `Unwrap` yöntemi olmayan bir sarmalayıcı), istemci kanalları bekler. Bkz. [Uyarılar](alerts.md).

## Ayrıca bkz. {#see-also}

- [Framework'ler](frameworks.md): Gin, Echo, Chi ve diğerlerinde middleware.
- [Middleware olmadan](without-middleware.md): kendi yazdığınız bir handler.
- [Nasıl çalışır](how-it-works.md): aşamalar ve kararlar.
