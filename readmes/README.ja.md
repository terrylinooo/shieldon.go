<h1><img src="../docs/images/logo.svg" alt="Shieldon" width="314" height="75"></h1>

<p>
  <a href="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml"><img src="https://github.com/terrylinooo/shieldon.go/actions/workflows/ci.yml/badge.svg?branch=main" alt="Build Status"></a>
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

CDN やロードバランサーの背後で動かす場合は、`httpx.NewVisitorFactory`（自前のプロキシ）または `httpx.ForEdge`（Cloudflare、AWS、Google、Azure）で構築した `Options.Visitors` を渡してください。そうしないと、すべての訪問者がプロキシのアドレスに見えてしまい、プロキシ自体が BAN されます。[インストール](https://terrylinooo.github.io/shieldon.go/ja/guide/installation.html#behind-a-cdn-or-a-load-balancer)を参照してください。期限切れの BAN とカウンターのクリーンアップは、ジョブとして定期実行するよう設定してください。[ストレージ](https://terrylinooo.github.io/shieldon.go/ja/guide/storage.html#scheduled-clean-up)を参照してください。

## ドキュメント

各ガイドの概要は[ドキュメント索引](https://terrylinooo.github.io/shieldon.go/ja/guide/)にまとめられています。API リファレンスは [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go) にあります。

- **はじめに**: [インストール](https://terrylinooo.github.io/shieldon.go/ja/guide/installation.html)、[仕組み](https://terrylinooo.github.io/shieldon.go/ja/guide/how-it-works.html)、[設定](https://terrylinooo.github.io/shieldon.go/ja/guide/configuration.html)、[ミドルウェア](https://terrylinooo.github.io/shieldon.go/ja/guide/middleware.html)、[フレームワーク](https://terrylinooo.github.io/shieldon.go/ja/guide/frameworks.html)。
- **保護**: [ルールコンポーネント](https://terrylinooo.github.io/shieldon.go/ja/guide/rule-components.html)、[ハニーポット](https://terrylinooo.github.io/shieldon.go/ja/guide/honeypot.html)、[スキャナープローブ](https://terrylinooo.github.io/shieldon.go/ja/guide/scanner-probes.html)、[他サイト宛てのリクエストの BAN](https://terrylinooo.github.io/shieldon.go/ja/guide/cross-site-bans.html)、[JavaScript Cookie](https://terrylinooo.github.io/shieldon.go/ja/guide/javascript-cookie.html)、[CAPTCHA ドライバー](https://terrylinooo.github.io/shieldon.go/ja/guide/captcha.html)。
- **運用**: [アラート](https://terrylinooo.github.io/shieldon.go/ja/guide/alerts.html)、[エッジファイアウォール](https://terrylinooo.github.io/shieldon.go/ja/guide/edge-firewalls.html)、[ストレージ](https://terrylinooo.github.io/shieldon.go/ja/guide/storage.html)、[複数サーバーでの運用](https://terrylinooo.github.io/shieldon.go/ja/guide/several-servers.html)、[既知の制限事項](https://terrylinooo.github.io/shieldon.go/ja/guide/known-limitations.html)。
- **ミドルウェアの先へ**: [拡張](https://terrylinooo.github.io/shieldon.go/ja/guide/extending.html)、[ミドルウェアを使わない場合](https://terrylinooo.github.io/shieldon.go/ja/guide/without-middleware.html)。
- **移植について**: [PORTING.md](../PORTING.md) では、PHP の各ファイルと対応する Go のファイルを対照し、PHP 版との意図的な相違点をすべて列挙しています。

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
