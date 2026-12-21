# Bannir les requêtes émises pour d'autres sites {#ban-requests-made-for-other-sites}

[Toute la documentation](README.md)

Le [pot de miel](honeypot.md) et les [sondes de scanners](scanner-probes.md) bannissent un client qui demande une URL qu'aucun visiteur de votre site ne sollicite. Cette page explique pourquoi une requête qu'un navigateur a émise pour le compte d'un autre site est refusée mais, par défaut, ne donne pas lieu à un bannissement ; elle décrit aussi ce qu'intercepte l'option qui bannit également ces requêtes, et ce qu'elle coûte.

## Le risque {#the-risk}

Ces deux types d'URL sont publics, si bien que n'importe qui peut en insérer une dans une page : une balise `<img src="https://your-site/.env">` publiée sur un forum amène le navigateur de chaque lecteur à la demander, depuis l'adresse de ce lecteur. Bannir ces requêtes permettrait à n'importe quelle page de faire bannir vos visiteurs.

## Ce qu'envoient les navigateurs {#what-browsers-send}

Les navigateurs indiquent la provenance d'une requête dans l'en-tête `Sec-Fetch-Site` :

| Valeur | Requête |
|---|---|
| `same-origin` | Émise depuis vos propres pages. |
| `none` | Une adresse saisie à la main, ou un favori. |
| `same-site` | Émise depuis une autre origine du même site (un sous-domaine voisin). |
| `cross-site` | Émise depuis n'importe quel autre site. |

Par défaut, une requête émise pour le compte d'un autre site ou d'une autre origine (`cross-site` ou `same-site`) est refusée et journalisée, mais ne fait bannir personne. Chaque étape dispose d'une option pour bannir également ces requêtes : `BanCrossSite` dans `checks.HoneypotConfig` et dans `checks.ProbeConfig` (les paramètres d'exécution `honeypot.ban_cross_site` et `probes.ban_cross_site`), toutes deux à false par défaut :

```go
config := checks.DefaultProbeConfig()
config.BanCrossSite = true
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
```

## L'option {#the-switch}

- **Désactivée** (par défaut) : personne ne peut faire bannir vos visiteurs en intégrant l'URL dans une page. L'en-tête n'engage toutefois que le client qui l'envoie : un scanner qui envoie `Sec-Fetch-Site: cross-site` avec chaque requête est refusé à chaque fois, mais jamais banni.
- **Activée** : ces scanners sont bannis, mais aussi tout visiteur dont le navigateur a été amené par une page à demander l'URL (une image, un ping de lien, un préchargement, un lien suivi), sur n'importe quel site, tant que cette page reste en ligne.

L'option n'intercepte qu'un scanner naïf qui falsifie la valeur `cross-site`. Celui qui envoie ce qu'envoie une adresse saisie à la main (`Sec-Fetch-Site: none` avec `Sec-Fetch-Dest: document`) est refusé et journalisé à chaque fois, mais jamais banni, quel que soit le réglage de l'option : une personne qui colle l'URL envoie les mêmes en-têtes.

## Pourquoi deux options {#why-there-are-two-switches}

Les options sont distinctes parce que les enjeux le sont. Un chemin de sonde est connu de tous, si bien que n'importe quelle page peut en intégrer un. Un piège du pot de miel est caché dans vos scripts, et une page doit d'abord lire votre bundle pour en trouver un ; activer l'option du pot de miel coûte donc moins cher. Laissez l'option des sondes désactivée, sauf si ces scanners vous gênent davantage que ce risque.

Un navigateur trop ancien pour envoyer les en-têtes `Sec-Fetch-*` (Safari avant 2023) est banni dans tous les cas, comme un scanner.

## Voir aussi {#see-also}

- [Pot de miel](honeypot.md#hits-that-do-not-ban) : les autres requêtes que le pot de miel refuse sans bannissement.
- [Sondes de scanners](scanner-probes.md#hits-that-do-not-ban).
