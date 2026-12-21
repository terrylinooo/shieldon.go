# Composants de règles {#rule-components}

[Toute la documentation](README.md)

Le panneau d'administration du projet PHP comporte une page **Composants de règles** : elle ordonne les étapes d'inspection, les active ou les désactive, évalue chaque ordre avant son enregistrement, permet de créer des composants sans code et de tester une requête d'exemple. Le panneau n'est pas porté, mais tout ce qu'il manipule l'est : dans le package `pipeline` pour la disposition, la vérification de l'ordre et la simulation (dry run), et dans le package `components` pour les composants. Cette page montre comment les utiliser depuis votre propre page d'administration, votre propre CLI ou votre propre vérification de déploiement. Pour les étapes elles-mêmes, voir [Comment ça fonctionne](how-it-works.md).

## D'où vient l'ordre {#where-the-order-comes-from}

Votre code construit les étapes, par défaut dans l'ordre que vous souhaitez. À l'exécution, un `pipeline.Layout` y superpose ce qui est stocké, dans trois paramètres qui ne contiennent que ce qui diffère de votre code :

- `pipeline.order` (`pipeline.SettingOrder`) : l'ordre, stocké uniquement lorsqu'il diffère de l'ordre par défaut.
- `pipeline.enabled` et `pipeline.disabled` (`SettingEnabled`, `SettingDisabled`) : les étapes activées, ou désactivées, à l'inverse de leur état par défaut. Une étape jamais basculée continue de suivre votre code.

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

Ceci affiche toutes les étapes, celles que votre code omet étant désactivées, chacune placée après l'étape intégrée qui la précède dans l'ordre par défaut :

```text
[ip rule_list trusted_bots honeypot probes user_agent header rdns frequency cookie referer multi_session session_limit]
```

- Lorsque rien n'est stocké, les étapes configurées s'exécutent dans leur ordre.
- Un ordre stocké est conservé. Une étape ajoutée depuis est placée après l'étape qui la précède dans l'ordre par défaut ; une étape qui a disparu est écartée et listée par `layout.Unknown()`.
- Une étape présente dans `pipeline.disabled` est désactivée, une étape présente dans `pipeline.enabled` est activée, et toute autre étape est activée lorsque votre code la configure.

Lisez les valeurs stockées dans un `pipeline.Stored` avec l'accesseur `Strings` de vos paramètres, puis construisez le pipeline à partir des étapes activées :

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

Une étape activée que votre code n'a pas construite (une étape intégrée omise de `configured`) doit également être construite à cet endroit ; `entry.TypeName` indique laquelle. `layout.Reset()` est la disposition que votre code produit à lui seul, et `layout.ToSettings()` renvoie les paramètres qui stockent une disposition.

## La vérification de l'ordre {#the-order-check}

`pipeline.Judge(layout, temporaryBans)` évalue un ordre avant qu'il soit stocké. Un ordre comportant une erreur doit être refusé ; un avertissement est affiché, mais l'ordre est accepté. Seules les étapes qui décrivent ce qu'elles sont ([`inspection.DescribedStage`](extending.md#describing-your-stage)) sont évaluées.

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

Certaines règles s'appliquent à toute étape, d'après ce qu'elle déclare faire :

| Constat | Type | Pourquoi |
|---|---|---|
| `allow_after_filter`, `custom_allow_after_filter` : une étape capable d'autoriser s'exécute après un filtre | erreur pour les étapes propres à Shieldon, avertissement pour un composant ou une étape à vous | Le visiteur qu'elle laisse passer est d'abord compté, et peut d'abord se voir soumettre un défi. |
| `deny_after_filter` : une étape qui refuse ou soumet un défi (qui n'est pas un filtre et ne peut pas autoriser) s'exécute après un filtre | avertissement | La requête est d'abord comptée, et le filtre peut lui soumettre un défi ou la bannir à la place. |
| `costly_before_cheap` : une résolution DNS qui ne peut pas autoriser s'exécute avant une étape moins coûteuse qui refuse | avertissement | La requête que l'étape peu coûteuse refuserait coûte une résolution DNS. |
| `nothing_enabled` : toutes les étapes sont désactivées | avertissement | Toutes les requêtes passent. |

D'autres protègent ce qu'un administrateur attend des étapes propres à Shieldon, identifiées par leur id :

| Constat | Type | Pourquoi |
|---|---|---|
| `manual_rules_shadowed` : les règles stockées (`rule_list`) s'exécutent après une étape qui bloque (qui n'est pas un filtre), autre que la règle IP | erreur | Une adresse autorisée peut tout de même être bloquée. |
| `bans_skipped`, `custom_bans_skipped` : une étape capable d'autoriser, autre que la règle IP, s'exécute avant les règles stockées | erreur pour les robots de confiance, avertissement pour un composant ou une étape à vous | Ceux qu'elle laisse entrer échappent aux bannissements manuels et temporaires. |
| `allow_list_shadowed` : la règle IP (`ip`) s'exécute après une étape qui bloque, autre que les règles stockées | erreur | Sa liste d'autorisation ne l'emporte plus. |
| `bans_over_allow_list` : les règles stockées s'exécutent avant la règle IP | avertissement | Un bannissement l'emporte sur la liste d'autorisation IP. |
| `custom_allow_before_ip` : un composant ou une étape à vous capable d'autoriser s'exécute avant la règle IP | avertissement | Ceux qu'il laisse entrer échappent à la liste de refus IP. |
| `crawlers_blocked` : une étape qui bloque (qui n'est pas un filtre), autre que la règle IP, les règles stockées et une étape qui demande des bannissements, s'exécute avant les robots de confiance | avertissement | Un véritable moteur de recherche qu'elle reconnaît est bloqué avant d'avoir été vérifié. |
| `ban_before_allow` : une étape qui demande des bannissements (le pot de miel, les sondes de scanners) s'exécute avant une étape capable d'autoriser, autre que la règle IP et les règles stockées | avertissement | Ceux que cette dernière laisserait entrer, comme un robot de confiance, sont bannis à la place. |
| `session_limit_unguarded` : la limite de visiteurs en ligne s'exécute sans le filtre de fréquence avant elle | avertissement | Un robot qui abandonne son cookie occupe une place à chaque requête. |
| `stored_rules_off` : les règles stockées sont désactivées alors que les bannissements temporaires sont activés | avertissement | Les bannissements sont stockés, mais rien n'agit dessus. |

Les avertissements qui assouplissent le pare-feu (`custom_bans_skipped`, `custom_allow_before_ip`, `stored_rules_off`, `nothing_enabled`) signalent `NeedsConfirmation()` sur leur `enums.OrderProblem` : le panneau PHP redemande le mot de passe avant de les enregistrer, et votre propre page d'administration devrait elle aussi demander une confirmation.

Conservez donc le [pot de miel](honeypot.md) et les [sondes de scanners](scanner-probes.md#hits-that-do-not-ban) après la règle IP, les règles stockées et les robots de confiance, comme c'est le cas par défaut.

## Enregistrer un ordre {#saving-an-order}

`actions.NewArrangePipeline(update).Arrange(ctx, layout, order, disabled, temporaryBans)` évalue le nouvel ordre, le stocke au moyen d'une `actions.UpdateSettings` ([Configuration](configuration.md#run-time-settings)), puis renvoie la disposition désormais en vigueur accompagnée des avertissements. Un ordre comportant une erreur renvoie une `*pipeline.RefusedError` qui liste chaque constat ; un ordre qui ne nomme pas chaque étape exactement une fois renvoie une erreur enveloppant `pipeline.ErrInvalidArgument`. L'action émet `events.SettingsUpdated`, afin que l'un de vos écouteurs puisse reconstruire le pipeline.

Deux personnes qui enregistrent simultanément pourraient, à elles deux, stocker ce qu'aucune des deux vérifications n'aurait autorisé : exécutez `Arrange` sous un verrou de votre choix (un verrou de base de données ou Redis) lorsque plusieurs administrateurs ou serveurs peuvent enregistrer en même temps.

## Composants créés sans code {#components-built-without-code}

Un composant est une étape construite à partir de données : un nom, sa finalité, de une à 20 conditions, l'indication qu'une requête doit les remplir toutes ou une seule, et ce qu'il faut en faire (autoriser, refuser ou soumettre un défi). Une condition lit le chemin, la méthode, un en-tête (est envoyé, vaut, contient), l'agent utilisateur (contient, vaut) ou l'adresse (dans une plage IPv4 ou IPv6), et peut être inversée.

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

- `components.FromValues` lit un composant à partir de JSON décodé, tel qu'un formulaire d'administration le soumet, et renvoie une `*components.InvalidComponentError` qui nomme le champ fautif (`conditions.2.value`).
- Conservez les composants dans un dépôt de votre choix qui implémente `components.Repository` ; le module ne fournit aucune table pour eux. Passez-les à `pipeline.Arrange` en troisième argument, sous forme d'entrées comportant `Source: enums.StageSourcePanel` et leur `Component`, afin qu'ils puissent être ordonnés, activés et désactivés comme n'importe quelle étape. Un nouveau composant est désactivé au départ.
- Une requête bloquée par un composant est journalisée avec le motif `custom_rule` et le nom du composant comme détail.

### Comment un chemin est comparé {#how-a-path-is-matched}

- Le chemin d'une requête est lu de deux façons : tel qu'un routeur le compare (`Visitor.RouterPath`) et sous forme résolue (`Visitor.NormalizedPath`), avec `//`, `.` et `..` réduits. Un composant qui refuse ou soumet un défi correspond lorsque ses conditions sont remplies sur l'une ou l'autre lecture, de sorte que `/x/../admin` reste bloqué par un refus sur `/admin` ; un composant qui autorise ne correspond que lorsqu'elles sont remplies sur les deux, de sorte que `/x/../webhooks` ne peut pas profiter d'une autorisation écrite pour `/webhooks`. Une condition de chemin inversée suit la même règle.
- Le chemin d'une condition s'écrit sous forme résolue (les échappements `%`, `//`, `.`, `..` et un `/` final sont refusés).
- « Vaut » compare le chemin entier ; « commence par » s'arrête à une limite de segment, de sorte que `/webhooks` correspond à `/webhooks` et à `/webhooks/github`, mais pas à `/webhooksevil` ; le `*` d'un motif représente toute suite de caractères, `/` compris.
- Une méthode `GET` correspond aussi à `HEAD`.

Il n'y a pas d'expressions régulières, si bien qu'aucune condition ne peut être rendue lente ; un motif contient au plus 8 `*`.

Les composants ne peuvent lire ni la chaîne de requête ni le corps (un `Visitor` ne contient ni l'une ni l'autre). Pour tout ce qu'une condition ne peut pas exprimer, écrivez une [étape personnalisée](extending.md#your-own-stage).

## Tester une requête {#try-a-request}

`pipeline.NewTrial` fait passer une requête d'exemple à travers une disposition et indique quelle étape la trancherait, et pourquoi :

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

Avec une règle d'agent utilisateur qui refuse `curl`, ceci affiche `user_agent deny [rule_list]`. Seules les étapes vérifiées en mémoire s'exécutent (les règles IP, d'agent utilisateur et d'en-têtes, le pot de miel, les sondes et les composants) : les règles stockées, les robots de confiance, la règle DNS inverse et les filtres sont ignorés, de sorte qu'un essai ne compte rien, ne stocke rien et n'effectue aucune résolution DNS. `result.Skipped` liste les étapes ignorées avant la décision, car une vraie requête aurait pu y être tranchée.

## Voir aussi {#see-also}

- [Comment ça fonctionne](how-it-works.md) : les étapes et leurs verdicts.
- [Extension](extending.md) : vos propres étapes, que la vérification de l'ordre évalue dès lors qu'elles se décrivent elles-mêmes.
