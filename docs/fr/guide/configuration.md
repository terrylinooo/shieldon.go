# Configuration {#configuration}

[Toute la documentation](README.md)

Shieldon for Go n'a pas de fichier de configuration : chaque étape, chaque dépôt et chaque option est un argument de constructeur ou une struct de configuration, ce qui permet au compilateur de les vérifier. Cette page présente les options de chaque étape et leurs valeurs par défaut. Elle décrit ensuite les paramètres d'exécution qu'une page d'administration de votre cru peut modifier pendant que le site tourne, les actions qui bannissent et autorisent des adresses, et enfin les pages présentées aux visiteurs et leurs traductions.

## Les étapes {#the-stages}

Chaque étape reçoit ses options dans son constructeur. Une fonction `Default...Config()` renvoie les valeurs par défaut du projet PHP, que vous modifiez champ par champ. Une étape que vous ne construisez pas ne coûte rien.

| Étape | Constructeur | Options et valeurs par défaut |
|---|---|---|
| Règle IP | `checks.NewIPRule(allow, deny, denyAll)` | Adresses et plages CIDR, en IPv4 comme en IPv6. La liste d'autorisation l'emporte ; `denyAll` refuse toute personne non autorisée. |
| Liste de règles | `checks.NewRuleListRule(ruleStore, clk, escalation)` | Avec `escalation` à nil, aucune escalade n'a lieu. Avec un pointeur vers `rules.DefaultEscalation()`, le client est banni définitivement au bout de 10 requêtes, chacune arrivant au plus 5 secondes après la précédente ; une pause de 1 800 secondes remet le décompte à zéro. |
| Robots de confiance | `checks.NewTrustedBotRule(resolver, counters, clk, cfg)` | `checks.DefaultTrustedBotConfig()` : Google, Bing, Yahoo, Yandex, Facebook et Twitter. Les usurpateurs sont refusés. Le budget est de 10 résolutions DNS par client et de 100 au total par minute. Les clients vérifiés sont mémorisés pendant une heure, les usurpateurs pendant 5 minutes. |
| Pot de miel | `checks.NewHoneypotRule(traps, cfg)` | `checks.DefaultHoneypotConfig()` : un bannissement d'un jour ; les requêtes intersites ne sont pas bannies. Voir [Pot de miel](honeypot.md). |
| Sondes de scanners | `checks.NewProbeRule(catalogue, cfg)` | `checks.DefaultProbeConfig()` : un bannissement d'un jour à la troisième sonde en moins de 10 minutes ; les requêtes intersites ne sont pas bannies. Voir [Sondes de scanners](scanner-probes.md). |
| Agent utilisateur | `checks.NewUserAgentRule(deny, denyEmpty)` | Les fragments d'agents utilisateurs à refuser, et le choix de refuser ou non un agent utilisateur vide. |
| En-têtes | `checks.NewHeaderRule(deny, require)` | Les `[]checks.HeaderFragments` à refuser, et les noms des en-têtes qu'une requête doit posséder. |
| DNS inverse | `checks.NewRDNSRule(resolver, deny, requireHostname, requireForwardMatch)` | Les domaines à refuser, et le choix d'exiger ou non qu'un client ait un nom d'hôte qui renvoie bien vers son adresse. Désactivée dans les valeurs par défaut du projet PHP. |
| Fréquence | `filters.NewFrequencyFilter(counters, clk, cfg)` | `filters.DefaultFrequencyConfig()` désactive toutes les limites ; définissez `PerSecond`, `PerMinute`, `PerHour` et `PerDay` (`*int`). Le projet PHP fixe ces limites à 5, 60, 1 000 et 5 000. |
| Cookie | `filters.NewCookieFilter(counters, clk, cfg)` | `filters.DefaultCookieConfig()` : cookie `ssjd=1`, et 5 requêtes par heure tolérées sans ce cookie. Voir [Le cookie JavaScript](javascript-cookie.md). |
| Referer | `filters.NewRefererFilter(counters, clk, cfg)` | `filters.DefaultRefererConfig()` : 10 requêtes par heure tolérées sans en-tête `Referer`. |
| Sessions par client | `filters.NewMultiSessionFilter(counters, cfg)` | `filters.DefaultMultiSessionConfig()` : 5 sessions par heure et par client. |
| Visiteurs en ligne | `filters.NewSessionLimitFilter(counters, cfg)` | `filters.DefaultSessionLimitConfig()` : 1 000 visiteurs, chacun considéré comme en ligne pendant 300 secondes après sa dernière requête. |

Tous les filtres, les robots de confiance et les bannissements qui attendent plusieurs requêtes identifient un client IPv6 par son réseau, `/64` par défaut. Ce préfixe se règle avec `IPv6Prefix` dans la configuration de chaque filtre et des robots de confiance, et avec le dernier argument de `rules.NewRequestedBans` pour les bannissements qui attendent plusieurs requêtes.

Le pare-feu reçoit sous forme d'options les bannissements qui suivent un verdict :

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

`WithEvents` ajoute un répartiteur d'événements ([Comment ça fonctionne](how-it-works.md#events)), et `WithClock` une horloge destinée aux tests (`clock.NewFrozenAt`).

## Paramètres d'exécution {#run-time-settings}

Le panneau d'administration du projet PHP modifie le pare-feu pendant que le site tourne : bannissements, autorisations, limites, ordre des étapes. Le panneau lui-même est une fonctionnalité Laravel, mais ce qu'il appelle relève de Core, et ce module en porte l'intégralité. Le paquet `settings` contient ce que modifie la page Settings, et le paquet `actions` fait ce que font les boutons du panneau. Construisez par-dessus vos propres pages d'administration, votre CLI ou votre API.

`settings.DefaultSchema()` recense chaque paramètre que modifie le panneau PHP (`filters.frequency.per_minute`, `bans.temporary_seconds`, `rules.ip.allow`, `captcha.driver`, les champs des fournisseurs de périphérie, etc.), chacun typé et borné. `With` vous permet d'ajouter vos propres paramètres. `settings.Resolve` superpose les valeurs stockées à votre configuration statique, et le résultat se lit avec des accesseurs typés :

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

- Une valeur que le schéma refuse renvoie une `*settings.InvalidSettingError`, dont le champ `Key` nomme le paramètre et qui enveloppe `settings.ErrInvalidSetting`.
- Les identifiants (les secrets des fournisseurs de périphérie) ne sont stockés que scellés par une `settings.SecretBox`. `settings.NewAESGCMBox` les scelle en AES-256-GCM avec une clé de 32 octets que vous conservez hors de la base de données ; `Settings.Secret` les ouvre. Une valeur scellée avec une autre clé produit `settings.ErrUnreadableSecret`, jamais des données incohérentes.
- Un service PHP et un service Go qui partagent la table des paramètres ne peuvent pas ouvrir les identifiants l'un de l'autre. En effet, PHP les scelle avec l'encrypter de Laravel, tandis que `AESGCMBox` les scelle au format `aesgcm1:` + AES-256-GCM. Fournissez aux deux services une `SecretBox` que chacun sait ouvrir (par exemple une box qui appelle le même KMS), ou conservez les identifiants dans la configuration statique. Les paramètres en clair, eux, sont partagés tels quels.
- `UpdateSettingsConfig.Check` exécute votre propre vérification sur les paramètres sur le point d'être stockés, et peut les refuser.
- Reconstruisez les étapes à partir des paramètres résolus lorsque ceux-ci changent : le pare-feu lui-même ne conserve aucun paramètre.

## Actions {#actions}

Chaque action reçoit ses dépôts dans son constructeur, émet son événement (un répartiteur nil n'en émet aucun) et valide ses entrées (les erreurs enveloppent `actions.ErrInvalidArgument`) :

| Action | Ce qu'elle fait | Événement |
|---|---|---|
| `NewBanIP(...).Ban(ctx, ip)`, `.BanFor(ctx, ip, seconds)` | Bannit une adresse, définitivement ou pour une durée donnée. | `IPBanned` |
| `NewUnbanIP(...).Unban(ctx, ip)` | Lève un bannissement. | `IPUnbanned` |
| `NewAllowIP(...).Allow(ctx, ip)`, `.AllowFor(...)` | Autorise une adresse à franchir toutes les étapes. | `IPAllowed` |
| `NewRevokeAllow(...).Revoke(ctx, ip)` | Retire une autorisation. | `AllowRevoked` |
| `NewResetCounters(...).Reset(ctx, ip)` | Remet à zéro les compteurs d'un client. | `CountersReset` |
| `NewResolveChallenge(...).Resolve(...)` | Vérifie une réponse au CAPTCHA et lève le bannissement temporaire. | `CaptchaPassed` |
| `NewPruneExpired(...).Prune(ctx, &days)` | Supprime les règles expirées et les anciens journaux. | `ExpiredPruned` |
| `NewUpdateSettings(...).Update(ctx, values, forget)` | Valide et stocke des paramètres. | `SettingsUpdated` |
| `NewArrangePipeline(...).Arrange(...)` | Stocke l'ordre des étapes et leur activation, après la vérification de l'ordre. | `SettingsUpdated` |
| `NewKeepOffEdge(...).Keep(ctx, ranges)` | Tient des plages d'adresses à l'écart des listes de la périphérie. | `SettingsUpdated` |
| `NewSyncEdge(...).Sync(ctx, dryRun)` | Exécute la synchronisation avec la périphérie et l'enregistre. | `EdgeSynced` |

Un CAPTCHA ne lève jamais un bannissement manuel. Qu'il ait ou non une date d'expiration, ce bannissement est transmis aux [pare-feux en périphérie](edge-firewalls.md).

## Pages et traductions {#pages-and-translations}

Le [middleware](middleware.md#the-pages) produit la page de blocage (403, ou 503 pour une mise en file d'attente) et la page de défi avec `middleware.DefaultRender`, qui génère des pages simples en anglais. Pour les adapter à l'apparence et aux langues de votre site :

- `Options.Render` reçoit une `middleware.RenderFunc` qui produit les pages avec vos propres gabarits, à partir d'une `middleware.Page`.
- `Options.FormOptions` renvoie, pour chaque requête, la langue du CAPTCHA (`Locale`, par exemple `zh_TW`), le nonce CSP de la page et les textes du CAPTCHA indexés par clé (`image.label`, `pow.working`, `slider.hint`, etc.). Une clé absente se rabat sur le texte anglais du pilote. La même langue et le même nonce sont transmis à la page.
- Les [alertes](alerts.md#wording) tirent leur formulation de `alerts.ComposerConfig.Messages` ou de `MessagesFunc`.

## Voir aussi {#see-also}

- [Comment ça fonctionne](how-it-works.md) : ce que décide chaque étape.
- [Composants de règles](rule-components.md) : l'ordre des étapes à l'exécution.
- [Extension](extending.md#your-own-settings) : vos propres paramètres.
