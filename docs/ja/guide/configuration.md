# 設定 {#configuration}

[すべてのドキュメント](README.md)

Shieldon for Go には設定ファイルがありません。各ステージ、ストア、オプションはコンストラクター引数または設定構造体として渡すため、内容はコンパイラーがチェックします。このページでは、各ステージのオプションとデフォルト値を示します。続いて、サイトの稼働中に独自の管理ページから変更できる実行時設定、アドレスを BAN・許可するアクション、訪問者向けのページとその翻訳について説明します。

## ステージ {#the-stages}

各ステージはコンストラクターでオプションを受け取ります。`Default...Config()` 関数は PHP 版プロジェクトのデフォルト値を返すので、必要なフィールドだけを変更してください。構築しないステージにはコストがかかりません。

| ステージ | コンストラクター | オプションとデフォルト値 |
|---|---|---|
| IP ルール | `checks.NewIPRule(allow, deny, denyAll)` | IPv4・IPv6 のアドレスおよび CIDR 範囲。許可リストが優先され、`denyAll` は許可されていない全員を拒否します。 |
| ルールリスト | `checks.NewRuleListRule(ruleStore, clk, escalation)` | `escalation` が nil の場合、エスカレーションは行いません。`rules.DefaultEscalation()` へのポインターを渡すと、前回から 5 秒以内のリクエストが 10 回続いた時点で永久 BAN にします。1,800 秒の間隔が空くとカウントは最初からやり直しになります。 |
| 信頼されたクローラー | `checks.NewTrustedBotRule(resolver, counters, clk, cfg)` | `checks.DefaultTrustedBotConfig()`：対象は Google、Bing、Yahoo、Yandex、Facebook、Twitter で、なりすましは拒否します。ルックアップは 1 分あたりクライアントごとに 10 回、全体で 100 回までです。検証済みのクライアントは 1 時間、なりすましは 5 分間記憶します。 |
| ハニーポット | `checks.NewHoneypotRule(traps, cfg)` | `checks.DefaultHoneypotConfig()`：BAN の期間は 1 日で、クロスサイトリクエストは BAN しません。[ハニーポット](honeypot.md)を参照してください。 |
| スキャナープローブ | `checks.NewProbeRule(catalogue, cfg)` | `checks.DefaultProbeConfig()`：10 分以内に 3 回目のプローブがあった時点で 1 日間 BAN します。クロスサイトリクエストは BAN しません。[スキャナープローブ](scanner-probes.md)を参照してください。 |
| ユーザーエージェント | `checks.NewUserAgentRule(deny, denyEmpty)` | 拒否するユーザーエージェントの文字列断片と、空のユーザーエージェントを拒否するかどうか。 |
| ヘッダー | `checks.NewHeaderRule(deny, require)` | 拒否する `[]checks.HeaderFragments` と、リクエストに必須のヘッダー名。 |
| 逆引き DNS | `checks.NewRDNSRule(resolver, deny, requireHostname, requireForwardMatch)` | 拒否するドメインと、正引きで元のアドレスに解決されるホスト名をクライアントに求めるかどうか。PHP のデフォルトではオフです。 |
| 頻度 | `filters.NewFrequencyFilter(counters, clk, cfg)` | `filters.DefaultFrequencyConfig()` はすべての制限をオフにします。`PerSecond`、`PerMinute`、`PerHour`、`PerDay`（`*int`）を設定してください。PHP 版の初期値は 5、60、1,000、5,000 です。 |
| Cookie | `filters.NewCookieFilter(counters, clk, cfg)` | `filters.DefaultCookieConfig()`：Cookie は `ssjd=1` で、Cookie なしのリクエストは 1 時間あたり 5 回までです。[JavaScript Cookie](javascript-cookie.md) を参照してください。 |
| Referer | `filters.NewRefererFilter(counters, clk, cfg)` | `filters.DefaultRefererConfig()`：`Referer` なしのリクエストは 1 時間あたり 10 回までです。 |
| クライアントあたりのセッション数 | `filters.NewMultiSessionFilter(counters, cfg)` | `filters.DefaultMultiSessionConfig()`：クライアントごとに 1 時間あたり 5 セッションまでです。 |
| オンライン訪問者数 | `filters.NewSessionLimitFilter(counters, cfg)` | `filters.DefaultSessionLimitConfig()`：上限は 1,000 人で、各訪問者は最後のリクエストから 300 秒間オンラインとみなされます。 |

すべてのフィルター、信頼されたクローラー、そして複数回のリクエストを待ってから発動する BAN は、IPv6 クライアントをネットワーク単位で数えます。フィルターと信頼されたクローラーではそれぞれの設定の `IPv6Prefix` で、待機型の BAN では `rules.NewRequestedBans` の最後の引数で指定します。デフォルトは `/64` です。

ファイアウォールは、判定に続く BAN をオプションとして受け取ります：

```go
bans, err := rules.NewTemporaryBans(ruleStore, clk, rules.DefaultTemporaryBanSeconds) // an hour
if err != nil {
	log.Fatal(err)
}
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithTemporaryBans(bans),
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)),
)
```

`WithEvents` はディスパッチャーを追加し（[仕組み](how-it-works.md#events)を参照）、`WithClock` はテスト用のクロック（`clock.NewFrozenAt`）を設定します。

## 実行時設定 {#run-time-settings}

PHP 版プロジェクトの管理パネルでは、サイトの稼働中にファイアウォールを変更できます。BAN、許可、制限、ステージの順序などです。パネル自体は Laravel の機能ですが、パネルが呼び出しているのは Core であり、このモジュールはそのすべてを移植しています。パッケージ `settings` は Settings ページで編集する内容を保持し、パッケージ `actions` はパネルのボタンと同じ処理を行います。これらの上に、独自の管理ページ、CLI、API を構築してください。

`settings.DefaultSchema()` には、PHP のパネルで編集できるすべての設定（`filters.frequency.per_minute`、`bans.temporary_seconds`、`rules.ip.allow`、`captcha.driver`、エッジプロバイダーの各フィールドなど）が、型と値の範囲付きで定義されています。独自の設定は `With` で追加できます。`settings.Resolve` は保存済みの値を静的設定の上に重ね合わせ、その結果を型付きのゲッターで読み取ります：

```go
ctx := context.Background()
var db *sqlstore.Database // your database
store := sqlstore.NewSettingsRepository(db)
schema := settings.DefaultSchema()
static := map[string]any{"filters": map[string]any{"frequency": map[string]any{"per_minute": 60}}}

box, err := settings.NewAESGCMBox([]byte(os.Getenv("SHIELDON_SETTINGS_KEY"))) // 32 bytes
if err != nil {
	log.Fatal(err)
}
update := actions.NewUpdateSettings(store, schema, actions.UpdateSettingsConfig{Static: static, Secrets: box})
current, err := update.Update(ctx, map[string]any{"filters.frequency.per_minute": 30}, nil)
if err != nil {
	log.Fatal(err) // an *settings.InvalidSettingError names the setting
}
perMinute, err := current.NullableInt("filters.frequency.per_minute", nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(*perMinute)
```

- スキーマが受け付けない値に対しては `*settings.InvalidSettingError` が返されます。その `Key` が該当する設定名を示し、エラーは `settings.ErrInvalidSetting` をラップしています。
- 認証情報（エッジプロバイダーのシークレット）は、`settings.SecretBox` で暗号化された状態でのみ保存されます。`settings.NewAESGCMBox` は、データベースの外で管理する 32 バイトの鍵を使って AES-256-GCM で暗号化します。復号には `Settings.Secret` を使います。別の鍵で暗号化された値は、壊れたデータとして読み取られることはなく、必ず `settings.ErrUnreadableSecret` になります。
- 設定テーブルを共有する PHP と Go のサービスは、互いの認証情報を復号できません。PHP は Laravel の encrypter で暗号化し、`AESGCMBox` は `aesgcm1:` + AES-256-GCM で暗号化するためです。両方が復号できる `SecretBox`（たとえば同じ KMS を呼び出すもの）を双方に渡すか、認証情報を静的設定に置いてください。通常の設定はそのまま共有されます。
- `UpdateSettingsConfig.Check` を使うと、保存される直前の設定に独自のチェックを実行し、不適切な設定を拒否できます。
- 設定が変更されたら、解決済みの設定からステージを再構築してください。ファイアウォール自体は設定を保持しません。

## アクション {#actions}

各アクションはコンストラクターでストアを受け取り、対応するイベントをディスパッチし（不要なら nil ディスパッチャーを渡します）、入力を検証します（エラーは `actions.ErrInvalidArgument` をラップします）：

| アクション | 処理内容 | イベント |
|---|---|---|
| `NewBanIP(...).Ban(ctx, ip)`, `.BanFor(ctx, ip, seconds)` | アドレスを永久に、または一定期間 BAN します。 | `IPBanned` |
| `NewUnbanIP(...).Unban(ctx, ip)` | BAN を解除します。 | `IPUnbanned` |
| `NewAllowIP(...).Allow(ctx, ip)`, `.AllowFor(...)` | アドレスを許可し、すべてのステージを通過させます。 | `IPAllowed` |
| `NewRevokeAllow(...).Revoke(ctx, ip)` | 許可を取り消します。 | `AllowRevoked` |
| `NewResetCounters(...).Reset(ctx, ip)` | クライアントのカウントをリセットします。 | `CountersReset` |
| `NewResolveChallenge(...).Resolve(...)` | CAPTCHA の回答を確認し、一時的な BAN を解除します。 | `CaptchaPassed` |
| `NewPruneExpired(...).Prune(ctx, &days)` | 期限切れのルールと古いログを削除します。 | `ExpiredPruned` |
| `NewUpdateSettings(...).Update(ctx, values, forget)` | 設定を検証して保存します。 | `SettingsUpdated` |
| `NewArrangePipeline(...).Arrange(...)` | 順序チェックを行ったうえで、ステージの順序と有効・無効の切り替えを保存します。 | `SettingsUpdated` |
| `NewKeepOffEdge(...).Keep(ctx, ranges)` | 指定した範囲をエッジのリストから除外します。 | `SettingsUpdated` |
| `NewSyncEdge(...).Sync(ctx, dryRun)` | エッジ同期を実行し、その結果を記録します。 | `EdgeSynced` |

手動 BAN は CAPTCHA では解除されず、有効期限の有無にかかわらず[エッジファイアウォール](edge-firewalls.md)へプッシュされます。

## ページと翻訳 {#pages-and-translations}

[ミドルウェア](middleware.md#the-pages)は、ブロックページ（403、キューの場合は 503）とチャレンジページを `middleware.DefaultRender` で出力します。これらはシンプルな英語のページです。サイトのデザインや言語に合わせるには、次の方法を使います：

- `Options.Render` には `middleware.RenderFunc` を指定します。この関数は `middleware.Page` を受け取り、独自のテンプレートでページを出力します。
- `Options.FormOptions` は、リクエストごとに CAPTCHA の言語（`Locale`、たとえば `zh_TW`）、ページの CSP nonce、キーごとの CAPTCHA のテキスト（`image.label`、`pow.working`、`slider.hint` など）を返します。キーが存在しない場合は、ドライバーの英語のテキストが使われます。同じ言語と nonce はページにも渡されます。
- [アラート](alerts.md#wording)の文言は、`alerts.ComposerConfig.Messages` または `MessagesFunc` から取得されます。

## 関連項目 {#see-also}

- [仕組み](how-it-works.md)：各ステージが何を判定するか。
- [ルールコンポーネント](rule-components.md)：実行時のステージの順序。
- [拡張](extending.md#your-own-settings)：独自の設定。
