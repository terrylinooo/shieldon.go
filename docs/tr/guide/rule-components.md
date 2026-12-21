# Kural bileşenleri {#rule-components}

[Tüm dokümantasyon](README.md)

PHP projesinin yönetim panelinde bir **Kural bileşenleri** sayfası bulunur. Bu sayfa denetim aşamalarını sıralar, açıp kapatır, her sırayı kaydedilmeden önce değerlendirir, kod yazmadan bileşenler oluşturur ve örnek bir isteği dener. Panelin kendisi Go sürümüne taşınmamıştır, ancak kullandığı her şey taşınmıştır: `pipeline` paketinde düzen, sıra denetimi ve deneme çalıştırması (dry run), `components` paketinde ise bileşenler bulunur. Bu sayfa, bunları kendi yönetim sayfanızdan, kendi CLI aracınızdan veya kendi dağıtım denetiminizden nasıl kullanacağınızı gösterir. Aşamaların kendileri için bkz. [Nasıl çalışır](how-it-works.md).

## Sıra nereden gelir {#where-the-order-comes-from}

Aşamaları kodunuz oluşturur ve varsayılan olarak bunlar sizin istediğiniz sırada çalışır. Bir `pipeline.Layout`, çalışma zamanında saklanan ayarları bunun üzerine uygular. Bunlar, yalnızca kodunuzdan farklı olanı tutan üç ayardır:

- `pipeline.order` (`pipeline.SettingOrder`): sıra. Yalnızca varsayılandan farklı olduğunda saklanır.
- `pipeline.enabled` ve `pipeline.disabled` (`SettingEnabled`, `SettingDisabled`): varsayılan durumlarının tersine açılan veya kapatılan aşamalar. Hiç açılıp kapatılmamış bir aşama kodunuzu izlemeye devam eder.

```go
// The stages your code builds, in the order you want by default.
configured := []inspection.Stage{ipRule, ruleList, userAgents, frequency}

entryOf := func(s inspection.Stage, enabled bool) pipeline.Entry {
	name := inspection.TypeName(s)
	source := enums.StageSourceApp
	if pipeline.IsBuiltin(name) {
		source = enums.StageSourceBuiltin
	}
	return pipeline.Entry{Stage: inspection.Describe(s), Source: source, Enabled: enabled, TypeName: name}
}
var entries, builtins []pipeline.Entry
for _, s := range configured {
	entries = append(entries, entryOf(s, true))
}
for _, s := range pipeline.BuiltinStages() {
	builtins = append(builtins, entryOf(s, false))
}
// What your admin page stored over it (pipeline.SettingOrder,
// SettingEnabled and SettingDisabled); the zero Stored is nothing.
layout, err := pipeline.Arrange(entries, builtins, nil, pipeline.Stored{})
if err != nil {
	log.Fatal(err)
}
fmt.Println(layout.IDs())
```

Bu kod her aşamayı yazdırır. Kodunuzun dışarıda bıraktığı aşamalar kapalı olarak görünür ve her biri, varsayılan sırada kendisinden önce gelen yerleşik aşamanın ardına yerleştirilir:

```text
[ip rule_list trusted_bots honeypot probes user_agent header rdns frequency cookie referer multi_session session_limit]
```

- Hiçbir şey saklanmamışsa yapılandırılan aşamalar kendi sıralarında çalışır.
- Saklanan bir sıra korunur. Sıra saklandıktan sonra eklenen bir aşama, varsayılan sırada kendisinden önce gelen aşamanın ardına yerleştirilir. Artık var olmayan bir aşama ise dışarıda bırakılır ve `layout.Unknown()` tarafından listelenir.
- `pipeline.disabled` içindeki bir aşama kapalı, `pipeline.enabled` içindeki bir aşama açıktır. Diğer aşamalar, kodunuz onları yapılandırıyorsa açıktır.

Saklanan değerleri ayarlarınızın `Strings` getter'ı ile bir `pipeline.Stored` içine okuyun ve denetim hattını açık olan aşamalardan oluşturun:

```go
// Build the pipeline from the stages switched on, in their order.
byID := map[string]inspection.Stage{}
for _, s := range configured {
	byID[inspection.Describe(s).ID] = s
}
var stages []inspection.Stage
for _, entry := range layout.Enabled() {
	if stage, ok := byID[entry.ID()]; ok {
		stages = append(stages, stage)
	}
}
p := inspection.NewInspectionPipeline(stages...)
```

Açık olduğu halde kodunuzun oluşturmadığı bir aşamanın (`configured` dışında bırakılmış yerleşik bir aşama) da orada oluşturulması gerekir; hangi aşama olduğunu `entry.TypeName` söyler. `layout.Reset()`, kodunuzun tek başına ortaya koyduğu düzeni verir; `layout.ToSettings()` ise bir düzeni saklamak için gereken ayarları verir.

## Sıra denetimi {#the-order-check}

`pipeline.Judge(layout, temporaryBans)` bir sırayı saklanmadan önce değerlendirir. Hata içeren bir sıra reddedilmelidir; uyarı içeren bir sıra ise uyarı gösterildikten sonra kabul edilir. Yalnızca ne olduklarını bildiren aşamalar ([`inspection.DescribedStage`](extending.md#describing-your-stage)) değerlendirilir.

```go
// Move the frequency filter above the IP rule: refused.
order := []string{"frequency", "ip", "rule_list", "user_agent"}
for _, id := range layout.IDs() {
	if !layout.IsEnabled(id) {
		order = append(order, id)
	}
}
next, err := layout.Rearranged(order, []string{"trusted_bots", "honeypot", "probes", "header", "rdns", "cookie", "referer", "multi_session", "session_limit"})
if err != nil {
	log.Fatal(err)
}
for _, finding := range pipeline.Judge(next, true) {
	fmt.Println(finding.Severity(), finding.Problem, finding.Stage, finding.Other)
}
```

```text
error allow_after_filter ip frequency
error allow_after_filter rule_list frequency
warning deny_after_filter user_agent frequency
```

Bazı kurallar, aşamanın ne yaptığına dair bildirdiklerine dayanarak her aşamaya uygulanır:

| Bulgu | Tür | Neden |
|---|---|---|
| `allow_after_filter`, `custom_allow_after_filter`: izin verebilen bir aşama bir filtrenin altında çalışıyor | Shieldon'un kendi aşamaları için hata, bir bileşen veya sizin yazdığınız bir aşama için uyarı | İçeri aldığı ziyaretçi önce sayılır ve doğrulamaya (challenge) tabi tutulabilir. |
| `deny_after_filter`: reddeden veya doğrulama sunan bir aşama (filtre olmayan ve izin veremeyen) bir filtrenin altında çalışıyor | uyarı | İstek önce sayılır; filtre de onun yerine isteğe doğrulama sunabilir veya istemciyi yasaklayabilir. |
| `costly_before_cheap`: izin veremeyen ve DNS sorgusu yapan bir aşama, reddeden daha ucuz bir aşamadan önce çalışıyor | uyarı | Ucuz aşamanın zaten reddedeceği istek de bir sorguya mal olur. |
| `nothing_enabled`: tüm aşamalar kapalı | uyarı | Her isteğe izin verilir. |

Diğer kurallar ise bir yöneticinin Shieldon'un kendi aşamalarından beklediği davranışı, bu aşamaların kimliklerine (id) göre korur:

| Bulgu | Tür | Neden |
|---|---|---|
| `manual_rules_shadowed`: saklanan kurallar (`rule_list`), IP kuralı dışında engelleyen bir aşamanın (filtre olmayan) altında çalışıyor | hata | İzin verilen bir adres yine de engellenebilir. |
| `bans_skipped`, `custom_bans_skipped`: IP kuralı dışında izin verebilen bir aşama, saklanan kuralların üstünde çalışıyor | güvenilir tarayıcılar için hata, bir bileşen veya sizin yazdığınız bir aşama için uyarı | Bu aşamanın içeri aldığı istemciler manuel ve geçici yasaklamaları atlar. |
| `allow_list_shadowed`: IP kuralı (`ip`), saklanan kurallar dışında engelleyen bir aşamanın altında çalışıyor | hata | IP kuralının izin listesi artık önceliğe sahip olmaz. |
| `bans_over_allow_list`: saklanan kurallar IP kuralının üstünde çalışıyor | uyarı | Bir yasaklama, IP izin listesinden önce gelir. |
| `custom_allow_before_ip`: izin verebilen bir bileşen veya sizin yazdığınız bir aşama IP kuralının üstünde çalışıyor | uyarı | Bu aşamanın içeri aldığı istemciler IP red listesini atlar. |
| `crawlers_blocked`: IP kuralı, saklanan kurallar ve yasaklama isteyen aşamalar dışında, engelleyen bir aşama (filtre olmayan) güvenilir tarayıcıların üstünde çalışıyor | uyarı | Bu aşamaya takılan gerçek bir arama motoru, doğrulanmadan önce engellenir. |
| `ban_before_allow`: yasaklama isteyen bir aşama (honeypot, tarayıcı yoklamaları), IP kuralı ve saklanan kurallar dışında izin verebilen bir aşamanın üstünde çalışıyor | uyarı | Alttaki aşamanın içeri alacağı istemci, örneğin güvenilir bir tarayıcı, bunun yerine yasaklanır. |
| `session_limit_unguarded`: çevrimiçi sınırı, üstünde frekans filtresi olmadan çalışıyor | uyarı | Çerezini bırakan bir bot her istekte yeni bir yer kapar. |
| `stored_rules_off`: geçici yasaklamalar açıkken saklanan kurallar kapalı | uyarı | Yasaklamalar saklanır ama hiçbir aşama bunları uygulamaz. |

Güvenlik duvarını gevşeten uyarılar (`custom_bans_skipped`, `custom_allow_before_ip`, `stored_rules_off`, `nothing_enabled`), kendi `enums.OrderProblem` değerleri üzerinde `NeedsConfirmation()` bildirir. PHP paneli bunları kaydetmeden önce parolayı yeniden sorar; sizin yönetim sayfanız da bir onay istemelidir.

Bu nedenle [honeypot](honeypot.md) ve [tarayıcı yoklamaları](scanner-probes.md#hits-that-do-not-ban) aşamalarını, varsayılan olarak olduğu gibi IP kuralının, saklanan kuralların ve güvenilir tarayıcıların altında tutun.

## Bir sırayı kaydetme {#saving-an-order}

`actions.NewArrangePipeline(update).Arrange(ctx, layout, order, disabled, temporaryBans)` yeni sırayı değerlendirir ve bir `actions.UpdateSettings` ([Yapılandırma](configuration.md#run-time-settings)) aracılığıyla saklar. Ardından artık geçerli olan düzeni uyarılarla birlikte döndürür. Hata içeren bir sıra, her bulguyu listeleyen bir `*pipeline.RefusedError` döndürür. Her aşamayı tam olarak bir kez anmayan bir sıra ise `pipeline.ErrInvalidArgument` değerini sarmalayan bir hata döndürür. Eylem `events.SettingsUpdated` olayını yayımlar; böylece sizin yazdığınız bir dinleyici denetim hattını yeniden oluşturabilir.

Aynı anda kaydeden iki kişi, denetimin ayrı ayrı hiçbirine izin vermeyeceği bir sırayı birlikte saklayabilir. Birden fazla yönetici veya sunucu aynı anda kaydedebiliyorsa `Arrange` çağrısını kendi kilidiniz (bir veritabanı veya Redis kilidi) altında çalıştırın.

## Kod yazmadan oluşturulan bileşenler {#components-built-without-code}

Bileşen, veriden oluşturulan bir aşamadır. Bir bileşen şunlardan oluşur: bir ad, amacına dair bir açıklama, bir ile 20 arasında koşul, isteğin bu koşulların tümünü mü yoksa herhangi birini mi karşılaması gerektiği ve istekle ne yapılacağı (izin ver, reddet veya doğrulama (challenge)). Bir koşul yolu, yöntemi, bir başlığı (gönderilmiş, eşittir, içerir), user agent'ı (içerir, eşittir) veya adresi (bir IPv4 ya da IPv6 aralığında) okur ve olumsuzlanabilir.

```go
condition, err := components.NewCondition(enums.ConditionFieldPath, enums.ConditionOperatorPrefix, "/admin", "", false)
if err != nil {
	log.Fatal(err)
}
office, err := components.NewCondition(enums.ConditionFieldIP, enums.ConditionOperatorInRange, "198.51.100.0/24", "", true)
if err != nil {
	log.Fatal(err)
}
component, err := components.NewComponent("Admin from the office only", "Denies /admin to everyone outside the office.",
	enums.ComponentMatchAll, enums.ComponentActionDeny, []*components.Condition{condition, office})
if err != nil {
	log.Fatal(err)
}
component, err = component.WithID(1) // the id your store gave it
if err != nil {
	log.Fatal(err)
}
adminOnly := components.NewStage(component) // stage id "component:1"
```

- `components.FromValues`, bir yönetim formunun gönderdiği biçimdeki çözülmüş JSON'dan bir bileşen okur. Bir alan hatalıysa o alanı belirten bir `*components.InvalidComponentError` döndürür (`conditions.2.value`).
- Bileşenleri, `components.Repository` arayüzünü uygulayan kendi deponuzda tutun; modül bunlar için bir tablo sağlamaz. Bileşenleri `pipeline.Arrange` fonksiyonuna üçüncü argüman olarak, `Source: enums.StageSourcePanel` ve kendi `Component` değerlerini taşıyan girdiler halinde verin. Böylece diğer aşamalar gibi sıralanabilir ve açılıp kapatılabilirler. Yeni bir bileşen kapalı başlar.
- Bir bileşenin engellediği istek, `custom_rule` nedeniyle ve ayrıntı alanında bileşenin adıyla günlüğe kaydedilir.

### Bir yol nasıl eşleşir {#how-a-path-is-matched}

- Bir isteğin yolu iki şekilde okunur: bir router (yönlendirici) tarafından eşleştirildiği haliyle (`Visitor.RouterPath`) ve `//`, `.` ile `..` daraltılarak çözümlenmiş haliyle (`Visitor.NormalizedPath`). Reddeden veya doğrulama sunan bir bileşen, koşulları bu iki okumadan herhangi birinde sağlandığında eşleşir; bu yüzden `/x/../admin`, `/admin` için yazılmış bir red kuralı tarafından yine engellenir. İzin veren bir bileşen ise yalnızca koşulları her iki okumada da sağlandığında eşleşir; bu yüzden `/x/../webhooks`, `/webhooks` için yazılmış bir izinden yararlanamaz. Olumsuzlanmış bir yol koşulu da aynı kuralı izler.
- Bir koşulun yolu çözümlenmiş haliyle yazılmalıdır: `%` kaçış dizileri, `//`, `.`, `..` ve sondaki `/` reddedilir.
- "Eşittir" yolun tamamını karşılaştırır. "İle başlar" ise yalnızca tam yol bölümlerini eşleştirir: `/webhooks`, `/webhooks` ve `/webhooks/github` ile eşleşir ancak `/webhooksevil` ile eşleşmez. Bir kalıptaki `*`, `/` dahil herhangi bir karakter dizisinin yerini tutar.
- `GET` yöntemi `HEAD` ile de eşleşir.

Düzenli ifadeler desteklenmez, bu nedenle hiçbir koşul yavaş çalışacak şekilde yazılamaz. Bir kalıp en fazla 8 `*` içerebilir.

Bileşenler sorgu dizesini veya istek gövdesini okuyamaz (bir `Visitor` ikisini de tutmaz). Bir koşulun ifade edemediği her şey için [kendi aşamanızı](extending.md#your-own-stage) yazın.

## Bir isteği deneyin {#try-a-request}

`pipeline.NewTrial`, örnek bir isteği bir düzen üzerinden çalıştırır ve isteğe hangi aşamanın karar vereceğini ve nedenini söyler:

```go
trial := pipeline.NewTrial(func(entry pipeline.Entry) (inspection.Stage, error) {
	if entry.Component != nil {
		return components.NewStage(entry.Component), nil
	}
	return byID[entry.ID()], nil
})
sample, err := inspection.NewVisitor(inspection.VisitorParams{IP: "192.0.2.10", Method: "GET", Path: "/", UserAgent: "curl/8.5"})
if err != nil {
	log.Fatal(err)
}
result, err := trial.Run(ctx, layout, sample)
if err != nil {
	log.Fatal(err)
}
fmt.Println(result.Stage, result.Verdict.Action(), result.Skipped)
```

`curl` user agent'ını reddeden bir user agent kuralı varken bu kod `user_agent deny [rule_list]` çıktısını verir. Yalnızca bellekte denetlenen aşamalar çalışır: IP, user agent ve başlık kuralları, honeypot, yoklamalar ve bileşenler. Saklanan kurallar, güvenilir tarayıcılar, ters DNS kuralı ve filtreler atlanır; böylece bir deneme hiçbir şeyi saymaz, saklamaz veya sorgulamaz. Gerçek bir istek bu aşamalardan birinde karara bağlanmış olabileceği için `result.Skipped`, karardan önce atlanan aşamaları listeler.

## Ayrıca bkz. {#see-also}

- [Nasıl çalışır](how-it-works.md): aşamalar ve verdikleri kararlar.
- [Genişletme](extending.md): kendi aşamalarınız. Sıra denetimi, bu aşamalar kendilerini tanımladıktan sonra onları da değerlendirir.
