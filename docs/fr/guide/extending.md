# Extension {#extending}

[Toute la documentation](README.md)

Shieldon est conçu pour être étendu en quelques points bien identifiés. Cette page explique comment écrire votre propre étape et la décrire pour la vérification de l'ordre, demander un bannissement depuis une étape, ajouter un pilote de CAPTCHA, ajouter des paramètres, et remplacer les dépôts et les canaux d'alerte.

## Votre propre étape {#your-own-stage}

Implémentez `inspection.Stage` (une seule méthode, `Inspect`) et passez-la à `inspection.NewInspectionPipeline` avec les autres. Si elle compte par visiteur, implémentez aussi `inspection.Resettable`, afin qu'un CAPTCHA résolu remette son compteur à zéro. Attribuez à ses verdicts le motif `enums.ReasonCustomRule` et précisez dans le détail quelle règle a correspondu : vos journaux reçoivent les deux, et les motifs intégrés restent réservés aux étapes intégrées.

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

Renvoyez `nil, nil` pour laisser l'étape suivante décider, et une erreur uniquement en cas de défaillance (un dépôt, une résolution, un contexte terminé) : l'erreur interrompt le pipeline et le middleware répond 503. Lorsqu'aucune étape ne tranche, le verdict du pipeline est `inspection.Undecided()`, dont l'action est d'autoriser : testez un verdict avec `IsAllowed()` ou son `Action()`, jamais en le comparant à un verdict de votre cru. Lisez le chemin avec `NormalizedPath()` (décodé, avec `//`, `.` et `..` résolus) afin que `/x/../wp-login.php` ne puisse pas passer entre les mailles du filet.

Une étape simple apparaît sous son nom de type (`inspection.TypeName`) dans une [disposition](rule-components.md) ; on peut l'y déplacer et la désactiver, et elle n'est jamais évaluée par la vérification de l'ordre.

### Décrire votre étape {#describing-your-stage}

Pour lui donner un identifiant, un nom, une description, ses options et ce sur quoi elle décide, implémentez plutôt `inspection.DescribedStage` : `Describe` ne doit pas lire son récepteur, de sorte qu'une étape désactivée peut être décrite sans être construite. L'identifiant est ce que référence un ordre enregistré (une lettre minuscule, suivie de lettres minuscules, de chiffres, de `_`, `.` et `-`, 64 caractères au plus) ; ne le modifiez donc plus une fois publié. La [vérification de l'ordre](rule-components.md#the-order-check) évalue l'étape d'après sa nature, ses verdicts et son coût.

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

Ce qu'annonce la description est pris pour acquis : `Verdicts` énumère chaque action que `Inspect` peut renvoyer, et `enums.StageCostMemory` garantit que `Inspect` se contente de lire la requête, sans aucun effet de bord (ni dépôt, ni compteur, ni réseau), car la [simulation (dry run)](rule-components.md#try-a-request) l'exécute alors sur une requête fictive. `Settings` énumère les préfixes de clés des paramètres qui constituent ses options (ajoutez-les à [votre schéma](#your-own-settings)). `inspection.NewStageDescription` vérifie une description et renvoie l'erreur qu'une description incorrecte provoquerait.

### Demander un bannissement {#asking-for-a-ban}

Une étape peut demander au pare-feu de bannir le visiteur, comme le font le pot de miel et les sondes de scanners : renvoyez un refus accompagné d'un `inspection.BanRequest`, et décrivez l'étape avec `Bans: true`, afin que la vérification de l'ordre vous avertisse lorsqu'elle s'exécute avant une étape qui laisse passer des visiteurs.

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

`inspection.BanForGood()` bannit définitivement. Le pare-feu enregistre le bannissement par l'intermédiaire du `rules.RequestedBans` que vous passez avec `shieldon.WithRequestedBans` ; avec un dépôt de compteurs, il décompte les requêtes qu'un bannissement attend. Une adresse interne n'est jamais bannie. Le bannissement fait l'objet d'une [alerte](alerts.md) sous le nom `stage_ban` ; un bannissement définitif est poussé vers les [pare-feux en périphérie](edge-firewalls.md).

## Votre propre CAPTCHA {#your-own-captcha}

Implémentez `captcha.Captcha` : `Form(ctx, visitor, options)` renvoie les champs et les scripts qui prennent place dans le formulaire du défi, chaque valeur étant échappée, et `Verify(ctx, visitor, input)` indique si les champs envoyés le résolvent ; toute erreur vaut échec, jamais réussite. Ne conservez aucun état entre les deux appels, car le formulaire et la réponse peuvent aboutir sur des serveurs différents. Fournissez le pilote au middleware via `Options.Captcha`.

Un pilote dont le formulaire a besoin de styles implémente également `captcha.HasStyles` ; le middleware les insère dans le `<head>` de la page avec le nonce CSP (voir [Le middleware](middleware.md#the-pages)). Utilisez `options.TextOr(key, def)` pour ses textes, avec des clés placées sous un préfixe qui lui est propre, afin qu'une page puisse les traduire.

## Vos propres paramètres {#your-own-settings}

Ajoutez vos propres paramètres au schéma pour les rendre modifiables à l'exécution, avec la même validation que ceux de Shieldon :

```go
blocked, err := settings.NewSetting("app.countries.blocked", enums.SettingTypeStrings, settings.Bounds{})
if err != nil {
	log.Fatal(err)
}
schema := settings.DefaultSchema().With(blocked)
```

`settings.Bounds` accepte un minimum et un maximum pour un entier, un motif pour les chaînes, ou une liste de choix.

## Autres dépôts et canaux {#other-stores-and-channels}

- Chaque dépôt est une interface : `rules.RuleRepository`, `contracts.CounterStore`, `logs.Repository`, `contracts.SettingsRepository`, `edge.StateRepository` et `components.Repository`. Implémentez-en une pour conserver cet état ailleurs ; la page [Stockage](storage.md) répertorie ceux qui sont fournis. `cachestore.NewCounterStore` accepte n'importe quel `contracts.Cache` (`Get`, `Set` avec un TTL, `Delete`), ce qui représente généralement moins de travail qu'un dépôt de compteurs de votre cru.
- Pour un autre canal d'alerte, implémentez `alerts.Sender` et passez-le à `alerts.NewChannels` sous la forme d'un `alerts.Channel{Name: "...", Sender: ...}` ; pour publier via un autre client HTTP, implémentez `alerts.WebhookPoster`. Voir [Alertes](alerts.md#channels).
- Les événements (paquet `events`) sont transmis à n'importe quel `contracts.EventDispatcher` ; `dispatch.New` est celui qui est fourni. Voir [Comment ça fonctionne](how-it-works.md#events).

## Voir aussi {#see-also}

- [Comment ça fonctionne](how-it-works.md) : le pipeline que rejoint votre étape.
- [Composants de règles](rule-components.md) : la vérification de l'ordre et la simulation (dry run).
- [Sans le middleware](without-middleware.md) : agir vous-même sur le verdict.
