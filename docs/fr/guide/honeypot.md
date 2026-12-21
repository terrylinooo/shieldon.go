# Pot de miel {#honeypot}

[Toute la documentation](README.md)

Les scanners extraient les points de terminaison d'API des scripts d'un site, puis les testent. Le pot de miel leur en fournit quelques-uns à découvrir : des URL leurres qui ressemblent à des points de terminaison de paiement, de commande ou de compte, dissimulées dans votre JavaScript compilé, et qu'aucun humain ne demande jamais.

![Le pot de miel : un TrapGenerator écrit des chemins leurres dans shieldon-honeypot.json ; votre build insère dans votre JavaScript compilé du code leurre qui les nomme ; un scanner qui demande un leurre est refusé et banni, tandis qu'une requête intersite émise par un navigateur est refusée et journalisée, mais pas bannie par défaut.](../../images/honeypot.svg)

## Mise en place {#setting-it-up}

Générez le fichier de pièges une seule fois avec `honeypot.TrapGenerator` et enregistrez-le avec `honeypot.TrapFile`. Placez `checks.HoneypotRule` dans le pipeline, après la règle IP, les règles stockées et les robots de confiance, puis fournissez au pare-feu un `rules.RequestedBans` pour enregistrer les bannissements que l'étape demande :

```go
traps := honeypot.NewTrapFile("/var/lib/myapp/shieldon-honeypot.json")
if !traps.Exists() {
	// 12 traps from the default keywords, drawn with crypto/rand.
	set, err := honeypot.NewTrapGenerator(nil).Generate(12, honeypot.DefaultKeywords(), nil, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	if err := traps.Write(set); err != nil {
		log.Fatal(err)
	}
}

day := int64(86400) // nil bans for good
trapRule, err := checks.NewHoneypotRule(traps, checks.HoneypotConfig{BanSeconds: &day})
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), trapRule /* ... */)
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, nil, 64)))
```

Votre build doit insérer les chemins dans vos scripts : `traps.Load().Traps()` les liste (`Load` renvoie nil lorsque le fichier est absent ou inutilisable, et `Problem()` en indique la raison). Le troisième argument du générateur permet d'écarter les chemins que votre application sert. Chaque requête doit atteindre le pare-feu, qu'elle soit routée ou non : enveloppez donc l'ensemble de votre routeur avec le [middleware](middleware.md).

## Ce que fait un piège {#what-a-trap-does}

Une requête vers un piège, quelle que soit sa méthode, est refusée et l'adresse est bannie pendant `BanSeconds` (un jour par défaut ; nil pour un bannissement définitif, qui est alors également poussé vers les [pare-feux en périphérie](edge-firewalls.md)). Elle est journalisée avec le motif `honeypot` et fait l'objet d'une [alerte](alerts.md) `honeypot_ban`.

## Requêtes qui n'entraînent pas de bannissement {#hits-that-do-not-ban}

Certaines requêtes sont refusées sans bannissement, afin que personne ne puisse retourner le pot de miel contre vos propres visiteurs :

- Une requête de navigateur qui n'est pas une récupération effectuée par le propre script du site : seules les requêtes avec `Sec-Fetch-Site` `same-origin` (ou `none`), `Sec-Fetch-Dest` `empty`, `Sec-Fetch-Mode` `cors` (ou `same-origin`) et sans `Sec-Purpose` sont bannies. Une balise `<img>` placée sur un autre site et pointant vers un piège, un lien vers un piège, ou encore un `<a ping>` ou un `<link rel=prefetch>` dans du HTML publié par vos utilisateurs ne font bannir personne. Une requête dépourvue de tous ces en-têtes (scanners, scripts, clients en ligne de commande) est bannie, sauf si elle envoie `Sec-Purpose`.

  Ces en-têtes n'engagent que le client : un scanner qui envoie `Sec-Fetch-Site: cross-site` avec chaque requête échappe au bannissement (chacune de ses requêtes vers un piège reste toutefois refusée). `BanCrossSite: true` bannit également ces requêtes, au prix de l'attaque que le comportement par défaut empêche : n'importe quelle page ouverte par vos visiteurs pourrait alors placer un piège dans une balise `<img>` et les faire bannir. Voir [Bannir les requêtes émises pour d'autres sites](cross-site-bans.md).
- Une adresse interne (boucle locale, privée, CGNAT). Derrière un proxy dont vous n'avez pas informé le middleware, tous les clients ressemblent au proxy ; le bannir reviendrait à bannir tout le monde. Déclarez d'abord vos proxys de confiance.
- Un client qui se réclame de l'agent utilisateur d'un robot que l'étape des robots de confiance n'a pas pu vérifier est banni pour 10 minutes au plus (transmettez les robots dans `Crawlers`, en plaçant cette étape avant le pot de miel).

## Gestion des pièges {#managing-the-traps}

Pour renouveler les pièges, écrivez un nouveau fichier, recompilez votre front-end et déployez les deux ensemble. L'étape lit un fichier de pièges nouveau ou modifié dès la requête suivante. Livrez le fichier avec votre déploiement, afin que chaque serveur dispose des mêmes pièges.

## Voir aussi {#see-also}

- [Sondes de scanners](scanner-probes.md) : l'autre étape qui bannit les scanners.
- [Comment ça fonctionne](how-it-works.md#bans).
