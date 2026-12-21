# ルールコンポーネント {#rule-components}

[すべてのドキュメント](README.md)

PHP 版プロジェクトの管理パネルには **ルールコンポーネント** ページがあります。このページでは、検査ステージの並び替えと有効・無効の切り替え、保存前のすべての順序の判定、コードを書かずにコンポーネントを作成すること、サンプルリクエストの試行ができます。パネル自体は移植されていませんが、パネルが扱う機能はすべて移植されています。パッケージ `pipeline`（レイアウト、順序チェック、ドライラン）とパッケージ `components`（コンポーネント）がそれにあたります。このページでは、独自の管理ページ、CLI、デプロイ時のチェックからこれらを使う方法を説明します。ステージそのものについては[仕組み](how-it-works.md)を参照してください。

## 順序の決まり方 {#where-the-order-comes-from}

ステージはあなたのコードが構築し、デフォルトではコードで指定した順序で並びます。`pipeline.Layout` は、実行時に保存された内容をその上に適用します。保存先は次の 3 つの設定で、いずれもコードとの差分のみを保持します：

- `pipeline.order`（`pipeline.SettingOrder`）：順序。デフォルトと異なる場合にのみ保存されます。
- `pipeline.enabled` と `pipeline.disabled`（`SettingEnabled`、`SettingDisabled`）：デフォルトに反して有効または無効に切り替えたステージ。一度も切り替えていないステージは、引き続きコードの指定に従います。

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

これを実行すると、すべてのステージが出力されます。コードで除外したステージは無効の状態で表示され、それぞれデフォルト順序で直前にある組み込みステージの後に並びます：

```text
[ip rule_list trusted_bots honeypot probes user_agent header rdns frequency cookie referer multi_session session_limit]
```

- 何も保存されていない場合は、設定されたステージがその順序で実行されます。
- 保存された順序は維持されます。その後に追加されたステージは、デフォルト順序で直前にあるステージの後に配置されます。なくなったステージは除外され、`layout.Unknown()` に列挙されます。
- `pipeline.disabled` にあるステージは無効、`pipeline.enabled` にあるステージは有効になります。それ以外のステージは、コードで設定されている場合に有効になります。

保存された値は設定の `Strings` ゲッターで `pipeline.Stored` に読み込み、有効になっているステージからパイプラインを構築します：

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

有効になっているのにコードで構築していないステージ（`configured` から除外した組み込みステージ）も、ここで構築する必要があります。どのステージが該当するかは `entry.TypeName` で分かります。`layout.Reset()` はコードだけで決まるレイアウトを、`layout.ToSettings()` はレイアウトを保存するための設定を返します。

## 順序チェック {#the-order-check}

`pipeline.Judge(layout, temporaryBans)` は、順序を保存する前に判定します。エラーのある順序は拒否し、警告は表示したうえでそのまま通してください。判定の対象になるのは、自身の役割を記述しているステージ（[`inspection.DescribedStage`](extending.md#describing-your-stage)）のみです。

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

一部のルールは、ステージが記述する役割に基づいて、あらゆるステージに適用されます：

| 検出項目 | 種類 | 理由 |
|---|---|---|
| `allow_after_filter`、`custom_allow_after_filter`：許可できるステージがフィルターより後で実行される | Shieldon 自身のステージではエラー、コンポーネントや独自のステージでは警告 | そのステージが通す訪問者が先にカウントされ、チャレンジを受ける可能性があります。 |
| `deny_after_filter`：拒否またはチャレンジを行うステージ（フィルターではなく、許可もできないもの）がフィルターより後で実行される | 警告 | リクエストが先にカウントされ、代わりにフィルターがチャレンジや BAN を行う可能性があります。 |
| `costly_before_cheap`：許可できない DNS ルックアップのステージが、拒否を行うより低コストなステージより前で実行される | 警告 | 低コストなステージで拒否できたはずのリクエストに、ルックアップのコストがかかります。 |
| `nothing_enabled`：すべてのステージが無効 | 警告 | すべてのリクエストが通過します。 |

その他の検出項目は、管理者が Shieldon 自身のステージに期待する動作を、ステージの ID に基づいて保護します：

| 検出項目 | 種類 | 理由 |
|---|---|---|
| `manual_rules_shadowed`：保存済みルール（`rule_list`）が、IP ルール以外のブロックするステージ（フィルター以外）より後で実行される | エラー | 許可したアドレスがブロックされる可能性があります。 |
| `bans_skipped`、`custom_bans_skipped`：IP ルール以外の許可できるステージが、保存済みルールより前で実行される | 信頼されたクローラーではエラー、コンポーネントや独自のステージでは警告 | そのステージが通した相手は、手動 BAN と一時的な BAN をすり抜けます。 |
| `allow_list_shadowed`：IP ルール（`ip`）が、保存済みルール以外のブロックするステージより後で実行される | エラー | IP ルールの許可リストが優先されなくなります。 |
| `bans_over_allow_list`：保存済みルールが IP ルールより前で実行される | 警告 | BAN が IP 許可リストより優先されます。 |
| `custom_allow_before_ip`：許可できるコンポーネントや独自のステージが、IP ルールより前で実行される | 警告 | そのステージが通した相手は、IP 拒否リストをすり抜けます。 |
| `crawlers_blocked`：IP ルール、保存済みルール、BAN を要求するステージ以外のブロックするステージ（フィルター以外）が、信頼されたクローラーより前で実行される | 警告 | 条件に一致した本物の検索エンジンが、検証される前にブロックされます。 |
| `ban_before_allow`：BAN を要求するステージ（ハニーポット、スキャナープローブ）が、IP ルールと保存済みルール以外の許可できるステージより前で実行される | 警告 | 信頼されたクローラーなど、そのステージが通すはずだった相手が代わりに BAN されます。 |
| `session_limit_unguarded`：オンライン訪問者数の制限が、前段に頻度フィルターがない状態で実行される | 警告 | Cookie を破棄するボットが、リクエストごとに枠を 1 つ占有します。 |
| `stored_rules_off`：一時的な BAN が有効なのに保存済みルールが無効 | 警告 | BAN は保存されますが、何も作用しません。 |

ファイアウォールを緩める警告（`custom_bans_skipped`、`custom_allow_before_ip`、`stored_rules_off`、`nothing_enabled`）は、その `enums.OrderProblem` で `NeedsConfirmation()` を返します。PHP 版のパネルでは、これらを保存する前にパスワードの再入力を求めます。独自の管理ページでも確認を求めるようにしてください。

したがって、[ハニーポット](honeypot.md)と[スキャナープローブ](scanner-probes.md#hits-that-do-not-ban)は、デフォルトどおり IP ルール、保存済みルール、信頼されたクローラーより後に配置してください。

## 順序の保存 {#saving-an-order}

`actions.NewArrangePipeline(update).Arrange(ctx, layout, order, disabled, temporaryBans)` は新しい順序を判定し、`actions.UpdateSettings`（[設定](configuration.md#run-time-settings)）を通じて保存したうえで、現在有効なレイアウトと警告を返します。エラーのある順序では、すべての検出項目を列挙した `*pipeline.RefusedError` が返されます。すべてのステージをちょうど 1 回ずつ指定していない順序では、`pipeline.ErrInvalidArgument` をラップしたエラーが返されます。このアクションは `events.SettingsUpdated` をディスパッチするため、独自のリスナーでパイプラインを再構築できます。

2 人が同時に保存すると、どちらのチェックも許可しないはずの内容が組み合わさって保存される可能性があります。複数の管理者やサーバーが同時に保存しうる場合は、独自のロック（データベースや Redis のロック）の下で `Arrange` を実行してください。

## コードを書かずに作るコンポーネント {#components-built-without-code}

コンポーネントは、データから構築されるステージです。名前、用途、1～20 個の条件、リクエストがすべての条件を満たす必要があるか、いずれか 1 つでよいか、そしてリクエストをどう扱うか（allow、deny、challenge）で構成されます。条件では、パス、メソッド、ヘッダー（送信されている、等しい、含む）、ユーザーエージェント（含む、等しい）、アドレス（IPv4 または IPv6 の範囲内）を読み取ることができ、否定することもできます。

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

- `components.FromValues` は、管理フォームが送信するようなデコード済みの JSON からコンポーネントを読み取ります。不正な場合は、問題のあるフィールド（`conditions.2.value`）を示す `*components.InvalidComponentError` を返します。
- コンポーネントは、`components.Repository` を実装した独自のストアに保存してください。このモジュールにはコンポーネント用のテーブルは含まれていません。コンポーネントは `Source: enums.StageSourcePanel` とその `Component` を持つエントリとして、`pipeline.Arrange` の第 3 引数に渡します。これにより、他のステージと同様に並び替えや切り替えができます。新しいコンポーネントは無効の状態で作成されます。
- コンポーネントがブロックしたリクエストは、理由 `custom_rule`、詳細にコンポーネント名を付けてログに記録されます。

### パスの照合方法 {#how-a-path-is-matched}

- リクエストのパスは 2 通りに読み取られます。ルーターが照合するとおりのパス（`Visitor.RouterPath`）と、`//`、`.`、`..` を解決した正規化済みのパス（`Visitor.NormalizedPath`）です。拒否またはチャレンジを行うコンポーネントは、どちらか一方で条件が成立すれば一致とみなすため、`/x/../admin` も `/admin` に対する拒否で引き続きブロックされます。許可を行うコンポーネントは、両方で条件が成立した場合にのみ一致とみなすため、`/x/../webhooks` が `/webhooks` 向けに書かれた許可を流用することはできません。否定したパス条件も同じ規則に従います。
- 条件のパスは正規化済みの形で記述します（`%` エスケープ、`//`、`.`、`..`、末尾の `/` は拒否されます）。
- 「等しい」はパス全体を比較します。「で始まる」はセグメント単位で区切るため、`/webhooks` は `/webhooks` と `/webhooks/github` に一致しますが、`/webhooksevil` には一致しません。パターンの `*` は、`/` を含む任意の文字列を表します。
- メソッド `GET` は `HEAD` にも一致します。

正規表現は使えないため、条件の処理が遅くなることはありません。1 つのパターンに含められる `*` は最大 8 個です。

コンポーネントはクエリ文字列やボディを読み取れません（`Visitor` はどちらも保持していません）。条件で表現できない処理には、[独自のステージ](extending.md#your-own-stage)を作成してください。

## リクエストを試す {#try-a-request}

`pipeline.NewTrial` は、サンプルリクエストをレイアウトに通し、どのステージがどのような理由で判定を下すかを示します：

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

ユーザーエージェントルールで `curl` を拒否している場合、これは `user_agent deny [rule_list]` を出力します。実行されるのはインメモリで検査するステージ（IP ルール、ユーザーエージェントルール、ヘッダールール、ハニーポット、プローブ、コンポーネント）のみです。保存済みルール、信頼されたクローラー、逆引き DNS ルール、フィルターはスキップされるため、試行によってカウント、保存、ルックアップが発生することはありません。実際のリクエストではそこで判定が下された可能性があるため、判定より前にスキップされたステージは `result.Skipped` に列挙されます。

## 関連項目 {#see-also}

- [仕組み](how-it-works.md)：ステージとその判定。
- [拡張](extending.md)：独自のステージ。自身の役割を記述すれば、順序チェックの判定対象になります。
