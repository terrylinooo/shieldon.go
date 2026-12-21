# インストール {#installation}

[すべてのドキュメント](README.md)

このページでは、Go アプリケーションに Shieldon をインストールする手順を説明します。必要な環境、モジュールの導入、テーブルの作成、ルーター全体へのミドルウェアの適用、CDN やロードバランサーの背後でクライアントの実際の IP アドレスを取得する方法、定期的なクリーンアップ、動作確認の手順、そしてアップデート後に行うべき作業について解説します。

## 必要な環境 {#requirements}

- Go 1.24 以降。
- サードパーティ製モジュールは不要です。Shieldon は標準ライブラリのみに依存しています。
- ルール（BAN と許可）、カウンター、ログを保存するためのデータベース：MySQL（または MariaDB）、PostgreSQL、SQLite のいずれかを、`database/sql` と自分でインポートするドライバー（`modernc.org/sqlite`、`github.com/go-sql-driver/mysql`、`github.com/jackc/pgx/v5/stdlib` など）を通じて使用します。単一プロセスで動かす場合は、代わりにすべてをインメモリで保持することもできます（[ストレージ](storage.md#in-memory)）。
- 複数のサーバーで運用する場合は、すべてのサーバーで共有するストアが必要です。[複数サーバーでの運用](several-servers.md)を参照してください。

## モジュールのインストール {#install-the-module}

```sh
go get github.com/terrylinooo/shieldon.go
```

インポートパスは `github.com/terrylinooo/shieldon.go` で、ルートパッケージの名前は `shieldon` です。API リファレンスは [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go) で参照できます。

## テーブルの作成 {#create-the-tables}

`sqlstore.NewSchema(db).Create(ctx)` を実行すると、`sqlstore.NewDatabase` に指定したテーブルプレフィックスでテーブルが作成されます。インストール時に実行し、アップデート後にも再度実行してください。不足しているものだけを追加し、既存のものには手を加えません。テーブルは PHP 版プロジェクトと同じ名前・同じカラムで構成されているため、PHP のサービスと Go のサービスでテーブルを共有できます。独自のマイグレーションツールを使う場合は、`Schema.Statements()` で SQL を取得できます。

## ルートの保護 {#protect-your-routes}

ストア、ステージ、ファイアウォールは起動時に一度だけ構築し、ルーター全体をミドルウェアでラップします：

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

- 検査パイプラインは、指定した順番でステージを実行します。ルールを先に、フィルターを後に配置してください。[仕組み](how-it-works.md#the-inspection-pipeline)では PHP 版プロジェクトの標準の順序ですべてのステージを紹介しており、[設定](configuration.md)では各ステージのオプションを説明しています。
- この例では `127.0.0.1` が IP の許可リストに含まれているため、マシン自身から送信したリクエストはそれ以上検査されません。ローカルで制限を試す場合は、これを外してください。
- 個別のルートではなく、ルーター全体をラップしてください。[スキャナープローブ](scanner-probes.md)や[ハニーポット](honeypot.md)は、どのルートにも該当しないパスへのリクエストを捕捉するためです。Chi、Gorilla、Echo、Gin、Fiber での例は[フレームワーク](frameworks.md)を参照してください。
- ファイアウォールはフェイルクローズ（遮断）で動作します。ストアがダウンしている場合、訪問者には 503 が返されます（[ミドルウェア](middleware.md#when-the-firewall-cannot-decide)）。

## CDN やロードバランサーの背後で使う場合 {#behind-a-cdn-or-a-load-balancer}

デフォルトでは、クライアントは `r.RemoteAddr` で識別されます。プロキシの背後では、すべてのリクエストがプロキシから届くように見えるため、BAN はすべてプロキシに対して行われ、結果として全員が BAN されてしまいます。プロキシの背後で本番運用を始める前に、`httpx.NewVisitorFactory`（自前のプロキシの場合）または `httpx.ForEdge`（Cloudflare、AWS、Google、Azure の場合）で構築した `Options.Visitors` を渡してください：

```go
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})
if err != nil {
	log.Fatal(err)
}
shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

各エッジと、そこで読み取るヘッダーの一覧は[ミドルウェア](middleware.md#behind-a-cdn-or-a-load-balancer)に記載されています。

## クリーンアップのスケジュール設定 {#schedule-the-clean-up}

期限切れの BAN、古いログ、期限切れのカウンターは、リクエストの処理中に削除されることはありません。クリーンアップは 1 台のサーバー上で、定期実行ジョブ（たとえば 1 日 1 回）から実行してください：

```go
retention := 30 // days of logs to keep; nil keeps them all
if _, err := actions.NewPruneExpired(ruleStore, logStore, clk, nil).Prune(ctx, &retention); err != nil {
	log.Print(err)
}
if _, err := counters.Prune(ctx); err != nil { // sqlstore.CounterStore
	log.Print(err)
}
```

`logStore` は `sqlstore.NewLogRepository(db)` です。[ストレージ](storage.md#scheduled-clean-up)を参照してください。

## 動作確認 {#check-the-setup}

`127.0.0.1` を許可リストから外し、`SHIELDON_CAPTCHA_SECRET` にシークレットを設定した状態でプログラムを起動して、1 秒以内に 6 回リクエストを送信します：

```sh
for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/; done
```

最初の 5 回は `200` が返り、6 回目には `403` と CAPTCHA ページが返されます。その後 1 時間は、ブラウザーで CAPTCHA を解くまですべてのリクエストに同じ結果が返されます。このアドレスは、一時的な BAN としてルールテーブルに登録されています。

## Shieldon のアップデート後 {#after-updating-shieldon}

該当リリースの [CHANGELOG.md](../../../CHANGELOG.md) を確認してから、`sqlstore.NewSchema(db).Create(ctx)` を再度実行してください（新しいリリースで必要なものが追加されます）。すべてのサーバーで同じバージョンを実行する必要があります。テーブルとカウンターを共有しているためです。

## 関連項目 {#see-also}

- [仕組み](how-it-works.md)：ステージ、判定、BAN。
- [ミドルウェア](middleware.md)：オプション、セッション、ページ。
- [設定](configuration.md)：各ステージのオプションと実行時設定。
