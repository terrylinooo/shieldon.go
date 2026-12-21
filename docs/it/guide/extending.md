# Estensione {#extending}

[Tutta la documentazione](README.md)

Shieldon è progettato per essere esteso in alcuni punti ben definiti. Questa pagina spiega come scrivere una tua fase e descriverla per il controllo dell'ordine, come richiedere un ban da una fase, come aggiungere un driver CAPTCHA o nuove impostazioni e come sostituire gli store e i canali degli avvisi.

## La tua fase {#your-own-stage}

Implementa `inspection.Stage` (un solo metodo, `Inspect`) e passa la fase a `inspection.NewInspectionPipeline` insieme alle altre. Se tiene un conteggio per visitatore, implementa anche `inspection.Resettable`, così un CAPTCHA risolto ne azzera il conteggio. Assegna ai suoi verdetti `enums.ReasonCustomRule` e indica nel dettaglio quale regola ha trovato corrispondenza. Nei log compaiono entrambe le informazioni, e le motivazioni predefinite restano riservate alle fasi predefinite.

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

Restituisci `nil, nil` per lasciare la decisione alla fase successiva. Restituisci un errore solo quando qualcosa non ha funzionato, come uno store, un lookup o un context concluso: l'errore interrompe la pipeline e il middleware risponde 503. Quando nessuna fase decide, il verdetto della pipeline è `inspection.Undecided()`, la cui azione è consenti. Verifica quindi un verdetto con `IsAllowed()` o con la sua `Action()`, mai confrontandolo con un verdetto creato da te. Leggi il percorso con `NormalizedPath()`, che lo restituisce decodificato e con `//`, `.` e `..` risolti, così `/x/../wp-login.php` non può passare inosservato.

Una fase semplice compare in un [layout](rule-components.md) con il nome del suo tipo (`inspection.TypeName`). Lì può essere spostata e disattivata, ma il controllo dell'ordine non la valuta mai.

### Descrivere la tua fase {#describing-your-stage}

Per assegnare alla fase un id, un nome, una descrizione, le sue opzioni e ciò che decide, implementa invece `inspection.DescribedStage`. `Describe` non deve leggere il proprio receiver, così una fase disattivata può essere descritta senza essere costruita. L'id è il nome con cui un ordine salvato fa riferimento alla fase. Inizia con una lettera minuscola, seguita da lettere minuscole, cifre, `_`, `.` e `-`, per un massimo di 64 caratteri. Una volta rilasciato, non modificarlo. Il [controllo dell'ordine](rule-components.md#the-order-check) valuta la fase in base al tipo, ai verdetti e al costo.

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

Ciò che la descrizione dichiara viene dato per certo. `Verdicts` deve elencare ogni azione che `Inspect` può restituire. `enums.StageCostMemory` garantisce che `Inspect` legga soltanto la richiesta e non abbia effetti collaterali (nessuno store, nessun contatore, nessun accesso alla rete), perché il [dry run](rule-components.md#try-a-request) la esegue su una richiesta fittizia. `Settings` elenca i prefissi delle chiavi delle impostazioni che costituiscono le opzioni della fase (aggiungile al [tuo schema](#your-own-settings)). `inspection.NewStageDescription` verifica una descrizione e restituisce l'errore che una descrizione non valida provocherebbe.

### Richiedere un ban {#asking-for-a-ban}

Una fase può chiedere al firewall di bannare il visitatore, come fanno l'honeypot e le sonde degli scanner. Restituisci un deny con un `inspection.BanRequest` e descrivi la fase con `Bans: true`. Così il controllo dell'ordine segnala quando la fase viene eseguita prima di una fase che lascia passare i visitatori.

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

`inspection.BanForGood()` applica un ban permanente. Il firewall salva il ban tramite il `rules.RequestedBans` che passi con `shieldon.WithRequestedBans`. Con uno store dei contatori, conta anche le richieste che devono arrivare prima che il ban scatti. Un indirizzo interno non viene mai bannato. Il ban genera un [avviso](alerts.md) come `stage_ban`, e un ban permanente viene inviato ai [firewall edge](edge-firewalls.md).

## Il tuo CAPTCHA {#your-own-captcha}

Implementa `captcha.Captcha`. `Form(ctx, visitor, options)` restituisce i campi e gli script da inserire nel modulo della sfida, con ogni valore sottoposto a escape. `Verify(ctx, visitor, input)` indica se i campi inviati risolvono la sfida. Qualsiasi errore conta come fallimento, mai come superamento. Non conservare alcuno stato tra le due chiamate, perché il modulo e la risposta possono arrivare a server diversi. Passa il driver al middleware come `Options.Captcha`.

Un driver il cui modulo richiede degli stili implementa anche `captcha.HasStyles`. Il middleware inserisce questi stili nell'`<head>` della pagina con il nonce CSP (consulta [Il middleware](middleware.md#the-pages)). Per i testi del driver usa `options.TextOr(key, def)`, con chiavi sotto un prefisso riservato al driver, così una pagina può tradurli.

## Le tue impostazioni {#your-own-settings}

Aggiungi le tue impostazioni allo schema per renderle modificabili a runtime. Verranno validate come quelle di Shieldon:

```go
blocked, err := settings.NewSetting("app.countries.blocked", enums.SettingTypeStrings, settings.Bounds{})
if err != nil {
	log.Fatal(err)
}
schema := settings.DefaultSchema().With(blocked)
```

`settings.Bounds` accetta un minimo e un massimo per un intero, un pattern per le stringhe oppure un elenco di scelte.

## Altri store e canali {#other-stores-and-channels}

- Ogni store è un'interfaccia: `rules.RuleRepository`, `contracts.CounterStore`, `logs.Repository`, `contracts.SettingsRepository`, `edge.StateRepository` e `components.Repository`. Implementane una per conservare quello stato altrove; [Archiviazione](storage.md) elenca quelle incluse. `cachestore.NewCounterStore` accetta qualsiasi `contracts.Cache` (`Get`, `Set` con un TTL, `Delete`), il che di solito richiede meno lavoro che scrivere uno store dei contatori da zero.
- Per un altro canale di avviso, implementa `alerts.Sender` e passalo a `alerts.NewChannels` come `alerts.Channel{Name: "...", Sender: ...}`. Per inviare tramite un altro client HTTP, implementa `alerts.WebhookPoster`. Consulta [Avvisi](alerts.md#channels).
- Gli eventi (pacchetto `events`) vengono inviati a qualsiasi `contracts.EventDispatcher`; quello incluso è `dispatch.New`. Consulta [Come funziona](how-it-works.md#events).

## Vedi anche {#see-also}

- [Come funziona](how-it-works.md): la pipeline di cui entra a far parte la tua fase.
- [Componenti delle regole](rule-components.md): il controllo dell'ordine e il dry run.
- [Senza il middleware](without-middleware.md): gestire il verdetto in autonomia.
