# Le cookie JavaScript {#the-javascript-cookie}

[Toute la documentation](README.md)

`filters.CookieFilter` soumet un défi aux clients qui n'exécutent pas de JavaScript. Cette page explique comment l'activer, présente le script qui définit le cookie, indique quelles requêtes le transportent (AJAX, applications monopages, autres hôtes, clients d'API) et précise ce que le filtre n'arrête pas. Il est désactivé dans la configuration par défaut du projet PHP.

## L'activer {#turning-it-on}

1. Construisez le filtre et placez-le dans le pipeline, avec les autres filtres, après les règles :

   ```go
   cookieFilter, err := filters.NewCookieFilter(counters, clk, filters.DefaultCookieConfig())
   if err != nil {
   	log.Fatal(err)
   }
   pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), frequency, cookieFilter)
   ```

2. Affichez `cookieFilter.Script(nonce)` dans le `<head>` de chaque page que le filtre protège, avant vos propres scripts. Avec `html/template`, transmettez-le sous forme de `template.HTML` :

   ```go
   var page = template.Must(template.New("page").Parse(
   	`<!doctype html><html><head>{{.Cookie}}<script src="/app.js"></script></head><body>Hello</body></html>`))

   mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
   	// Pass your Content-Security-Policy nonce instead of "", if you have one.
   	page.Execute(w, map[string]any{"Cookie": template.HTML(cookieFilter.Script(""))})
   })
   ```

   Il produit un unique script en ligne, qui définit le cookie pour 30 jours :

   ```html
   <script>document.cookie="ssjd=1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>
   ```

Le navigateur envoie ensuite le cookie avec chaque requête vers le même hôte, y compris les appels `fetch` et XHR émis depuis la page, qui passent donc. Les requêtes dépourvues du cookie sont comptées par client : `Limit` d'entre elles (5) passent sur une période de `Window` secondes (une heure), puisqu'une première visite n'a pas encore de cookie ; la suivante se voit soumettre un défi, et le client est banni comme tout autre visiteur ayant reçu un défi. `CookieConfig.Name` et `Value` permettent de modifier le cookie (des jetons simples composés de lettres, de chiffres, de `_` et de `-`).

## AJAX et API {#ajax-and-apis}

Ce qui compte, c'est que le client ait exécuté le script, et non que la requête soit de type AJAX :

| Requête | Porte-t-elle le cookie ? |
|---|---|
| `fetch` / XHR depuis une page qui a affiché le script | Oui, sur le même hôte. |
| Une application monopage dont votre code Go ne produit pas le HTML, sur le même hôte | Seulement si l'application définit elle-même le cookie (voir ci-dessous). |
| Un front-end sur un autre hôte (`app.example.com` qui appelle `api.example.com`) | Non : le cookie n'est défini que pour l'hôte de la page. |
| curl, applications mobiles, webhooks, autres serveurs, clients d'API | Non. |

Les clients sans cookie se voient soumettre un défi au-delà de `Limit` requêtes et reçoivent la page de défi, qu'un client d'API est incapable de résoudre. Les étapes s'appliquent à chaque requête traitée par le middleware ; attribuez donc aux routes destinées à ces clients un pare-feu distinct, construit à partir d'un pipeline sans le filtre de cookie :

```go
apiShield, err := middleware.New(shieldon.NewFirewall(apiPipeline, shieldon.WithTemporaryBans(bans)), middleware.Options{})
if err != nil {
	log.Fatal(err)
}
root := http.NewServeMux()
root.Handle("/api/", apiShield(api))
root.Handle("/", shield(site))
log.Fatal(http.ListenAndServe(":8080", root))
```

## Un front-end qui n'est pas produit par Go {#a-front-end-not-rendered-by-go}

Un front-end dont votre code Go ne produit pas le HTML définit le même cookie avant sa première requête, avec le nom et la valeur de `CookieConfig` :

```js
document.cookie = 'ssjd=1; path=/; max-age=2592000; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');
```

## Ce qu'il n'arrête pas {#what-it-does-not-stop}

Le cookie ne contient aucun secret et ne peut pas être `HttpOnly`, puisque c'est JavaScript qui l'écrit. Un robot qui le définit manuellement passe : le filtre n'écarte que les clients qui n'exécutent aucun script, et le filtre de fréquence continue de compter tout le monde.

## Voir aussi {#see-also}

- [Comment ça fonctionne](how-it-works.md#filters) : les autres filtres.
- [Pilotes CAPTCHA](captcha.md) : ce que voit un client qui reçoit un défi.
