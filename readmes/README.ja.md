<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=alert_status" alt="Quality Gate Status"></a>
  <a href="https://sonarcloud.io/summary/new_code?id=terrylinooo_shieldon.go"><img src="https://sonarcloud.io/api/project_badges/measure?project=terrylinooo_shieldon.go&metric=security_rating" alt="Security Rating"></a>
  <a href="https://pkg.go.dev/github.com/terrylinooo/shieldon.go"><img src="https://pkg.go.dev/badge/github.com/terrylinooo/shieldon.go.svg" alt="Go Reference"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/terrylinooo/shieldon.go" alt="Go Version"></a>
  <a href="https://github.com/terrylinooo/shieldon.go/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License"></a>
</p>

<p>
  <a href="../README.md">English</a> ·
  <a href="README.zh-tw.md">繁體中文</a> ·
  <a href="README.zh-cn.md">简体中文</a> ·
  <strong>日本語</strong> ·
  <a href="README.ko.md">한국어</a> ·
  <a href="README.fr.md">Français</a> ·
  <a href="README.de.md">Deutsch</a> ·
  <a href="README.es.md">Español</a> ·
  <a href="README.pt.md">Português</a> ·
  <a href="README.it.md">Italiano</a> ·
  <a href="README.ru.md">Русский</a> ·
  <a href="README.tr.md">Türkçe</a> ·
  <a href="README.vi.md">Tiếng Việt</a> ·
  <a href="README.id.md">Bahasa Indonesia</a> ·
  <a href="README.ar.md">العربية</a>
</p>

Go 向けの Web アプリケーションファイアウォール（WAF）です。標準ライブラリ以外に依存しない `net/http` ミドルウェアとして動作します。

Shieldon は、ハンドラーよりも先にすべてのリクエストを検査します。望まないアドレスやクローラーを拒否し、検索エンジンを DNS で検証し、各クライアントのアクセスの速さや不審さをカウントして、スクリプトらしく見えるクライアントには CAPTCHA を表示します。CAPTCHA を解いた訪問者はそのまま閲覧を続けられます。一方、執拗にアクセスを続けるスクリプトは永久 BAN にでき、永久 BAN はエッジファイアウォールへプッシュできます。

このモジュールは [Shieldon](https://github.com/terrylinooo/shieldon) 3.x Core の Go 移植版です。Core は PHP 版プロジェクトのうちフレームワークに依存しない部分です。検出ルール、デフォルト値、しきい値、データベーステーブルはすべて共通なので、PHP と Go のサービスでこれらを共有できます。ミドルウェアは `net/http`、Chi、Gorilla ではそのまま動作し、Gin、Echo、Fiber ではそれぞれのアダプターを介して動作します。

## 防御の仕組み

![Shieldon のレイヤー：リクエストはまずエッジのブロックリスト（Cloudflare、AWS WAF、Google Cloud Armor、Azure WAF）を通過し、ここで BAN 済みのクライアントが落とされます。次に Go アプリのファイアウォールミドルウェアと検査パイプラインに到達し、allow、deny 403、challenge CAPTCHA、または queue 503 が返されます。期限付きの BAN はアプリ内に留まり、永久 BAN（エスカレーションによるもの、デフォルトでは無効）と手動 BAN はエッジへプッシュされます。](../docs/images/layers.svg)

すべてのリクエストは、アプリ内のステージで構成されるパイプラインを通過します。ルールはリクエストの見た目から判定し、フィルターはクライアントの振る舞いから判定します。不審なクライアントには CAPTCHA と一時的な BAN が科されます。それでもアクセスを続けるクライアントは永久 BAN にでき、永久 BAN はエッジファイアウォールへプッシュされます。これにより、そのクライアントはサーバーに到達する前に遮断されます。詳しくは[仕組み](https://terrylinooo.github.io/shieldon.go/ja/guide/how-it-works.html)を参照してください。

## 機能

- **[ルール](https://terrylinooo.github.io/shieldon.go/ja/guide/how-it-works.html#rules)**: IP の許可リストと拒否リスト、保存済みの BAN、ユーザーエージェント、ヘッダー、逆引き DNS。
- **[信頼されたクローラー](https://terrylinooo.github.io/shieldon.go/ja/guide/how-it-works.html#rules)**: Google や Bing などを DNS で検証し、なりすましは拒否します。
- **[振る舞いフィルター](https://terrylinooo.github.io/shieldon.go/ja/guide/how-it-works.html#filters)**: リクエスト頻度、JavaScript Cookie、Referer、クライアントあたりのセッション数、オンライン訪問者数。
- **[CAPTCHA](https://terrylinooo.github.io/shieldon.go/ja/guide/captcha.html)**: サードパーティを使わない画像、Proof of Work、スライダーパズル、または reCAPTCHA や Turnstile。
- **[ハニーポット](https://terrylinooo.github.io/shieldon.go/ja/guide/honeypot.html)**: JavaScript 内に隠したおとり URL にリクエストしてきたスキャナーを BAN します。
- **[スキャナープローブ](https://terrylinooo.github.io/shieldon.go/ja/guide/scanner-probes.html)**: `/.env`、`/wp-login.php` など、スキャナーが試行するパスを拒否し、試行を続けるスキャナーを BAN します。
- **[ルールコンポーネント](https://terrylinooo.github.io/shieldon.go/ja/guide/rule-components.html)**: 順序チェック付きで、実行時にステージの並び替えや有効・無効の切り替えができ、コードを書かずにルールを作成できます。
- **[エッジファイアウォール](https://terrylinooo.github.io/shieldon.go/ja/guide/edge-firewalls.html)**: 永久 BAN を Cloudflare、AWS WAF、Google Cloud Armor、Azure WAF へプッシュします。クラウド SDK は不要です。
- **[アラート](https://terrylinooo.github.io/shieldon.go/ja/guide/alerts.html)**: Slack、Discord、Telegram に対応し、フラッド保護付きで、レスポンスの送信後に通知します。
- **[実行時設定とアクション](https://terrylinooo.github.io/shieldon.go/ja/guide/configuration.html)**: サイトの稼働中に、アドレスの BAN・許可・BAN 解除、制限値の変更、ステージの並び替えができます。
- **[ストレージ](https://terrylinooo.github.io/shieldon.go/ja/guide/storage.html)**: `database/sql` 経由の MySQL、PostgreSQL、SQLite、カウンター用には任意のキャッシュ、単一プロセスならインメモリを利用できます。[複数のサーバー](https://terrylinooo.github.io/shieldon.go/ja/guide/several-servers.html)でこれらを共有できます。
- **[フレームワーク](https://terrylinooo.github.io/shieldon.go/ja/guide/frameworks.html)**: `net/http`、Chi、Gorilla、Echo、Gin、Fiber。

## 動作要件

- Go 1.24 以降。
- サードパーティのモジュールは不要です。SQL ストアには、ご自身でインポートする `database/sql` ドライバー（例：`modernc.org/sqlite`、`github.com/go-sql-driver/mysql`、`github.com/jackc/pgx/v5/stdlib`）が必要です。

詳しくは[インストール](https://terrylinooo.github.io/shieldon.go/ja/guide/installation.html#requirements)を参照してください。

## クイックスタート

モジュールをインストールします：

```sh
go get github.com/terrylinooo/shieldon.go
```

起動時にステージとファイアウォールを一度だけ構築し、ルーター全体をミドルウェアでラップします：

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/captcha"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

func main() {
	ctx := context.Background()
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	db, err := sqlstore.NewDatabase(conn, enums.DialectSQLite, "shieldon_")
	if err != nil {
		log.Fatal(err)
	}
	// Once, when installing, and again after an update (it adds what is
	// missing).
	if err := sqlstore.NewSchema(db).Create(ctx); err != nil {
		log.Fatal(err)
	}

	clk := clock.System{}
	ruleStore := sqlstore.NewRuleRepository(db, clk)
	counters := sqlstore.NewCounterStore(db, clk)

	ipRule, err := checks.NewIPRule([]string{"127.0.0.1"}, nil, false)
	if err != nil {
		log.Fatal(err)
	}
	userAgents, err := checks.NewUserAgentRule([]string{"Ahrefs", "MJ12bot"}, false)
	if err != nil {
		log.Fatal(err)
	}
	perSecond, perMinute := 5, 60
	limits := filters.DefaultFrequencyConfig()
	limits.PerSecond, limits.PerMinute = &perSecond, &perMinute
	frequency, err := filters.NewFrequencyFilter(counters, clk, limits)
	if err != nil {
		log.Fatal(err)
	}
	pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), userAgents, frequency)

	bans, err := rules.NewTemporaryBans(ruleStore, clk, 3600)
	if err != nil {
		log.Fatal(err)
	}
	firewall := shieldon.NewFirewall(pipeline, shieldon.WithTemporaryBans(bans))

	// A random secret of at least 16 bytes, kept out of your code.
	image, err := captcha.NewImageCaptcha(os.Getenv("SHIELDON_CAPTCHA_SECRET"), counters, clk, captcha.DefaultImageOptions())
	if err != nil {
		log.Fatal(err)
	}
	shield, err := middleware.New(firewall, middleware.Options{
		Captcha:    image,
		Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
	})
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })
	log.Fatal(http.ListenAndServe(":8080", shield(mux)))
}
```

CDN やロードバランサーの背後で動かす場合は、`httpx.NewVisitorFactory`（自前のプロキシ）または `httpx.ForEdge`（Cloudflare、AWS、Google、Azure）で構築した `Options.Visitors`、または `setup` を使う場合は `trusted_proxies` から構築される `Shieldon.Visitors` を渡してください。そうしないと、すべての訪問者がプロキシのアドレスに見えてしまい、プロキシ自体が BAN されます。[インストール](https://terrylinooo.github.io/shieldon.go/ja/guide/installation.html#behind-a-cdn-or-a-load-balancer)を参照してください。期限切れの BAN とカウンターのクリーンアップは、ジョブとして定期実行するよう設定してください。[ストレージ](https://terrylinooo.github.io/shieldon.go/ja/guide/storage.html#scheduled-clean-up)を参照してください。

## ストレージの選び方

クイックスタートでは各ストアを個別に生成して手作業でつなぎました。特殊な構成では今もこの方法が使えます。`setup` パッケージは、PHP パッケージの `config/shieldon.php`（`database.connection`、`counters.cache_store`）と同じように、ひとつの設定から同じオブジェクトを構築します。設定するのは、テーブルの置き場所、カウンターの置き場所、そして管理パネルのセッションの保存先です。

| キー | 値 | 保存するもの |
| --- | --- | --- |
| `database.driver` | `memory`、`sqlite`、`mysql`、`pgsql`、`file` | ファイアウォールのルール、ログ、設定、エッジの状態、およびパネルのアカウントと二要素認証ポリシー |
| `database.path` | ディレクトリ | `file` ドライバーのファイル |
| `database.connection` | アプリの `*sql.DB`（コードのみ） | `sqlite`、`mysql`、`pgsql` では必須。このモジュールは SQL ドライバーを同梱しないため、アプリがインポートしたドライバーでデータベースを開きます |
| `database.prefix` | デフォルトは `shieldon_` | SQL テーブルのプレフィックス |
| `counters.driver` | `database`（デフォルト）、`cache`、`memory` | フィルター、CAPTCHA、パネルのサインインのカウンター。`cache` には `counters.cache`（`contracts.Cache`、コードのみ）を指定します |
| `panel.sessions.driver` | `database`（デフォルト）、`cache`、`memory` | パネルのセッション。`cache` には `panel.sessions.cache` を指定します |
| `panel.*` | `path`、`secret_key`、`session_minutes`、`secure_cookie`、`cookie_name`、`app_name`、`locale` | パネルのオプション |

`memory` はすべてをプロセス内に保持するため、テストやデモ専用です。再起動すると BAN、ログ、アカウントはすべて失われます（このドライバーでは、カウンターとセッションのデフォルトも `memory` になります）。`file` はドライバーが不要です。パネルのアカウントと二要素認証ポリシーはディレクトリ内の JSON ファイルに、カウンターとセッションは同じディレクトリ内のファイルキャッシュに保存されます。ただし、ファイアウォールのルール、ログ、設定、エッジの状態にはファイルストアがなくメモリに残るため、再起動後も BAN を維持する必要がある場合は SQL データベースを用意してください。

デプロイ形態ごとに適したドライバーは次のとおりです。

| デプロイ形態 | `database.driver` | カウンターとセッション |
| --- | --- | --- |
| テスト、デモ | `memory` | `memory`（この場合のデフォルト） |
| サーバー 1 台 | `file`（BAN とログはメモリ）または `sqlite` | `database`（デフォルト） |
| ロードバランサー配下の複数サーバー | すべてのサーバーから接続できる `mysql` または `pgsql` | `database`、またはすべてのサーバーが共有する Redis を使う `cache` |

`file` と `sqlite` は 1 台のホスト専用です。複数のサーバーで使うと、各サーバーがそれぞれ別の BAN、ログ、設定、カウンター、セッションを持つことになります（`file` ではアカウントも別々になります）。ほかに何を共有すべきかは[複数サーバーでの運用](https://terrylinooo.github.io/shieldon.go/ja/guide/several-servers.html)で説明しています。

設定は JSON（`setup.LoadConfig`、キーは snake_case）、コード（`setup.Config`。接続やキャッシュを渡せるのはこの方法だけです）、または環境変数から読み込めます。環境変数は `SHIELDON_DB_DRIVER`、`SHIELDON_DB_PATH`、`SHIELDON_DB_PREFIX`、`SHIELDON_COUNTERS_DRIVER`、`SHIELDON_PANEL_SESSIONS_DRIVER`、`SHIELDON_PANEL_PATH`、`SHIELDON_PANEL_SECRET_KEY`、`SHIELDON_PANEL_SESSION_MINUTES` です。設定で指定したキーは対応する環境変数より優先され、環境変数はデフォルト値より優先されます（`cfg.WithEnv(os.Getenv)`）。つまり、コードに書いたことはそのとおりになり、残りはデプロイ環境が決めます。`setup.Build` は設定を検証して問題のあるキーを示し（`database.connection is required for driver mysql: ...`）、ストア群と、その上に構築した Firewall とパネルを返します。グローバルな状態は一切ありません。`Migrate` はパネルのものも含め必要なテーブルをすべて作成し、デプロイのたびに実行できます。`database.prefix` は SQL テーブルの名前にしか使わないため、`memory` と `file` では拒否されます。空の `SHIELDON_DB_PREFIX` は未設定と同じ扱いになるため、プレフィックスをまったく付けない場合は JSON（`"prefix": ""`）かコードで指定してください。`panel.session_minutes` が 0（または未設定）のときはデフォルトの 30 になります。

アプリのドライバーで開いた SQLite ファイルの例です。

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite" // or any database/sql driver

	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/setup"
)

func main() {
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := setup.Config{
		Database: setup.DatabaseConfig{Driver: "sqlite", Connection: conn},
		Panel:    setup.PanelConfig{SecureCookie: true},
	}.WithEnv(os.Getenv) // SHIELDON_PANEL_SECRET_KEY
	if err != nil {
		log.Fatal(err)
	}
	s, err := setup.Build(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if err := s.Migrate(context.Background()); err != nil {
		log.Fatal(err)
	}

	// The stages of the PHP package's config/shieldon.php (cfg.Firewall.Stages
	// nil), as the panel's Rule components page orders and switches them:
	// read for every request, so a change there is in force at once.
	shield, err := middleware.New(s.Firewall(), middleware.Options{})
	if err != nil {
		log.Fatal(err)
	}
	admin, err := s.Panel() // the configured accounts, sessions, policy and counters
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(admin.Path()+"/", admin)
	mux.Handle(admin.Path(), admin)
	mux.Handle("/", shield(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("Hello")) })))
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

### ファイアウォールが実行するステージ

`Shieldon.Firewall()` は、PHP パッケージが `shieldon.stages` を実行するのと同じように、`Config.Firewall.Stages`（コードのみ）のステージを実行します。指定したステージはその順序で有効になり、それ以外の組み込みステージは無効の状態で一覧に並び、パネルで作成したコンポーネントも無効の状態で加わります。その上に、パネルの「ルールコンポーネント」ページが保存した順序と有効・無効の切り替えが適用されます。事前に構築されるものはありません。

- `pipeline.Builtin(pipeline.IDIP)` などの組み込み ID は、現在有効な設定（`rules.ip.deny`、`filters.frequency.per_minute` など）と設定済みのストアから Shieldon が構築します。そのため、パネルで組み込みステージを有効にすれば、アプリ側のコードなしで動作します。ステージが `nil` の場合は `pipeline.DefaultStages()`、つまり PHP パッケージと同じ構成になります。IP ルール、保存済みのルール、信頼されたクローラー、ハニーポット、スキャナープローブ、ユーザーエージェントとヘッダーのルール、頻度フィルターです。
- `pipeline.Instance(stage)` はアプリが構築したステージです。`pipeline.Lazy((*GeoRule)(nil), factory)` は有効になっている間だけ `factory` で構築されるステージで、それまではその型で表されます。`Overrides`（ID ごと）を使うと、組み込みステージをアプリ独自の方法で構築できます。
- `Traps`（ハニーポットのトラップファイル）、`Routes`、`ProbeGroups`、`TrustedBots`、`TrustedBotLimits`（信頼されたクローラーの 1 分あたりの DNS 照会数と、結果を記憶しておく期間）、`HeaderDeny`、`Resolver` は、組み込みステージが設定以外に必要とするものです。

ファイアウォールはリクエストごとに、保存されたレイアウトと設定を読み込みます（設定テーブルを 1 回読むだけで、設定はキャッシュされません）。有効なステージを再構築するのは、設定または有効なコンポーネントが変わったときだけです。パネルで切り替えた内容は、再起動なしで、同じデータベースを共有するすべてのプロセスで次のリクエストから有効になり、無効なステージが構築されることはありません。リクエストごとのコストは、この読み込みと、有効なコンポーネントの読み込み（ある場合）、そしてバージョンスタンプとしての設定の SHA-256 です。現行のステージに当たるリクエストはロックを取らず、新しいバージョンに当たったリクエストはその 1 回だけの構築を待ちます（アプリの factory が遅いと、その間リクエストは待たされます）。「ルールコンポーネント」ページのドライランは、試すステージをファイアウォールと同じ方法で構築するため、試行のたびに `pipeline.Lazy` の factory を呼び出します。そのため factory は外部に作用してはいけません。

パネルとファイアウォールはストアを共有します。`Config.Panel.Firewall` の `Rules`、`Logs`、`Settings`、`EdgeState` を指定すると、設定されたストアはあらゆる場所（`Shieldon` のフィールド、カタログ、ファイアウォール）でそれに置き換わります。また `setup.Build` は `Panel.Firewall.Catalog` と `Panel.Firewall.Pipeline` を拒否します（アプリ独自のステージは `Config.Firewall.Stages` に指定し、構築済みのものは `pipeline.Instance` で渡してください）。同様に `panel.New` も `Firewall.Catalog` のローダーを通じて設定を読み込み、カタログのものと異なる `Firewall.Settings`、`Firewall.Rules`、`Firewall.Defaults`、`Firewall.Schema` を拒否します。（このプレビュー版の「ルールコンポーネント」ページでは、レイアウトの表示、チェック、試行ができます。保存はパネルの変更機能とともに提供される予定で、それまでは `actions.ArrangePipeline` がこのページと同じ形式でレイアウトを保存します。）パネルで作成したコンポーネントは、今のところメモリに保持されます（`Config.Firewall.Components`、任意の `components.Repository`）。すべてのサーバーで共有するストアは、パネルのコンポーネントエディターとともに提供される予定です。

手作業で構築したパイプライン（クイックスタートの `inspection.NewInspectionPipeline`）は、構築したとおりにそのまま動作します（`Shieldon.Firewall` ではなく `shieldon.NewFirewall` で使います）。パネルの順序や切り替えはこのパイプラインには反映されず、`panel.New` にこれを渡すと（`panel.Firewall.Pipeline`。`setup` の `PanelOptions` はこれを拒否するので使いません）、「システム」ページにその旨が表示されます。カタログのパイプライン（`Shieldon.Pipeline()`）はこれに当たりません。パネルにはカタログを渡してください（`panel.Firewall.Catalog`）。`Shieldon.PanelOptions` はそのようにしています。

アプリの接続で MySQL を使い、残りを JSON ファイル（`{"database": {"driver": "mysql"}, "panel": {"secure_cookie": true}}`）で設定する例です。

```go
conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN")) // go-sql-driver/mysql
data, err := os.ReadFile("/etc/myapp/shieldon.json")
cfg, err := setup.LoadConfig(data)
cfg.Database.Connection = conn
cfg, err = cfg.WithEnv(os.Getenv)
s, err := setup.Build(cfg)
```

カウンターとパネルのセッションをすべてのサーバーが共有する Redis（任意の `contracts.Cache`。Get、TTL 付きの Set、Delete）に置き、テーブルを PostgreSQL に置く例です。

```go
s, err := setup.Build(setup.Config{
	Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn},
	Counters: setup.StoreConfig{Driver: "cache", Cache: redisCache},
	Panel: setup.PanelConfig{
		SecretKey: os.Getenv("SHIELDON_PANEL_SECRET_KEY"),
		Sessions:  setup.StoreConfig{Driver: "cache", Cache: redisCache},
	},
})
```

SQL ドライバーをまったく使わず、環境変数だけで `file` ドライバーを使うこともできます：`SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon`。

コマンドラインも同じ設定（`--config <file.json>` と環境変数）を読み込みます。`shieldon migrate` はテーブルを作成し、`shieldon admin` は設定が指定する保存先でパネルのアカウントを管理します。このコマンドは SQL ドライバーをリンクしていないため、開けるのは `memory` と `file` ドライバーだけです。SQL データベースを使う場合は、ドライバーをリンクして接続を渡す小さなプログラムをアプリ側で用意し、そこから `setup.Command` を実行してください。

```go
func main() { // myapp-shieldon migrate; myapp-shieldon admin create alice
	conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	// The configuration the app's server builds, the same variables
	// included (SHIELDON_DB_PREFIX names the same tables).
	cfg, err := setup.Config{Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn}}.WithEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	command := &setup.Command{Config: &cfg, Name: "myapp-shieldon", Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	os.Exit(command.Run(context.Background(), os.Args[1:]))
}
```

`Config` を指定した場合、コマンド自身は環境変数を読みません。サーバーが構築に使うものを渡してください。端末（`os.Stdin`）では、`shieldon admin` と同様にエコーを切った状態でパスワードを 2 回尋ねます。パイプで渡した場合は最初の行がパスワードになります。

## 管理パネル（プレビュー）

`panel` パッケージは PHP パッケージの管理パネルを提供します。同じ React フロントエンド（ビルド済みでパッケージに組み込まれているため、Node は不要です）と、段階的に揃えていく同じ API で、その内容は [contracts/panel](../contracts/panel/README.md) に記載されています。このプレビュー版で提供するのは、各ページ、サインイン（パスワードの後、二要素認証が有効なら TOTP コードまたはリカバリーコード。コントラクトのサインイン制限付き）、sudo モード、「アカウント」ページ（パスワード、二要素認証の設定、リカバリーコード）、そして閲覧専用の「ダッシュボード」「ルール」「ログ」「監査ログ」「ユーザー」「設定」「システム」「エッジファイアウォール」（プロバイダーごとのブロックリスト、接続テスト、エッジネットワークのアドレス範囲）「ルールコンポーネント」の各ページ（パイプライン、順序チェック、サンプルリクエストのドライラン、スキャナープローブとそのテスター）です。パネルからのルール、設定、コンポーネント、アカウントの変更と、その他のページは、今後の段階で提供します。各ページは PHP パッケージではなくこの移植版について説明しています。その設定とコード、`SHIELDON_*` 環境変数、`shieldon migrate` について、15 の言語すべてで表示されます（[PANEL.md](../PANEL.md) の「The frontend's own words」を参照）。MCP サーバーと REST API はまだこの移植版にはなく、各ページにもその旨が表示されます。

最初の Owner が存在しない間、サインインページには PHP パッケージのコマンド（`php artisan shieldon:admin create`）が表示されたままです。これはフロントエンド自身が書いている文言で、この移植版でのコマンドは下記の `shieldon admin create` です。

パネルは独自のアカウントを持ち、ファイル（`panel.FileAccountStore`）、アプリの SQL データベース（`panel.SQLAccountStore`、`shieldon_panel_users` テーブル）、または任意の `panel.AccountStore` に保存します。最初の Owner は Web からではなく、必ずコマンドラインで作成してください。

```sh
# The command ships from the next release on; until then, from a checkout:
#   go run ./cmd/shieldon admin create alice --accounts ...
go install github.com/terrylinooo/shieldon.go/cmd/shieldon@latest
shieldon admin create alice --config /etc/myapp/shieldon.json # where the configuration keeps them
shieldon admin create alice --accounts /var/lib/myapp/panel-accounts.json
```

（`shieldon admin password alice` で新しいパスワードを設定し、`reset-2fa` で二要素認証を無効にし、`list` でアカウントを一覧表示します。アカウントの場所は設定が指定する保存先（「ストレージの選び方」を参照）か、`--accounts` で指定したファイルで、後者のデフォルトは `$SHIELDON_PANEL_ACCOUNTS` です。）`setup.Build` が返すものの `Panel` メソッドは、設定されたストアの上にパネルを構築します。手作業で構築する場合は次のとおりです。

```go
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/terrylinooo/shieldon.go/panel"
)

func main() {
	p, err := panel.New(panel.Options{
		SecretKey:    []byte(os.Getenv("SHIELDON_PANEL_KEY")), // 32 random bytes or more
		Accounts:     panel.NewFileAccountStore("/var/lib/myapp/panel-accounts.json"),
		CookieSecure: true, // served over HTTPS
	})
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(p.Path()+"/", p) // /shieldon/...
	mux.Handle(p.Path(), p)     // /shieldon
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

各ページはファイアウォールの情報を `panel.Options.Firewall` から読み込みます。ミドルウェアが使うのと同じ `Rules`、`Logs`、`Settings`、`EdgeState`、そしてファイアウォールが実行するステージの `Catalog` を渡してください。そうすれば、パネルにはファイアウォールの実際の動作が表示され、パネルでの順序と切り替えも反映されます。`setup.Build` の `PanelOptions` は、この 4 つのストア、`Catalog`（`Shieldon.Firewall` が実行する `Shieldon.Catalog`）、`Environment`（アプリが空のままにした各フィールド。アプリ独自の `Environment.Checks` は設定によるチェックの後に実行されます）を設定から埋めます。`TrustedEdge` とエッジのアドレス範囲は Visitor ファクトリー（`trusted_proxies`、`Shieldon.Visitors`）から、`TrustedBots` はカタログが実行する信頼されたクローラーのステージから取得します。残りはアプリにしか分からないため、アプリ側で設定します：`Disabled`、`LogsDisabled`、`CaptchaDrivers`、`EdgeHTTP`。

```go
cfg.TrustedProxies.Preset = enums.TrustedEdgeCloudflare // or SHIELDON_TRUSTED_PROXY_PRESET
s, err := setup.Build(cfg) // cfg.Firewall.Stages: the stages, see "The stages the firewall runs"
shield, err := middleware.New(s.Firewall(), middleware.Options{Visitors: s.Visitors})
admin, err := s.Panel() // the same visitor factory: the Edge firewalls page shows its preset

// The edge sync: soon after each ban while edge.sync_on_change is on
// (give events to the actions and the firewall), and from the app's
// scheduled job.
onChange := admin.EdgeSyncOnChange(0) // panel.DefaultEdgeSyncDelay
events := dispatch.New(dispatch.On(onChange.Handle))
onChange.Events = events
results, err := admin.SyncEdge(ctx, events)
```

「システム」ページは、インストール環境を Go の観点で説明します。Go のバージョンとプラットフォーム、`SHIELDON_*` 環境変数、データの種類ごとの保存先、そしてヘルスチェック（データベースが応答するか、各ストアが読めるか、保存された認証情報が開けるか、パイプラインの順序、エッジファイアウォール、サインインできる Owner がいるか）です。監査ログはすべてのサインインとアカウントの変更を記録し、メモリ（最新の 10000 件）または `shieldon_panel_audit` テーブル（`panel.SQLAuditStore`。インターネットから到達できるパネル向け）に保存します。`Prune(ctx, before)` で古いエントリーを削除できます。

プロキシやロードバランサーの背後では、ミドルウェアの Visitor ファクトリーをパネルにも渡してください（`Options.Visitors`）。そうすれば、サインイン制限と最終サインインにクライアントのアドレスが記録されます。複数のサーバーで運用する場合は、アカウントとセッションをすべてのサーバーから見える場所、つまりアプリのデータベースに置き、カウンターも共有してください（`Options.Counters`）。

```go
d, err := sqlstore.NewDatabase(db, enums.DialectMySQL, sqlstore.DefaultPrefix) // db: your *sql.DB and driver
err = panel.SQLSchema(d).Create(ctx) // shieldon_panel_users, _sessions, _files, _audit
p, err := panel.New(panel.Options{
	SecretKey:       key, // the same on every server
	Accounts:        panel.NewSQLAccountStore(d),
	Sessions:        panel.NewSQLSessionStore(d, nil), // or panel.NewCacheSessionStore over a shared cache
	TwoFactorPolicy: panel.NewSQLTwoFactorPolicy(d),
	Audit:           panel.NewSQLAuditStore(d),
})
```

`shieldon admin` が開けるのは `file` と `memory` のドライバー、およびアカウントファイルです。アカウントを SQL に置く場合は、ドライバーをリンクしたプログラムから `setup.Command`（前述）を実行するか、`SQLAccountStore` を使った `panel.AdminCommand` を実行してください。[PANEL.md](../PANEL.md) では、フロントエンドを PHP リポジトリからコピーし、ビルドしてチェックする方法、PHP 版との違い、そしてコントラクトのテストケースとスクリーンショットを再生する方法を説明しています。

## ドキュメント

各ガイドの概要は[ドキュメント索引](https://terrylinooo.github.io/shieldon.go/ja/guide/)にまとめられています。API リファレンスは [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go) にあります。

- **はじめに**: [インストール](https://terrylinooo.github.io/shieldon.go/ja/guide/installation.html)、[仕組み](https://terrylinooo.github.io/shieldon.go/ja/guide/how-it-works.html)、[設定](https://terrylinooo.github.io/shieldon.go/ja/guide/configuration.html)、[ミドルウェア](https://terrylinooo.github.io/shieldon.go/ja/guide/middleware.html)、[フレームワーク](https://terrylinooo.github.io/shieldon.go/ja/guide/frameworks.html)。
- **保護**: [ルールコンポーネント](https://terrylinooo.github.io/shieldon.go/ja/guide/rule-components.html)、[ハニーポット](https://terrylinooo.github.io/shieldon.go/ja/guide/honeypot.html)、[スキャナープローブ](https://terrylinooo.github.io/shieldon.go/ja/guide/scanner-probes.html)、[他サイト宛てのリクエストの BAN](https://terrylinooo.github.io/shieldon.go/ja/guide/cross-site-bans.html)、[JavaScript Cookie](https://terrylinooo.github.io/shieldon.go/ja/guide/javascript-cookie.html)、[CAPTCHA ドライバー](https://terrylinooo.github.io/shieldon.go/ja/guide/captcha.html)。
- **運用**: [アラート](https://terrylinooo.github.io/shieldon.go/ja/guide/alerts.html)、[エッジファイアウォール](https://terrylinooo.github.io/shieldon.go/ja/guide/edge-firewalls.html)、[ストレージ](https://terrylinooo.github.io/shieldon.go/ja/guide/storage.html)、[複数サーバーでの運用](https://terrylinooo.github.io/shieldon.go/ja/guide/several-servers.html)、[既知の制限事項](https://terrylinooo.github.io/shieldon.go/ja/guide/known-limitations.html)。
- **ミドルウェアの先へ**: [拡張](https://terrylinooo.github.io/shieldon.go/ja/guide/extending.html)、[ミドルウェアを使わない場合](https://terrylinooo.github.io/shieldon.go/ja/guide/without-middleware.html)。
- **移植について**: [PORTING.md](../PORTING.md) では、PHP の各ファイルと対応する Go のファイルを対照し、PHP 版との意図的な相違点をすべて列挙しています。[PANEL.md](../PANEL.md) は管理パネルについて同じことをしています。

## 他の言語版

- **PHP**: オリジナルの [Shieldon](https://github.com/terrylinooo/shieldon)。Laravel 連携と管理パネルを備えています（[ドキュメント](https://terrylinooo.github.io/shieldon/)）。
- **JavaScript**: [shieldon.js](https://github.com/terrylinooo/shieldon.js)。
- **Python**: [shieldon.py](https://github.com/terrylinooo/shieldon.py)。

## 開発

```sh
scripts/check.sh
```

このコマンドで、gofmt、go vet、staticcheck、アーキテクチャテスト、`-race` 付きのテストスイート、ステートメントカバレッジ 100.0% のチェックという、すべてのゲートが実行されます。どの変更も、取り込む前にこれをパスしなければなりません。ツールチェーンのバージョンは `mise.toml` で固定されています。リリースごとの変更点は [CHANGELOG.md](../CHANGELOG.md) に記載されています。

## 作者

**Terry Lin** によって開発されました — [terryl.in](https://terryl.in) · [Blog (日本語)](https://terryl.in/ja/blog) · [X (@terrylinooo)](https://x.com/terrylinooo) · [PCDIY](https://pcdiy.com/ja/)

## ライセンス

MIT
