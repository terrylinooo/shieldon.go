# JavaScript çerezi {#the-javascript-cookie}

[Tüm dokümantasyon](README.md)

`filters.CookieFilter`, JavaScript çalıştırmayan istemcilere doğrulama (challenge) sunar. Bu sayfa filtreyi açmayı, çerezi ayarlayan betiği, hangi isteklerin çerezi taşıdığını (AJAX, tek sayfa uygulamalar, diğer ana bilgisayarlar, API istemcileri) ve filtrenin neleri durduramadığını ele alır. PHP projesinin varsayılan ayarlarında bu filtre kapalıdır.

## Açma {#turning-it-on}

1. Filtreyi oluşturun ve diğer filtrelerle birlikte kuralların ardından gelecek şekilde denetim hattına ekleyin:

   ```go
   cookieFilter, err := filters.NewCookieFilter(counters, clk, filters.DefaultCookieConfig())
   if err != nil {
   	log.Fatal(err)
   }
   pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), frequency, cookieFilter)
   ```

2. Filtrenin koruduğu her sayfanın `<head>` bölümüne, kendi betiklerinizden önce `cookieFilter.Script(nonce)` çıktısını yazdırın. `html/template` kullanıyorsanız bunu `template.HTML` olarak geçirin:

   ```go
   var page = template.Must(template.New("page").Parse(
   	`<!doctype html><html><head>{{.Cookie}}<script src="/app.js"></script></head><body>Hello</body></html>`))

   mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
   	// Pass your Content-Security-Policy nonce instead of "", if you have one.
   	page.Execute(w, map[string]any{"Cookie": template.HTML(cookieFilter.Script(""))})
   })
   ```

   Bu, çerezi 30 gün boyunca ayarlayan tek bir satır içi betik üretir:

   ```html
   <script>document.cookie="ssjd=1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>
   ```

Tarayıcı bundan sonra çerezi aynı ana bilgisayara giden her istekle birlikte gönderir; sayfadan yapılan `fetch` ve XHR çağrıları da buna dahildir, dolayısıyla bunlar da geçer. Çerez taşımayan istekler istemci başına sayılır: ilk ziyarette henüz çerez bulunmadığından `Window` saniye (bir saat) içinde bu türden `Limit` (5) isteğe izin verilir; bir sonrakine doğrulama sunulur ve istemci, doğrulama sunulan diğer tüm ziyaretçiler gibi yasaklanır. Çerezi değiştirmek için `CookieConfig.Name` ve `Value` alanlarını kullanın (harf, rakam, `_` ve `-` içeren düz belirteçler).

## AJAX ve API'ler {#ajax-and-apis}

Belirleyici olan isteğin AJAX olup olmadığı değil, istemcinin betiği çalıştırıp çalıştırmadığıdır:

| İstek | Çerez var mı? |
|---|---|
| Betiği yazdıran bir sayfadan yapılan `fetch` / XHR | Evet, aynı ana bilgisayarda. |
| HTML'ini Go kodunuzun üretmediği, aynı ana bilgisayardaki tek sayfa uygulama | Yalnızca uygulama çerezi kendisi ayarlarsa (aşağıya bakın). |
| Başka bir ana bilgisayardaki ön yüz (`api.example.com` adresini çağıran `app.example.com`) | Hayır: çerez yalnızca sayfanın ana bilgisayarı için ayarlanır. |
| curl, mobil uygulamalar, webhook'lar, diğer sunucular, API istemcileri | Hayır. |

Çerezi olmayan istemcilere `Limit` istekten sonra doğrulama sunulur ve bir API istemcisinin çözemeyeceği doğrulama sayfası gösterilir. Aşamalar middleware'in (ara yazılım) çalıştığı her isteğe uygulanır; bu nedenle bu tür istemcilere ait yollara, çerez filtresi içermeyen bir denetim hattından oluşturulmuş ayrı bir güvenlik duvarı verin:

```go
apiShield, err := middleware.New(shieldon.NewFirewall(apiPipeline, shieldon.WithTemporaryBans(bans)), middleware.Options{})
if err != nil {
	log.Fatal(err)
}
root := http.NewServeMux()
root.Handle("/api/", apiShield(api))
root.Handle("/", shield(site))
log.Fatal(http.ListenAndServe(":8080", root))
```

## Go tarafından üretilmeyen bir ön yüz {#a-front-end-not-rendered-by-go}

HTML'ini Go kodunuzun üretmediği bir ön yüz, ilk isteğinden önce aynı çerezi `CookieConfig` içindeki ad ve değerle kendisi ayarlar:

```js
document.cookie = 'ssjd=1; path=/; max-age=2592000; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');
```

## Neleri durdurmaz {#what-it-does-not-stop}

Çerez herhangi bir gizli bilgi taşımaz ve JavaScript tarafından yazıldığı için `HttpOnly` olamaz. Çerezi elle ayarlayan bir bot geçer: filtre yalnızca hiç betik çalıştırmayan istemcileri ayıklar; frekans filtresi ise herkesi saymaya devam eder.

## Ayrıca bkz. {#see-also}

- [Nasıl çalışır](how-it-works.md#filters): diğer filtreler.
- [CAPTCHA sürücüleri](captcha.md): doğrulama sunulan bir istemcinin gördükleri.
