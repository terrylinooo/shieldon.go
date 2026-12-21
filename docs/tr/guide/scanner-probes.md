# Tarayıcı yoklamaları {#scanner-probes}

[Tüm dokümantasyon](README.md)

Zafiyet tarayıcıları her sitede aynı yolları dener: `/.env`, `/.git/config`, `/wp-login.php`, `/phpmyadmin/`, `/backup.sql` ya da bir web shell'in adı. `checks.ProbeRule` bu istekleri reddeder ve denemeyi sürdüren istemciyi yasaklar.

## Kurulum {#setting-it-up}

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

![Bir tarayıcı yoklamasının güvenlik duvarına nasıl ulaştığı: middleware (ara yazılım) tüm router'ı (yönlendirici) sarar; bu nedenle bir rotaya karşılık gelsin ya da gelmesin her istek, yönlendirmeden önce denetlenir. Tarayıcı yoklamaları aşaması, katalogdaki bir yolu 403 ile reddeder ve 10 dakika içindeki üçüncü yoklamada istemciyi yasaklar. ProbeConfig.Routes içinde listelenen bir yol ise her zaman handler'ınıza (işleyici) ulaşır.](../../images/probes.svg)

Aşama yalnızca kendisine ulaşan istekleri görür ve yoklamaların çoğu, hiçbir rotanın sunmadığı yolları hedefler. Bu yüzden [middleware (ara yazılım)](middleware.md) ile tek tek rotaları değil, router'ınızın tamamını sarın.

## Ne yapar {#what-it-does}

Bir yoklama yoluna gelen istek, yöntemi ne olursa olsun reddedilir (neden: `scan_probe`). İstemci `BanWindow` saniye içinde bu türden `BanAfter` istek yaptığında (varsayılan olarak 10 dakika içinde 3), `BanSeconds` süresince yasaklanır. Bu süre varsayılan olarak bir gündür; nil verilirse yasaklama kalıcı olur ve [uç güvenlik duvarlarına](edge-firewalls.md) da gönderilir. Bu eşik yalnızca eskimiş tek bir bağlantıyı izleyen bir kişiyi korumak içindir; bir tarayıcı ise onlarca yol dener.

- Sayım, `RequestedBans` değerine verilen sayaç deposunda tutulur; dolayısıyla depo sunucularınız arasında paylaşılıyorsa sayım da paylaşılır. Sayaç deposu yoksa yasaklama ilk yoklamada kaydedilir.
- Sayım, geçerli pencere ile bir önceki pencereyi toplar; böylece yoklamalarını pencere sınırlarına göre zamanlayan bir tarayıcı da yakalanır.
- Bir IPv6 istemcisi, frekans filtresinde olduğu gibi ağına göre sayılır.
- Yasaklama için `probe_ban` olarak [uyarı](alerts.md) gönderilir.

## Katalog {#the-catalogue}

`probes.DefaultGroups()` grupları içerir; bu gruplar modülle birlikte güncellenir:

| Grup | Örnekler |
|---|---|
| `dotfiles` | Her derinlikte `.env`, `.env.*`, `.git/`, `.svn/`, `.aws/`, `.ssh/`, `.htpasswd`, `.DS_Store`, `.idea/` |
| `wordpress` | `wp-login.php`, `xmlrpc.php`, `wp-config.php*`, `wp-admin/`, `wp-includes/`, `wp-content/plugins/` |
| `db_admin` | Her derinlikte `phpmyadmin*/`, `adminer*.php`; kökten itibaren `/pma/`, `/adminer/` |
| `server_info` | `phpinfo.php`, `info.php`, `server-status` |
| `cms` | Drupal, Joomla, Magento, TYPO3 ve diğer CMS yolları |
| `frameworks` | `_ignition/`, `telescope/`, `horizon/`, `_debugbar/`, `vendor/phpunit/`; kökten itibaren `/actuator/` |
| `config_files` | `config.json`, `config.php.bak`, `web.config`, `docker-compose.yml`, `composer.json` |
| `backups` | `*.sql` ve arşivleri, `backup.zip`, `site.tar.gz`, düzenleyici yedek kopyaları; kökten itibaren `/backup/`, `/backups/` |
| `webshells` | `shell*.php`, `c99.php`, `wso*.php`, `alfa*.php` |
| `devices` | Yönlendirici, VPN ağ geçidi, Exchange, Tomcat, WebLogic ve Solr yolları |
| `php_files` | Herhangi bir `.php`, `.asp`, `.aspx` veya `.jsp` URL'si; varsayılan olarak kapalı (`probes.DefaultOff()`) |

`probes.Groups(off)`, adını verdiğiniz gruplar dışındaki tüm grupları döndürür. Bir Go sitesi `.php` dosyası sunmadığı için genellikle `php_files` grubunu açabilirsiniz: bunun için `probes.DefaultGroups()` değerini olduğu gibi verin.

## Desen yazma {#writing-a-pattern}

| Desen | Eşleştiği yollar |
|---|---|
| `/wp-login.php` | Kökten itibaren tam olarak bu yol. |
| `/wp-admin/` | Sondaki `/` nedeniyle bu yol ve altındaki her şey. |
| `/*.sql` | `*`, tek bir yol bölümü içindeki herhangi karakterlerin yerini tutar. |
| `**/.env` | İlk bölümdeki `**` her derinlikte eşleşir: `/.env` ile `/api/.env` aynı şekilde yakalanır. |

Büyük/küçük harf farkı gözetilmez. Bir desen, `*` ve `/` dışında en az 3 karakter içermeli ve en fazla 8 yıldız barındırmalıdır; böylece hiçbir desen tüm yolları kapsayamaz. Yollar, kodlaması çözülmüş ve normalleştirilmiş halleriyle karşılaştırılır; bu nedenle `/%2eenv`, `//.env`, `/x/../.env`, `/.ENV` ve `/.env.` yollarının hepsi `/.env` olarak değerlendirilir. `probes.NewProbeCatalogue`, kabul etmediği bir desen için `*probes.InvalidProbePatternError` döndürür.

## Uygulamanızın rotası her zaman önceliklidir {#a-route-of-your-app-always-wins}

Uygulamanızın sunduğu bir yol, desenler ne derse desin hiçbir zaman yoklama sayılmaz. Rotaları `ProbeConfig.Routes` alanına bir `probes.AppRoutes` olarak verin (tek bir metodu vardır: bir yola yanıt veren rotayı, varsa, döndürür). `probes.NewStaticAppRoutes`, desen biçiminde yazılmış bir yol listesi alır. Her şeye yanıt veren bir rota (örneğin tek sayfalı bir uygulamanın catch-all rotası) listeye eklenmemelidir; aksi halde her yoklama yolu "sizin" sayılır ve hiçbiri yakalanmaz. Size ait olan ancak uygulamanın hiçbir rotasının yanıt vermediği yollar (öndeki bir web sunucusunun sunduğu bir sayfa, hâlâ çalışır tutulan eski bir bağlantı gibi) katalogdaki istisnalara eklenir.

## Yasaklamaya yol açmayan isabetler {#hits-that-do-not-ban}

Durum [honeypot (bal küpü)](honeypot.md#hits-that-do-not-ban) ile aynıdır: dahili bir adres reddedilir ama asla yasaklanmaz; mevcut bir manuel yasaklama olduğu gibi kalır; doğrulanmadan güvenilir bir tarayıcının user agent'ını kullanan bir istemci en fazla 10 dakika yasaklanır; bir web tarayıcısının başka bir site için yaptığı istek (birinin sayfasındaki, `/.env` adresini gösteren bir `<img>` gibi) ise reddedilir ancak `BanCrossSite` true olmadıkça yasaklanmaz ([Başka siteler için yapılan istekleri yasaklama](cross-site-bans.md)).

Bu aşamayı IP kuralının, saklanan kuralların ve güvenilir tarayıcıların altında tutun; kendi güvenlik tarayıcılarınızı siteye yöneltmeden önce onlara izin verin.
