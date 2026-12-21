# Le middleware {#the-middleware}

[Toute la documentation](README.md)

Le paquet `github.com/terrylinooo/shieldon.go/middleware` exécute le pare-feu devant n'importe quel handler (gestionnaire) `net/http`. `middleware.New` renvoie un `func(http.Handler) http.Handler`, la signature qu'accepte tout routeur Go ; voir [Frameworks](frameworks.md). Cette page présente le traitement de chaque verdict, les options du middleware, l'adresse du client derrière un proxy, les sessions, les pages et leur apparence, ainsi que le comportement en cas d'indisponibilité d'un dépôt.

- [Ce qu'il fait](#what-it-does)
- [Options](#options)
- [Derrière un CDN ou un répartiteur de charge](#behind-a-cdn-or-a-load-balancer)
- [Sessions](#sessions)
- [Les pages](#the-pages)
- [Lorsque le pare-feu ne peut pas trancher](#when-the-firewall-cannot-decide)
- [Les alertes après la réponse](#alerts-after-the-response)

## Ce qu'il fait {#what-it-does}

Construisez le pare-feu une seule fois, au démarrage ([Installation](installation.md#protect-your-routes) présente un programme complet), puis enveloppez votre handler :

```go
shield, err := middleware.New(firewall, middleware.Options{
	Captcha:    image,
	Challenges: actions.NewResolveChallenge(ruleStore, pipeline, nil, nil),
})
if err != nil {
	log.Fatal(err)
}
http.ListenAndServe(":8080", shield(mux))
```

Pour chaque requête, le middleware construit le `Visitor`, lui fait traverser le pare-feu et applique le verdict :

| Verdict | Réponse |
|---|---|
| allow | Votre handler traite la requête. |
| challenge | 403 et une page contenant le formulaire du CAPTCHA. Le formulaire est renvoyé (POST) vers la même URL ; une bonne réponse lève le bannissement temporaire du visiteur, remet ses compteurs à zéro et le redirige (303) vers l'URL qu'il avait demandée. Une mauvaise réponse réaffiche le formulaire en le signalant. |
| deny | 403 et la page de blocage, avec `Retry-After` lorsque le blocage a une fin. |
| queue | 503 et la page de blocage (« le site est saturé »). |

Sans CAPTCHA (`Options.Captcha` à nil), un visiteur soumis à un défi reçoit la page de blocage. Les pages sont envoyées avec `Cache-Control: no-store` et `X-Content-Type-Options: nosniff`.

`Retry-After` est envoyé chaque fois que le contexte visible du verdict contient `retry_after` (`inspection.ContextRetryAfter`, de n'importe quel type entier) : un bannissement à durée limitée le fournit, il accompagne donc aussi les pages 403, et c'est voulu : un bannissement temporaire prend fin, et c'est l'en-tête que les clients lisent déjà pour savoir quand « revenir plus tard ». La limite intégrée de visiteurs en ligne (`filters.SessionLimitFilter`) met en file d'attente en indiquant uniquement la position du visiteur, si bien que sa réponse 503 ne comporte pas de `Retry-After` ; une étape de mise en file d'attente de votre cru peut en ajouter un. Les codes de motif internes (tels que `minutely_limit`) ne sont jamais affichés : ils indiqueraient à un scraper quelle limite il a atteinte.

## Options {#options}

Seul le pare-feu est obligatoire. `New` renvoie une erreur enveloppant `middleware.ErrInvalidOptions` lorsque le pare-feu est nil, ou lorsqu'un CAPTCHA est fourni sans `Challenges`.

| Option | Valeur par défaut | Rôle |
|---|---|---|
| `Visitors` | aucun proxy de confiance | Construit le visiteur ; voir [plus bas](#behind-a-cdn-or-a-load-balancer). |
| `SessionID` | aucune session | Renvoie l'identifiant de session de la requête, pour les filtres de session. |
| `Captcha` | aucun | Le CAPTCHA que résout un visiteur soumis à un défi ; voir [Pilotes CAPTCHA](captcha.md). |
| `Challenges` | aucun | Un `middleware.ChallengeResolver` qui vérifie les réponses : `actions.NewResolveChallenge(...)`, ou votre propre implémentation qui l'enveloppe. Obligatoire avec `Captcha`. |
| `FormOptions` | anglais, sans nonce | La langue du CAPTCHA, le nonce CSP de la page et les textes traduits, pour chaque requête. |
| `Render` | `middleware.DefaultRender` | Écrit les pages de blocage et de défi. |
| `Alerts` | aucun | `alerts.DeferredAlerts` : les alertes de bannissement de la requête sont envoyées une fois que votre handler a terminé et que la réponse a été vidée (flush). |
| `Skip` | aucun | Laisse passer une requête sans inspection lorsqu'il renvoie true (un contrôle de santé, vos propres pages d'administration). |
| `FailOpen` | false | Laisse passer une requête lorsqu'elle ne peut pas être inspectée ; voir [plus bas](#when-the-firewall-cannot-decide). |
| `MaxFormBytes` | 64 Kio | La taille maximale lue du corps de la requête contenant la réponse au CAPTCHA. |
| `Logger` | `slog.Default()` | Reçoit ce qui échoue : un dépôt, un CAPTCHA, une page. |

Le middleware ne lance aucune goroutine et ne conserve aucun état propre : les compteurs, les bannissements et les jetons CAPTCHA déjà utilisés se trouvent dans les dépôts que vous fournissez aux étapes. Il peut donc être utilisé de façon concurrente sans risque et fonctionne de la même manière sur plusieurs serveurs partageant ces dépôts ([Stockage](storage.md)).

## Derrière un CDN ou un répartiteur de charge {#behind-a-cdn-or-a-load-balancer}

Par défaut, le client est `r.RemoteAddr`. Derrière un proxy, toutes les requêtes proviennent du proxy : chaque bannissement le frappe, et donc frappe tout le monde. Indiquez au middleware à quels proxys faire confiance :

```go
// Your own load balancers (addresses or CIDR ranges): the client is read
// from X-Forwarded-For, walking from the right past the trusted hops.
visitors, err := httpx.NewVisitorFactory([]string{"10.0.0.0/8"})

// Behind an edge: its published ranges (shipped with the module) and your
// own proxies are trusted, and the client is read from the edge's header.
visitors, err := httpx.ForEdge(enums.TrustedEdgeCloudflare, nil, []string{"10.0.0.0/8"})

shield, err := middleware.New(firewall, middleware.Options{Visitors: visitors /* ... */})
```

| Périphérie | En-tête lu |
|---|---|
| `TrustedEdgeCloudflare` | `CF-Connecting-IP` |
| `TrustedEdgeAWS` | `X-Forwarded-For` (plages de CloudFront orientées vers l'origine) |
| `TrustedEdgeGoogle` | `X-Forwarded-For`, moins l'adresse propre du répartiteur de charge |
| `TrustedEdgeAzure` | `X-Azure-SocketIP` (jamais `X-Azure-ClientIP`, que le client peut écrire) |

Un en-tête n'est lu que lorsque la connexion provient d'une adresse de confiance ; un client qui atteint directement le serveur ne peut donc pas choisir lui-même son adresse. Pour utiliser des plages de périphérie plus récentes que celles livrées avec la bibliothèque, écrivez-les avec `httpx.WriteEdgeRanges` depuis une tâche planifiée, lisez-les avec `ranges := httpx.LoadEdgeRanges(edge, directory)` et passez `&ranges` comme second argument de `ForEdge`. La page [Pare-feux en périphérie](edge-firewalls.md#the-real-client-ip-behind-an-edge) donne tous les détails.

Ne placez pas devant Shieldon le middleware « real IP » d'un routeur (tel que `middleware.RealIP` de Chi) : il réécrit `r.RemoteAddr` à partir d'en-têtes que n'importe quel client peut envoyer.

## Sessions {#sessions}

Les filtres de session (`filters.MultiSessionFilter`, `filters.SessionLimitFilter`) comptent par identifiant de session. Fournissez au middleware une fonction qui le lit, depuis votre bibliothèque de sessions ou un cookie :

```go
SessionID: func(r *http.Request) string {
	if c, err := r.Cookie("session_id"); err == nil {
		return c.Value
	}
	return ""
},
```

Le middleware de session, s'il définit le cookie, doit s'exécuter avant celui de Shieldon. Une requête sans session compte à chaque fois comme une nouvelle session ; laissez donc le filtre de fréquence devant les filtres de session.

## Les pages {#the-pages}

`DefaultRender` écrit des pages simples en anglais avec `html/template`. Pour adopter l'apparence et les langues de votre site, passez une `RenderFunc` :

```go
var pages = template.Must(template.ParseFS(templates, "shieldon/*.html"))

Render: func(w io.Writer, page middleware.Page) error {
	if page.Challenge {
		return pages.ExecuteTemplate(w, "challenge.html", page)
	}
	return pages.ExecuteTemplate(w, "blocked.html", page)
},
```

Une `Page` contient le statut, le verdict, le visiteur, `Retry` (la dernière réponse était incorrecte), `RetryAfter` (en secondes, ou 0), `Lang`, `Nonce` et, pour la page de défi, le `Form` et les `Styles` du CAPTCHA :

- `Form` se place à l'intérieur de `<form method="post">`, avec un champ caché `middleware.ChallengeField` (`shieldon_challenge`) et un bouton d'envoi. C'est du HTML déjà échappé par le CAPTCHA ; dans `html/template`, convertissez-le avec `template.HTML(page.Form)`.
- `Styles` (ceux du puzzle à glissière) se placent dans une balise `<style>` du `<head>` de la page, avec le nonce s'il y en a un (`template.CSS(page.Styles)`).
- N'affichez au visiteur que `page.Verdict.VisibleContext()` (le délai d'attente, une position dans la file), jamais `Context()` ni `Detail()`, qui peuvent révéler vos règles.

`FormOptions` définit, pour chaque requête, la langue du CAPTCHA (`Locale`, par exemple `zh_TW`), le nonce CSP de la page et les textes du CAPTCHA ; la même langue et le même nonce sont transmis à la page. Un rendu qui échoue est journalisé et remplacé par une page en texte brut portant le même statut.

## Lorsque le pare-feu ne peut pas trancher {#when-the-firewall-cannot-decide}

Lorsque la requête ne peut pas être inspectée (la base de données est indisponible, le visiteur ne peut pas être construit), l'erreur est journalisée et le visiteur reçoit une 503 : le pare-feu échoue en mode fermé, de même que celui du projet PHP laisse l'erreur interrompre la requête. `FailOpen: true` laisse au contraire passer ces requêtes jusqu'à votre handler ; le site reste ainsi disponible pendant une panne des dépôts, au prix d'une absence totale de protection tant qu'elle dure.

`FailOpen` ne couvre pas les défis. Un CAPTCHA qui ne parvient pas à générer son formulaire, ou un dépôt de règles qui échoue pendant la vérification d'une réponse, est journalisé et reçoit une réponse 503 quelle que soit la valeur de `FailOpen` : échouer en mode ouvert à ce stade permettrait à un visiteur soumis à un défi de le contourner. Un fournisseur de CAPTCHA injoignable pendant la vérification d'une réponse (reCAPTCHA, Turnstile) équivaut à une mauvaise réponse : le visiteur revoit donc le formulaire, avec une 403.

## Les alertes après la réponse {#alerts-after-the-response}

Lorsque `Options.Alerts` reçoit un `alerts.DeferredAlerts` dont les écouteurs sont enregistrés sur le répartiteur d'événements du pare-feu, les alertes de bannissement d'une requête sont retenues puis envoyées une fois que votre handler a terminé. Lorsqu'une requête a des alertes à envoyer, le middleware vide d'abord la réponse (flush), de sorte que le visiteur dont la requête a provoqué le bannissement reçoit la page avant que Slack ou Telegram ne soit appelé (le projet PHP appelle `fastcgi_finish_request()` pour la même raison). Derrière un `ResponseWriter` incapable de vider sa sortie (un wrapper qui masque `http.Flusher` et ne fournit pas de méthode `Unwrap`), le client attend la fin de l'envoi vers les canaux. Voir [Alertes](alerts.md).

## Voir aussi {#see-also}

- [Frameworks](frameworks.md) : le middleware dans Gin, Echo, Chi et d'autres.
- [Sans le middleware](without-middleware.md) : un handler de votre cru.
- [Comment ça fonctionne](how-it-works.md) : les étapes et les verdicts.
