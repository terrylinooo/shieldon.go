# Componenti delle regole {#rule-components}

[Tutta la documentazione](README.md)

Il pannello di amministrazione del progetto PHP ha una pagina **Componenti delle regole**: ordina le fasi della pipeline di ispezione, le attiva e le disattiva, valuta ogni ordine prima che venga salvato, crea componenti senza codice e prova una richiesta di esempio. Il pannello non è stato portato, ma tutto ciò con cui lavora sì: il package `pipeline` contiene il layout, il controllo dell'ordine e il dry run, e il package `components` contiene i componenti. Questa pagina mostra come usarli da una tua pagina di amministrazione, da una CLI o da un tuo controllo in fase di deploy. Per le fasi in sé, consulta [Come funziona](how-it-works.md).

## Da dove viene l'ordine {#where-the-order-comes-from}

L'ordine predefinito è quello in cui il tuo codice costruisce le fasi. A runtime, un `pipeline.Layout` vi sovrappone ciò che è salvato in tre impostazioni, che contengono solo ciò che differisce dal tuo codice:

- `pipeline.order` (`pipeline.SettingOrder`): l'ordine, salvato solo quando differisce da quello predefinito.
- `pipeline.enabled` e `pipeline.disabled` (`SettingEnabled`, `SettingDisabled`): le fasi attivate o disattivate rispetto al loro stato predefinito. Una fase mai attivata né disattivata continua a seguire il tuo codice.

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

Questo codice stampa ogni fase. Quelle che il tuo codice esclude risultano disattivate, e ciascuna compare dopo la fase integrata che la precede nell'ordine predefinito:

```text
[ip rule_list trusted_bots honeypot probes user_agent header rdns frequency cookie referer multi_session session_limit]
```

- Se non è salvato nulla, le fasi configurate vengono eseguite nel loro ordine.
- Un ordine salvato viene mantenuto. Una fase aggiunta in seguito viene posizionata dopo la fase che la precede nell'ordine predefinito; una fase che non esiste più viene esclusa ed elencata da `layout.Unknown()`.
- Una fase in `pipeline.disabled` è disattivata e una in `pipeline.enabled` è attiva; qualsiasi altra è attiva se il tuo codice la configura.

Leggi i valori salvati in un `pipeline.Stored` con il getter `Strings` delle tue impostazioni, poi costruisci la pipeline con le fasi attive:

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

Una fase attivata che il tuo codice non ha costruito (una fase integrata esclusa da `configured`) va costruita anche in quel punto; `entry.TypeName` indica quale sia. `layout.Reset()` restituisce il layout che il tuo codice produce da solo, mentre `layout.ToSettings()` restituisce le impostazioni che salvano un layout.

## Il controllo dell'ordine {#the-order-check}

`pipeline.Judge(layout, temporaryBans)` valuta un ordine prima che venga salvato. Un ordine con un errore va rifiutato; un'avvertenza viene mostrata, ma l'ordine passa comunque. Vengono valutate solo le fasi che dichiarano cosa sono ([`inspection.DescribedStage`](extending.md#describing-your-stage)).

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

Alcune regole si applicano a qualsiasi fase, in base a ciò che dichiara di fare:

| Esito | Tipo | Perché |
|---|---|---|
| `allow_after_filter`, `custom_allow_after_filter`: una fase che può consentire viene eseguita sotto un filtro | errore per le fasi di Shieldon, avvertenza per un componente o per una tua fase | Il visitatore che lascia passare viene prima conteggiato e può ricevere una sfida. |
| `deny_after_filter`: una fase che nega o sottopone una sfida (non un filtro, e che non può consentire) viene eseguita sotto un filtro | avvertenza | La richiesta viene prima conteggiata, e il filtro può sottoporle una sfida o bannarla al posto della fase. |
| `costly_before_cheap`: un lookup DNS che non può consentire viene eseguito prima di una fase meno costosa che nega | avvertenza | La richiesta che la fase meno costosa negherebbe costa un lookup. |
| `nothing_enabled`: tutte le fasi sono disattivate | avvertenza | Ogni richiesta viene lasciata passare. |

Altre regole tutelano, tramite il loro id, ciò che un amministratore si aspetta dalle fasi di Shieldon:

| Esito | Tipo | Perché |
|---|---|---|
| `manual_rules_shadowed`: le regole salvate (`rule_list`) vengono eseguite sotto una fase che blocca (non un filtro) diversa dalla regola IP | errore | Un indirizzo consentito può comunque essere bloccato. |
| `bans_skipped`, `custom_bans_skipped`: una fase che può consentire, diversa dalla regola IP, viene eseguita sopra le regole salvate | errore per i crawler attendibili, avvertenza per un componente o per una tua fase | Chi viene lasciato entrare da quella fase salta i ban manuali e temporanei. |
| `allow_list_shadowed`: la regola IP (`ip`) viene eseguita sotto una fase che blocca, diversa dalle regole salvate | errore | La sua lista di autorizzazione non prevale più. |
| `bans_over_allow_list`: le regole salvate vengono eseguite sopra la regola IP | avvertenza | Un ban prevale sulla lista di autorizzazione IP. |
| `custom_allow_before_ip`: un componente o una tua fase che può consentire viene eseguito sopra la regola IP | avvertenza | Chi viene lasciato entrare da quella fase salta la lista di rifiuto IP. |
| `crawlers_blocked`: una fase che blocca (non un filtro), diversa dalla regola IP, dalle regole salvate e da una fase che richiede ban, viene eseguita sopra i crawler attendibili | avvertenza | Un vero motore di ricerca che corrisponde alla fase viene bloccato prima di essere verificato. |
| `ban_before_allow`: una fase che richiede ban (l'honeypot, le sonde degli scanner) viene eseguita sopra una fase che può consentire, diversa dalla regola IP e dalle regole salvate | avvertenza | Chi verrebbe lasciato entrare da quella fase, per esempio un crawler attendibile, viene invece bannato. |
| `session_limit_unguarded`: il limite di utenti online viene eseguito senza il filtro di frequenza sopra di esso | avvertenza | Un bot che scarta il proprio cookie occupa un posto a ogni richiesta. |
| `stored_rules_off`: le regole salvate sono disattivate mentre i ban temporanei sono attivi | avvertenza | I ban vengono salvati, ma nulla agisce su di essi. |

Le avvertenze che allentano il firewall (`custom_bans_skipped`, `custom_allow_before_ip`, `stored_rules_off`, `nothing_enabled`) restituiscono `NeedsConfirmation()` sul loro `enums.OrderProblem`. Il pannello PHP chiede di nuovo la password prima di salvarle, e anche una tua pagina di amministrazione dovrebbe chiedere una conferma.

Mantieni quindi l'[honeypot](honeypot.md) e le [sonde degli scanner](scanner-probes.md#hits-that-do-not-ban) sotto la regola IP, le regole salvate e i crawler attendibili, come avviene di default.

## Salvare un ordine {#saving-an-order}

`actions.NewArrangePipeline(update).Arrange(ctx, layout, order, disabled, temporaryBans)` valuta il nuovo ordine, lo salva tramite un `actions.UpdateSettings` ([Configurazione](configuration.md#run-time-settings)) e restituisce il layout ora in vigore insieme alle avvertenze. Un ordine con un errore restituisce un `*pipeline.RefusedError` che elenca ogni esito; un ordine che non nomina ogni fase esattamente una volta restituisce un errore che incapsula `pipeline.ErrInvalidArgument`. L'azione emette `events.SettingsUpdated`, così un tuo listener può ricostruire la pipeline.

Due salvataggi contemporanei potrebbero produrre insieme un ordine che nessuno dei due controlli avrebbe consentito. Quando più amministratori o server possono salvare nello stesso momento, esegui quindi `Arrange` sotto un tuo lock (su database o su Redis).

## Componenti creati senza codice {#components-built-without-code}

Un componente è una fase costruita a partire da dati. Contiene un nome, lo scopo del componente, da una a 20 condizioni, l'indicazione se una richiesta debba soddisfarle tutte o almeno una, e cosa farne (consentire, negare o sottoporre una sfida). Una condizione legge il percorso, il metodo, un header (è inviato, è uguale a, contiene), lo user agent (contiene, è uguale a) o l'indirizzo (in un intervallo IPv4 o IPv6), e può essere negata.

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

- `components.FromValues` legge un componente da JSON decodificato, nella forma in cui lo invia un modulo di amministrazione, e restituisce un `*components.InvalidComponentError` che indica il campo errato (`conditions.2.value`).
- Conserva i componenti in un tuo store che implementi `components.Repository`; il modulo non fornisce alcuna tabella per essi. Passali a `pipeline.Arrange` come terzo argomento, sotto forma di voci con `Source: enums.StageSourcePanel` e il relativo `Component`. Potrai così ordinarli, attivarli e disattivarli come qualsiasi altra fase. Un nuovo componente parte disattivato.
- Una richiesta bloccata da un componente viene registrata con il motivo `custom_rule` e con il nome del componente come dettaglio.

### Come viene confrontato un percorso {#how-a-path-is-matched}

- Il percorso di una richiesta viene letto in due forme: come lo vede un router (`Visitor.RouterPath`) e in forma risolta (`Visitor.NormalizedPath`), con `//`, `.` e `..` normalizzati. Un componente che nega o sottopone una sfida corrisponde quando le sue condizioni valgono per almeno una delle due forme, quindi un rifiuto su `/admin` blocca comunque `/x/../admin`. Un componente che consente corrisponde solo quando le condizioni valgono per entrambe, quindi `/x/../webhooks` non può sfruttare un'autorizzazione scritta per `/webhooks`. Una condizione di percorso negata segue la stessa regola.
- Il percorso di una condizione va scritto in forma risolta: gli escape `%`, `//`, `.`, `..` e una `/` finale vengono rifiutati.
- «È uguale a» confronta l'intero percorso; «inizia con» rispetta i confini dei segmenti, quindi `/webhooks` corrisponde a `/webhooks` e a `/webhooks/github`, ma non a `/webhooksevil`. In un pattern, `*` rappresenta qualsiasi sequenza di caratteri, `/` compreso.
- Una condizione sul metodo `GET` corrisponde anche a `HEAD`.

Non ci sono espressioni regolari, quindi una condizione non può diventare lenta; un pattern contiene al massimo 8 `*`.

I componenti non possono leggere la query string né il corpo della richiesta, perché un `Visitor` non contiene nessuno dei due. Per tutto ciò che una condizione non può esprimere, scrivi una [tua fase](extending.md#your-own-stage).

## Provare una richiesta {#try-a-request}

`pipeline.NewTrial` fa passare una richiesta di esempio attraverso un layout e indica quale fase la deciderebbe e perché:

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

Con una regola sullo user agent che nega `curl`, questo codice stampa `user_agent deny [rule_list]`. Vengono eseguite solo le fasi che lavorano in memoria: le regole su IP, user agent e header, l'honeypot, le sonde e i componenti. Le regole salvate, i crawler attendibili, la regola sul DNS inverso e i filtri vengono saltati, quindi una prova non conteggia, non salva e non cerca nulla. `result.Skipped` elenca le fasi saltate prima della decisione, perché una richiesta reale avrebbe potuto essere decisa lì.

## Vedi anche {#see-also}

- [Come funziona](how-it-works.md): le fasi e i loro verdetti.
- [Estensione](extending.md): le fasi personalizzate, che il controllo dell'ordine valuta una volta che si descrivono.
