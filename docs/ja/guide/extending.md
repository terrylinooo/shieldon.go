# 拡張 {#extending}

[すべてのドキュメント](README.md)

Shieldon は、いくつかの決まったポイントで拡張できるように設計されています。このページでは、独自のステージの作成と順序チェック向けのステージ記述、ステージからの BAN の要求、CAPTCHA ドライバーの追加、設定の追加、そしてストアやアラートチャネルの置き換えについて説明します。

## 独自のステージ {#your-own-stage}

`inspection.Stage`（メソッドは `Inspect` の 1 つのみ）を実装し、他のステージとともに `inspection.NewInspectionPipeline` に渡します。訪問者ごとにカウントを行うステージであれば `inspection.Resettable` も実装してください。こうすることで、CAPTCHA が解かれたときにカウントがリセットされます。判定には `enums.ReasonCustomRule` を指定し、どのルールに一致したかを詳細（detail）に記載してください。ログには両方が記録され、組み込みの理由コードは組み込みステージ専用のまま保たれます。

```go
// BlockWpLoginProbes denies requests for WordPress's login page on a site
// that runs no WordPress.
type BlockWpLoginProbes struct{}

func (BlockWpLoginProbes) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	if strings.HasPrefix(visitor.NormalizedPath(), "/wp-login.php") {
		return inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, nil), nil
	}
	return nil, nil
}
```

次のステージに判定を委ねる場合は `nil, nil` を返します。エラーは、何らかの処理が失敗した場合（ストア、ルックアップ、完了済みのコンテキストなど）にのみ返してください。エラーが返るとパイプラインは停止し、ミドルウェアは 503 を返します。どのステージも判定を下さなかった場合、パイプラインの判定は `inspection.Undecided()` となり、そのアクションは許可（allow）です。判定を調べるときは `IsAllowed()` またはその `Action()` を使い、独自に作成した判定と比較することは決してしないでください。パスは `NormalizedPath()`（デコード済みで、`//`、`.`、`..` が解決されたもの）で読み取ってください。これにより `/x/../wp-login.php` のようなパスによるすり抜けを防げます。

通常のステージは、[レイアウト](rule-components.md)上では型名（`inspection.TypeName`）で表示され、そこで移動や無効化ができますが、順序チェックの対象になることはありません。

### ステージの記述 {#describing-your-stage}

ステージに ID、名前、説明、オプション、そして判定内容を持たせるには、代わりに `inspection.DescribedStage` を実装します。`Describe` はレシーバーを読み取ってはいけません。これにより、無効化されたステージもインスタンス化せずに記述できます。ID は保存された順序で参照される名前です（小文字の英字で始まり、以降は小文字の英字、数字、`_`、`.`、`-` で構成され、最大 64 文字）。そのため、一度公開した ID は変更しないでください。[順序チェック](rule-components.md#the-order-check)は、ステージの種類、判定、コストに基づいてステージを評価します。

```go
// BlockCountries denies the countries Cloudflare names in CF-IPCountry.
// Trust that header only behind Cloudflare (httpx.ForEdge).
type BlockCountries struct {
	Blocked []string // ISO codes, such as "XX"
}

func (*BlockCountries) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:           "app.countries",
		Name:         "Countries",
		Description:  "Denies requests from the blocked countries, by Cloudflare's CF-IPCountry header.",
		Kind:         enums.StageKindRule,
		Verdicts:     []enums.Action{enums.ActionDeny},
		Cost:         enums.StageCostMemory,
		Settings:     []string{"app.countries."},
		Translations: map[string]inspection.Translation{"zh_TW": {Name: "國家"}},
	}
}

func (s *BlockCountries) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	country, _ := visitor.Header("CF-IPCountry")
	if slices.Contains(s.Blocked, strings.ToUpper(country)) {
		return inspection.Deny(enums.ReasonCustomRule, "country "+country, nil, nil), nil
	}
	return nil, nil
}
```

記述の内容は、そのとおりであることを前提に利用されます。`Verdicts` には `Inspect` が返しうるすべてのアクションを列挙してください。また `enums.StageCostMemory` は、`Inspect` がリクエストを読み取るだけで副作用がない（ストア、カウンター、ネットワークを使わない）ことを保証するものです。[ドライラン](rule-components.md#try-a-request)では、そのステージを架空のリクエストに対して実行するためです。`Settings` には、そのステージのオプションとなる設定のキープレフィックスを列挙します（それらを[スキーマ](#your-own-settings)に追加してください）。`inspection.NewStageDescription` は記述を検証し、不正な記述が引き起こすエラーを返します。

### BAN の要求 {#asking-for-a-ban}

ハニーポットやスキャナープローブと同様に、ステージはファイアウォールに訪問者の BAN を要求できます。`inspection.BanRequest` を付けて拒否（deny）を返し、ステージの記述に `Bans: true` を指定してください。こうすることで、訪問者を通過させるステージより上にこのステージが配置されている場合に、順序チェックが警告を出します。

```go
ban, err := inspection.BanFor(3600)
if err != nil {
	log.Fatal(err)
}
ban, err = ban.WaitingFor(3, 600) // the third such request within 600 seconds
if err != nil {
	log.Fatal(err)
}
verdict := inspection.Deny(enums.ReasonCustomRule, "probe for WordPress", nil, &ban)
```

`inspection.BanForGood()` は永久 BAN を行います。ファイアウォールは、`shieldon.WithRequestedBans` で渡した `rules.RequestedBans` を通じて BAN を保存します。カウンターストアがある場合は、BAN が発動するまでに必要なリクエスト数をカウントします。内部アドレスが BAN されることはありません。BAN は `stage_ban` として[アラート](alerts.md)が送信され、永久 BAN は[エッジファイアウォール](edge-firewalls.md)へプッシュされます。

## 独自の CAPTCHA {#your-own-captcha}

`captcha.Captcha` を実装します。`Form(ctx, visitor, options)` はチャレンジフォーム内に配置するフィールドとスクリプトを返し（すべての値はエスケープすること）、`Verify(ctx, visitor, input)` は送信されたフィールドが CAPTCHA を解いているかどうかを報告します。エラーはすべて失敗として扱われ、通過になることはありません。フォームと回答が別々のサーバーに届く可能性があるため、2 つの呼び出しの間で状態を保持しないでください。ドライバーは `Options.Captcha` としてミドルウェアに渡します。

フォームにスタイルが必要なドライバーは、`captcha.HasStyles` も実装します。ミドルウェアはそのスタイルを CSP の nonce 付きでページの `<head>` に挿入します（[ミドルウェア](middleware.md#the-pages)を参照）。テキストには `options.TextOr(key, def)` を使い、キーはドライバー独自のプレフィックス配下に置いてください。こうすることで、ページ側でテキストを翻訳できます。

## 独自の設定 {#your-own-settings}

独自の設定をスキーマに追加すると、実行時に編集できるようになり、Shieldon の設定と同様に検証されます：

```go
blocked, err := settings.NewSetting("app.countries.blocked", enums.SettingTypeStrings, settings.Bounds{})
if err != nil {
	log.Fatal(err)
}
schema := settings.DefaultSchema().With(blocked)
```

`settings.Bounds` には、整数の場合は最小値と最大値、文字列の場合はパターン、または選択肢のリストを指定します。

## その他のストアとチャネル {#other-stores-and-channels}

- 各ストアはインターフェースです：`rules.RuleRepository`、`contracts.CounterStore`、`logs.Repository`、`contracts.SettingsRepository`、`edge.StateRepository`、`components.Repository`。いずれかを実装すると、その状態を別の場所に保持できます。同梱の実装は[ストレージ](storage.md)に記載しています。`cachestore.NewCounterStore` は任意の `contracts.Cache`（`Get`、TTL 付きの `Set`、`Delete`）を受け取るため、通常は独自のカウンターストアを作るより手間がかかりません。
- 別のアラートチャネルを追加するには、`alerts.Sender` を実装し、`alerts.Channel{Name: "...", Sender: ...}` として `alerts.NewChannels` に渡します。別の HTTP クライアントで送信するには、`alerts.WebhookPoster` を実装します。[アラート](alerts.md#channels)を参照してください。
- イベント（`events` パッケージ）は任意の `contracts.EventDispatcher` に送られます。同梱の実装は `dispatch.New` です。[仕組み](how-it-works.md#events)を参照してください。

## 関連項目 {#see-also}

- [仕組み](how-it-works.md)：独自のステージが加わるパイプライン。
- [ルールコンポーネント](rule-components.md)：順序チェックとドライラン。
- [ミドルウェアを使わない場合](without-middleware.md)：判定に基づく処理を自分で行う方法。
