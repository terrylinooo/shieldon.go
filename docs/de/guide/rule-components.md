# Regelkomponenten {#rule-components}

[Gesamte Dokumentation](README.md)

Das Admin-Panel des PHP-Projekts hat eine Seite **Regelkomponenten**: Dort werden die Inspektionsstufen angeordnet sowie ein- und ausgeschaltet, jede Reihenfolge wird vor dem Speichern beurteilt, Komponenten lassen sich ohne Code erstellen, und eine Beispielanfrage kann ausprobiert werden. Das Panel selbst wurde nicht portiert, wohl aber alles, womit es arbeitet: das Paket `pipeline` (das Layout, die Reihenfolgeprüfung, der Dry Run (Probelauf)) und das Paket `components` (die Komponenten). Diese Seite zeigt, wie Sie diese Bausteine in einer eigenen Admin-Seite, einer CLI oder einer Prüfung beim Deployment verwenden. Die Stufen selbst beschreibt [Funktionsweise](how-it-works.md).

## Woher die Reihenfolge stammt {#where-the-order-comes-from}

Ihr Code erstellt die Stufen, und zwar standardmäßig in der von Ihnen gewünschten Reihenfolge. Ein `pipeline.Layout` legt zur Laufzeit die gespeicherten Werte darüber. Sie stehen in drei Einstellungen, die nur das enthalten, was von Ihrem Code abweicht:

- `pipeline.order` (`pipeline.SettingOrder`): die Reihenfolge. Sie wird erst gespeichert, sobald sie vom Standard abweicht.
- `pipeline.enabled` und `pipeline.disabled` (`SettingEnabled`, `SettingDisabled`): die Stufen, die abweichend von ihrem Standard ein- beziehungsweise ausgeschaltet wurden. Eine Stufe, die nie umgeschaltet wurde, folgt weiterhin Ihrem Code.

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

Dies gibt jede Stufe aus. Stufen, die Ihr Code weglässt, erscheinen ausgeschaltet, und zwar jeweils hinter der eingebauten Stufe, die ihnen in der Standardreihenfolge vorausgeht:

```text
[ip rule_list trusted_bots honeypot probes user_agent header rdns frequency cookie referer multi_session session_limit]
```

- Ist nichts gespeichert, laufen die konfigurierten Stufen in ihrer Reihenfolge.
- Eine gespeicherte Reihenfolge bleibt erhalten. Eine seither hinzugekommene Stufe wird hinter die Stufe gesetzt, die ihr in der Standardreihenfolge vorausgeht; eine nicht mehr vorhandene Stufe wird weggelassen und von `layout.Unknown()` aufgeführt.
- Eine Stufe in `pipeline.disabled` ist ausgeschaltet, eine in `pipeline.enabled` eingeschaltet, und jede andere ist eingeschaltet, sofern Ihr Code sie konfiguriert.

Lesen Sie die gespeicherten Werte mit dem `Strings`-Getter Ihrer Einstellungen in ein `pipeline.Stored` ein und erstellen Sie die Pipeline aus den eingeschalteten Stufen:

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

Eine eingeschaltete Stufe, die Ihr Code nicht erstellt hat (eine eingebaute Stufe, die in `configured` fehlt), muss an dieser Stelle ebenfalls erstellt werden; welche das ist, verrät `entry.TypeName`. `layout.Reset()` liefert das Layout, das sich allein aus Ihrem Code ergibt, und `layout.ToSettings()` die Einstellungen, unter denen ein Layout gespeichert wird.

## Die Reihenfolgeprüfung {#the-order-check}

`pipeline.Judge(layout, temporaryBans)` beurteilt eine Reihenfolge, bevor sie gespeichert wird. Eine Reihenfolge mit einem Fehler sollte abgelehnt werden; eine Warnung wird angezeigt, die Reihenfolge aber zugelassen. Beurteilt werden nur Stufen, die angeben, was sie tun ([`inspection.DescribedStage`](extending.md#describing-your-stage)).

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

Einige Regeln gelten für jede Stufe und stützen sich darauf, was die Stufe über sich angibt:

| Befund | Art | Grund |
|---|---|---|
| `allow_after_filter`, `custom_allow_after_filter`: Eine Stufe, die zulassen kann, läuft unterhalb eines Filters | Fehler bei Shieldons eigenen Stufen, Warnung bei einer Komponente oder einer eigenen Stufe | Der Besucher, den sie durchlässt, wird vorher gezählt und womöglich herausgefordert. |
| `deny_after_filter`: Eine Stufe, die ablehnt oder herausfordert (kein Filter und ohne Möglichkeit zuzulassen), läuft unterhalb eines Filters | Warnung | Die Anfrage wird zuerst gezählt, und der Filter fordert sie womöglich stattdessen heraus oder sperrt sie. |
| `costly_before_cheap`: Ein DNS-Lookup, der nicht zulassen kann, läuft vor einer günstigeren Stufe, die ablehnt | Warnung | Eine Anfrage, die die günstige Stufe ohnehin ablehnen würde, kostet einen Lookup. |
| `nothing_enabled`: Alle Stufen sind ausgeschaltet | Warnung | Jede Anfrage wird durchgelassen. |

Andere sichern ab, was ein Administrator von Shieldons eigenen Stufen erwartet, und erkennen diese an ihrer ID:

| Befund | Art | Grund |
|---|---|---|
| `manual_rules_shadowed`: Die gespeicherten Regeln (`rule_list`) laufen unterhalb einer blockierenden Stufe (kein Filter), die nicht die IP-Regel ist | Fehler | Eine zugelassene Adresse kann trotzdem blockiert werden. |
| `bans_skipped`, `custom_bans_skipped`: Eine Stufe, die zulassen kann und nicht die IP-Regel ist, läuft oberhalb der gespeicherten Regeln | Fehler bei den vertrauenswürdigen Crawlern, Warnung bei einer Komponente oder einer eigenen Stufe | Wen sie durchlässt, der umgeht die manuellen und temporären Sperren. |
| `allow_list_shadowed`: Die IP-Regel (`ip`) läuft unterhalb einer blockierenden Stufe, die nicht die gespeicherten Regeln sind | Fehler | Ihre Zulassungsliste hat keinen Vorrang mehr. |
| `bans_over_allow_list`: Die gespeicherten Regeln laufen oberhalb der IP-Regel | Warnung | Eine Sperre hat Vorrang vor der IP-Zulassungsliste. |
| `custom_allow_before_ip`: Eine Komponente oder eine eigene Stufe, die zulassen kann, läuft oberhalb der IP-Regel | Warnung | Wen sie durchlässt, der umgeht die IP-Ablehnungsliste. |
| `crawlers_blocked`: Eine blockierende Stufe (kein Filter), die weder die IP-Regel noch die gespeicherten Regeln noch eine Sperren anfordernde Stufe ist, läuft oberhalb der vertrauenswürdigen Crawler | Warnung | Eine echte Suchmaschine, auf die sie zutrifft, wird blockiert, bevor sie verifiziert ist. |
| `ban_before_allow`: Eine Stufe, die Sperren anfordert (der Honeypot, die Scanner-Probes), läuft oberhalb einer Stufe, die zulassen kann und weder die IP-Regel noch die gespeicherten Regeln ist | Warnung | Wen jene Stufe durchlassen würde, etwa einen vertrauenswürdigen Crawler, der wird stattdessen gesperrt. |
| `session_limit_unguarded`: Das Limit für gleichzeitig aktive Besucher läuft ohne den Frequenzfilter darüber | Warnung | Ein Bot, der seinen Cookie verwirft, belegt bei jeder Anfrage einen neuen Platz. |
| `stored_rules_off`: Die gespeicherten Regeln sind ausgeschaltet, während temporäre Sperren aktiv sind | Warnung | Sperren werden gespeichert, aber nichts reagiert auf sie. |

Die Warnungen, die die Firewall lockern (`custom_bans_skipped`, `custom_allow_before_ip`, `stored_rules_off`, `nothing_enabled`), melden `NeedsConfirmation()` an ihrem `enums.OrderProblem`: Das PHP-Panel fragt vor dem Speichern erneut nach dem Passwort, und auch Ihre eigene Admin-Seite sollte eine Bestätigung verlangen.

Belassen Sie daher den [Honeypot](honeypot.md) und die [Scanner-Probes](scanner-probes.md#hits-that-do-not-ban) unterhalb der IP-Regel, der gespeicherten Regeln und der vertrauenswürdigen Crawler, wie es standardmäßig der Fall ist.

## Eine Reihenfolge speichern {#saving-an-order}

`actions.NewArrangePipeline(update).Arrange(ctx, layout, order, disabled, temporaryBans)` beurteilt die neue Reihenfolge, speichert sie über ein `actions.UpdateSettings` ([Konfiguration](configuration.md#run-time-settings)) und gibt das nun geltende Layout zusammen mit den Warnungen zurück. Bei einer Reihenfolge mit einem Fehler kommt ein `*pipeline.RefusedError` zurück, der jeden Befund auflistet; bei einer Reihenfolge, die nicht jede Stufe genau einmal nennt, ein Fehler, der `pipeline.ErrInvalidArgument` umschließt. Die Aktion löst `events.SettingsUpdated` aus, sodass ein eigener Listener die Pipeline neu aufbauen kann.

Speichern zwei Personen gleichzeitig, könnten sie gemeinsam etwas ablegen, das keine der beiden Prüfungen zulassen würde: Führen Sie `Arrange` unter einem eigenen Lock aus (etwa einem Datenbank- oder Redis-Lock), wenn mehrere Administratoren oder Server zur selben Zeit speichern können.

## Ohne Code erstellte Komponenten {#components-built-without-code}

Eine Komponente ist eine aus Daten erstellte Stufe: ein Name, ihr Zweck, eine bis 20 Bedingungen, die Angabe, ob eine Anfrage alle oder nur eine davon erfüllen muss, und was mit der Anfrage geschehen soll (zulassen, ablehnen oder herausfordern). Eine Bedingung prüft den Pfad, die Methode, einen Header (wird gesendet, ist, enthält), den User-Agent (enthält, ist) oder die Adresse (in einem IPv4- oder IPv6-Bereich) und lässt sich negieren.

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

- `components.FromValues` liest eine Komponente aus dekodiertem JSON, wie es ein Admin-Formular sendet, und gibt einen `*components.InvalidComponentError` zurück, der das fehlerhafte Feld benennt (`conditions.2.value`).
- Bewahren Sie Komponenten in einem eigenen Store auf, der `components.Repository` implementiert; das Modul bringt dafür keine Tabelle mit. Übergeben Sie sie `pipeline.Arrange` als drittes Argument, als Einträge mit `Source: enums.StageSourcePanel` und ihrer `Component`, damit sie sich wie jede andere Stufe anordnen und umschalten lassen. Eine neue Komponente ist anfangs ausgeschaltet.
- Eine von einer Komponente blockierte Anfrage wird mit dem Grund `custom_rule` und dem Namen der Komponente als Detail protokolliert.

### Wie ein Pfad abgeglichen wird {#how-a-path-is-matched}

- Der Pfad einer Anfrage wird auf zwei Arten gelesen: so, wie ein Router ihn abgleicht (`Visitor.RouterPath`), und aufgelöst (`Visitor.NormalizedPath`), wobei `//`, `.` und `..` zusammengefasst werden. Eine Komponente, die ablehnt oder herausfordert, greift, sobald ihre Bedingungen auf eine der beiden Lesarten zutreffen, sodass `/x/../admin` weiterhin von einer Ablehnung für `/admin` blockiert wird; eine Komponente, die zulässt, greift nur, wenn die Bedingungen auf beide zutreffen, sodass sich `/x/../webhooks` keine für `/webhooks` geschriebene Zulassung erschleichen kann. Eine negierte Pfadbedingung folgt derselben Regel.
- Der Pfad einer Bedingung wird in aufgelöster Form angegeben (`%`-Escapes, `//`, `.`, `..` und ein abschließender `/` werden abgelehnt).
- „Ist“ vergleicht den gesamten Pfad; „beginnt mit“ endet an einer Segmentgrenze, sodass `/webhooks` auf `/webhooks` und `/webhooks/github` zutrifft, nicht aber auf `/webhooksevil`; ein `*` in einem Muster steht für eine beliebige Zeichenfolge, `/` eingeschlossen.
- Die Methode `GET` trifft auch auf `HEAD` zu.

Es gibt keine regulären Ausdrücke, sodass sich keine Bedingung langsam machen lässt; ein Muster enthält höchstens 8 `*`.

Komponenten können weder den Query-String noch den Body lesen (ein `Visitor` enthält keines von beiden). Für alles, was sich mit einer Bedingung nicht ausdrücken lässt, schreiben Sie eine [eigene Stufe](extending.md#your-own-stage).

## Eine Anfrage ausprobieren {#try-a-request}

`pipeline.NewTrial` schickt eine Beispielanfrage durch ein Layout und gibt an, welche Stufe über sie entscheiden würde und warum:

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

Mit einer User-Agent-Regel, die `curl` ablehnt, gibt dies `user_agent deny [rule_list]` aus. Es laufen nur die Stufen, die im Arbeitsspeicher prüfen (die IP-, User-Agent- und Header-Regeln, der Honeypot, die Probes und die Komponenten): Die gespeicherten Regeln, die vertrauenswürdigen Crawler, die Reverse-DNS-Regel und die Filter werden übersprungen, sodass ein Versuch nichts zählt, nichts speichert und nichts nachschlägt. `result.Skipped` listet die vor der Entscheidung übersprungenen Stufen auf, da eine echte Anfrage bereits dort hätte entschieden werden können.

## Siehe auch {#see-also}

- [Funktionsweise](how-it-works.md): die Stufen und ihre Entscheidungen.
- [Erweiterung](extending.md): eigene Stufen, die die Reihenfolgeprüfung beurteilt, sobald sie sich selbst beschreiben.
