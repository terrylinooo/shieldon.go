# Erweiterung {#extending}

[Gesamte Dokumentation](README.md)

Shieldon ist darauf ausgelegt, an einigen klar definierten Stellen erweitert zu werden. Diese Seite erklärt, wie Sie eine eigene Stufe schreiben und für die Reihenfolgeprüfung beschreiben, wie eine Stufe eine Sperre anfordert, wie Sie einen CAPTCHA-Treiber und eigene Einstellungen hinzufügen und wie Sie die Stores und die Benachrichtigungskanäle austauschen.

## Eigene Stufe {#your-own-stage}

Implementieren Sie `inspection.Stage` (eine einzige Methode, `Inspect`) und übergeben Sie die Stufe zusammen mit den anderen an `inspection.NewInspectionPipeline`. Zählt die Stufe pro Besucher, implementieren Sie zusätzlich `inspection.Resettable`, damit ihre Zählung nach einem gelösten CAPTCHA von vorn beginnt. Versehen Sie ihre Entscheidungen mit `enums.ReasonCustomRule` und nennen Sie im Detail, welche Regel gegriffen hat: So landet beides in Ihren Protokollen, und die eingebauten Gründe bleiben den eingebauten Stufen vorbehalten.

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

Geben Sie `nil, nil` zurück, um die Entscheidung der nächsten Stufe zu überlassen, und einen Fehler nur dann, wenn etwas fehlgeschlagen ist (ein Store, ein Lookup, ein beendeter Context): Der Fehler hält die Pipeline an, und die Middleware antwortet mit 503. Entscheidet keine Stufe, lautet die Entscheidung der Pipeline `inspection.Undecided()`, deren Aktion allow ist: Prüfen Sie eine Entscheidung mit `IsAllowed()` oder über ihre `Action()`, niemals durch Vergleich mit einer selbst erzeugten Entscheidung. Lesen Sie den Pfad mit `NormalizedPath()` (dekodiert, `//`, `.` und `..` aufgelöst), damit `/x/../wp-login.php` nicht durchschlüpfen kann.

Eine einfache Stufe erscheint in einem [Layout](rule-components.md) unter ihrem Typnamen (`inspection.TypeName`), kann dort verschoben und abgeschaltet werden und wird von der Reihenfolgeprüfung nie bewertet.

### Die eigene Stufe beschreiben {#describing-your-stage}

Um der Stufe eine ID, einen Namen, eine Beschreibung und Optionen zu geben und anzugeben, worüber sie entscheidet, implementieren Sie stattdessen `inspection.DescribedStage`: `Describe` darf seinen Receiver nicht lesen, damit sich eine abgeschaltete Stufe beschreiben lässt, ohne sie zu erzeugen. Über die ID wird die Stufe in einer gespeicherten Reihenfolge benannt (ein Kleinbuchstabe, gefolgt von Kleinbuchstaben, Ziffern, `_`, `.` und `-`, höchstens 64 Zeichen); ändern Sie sie daher nach der Veröffentlichung nicht mehr. Die [Reihenfolgeprüfung](rule-components.md#the-order-check) bewertet die Stufe nach ihrer Art, ihren Entscheidungen und ihren Kosten.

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

Auf die Zusagen der Beschreibung wird sich verlassen: `Verdicts` führt jede Aktion auf, die `Inspect` zurückgeben kann, und `enums.StageCostMemory` sichert zu, dass `Inspect` ausschließlich die Anfrage liest und keine Nebenwirkungen hat (kein Store, kein Zähler, kein Netzwerk), denn der [Dry Run (Probelauf)](rule-components.md#try-a-request) führt die Stufe dann mit einer erfundenen Anfrage aus. `Settings` führt die Schlüsselpräfixe der Einstellungen auf, die ihre Optionen bilden (fügen Sie diese [Ihrem Schema](#your-own-settings) hinzu). `inspection.NewStageDescription` prüft eine Beschreibung und gibt den Fehler zurück, den eine fehlerhafte Beschreibung verursachen würde.

### Eine Sperre anfordern {#asking-for-a-ban}

Eine Stufe kann die Firewall auffordern, den Besucher zu sperren, wie es der Honeypot und die Scanner-Probes tun: Geben Sie ein deny mit einer `inspection.BanRequest` zurück und beschreiben Sie die Stufe mit `Bans: true`, damit die Reihenfolgeprüfung warnt, wenn sie oberhalb einer Stufe läuft, die Besucher durchlässt.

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

`inspection.BanForGood()` sperrt dauerhaft. Die Firewall speichert die Sperre über die `rules.RequestedBans`, die Sie mit `shieldon.WithRequestedBans` übergeben; mit einem Zähler-Store zählt sie die Anfragen, auf die eine Sperre wartet. Eine interne Adresse wird nie gesperrt. Für die Sperre wird eine [Benachrichtigung](alerts.md) als `stage_ban` ausgelöst; eine dauerhafte Sperre wird an die [Edge-Firewalls](edge-firewalls.md) übertragen.

## Eigenes CAPTCHA {#your-own-captcha}

Implementieren Sie `captcha.Captcha`: `Form(ctx, visitor, options)` liefert die Felder und Skripte für das Herausforderungsformular, jeder Wert maskiert, und `Verify(ctx, visitor, input)` meldet, ob die gesendeten Felder die Herausforderung lösen; jeder Fehler gilt als Fehlschlag, niemals als Erfolg. Halten Sie zwischen den beiden Aufrufen keinen Zustand vor, da Formular und Antwort bei unterschiedlichen Servern ankommen können. Übergeben Sie den Treiber der Middleware als `Options.Captcha`.

Ein Treiber, dessen Formular Styles benötigt, implementiert zusätzlich `captcha.HasStyles`; die Middleware fügt diese mit der CSP-Nonce in den `<head>` der Seite ein (siehe [Die Middleware](middleware.md#the-pages)). Verwenden Sie für die Texte des Treibers `options.TextOr(key, def)` mit Schlüsseln unter einem eigenen Präfix, damit eine Seite sie übersetzen kann.

## Eigene Einstellungen {#your-own-settings}

Fügen Sie dem Schema eigene Einstellungen hinzu, um sie zur Laufzeit bearbeitbar zu machen; sie werden genauso validiert wie die von Shieldon:

```go
blocked, err := settings.NewSetting("app.countries.blocked", enums.SettingTypeStrings, settings.Bounds{})
if err != nil {
	log.Fatal(err)
}
schema := settings.DefaultSchema().With(blocked)
```

`settings.Bounds` nimmt ein Minimum und ein Maximum für eine Ganzzahl, ein Muster für Zeichenketten oder eine Liste von Auswahlmöglichkeiten entgegen.

## Weitere Stores und Kanäle {#other-stores-and-channels}

- Jeder Store ist ein Interface: `rules.RuleRepository`, `contracts.CounterStore`, `logs.Repository`, `contracts.SettingsRepository`, `edge.StateRepository` und `components.Repository`. Implementieren Sie eines davon, um den jeweiligen Zustand anderswo abzulegen; [Speicher](storage.md) listet die mitgelieferten auf. `cachestore.NewCounterStore` akzeptiert jeden `contracts.Cache` (`Get`, `Set` mit einer TTL, `Delete`), was meist weniger Aufwand bedeutet als ein eigener Zähler-Store.
- Für einen weiteren Benachrichtigungskanal implementieren Sie `alerts.Sender` und übergeben ihn als `alerts.Channel{Name: "...", Sender: ...}` an `alerts.NewChannels`; um über einen anderen HTTP-Client zu senden, implementieren Sie `alerts.WebhookPoster`. Siehe [Benachrichtigungen](alerts.md#channels).
- Die Events (Paket `events`) gehen an einen beliebigen `contracts.EventDispatcher`; `dispatch.New` ist der mitgelieferte. Siehe [Funktionsweise](how-it-works.md#events).

## Siehe auch {#see-also}

- [Funktionsweise](how-it-works.md): die Pipeline, in die sich Ihre Stufe einreiht.
- [Regelkomponenten](rule-components.md): die Reihenfolgeprüfung und der Dry Run (Probelauf).
- [Ohne die Middleware](without-middleware.md): selbst auf die Entscheidung reagieren.
