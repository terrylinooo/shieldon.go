# ストレージ {#storage}

[すべてのドキュメント](README.md)

Shieldon は 4 種類の状態を保持します。ルール（BAN と許可）、カウンター（フィルターのカウント、使用済みの CAPTCHA トークン、アラートのスロットル）、ログ、そして設定です。それぞれにコントラクト（インターフェース）があり、複数のストアが用意されています。

| 状態 | コントラクト | ストア |
|---|---|---|
| ルール | `rules.RuleRepository` | `sqlstore.NewRuleRepository`、`storage.NewInMemoryRuleRepository` |
| カウンター | `contracts.CounterStore` | `sqlstore.NewCounterStore`、任意の `contracts.Cache` 上で動作する `cachestore.NewCounterStore`、`storage.NewInMemoryCounterStore` |
| ログ | `logs.Repository` | `sqlstore.NewLogRepository`、`storage.NewInMemoryLogRepository` |
| 設定 | `contracts.SettingsRepository` | `sqlstore.NewSettingsRepository`、`storage.NewInMemorySettingsRepository` |
| エッジ同期の状態 | `edge.StateRepository` | `sqlstore.NewEdgeStateRepository`、`storage.NewInMemoryEdgeStateRepository` |

## SQL {#sql}

`storage/sqlstore` パッケージは、`database/sql` を介して MySQL（および MariaDB）、PostgreSQL、SQLite で動作します。ドライバーはお好みのものをインポートしてください。このモジュール自体はドライバーを一切インポートしません：

```go
conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL")) // github.com/jackc/pgx/v5/stdlib
if err != nil {
	log.Fatal(err)
}
db, err := sqlstore.NewDatabase(conn, enums.DialectPostgreSQL, "shieldon_")
if err != nil {
	log.Fatal(err)
}
if err := sqlstore.NewSchema(db).Create(ctx); err != nil { // once, and after an upgrade
	log.Fatal(err)
}
```

テーブルは PHP 版プロジェクトと同じ名前・同じカラムを使用しているため、PHP のサービスと Go のサービスでテーブルを共有できます。ただし例外が 1 つあります。設定テーブル内の認証情報は、それぞれの側の `SecretBox`（PHP では Laravel の暗号化機能、Go では通常 `settings.AESGCMBox`）によって暗号化されており、暗号化した側でしか復号できません。もう一方の側では `settings.ErrUnreadableSecret` が返されます。両者で設定テーブルを共有する場合は、双方が復号できるシークレットボックスを渡すか、認証情報を静的設定に保持してください（[設定](configuration.md#run-time-settings)）。独自のマイグレーションツールを使う場合は、`Schema.Statements()` で SQL を取得できます。

## キャッシュ {#caches}

`storage/cachestore` は、`contracts.Cache`（`Get`、TTL 付きの `Set`、`Delete`）を実装した任意のキャッシュにカウンターを保持します。Redis や Memcached 向けの小さなアダプターを用意するだけで十分です。キャッシュにはアトミックなインクリメントがないため、2 台のサーバーが同時にカウントすると、ときおりカウントが失われることがあります。SQL のカウンターストアは正確にカウントします。`storage/filecache` はローカルディレクトリを使う `contracts.Cache` で、1 台のマシン上のプロセス間で共有されます。

## インメモリ {#in-memory}

`storage.NewInMemory*` のストアはプロセス内に存在します。テストや単一プロセスでの運用に適しています。プロセスが終了すると、ルールとログは失われます。

## 複数サーバー {#several-servers}

ロードバランサーの背後では、すべてのサーバーがルールストア、カウンターストア、CAPTCHA のシークレットを共有する必要があります。共有しない場合、各サーバーが個別にカウントするため、リクエストを複数のサーバーに分散させたクライアントが制限をすり抜けてしまいます。どの状態がどこに保持されるか、共有しない場合に何が機能しなくなるかは、[複数サーバーでの運用](several-servers.md)にまとめています。

## 定期的なクリーンアップ {#scheduled-clean-up}

期限切れのルール、古いログ、期限切れのカウンターは、リクエスト処理中ではなく、定期ジョブによって削除されます。ルールとログには `actions.NewPruneExpired(ruleStore, logStore, clk, dispatcher).Prune(ctx, &days)` を、カウンターには SQL カウンターストアの `Prune(ctx)` を使用します（インメモリのストアは自動的に掃除され、キャッシュはエントリーが自動的に期限切れになります）。[ミドルウェアを使わない場合](without-middleware.md#scheduled-clean-up)を参照してください。

## 関連項目 {#see-also}

- [複数サーバーでの運用](several-servers.md)。
- [設定](configuration.md#run-time-settings)：設定ストア。
- [拡張](extending.md#other-stores-and-channels)：独自のストア。
