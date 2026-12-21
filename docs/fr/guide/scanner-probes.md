# Sondes de scanners {#scanner-probes}

[Toute la documentation](README.md)

Les scanners de vulnérabilités testent les mêmes chemins sur chaque site : `/.env`, `/.git/config`, `/wp-login.php`, `/phpmyadmin/`, `/backup.sql`, le nom d'un web shell. `checks.ProbeRule` refuse ces requêtes et bannit un client qui insiste.

## Mise en place {#setting-it-up}

```go
// The shipped groups without those you switch off, your own first.
groups := append([]probes.ProbeGroup{{Name: "custom", Patterns: []string{"/old-admin/"}}},
	probes.Groups([]string{probes.PHPFilesGroup, "devices"})...)
catalogue, err := probes.NewProbeCatalogue(groups, []string{"/blog/wp-content/"}) // exceptions
if err != nil {
	log.Fatal(err)
}
routes, err := probes.NewStaticAppRoutes([]string{"/info.php", "/admin/"}) // paths your app serves
if err != nil {
	log.Fatal(err)
}
config := checks.DefaultProbeConfig() // a day's ban at the third probe within 10 minutes
config.Routes = routes
probeRule, err := checks.NewProbeRule(catalogue, config)
if err != nil {
	log.Fatal(err)
}
pipeline := inspection.NewInspectionPipeline(ipRule, checks.NewRuleListRule(ruleStore, clk, nil), probeRule /* ... */)
// The counter store counts the probes before the ban, an IPv6 client by its /64.
firewall := shieldon.NewFirewall(pipeline,
	shieldon.WithRequestedBans(rules.NewRequestedBans(ruleStore, clk, counters, 64)))
```

![Comment une sonde de scanner atteint le pare-feu : le middleware enveloppe l'ensemble du routeur, si bien que chaque requête, routée ou non, est inspectée avant le routage ; l'étape des sondes de scanners refuse un chemin du catalogue avec un 403 et bannit à la troisième sonde en 10 minutes, tandis qu'un chemin listé dans ProbeConfig.Routes atteint toujours votre handler.](../../images/probes.svg)

L'étape ne voit que les requêtes qui lui parviennent, et la plupart des sondes visent des chemins qu'aucune route ne sert : enveloppez l'ensemble de votre routeur avec le [middleware](middleware.md), et non des routes isolées.

## Ce qu'elle fait {#what-it-does}

Une requête vers un chemin de sonde, quelle que soit sa méthode, est refusée (motif `scan_probe`), et le client est banni dès qu'il a envoyé `BanAfter` requêtes de ce type en `BanWindow` secondes (3 en 10 minutes par défaut), pour une durée de `BanSeconds` (un jour ; nil pour un bannissement définitif, qui est alors également poussé vers les [pare-feux en périphérie](edge-firewalls.md)). Ce décompte épargne seulement la personne qui a suivi un lien obsolète, là où un scanner en essaie des dizaines.

- Le décompte est conservé dans le dépôt de compteurs fourni à `RequestedBans` ; il est donc partagé entre vos serveurs dès lors que le dépôt l'est. Sans dépôt de compteurs, un bannissement est enregistré dès la première sonde.
- Il additionne la fenêtre en cours et la précédente, de sorte qu'un scanner qui cale ses sondes sur la limite de la fenêtre est tout de même comptabilisé.
- Il compte un client IPv6 d'après son réseau, comme le fait le filtre de fréquence.
- Le bannissement fait l'objet d'une [alerte](alerts.md) sous le nom `probe_ban`.

## Le catalogue {#the-catalogue}

`probes.DefaultGroups()` contient les groupes, mis à jour avec le module :

| Groupe | Exemples |
|---|---|
| `dotfiles` | `.env`, `.env.*`, `.git/`, `.svn/`, `.aws/`, `.ssh/`, `.htpasswd`, `.DS_Store`, `.idea/`, à n'importe quelle profondeur |
| `wordpress` | `wp-login.php`, `xmlrpc.php`, `wp-config.php*`, `wp-admin/`, `wp-includes/`, `wp-content/plugins/` |
| `db_admin` | `phpmyadmin*/`, `adminer*.php` à n'importe quelle profondeur ; `/pma/`, `/adminer/` depuis la racine |
| `server_info` | `phpinfo.php`, `info.php`, `server-status` |
| `cms` | Chemins de Drupal, Joomla, Magento, TYPO3 et d'autres CMS |
| `frameworks` | `_ignition/`, `telescope/`, `horizon/`, `_debugbar/`, `vendor/phpunit/` ; `/actuator/` depuis la racine |
| `config_files` | `config.json`, `config.php.bak`, `web.config`, `docker-compose.yml`, `composer.json` |
| `backups` | `*.sql` et ses archives, `backup.zip`, `site.tar.gz`, copies d'éditeurs ; `/backup/`, `/backups/` depuis la racine |
| `webshells` | `shell*.php`, `c99.php`, `wso*.php`, `alfa*.php` |
| `devices` | Chemins de routeurs, de passerelles VPN, d'Exchange, de Tomcat, de WebLogic et de Solr |
| `php_files` | Toute URL en `.php`, `.asp`, `.aspx` ou `.jsp` ; désactivé par défaut (`probes.DefaultOff()`) |

`probes.Groups(off)` les renvoie sans les groupes que vous nommez. Un site Go ne sert aucun `.php` et peut donc généralement activer `php_files` : passez `probes.DefaultGroups()` dans son intégralité.

## Écrire un motif {#writing-a-pattern}

| Motif | Correspond à |
|---|---|
| `/wp-login.php` | Ce chemin, depuis la racine. |
| `/wp-admin/` | Un `/` final : le chemin et tout ce qui se trouve en dessous. |
| `/*.sql` | `*` représente n'importe quels caractères au sein d'un même segment. |
| `**/.env` | Un premier segment `**` correspond à n'importe quelle profondeur : `/.env` comme `/api/.env`. |

La casse est ignorée. Un motif doit comporter au moins 3 caractères hors `*` et `/`, et au plus 8 étoiles, afin qu'aucun ne puisse englober tous les chemins. Les chemins sont comparés après décodage et résolution, si bien que `/%2eenv`, `//.env`, `/x/../.env`, `/.ENV` et `/.env.` équivalent tous à `/.env`. `probes.NewProbeCatalogue` renvoie une `*probes.InvalidProbePatternError` pour un motif qu'il refuse.

## Une route de votre application l'emporte toujours {#a-route-of-your-app-always-wins}

Un chemin que votre application sert n'est jamais une sonde, quoi qu'en disent les motifs. Passez les routes dans `ProbeConfig.Routes`, un `probes.AppRoutes` (une seule méthode : la route qui répond à un chemin, s'il y en a une). `probes.NewStaticAppRoutes` accepte une liste de chemins, écrits sous forme de motifs. Une route qui répond à tout (la route attrape-tout d'une application monopage) ne doit pas figurer dans la liste : aucun chemin de sonde ne serait alors « à vous ». Les chemins qui vous appartiennent mais auxquels aucune route de l'application ne répond (une page servie par un serveur web placé en amont, un ancien lien maintenu en service) vont dans les exceptions du catalogue.

## Les requêtes qui n'entraînent pas de bannissement {#hits-that-do-not-ban}

Comme pour le [pot de miel](honeypot.md#hits-that-do-not-ban) : une adresse interne est refusée mais jamais bannie ; un bannissement manuel reste inchangé ; un client qui se réclame de l'agent utilisateur d'un robot de confiance sans être vérifié est banni pour 10 minutes au plus ; et une requête de navigateur émise pour un autre site (une balise `<img>` sur la page de quelqu'un d'autre pointant vers `/.env`) est refusée mais pas bannie, sauf si `BanCrossSite` vaut true ([Bannir les requêtes émises pour d'autres sites](cross-site-bans.md)).

Placez l'étape après la règle IP, les règles stockées et les robots de confiance ; autorisez vos propres scanners de sécurité avant de les lancer sur le site.
