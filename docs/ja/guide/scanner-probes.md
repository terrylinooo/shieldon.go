# スキャナープローブ {#scanner-probes}

[すべてのドキュメント](README.md)

脆弱性スキャナーは、どのサイトに対しても同じパスを試します。`/.env`、`/.git/config`、`/wp-login.php`、`/phpmyadmin/`、`/backup.sql`、Web シェルの名前などです。`checks.ProbeRule` はこうしたリクエストを拒否し、試行を続けるクライアントを BAN します。

## 設定方法 {#setting-it-up}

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

![スキャナープローブがファイアウォールに到達する流れ：ミドルウェアがルーター全体をラップするため、ルーティングの有無にかかわらず、すべてのリクエストはルーティングの前に検査されます。スキャナープローブのステージは、カタログにあるパスを 403 で拒否し、10 分以内に 3 回目のプローブがあった時点で BAN します。一方、ProbeConfig.Routes に記載されたパスは常にハンドラーに到達します。](../../images/probes.svg)

このステージは自身に到達したリクエストしか検査できず、プローブの大半はどのルートも提供していないパスを狙います。個別のルートではなく、ルーター全体を[ミドルウェア](middleware.md)でラップしてください。

## 動作 {#what-it-does}

プローブパスへのリクエストは、メソッドを問わず拒否されます（理由は `scan_probe`）。また、クライアントが `BanWindow` 秒以内にこうしたリクエストを `BanAfter` 回行うと（デフォルトでは 10 分以内に 3 回）、`BanSeconds` の間 BAN されます（1 日間。nil を指定すると永久 BAN となり、[エッジファイアウォール](edge-firewalls.md)にもプッシュされます）。このカウントは、古いリンクを 1 回たどっただけの人を見逃すためのものです。スキャナーは何十回も試行します。

- カウントは `RequestedBans` に渡したカウンターストアに保持されるため、ストアを共有していれば複数のサーバー間でも共有されます。カウンターストアがない場合は、最初のプローブで BAN が保存されます。
- 現在のウィンドウと直前のウィンドウを合算するため、ウィンドウの境界に合わせてプローブの間隔を調整するスキャナーもカウントされます。
- IPv6 クライアントは、頻度フィルターと同様にネットワーク単位でカウントされます。
- BAN は `probe_ban` として[アラート](alerts.md)されます。

## カタログ {#the-catalogue}

`probes.DefaultGroups()` がグループを保持しており、モジュールの更新とともに更新されます：

| グループ | 例 |
|---|---|
| `dotfiles` | 任意の階層の `.env`、`.env.*`、`.git/`、`.svn/`、`.aws/`、`.ssh/`、`.htpasswd`、`.DS_Store`、`.idea/` |
| `wordpress` | `wp-login.php`、`xmlrpc.php`、`wp-config.php*`、`wp-admin/`、`wp-includes/`、`wp-content/plugins/` |
| `db_admin` | 任意の階層の `phpmyadmin*/`、`adminer*.php`。ルートからの `/pma/`、`/adminer/` |
| `server_info` | `phpinfo.php`、`info.php`、`server-status` |
| `cms` | Drupal、Joomla、Magento、TYPO3 などの CMS のパス |
| `frameworks` | `_ignition/`、`telescope/`、`horizon/`、`_debugbar/`、`vendor/phpunit/`。ルートからの `/actuator/` |
| `config_files` | `config.json`、`config.php.bak`、`web.config`、`docker-compose.yml`、`composer.json` |
| `backups` | `*.sql` とそのアーカイブ、`backup.zip`、`site.tar.gz`、エディターのコピー。ルートからの `/backup/`、`/backups/` |
| `webshells` | `shell*.php`、`c99.php`、`wso*.php`、`alfa*.php` |
| `devices` | ルーター、VPN ゲートウェイ、Exchange、Tomcat、WebLogic、Solr のパス |
| `php_files` | `.php`、`.asp`、`.aspx`、`.jsp` で終わるすべての URL。デフォルトでは無効（`probes.DefaultOff()`） |

`probes.Groups(off)` は、指定したグループを除いたグループを返します。Go のサイトは `.php` を提供しないため、通常は `php_files` を有効にできます。その場合は `probes.DefaultGroups()` をそのまま渡してください。

## パターンの書き方 {#writing-a-pattern}

| パターン | 一致する対象 |
|---|---|
| `/wp-login.php` | ルートからのそのパス。 |
| `/wp-admin/` | 末尾が `/` の場合：そのパスとその配下すべて。 |
| `/*.sql` | `*` は 1 つのセグメント内の任意の文字を表します。 |
| `**/.env` | 先頭セグメントの `**` は任意の階層に一致します：`/.env` も `/api/.env` も同様です。 |

大文字と小文字は区別されません。パターンには `*` と `/` 以外の文字が 3 文字以上必要で、`*` は 8 個までです。そのため、すべてのパスに一致するパターンは作れません。パスはデコードおよび正規化してから比較されるため、`/%2eenv`、`//.env`、`/x/../.env`、`/.ENV`、`/.env.` はすべて `/.env` として扱われます。受け付けられないパターンに対して、`probes.NewProbeCatalogue` は `*probes.InvalidProbePatternError` を返します。

## アプリのルートが常に優先される {#a-route-of-your-app-always-wins}

アプリが提供しているパスは、パターンの内容にかかわらずプローブとして扱われることはありません。ルートは `ProbeConfig.Routes` として `probes.AppRoutes`（メソッドは 1 つで、あるパスに応答するルートがあればそれを返します）の形で渡します。`probes.NewStaticAppRoutes` はパターン形式で記述したパスのリストを受け取ります。あらゆるパスに応答するルート（シングルページアプリのキャッチオール）は登録しないでください。登録すると、どのプローブパスも「自分のもの」になってしまいます。自分のパスではあるものの、アプリのどのルートも応答しないパス（前段の Web サーバーが提供するページや、残しておきたい古いリンクなど）は、カタログの例外に追加してください。

## BAN にならないヒット {#hits-that-do-not-ban}

[ハニーポット](honeypot.md#hits-that-do-not-ban)と同様です。内部アドレスは拒否されますが BAN されることはありません。手動 BAN はそのまま維持されます。検証されていないのに信頼されたクローラーのユーザーエージェントを名乗るクライアントは、最大 10 分間 BAN されます。また、別のサイト向けにブラウザーが行ったリクエスト（誰かのページ上の `/.env` を指す `<img>` など）は拒否されますが、`BanCrossSite` が true でない限り BAN されません（[他サイト向けのリクエストを BAN する](cross-site-bans.md)）。

このステージは、IP ルール、保存済みルール、信頼されたクローラーより後に配置してください。自社のセキュリティスキャナーをサイトに向ける前に、それらを許可しておいてください。
