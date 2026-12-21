# Shieldon for Go ドキュメント {#shieldon-for-go-documentation}

Shieldon for Go のインストール、設定、運用のためのガイドです。Shieldon for Go は Go アプリケーション向けの Web アプリケーションファイアウォール（WAF）で、標準ライブラリ以外に依存しない `net/http` ミドルウェアとして動作します。まずは[インストール](installation.md)と[仕組み](how-it-works.md)から読み始めてください。それ以外のページはどの順番で読んでもかまいません。プロジェクトのトップページは [README](../../../readmes/README.ja.md)、API リファレンスは [pkg.go.dev](https://pkg.go.dev/github.com/terrylinooo/shieldon.go) にあります。

このモジュールは、PHP 版プロジェクトの Core（Shieldon 3.x のうちフレームワークに依存しない部分）の Go 移植版です。PHP 版プロジェクトの管理パネル、REST API、MCP サーバー、Artisan コマンドは Laravel 連携の一部であるため移植していませんが、それらが呼び出すアクションと設定は移植しています。

## はじめに {#getting-started}

| ドキュメント | 内容 |
|---|---|
| [インストール](installation.md) | 動作要件、モジュール、テーブル、ルーターのラップ、CDN やロードバランサーの背後でのクライアントのアドレス、定期的なクリーンアップ、アップデート。 |
| [仕組み](how-it-works.md) | 用語、検査パイプライン、判定、ルール、フィルター、BAN、イベント。 |
| [設定](configuration.md) | 各ステージのオプションとデフォルト値、実行時設定、アクション、各ページとその翻訳。 |
| [ミドルウェア](middleware.md) | オプション、セッション、各ページ、フェイルクローズ（遮断）とフェイルオープン（通過）、レスポンス後のアラート送信。 |
| [フレームワーク](frameworks.md) | `net/http`、Chi、Gorilla、Echo、Gin、Fiber。 |

## 防御 {#protection}

| ドキュメント | 内容 |
|---|---|
| [ルールコンポーネント](rule-components.md) | 実行時のステージの並び替えと切り替え、順序チェック、コードを書かずに作成するコンポーネント、リクエストの試行。 |
| [ハニーポット](honeypot.md) | JavaScript 内に隠したおとり URL。リクエストしたクライアントを BAN します。 |
| [スキャナープローブ](scanner-probes.md) | 脆弱性スキャナーが試行するパスを拒否し、試行を続けるクライアントを BAN します。 |
| [他サイト向けに発行されたリクエストの BAN](cross-site-bans.md) | ブラウザーが他のサイト向けに発行したリクエストがデフォルトで BAN されない理由と、BAN するための設定。 |
| [JavaScript Cookie](javascript-cookie.md) | JavaScript を実行しないクライアントへのチャレンジと、AJAX クライアントや API クライアントを引き続き動作させる方法。 |
| [CAPTCHA ドライバー](captcha.md) | 画像、Proof of Work、スライダーパズル、reCAPTCHA、Turnstile：それぞれが何を証明し、どれだけのコストがかかるか。 |

## 運用 {#operations}

| ドキュメント | 内容 |
|---|---|
| [アラート](alerts.md) | Slack、Discord、Telegram への BAN アラート、フラッド保護、レスポンス後の送信。 |
| [エッジファイアウォール](edge-firewalls.md) | 永久 BAN の Cloudflare、AWS WAF、Google Cloud Armor、Azure WAF へのプッシュと、エッジの背後でのクライアントのアドレスの読み取り。 |
| [ストレージ](storage.md) | SQL、キャッシュ、インメモリの各ストアと、定期的なクリーンアップ。 |
| [複数サーバーでの運用](several-servers.md) | どの状態がどこに保持されるか、すべてのサーバーで共有すべきもの。 |
| [既知の制限事項](known-limitations.md) | 知っておくべきトレードオフ。 |

## ミドルウェアの先へ {#beyond-the-middleware}

| ドキュメント | 内容 |
|---|---|
| [拡張](extending.md) | 独自のステージ、CAPTCHA ドライバー、設定、ストア。 |
| [ミドルウェアを使わない場合](without-middleware.md) | 独自のハンドラー内で判定に応じた処理を自分で行い、アラート、エッジ同期、クリーンアップを手動で組み込む方法。 |

## 移植について {#the-port}

[PORTING.md](../../../PORTING.md) では、PHP 版プロジェクトの Core の各ファイルと対応する Go のファイルを対照し、PHP 版との意図的な相違点をすべて挙げています。[CHANGELOG.md](../../../CHANGELOG.md) にはリリースごとの変更点を記載しています。Laravel 連携とその管理パネルに関する PHP 版プロジェクト自体のドキュメントは <https://terrylinooo.github.io/shieldon/3.x/> にあります。
