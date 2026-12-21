# 掃描器探測 {#scanner-probes}

[所有文件](README.md)

弱點掃描器會在每個網站上嘗試相同的路徑：`/.env`、`/.git/config`、`/wp-login.php`、`/phpmyadmin/`、`/backup.sql`，或是某個 Web Shell 的檔名。`checks.ProbeRule` 會拒絕這類請求，並封鎖持續嘗試的用戶端。

## 設定方式 {#setting-it-up}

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

![掃描器探測如何抵達防火牆：中介軟體包覆整個路由器，因此每筆請求不論是否有對應的路由，都會在路由之前接受檢測；掃描器探測階段會以 403 拒絕路徑目錄中的路徑，並在 10 分鐘內第三次探測時予以封鎖；而列於 ProbeConfig.Routes 中的路徑則一律會抵達您的 handler（處理器）。](../../images/probes.svg)

此階段只看得到抵達它的請求，而大多數探測針對的都是沒有任何路由負責的路徑：請以[中介軟體](middleware.md)包覆整個路由器，而非個別路由。

## 運作方式 {#what-it-does}

任何 HTTP 方法對探測路徑發出的請求都會遭到拒絕（原因為 `scan_probe`）。當用戶端在 `BanWindow` 秒內發出 `BanAfter` 次這類請求（預設為 10 分鐘內 3 次）時，即會被封鎖 `BanSeconds`（預設一天；設為 nil 則為永久封鎖，並同時推送至[邊緣防火牆](edge-firewalls.md)）。這個計數門檻只是為了放過點到一個過時連結的一般使用者，掃描器則往往會嘗試數十個路徑。

- 計數保存在傳給 `RequestedBans` 的計數器儲存區中，因此只要該儲存區為各伺服器共用，計數也會在您的各台伺服器之間共用。若沒有計數器儲存區，則第一次探測時便會記錄封鎖。
- 計數會將目前時間窗與前一個時間窗加總，因此即使掃描器刻意將探測時間卡在時間窗邊緣，仍會被計入。
- 與頻率過濾器相同，IPv6 用戶端以其所屬網段計數。
- 此封鎖會以 `probe_ban` 發出[警報](alerts.md)。

## 路徑目錄 {#the-catalogue}

`probes.DefaultGroups()` 包含以下各群組，並會隨模組更新：

| 群組 | 範例 |
|---|---|
| `dotfiles` | `.env`、`.env.*`、`.git/`、`.svn/`、`.aws/`、`.ssh/`、`.htpasswd`、`.DS_Store`、`.idea/`，位於任何層級皆符合 |
| `wordpress` | `wp-login.php`、`xmlrpc.php`、`wp-config.php*`、`wp-admin/`、`wp-includes/`、`wp-content/plugins/` |
| `db_admin` | 任何層級的 `phpmyadmin*/`、`adminer*.php`；根目錄下的 `/pma/`、`/adminer/` |
| `server_info` | `phpinfo.php`、`info.php`、`server-status` |
| `cms` | Drupal、Joomla、Magento、TYPO3 及其他 CMS 的路徑 |
| `frameworks` | `_ignition/`、`telescope/`、`horizon/`、`_debugbar/`、`vendor/phpunit/`；根目錄下的 `/actuator/` |
| `config_files` | `config.json`、`config.php.bak`、`web.config`、`docker-compose.yml`、`composer.json` |
| `backups` | `*.sql` 及其壓縮檔、`backup.zip`、`site.tar.gz`、編輯器產生的副本；根目錄下的 `/backup/`、`/backups/` |
| `webshells` | `shell*.php`、`c99.php`、`wso*.php`、`alfa*.php` |
| `devices` | 路由器、VPN 閘道、Exchange、Tomcat、WebLogic 與 Solr 的路徑 |
| `php_files` | 任何 `.php`、`.asp`、`.aspx` 或 `.jsp` 網址；預設關閉（`probes.DefaultOff()`） |

`probes.Groups(off)` 會回傳排除您所指定群組後的其餘群組。Go 網站不會提供任何 `.php` 檔案，因此通常可以開啟 `php_files`：直接傳入完整的 `probes.DefaultGroups()` 即可。

## 撰寫比對模式 {#writing-a-pattern}

| 模式 | 符合的路徑 |
|---|---|
| `/wp-login.php` | 從根目錄起算的該路徑。 |
| `/wp-admin/` | 結尾為 `/`：該路徑及其下的所有路徑。 |
| `/*.sql` | `*` 代表單一路徑區段內的任意字元。 |
| `**/.env` | 第一個區段為 `**` 時可符合任何層級：`/.env` 與 `/api/.env` 皆符合。 |

比對時不分大小寫。每個模式除了 `*` 與 `/` 之外至少須有 3 個字元，且最多只能有 8 個星號，因此沒有任何模式能涵蓋所有路徑。路徑會先經過解碼與正規化再進行比對，因此 `/%2eenv`、`//.env`、`/x/../.env`、`/.ENV` 與 `/.env.` 都會視為 `/.env`。遇到無法接受的模式時，`probes.NewProbeCatalogue` 會回傳 `*probes.InvalidProbePatternError`。

## 應用程式自身的路由永遠優先 {#a-route-of-your-app-always-wins}

無論模式如何設定，您的應用程式所提供的路徑都絕不會被視為探測。請將路由以 `ProbeConfig.Routes` 傳入，其型別為 `probes.AppRoutes`（只有一個方法：回傳負責某路徑的路由，若有的話）。`probes.NewStaticAppRoutes` 接受一組以模式寫成的路徑清單。可回應任何路徑的路由（例如單頁應用程式的萬用路由）不得列入：否則所有探測路徑都會被視為「您的」路徑。至於屬於您、但沒有任何應用程式路由負責的路徑（例如由前端網頁伺服器提供的頁面，或為保留而維持運作的舊連結），請加入路徑目錄的例外清單。

## 不會觸發封鎖的情況 {#hits-that-do-not-ban}

與[誘捕陷阱](honeypot.md#hits-that-do-not-ban)相同：內部位址會遭到拒絕但絕不會被封鎖；既有的手動封鎖維持不變；自稱受信任爬蟲 User-Agent 卻未通過驗證的用戶端，最多只會被封鎖 10 分鐘；而瀏覽器為其他網站發出的請求（例如某人網頁上指向 `/.env` 的 `<img>`）會遭到拒絕，但除非 `BanCrossSite` 為 true，否則不會被封鎖（[封鎖為其他網站發出的請求](cross-site-bans.md)）。

請將此階段置於 IP 規則、資料庫儲存規則與受信任爬蟲之後；在讓您自己的安全掃描工具掃描網站之前，請先將其加入允許清單。
