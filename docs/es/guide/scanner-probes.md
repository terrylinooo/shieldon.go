# Sondas de escáneres {#scanner-probes}

[Toda la documentación](README.md)

Los escáneres de vulnerabilidades prueban las mismas rutas en todos los sitios: `/.env`, `/.git/config`, `/wp-login.php`, `/phpmyadmin/`, `/backup.sql` o el nombre de una web shell. `checks.ProbeRule` deniega esas peticiones y bloquea al cliente que insiste.

## Puesta en marcha {#setting-it-up}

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

![Cómo llega una sonda de escáner al firewall: el middleware envuelve todo el router, de modo que cada petición, tenga ruta definida o no, se inspecciona antes del enrutamiento; la etapa de sondas de escáneres deniega con un 403 una ruta del catálogo y aplica un bloqueo a la tercera sonda en 10 minutos, mientras que una ruta incluida en ProbeConfig.Routes siempre llega a tu handler.](../../images/probes.svg)

La etapa solo ve las peticiones que llegan hasta ella, y la mayoría de las sondas piden rutas que ninguna ruta de tu aplicación atiende: envuelve todo el router con el [middleware](middleware.md), no rutas sueltas.

## Qué hace {#what-it-does}

Una petición a una ruta de sonda, con cualquier método, se deniega (motivo `scan_probe`), y el cliente queda bloqueado durante `BanSeconds` (un día; nil para un bloqueo permanente, que además se envía a los [firewalls perimetrales](edge-firewalls.md)) en cuanto ha hecho `BanAfter` peticiones de este tipo en `BanWindow` segundos (3 en 10 minutos por defecto). La cuenta solo sirve para perdonar a quien siguió un único enlace obsoleto, mientras que un escáner prueba decenas.

- La cuenta se guarda en el almacén de contadores que se pasa a `RequestedBans`, de modo que tus servidores la comparten si comparten el almacén. Sin almacén de contadores, el bloqueo se guarda a la primera sonda.
- Suma la ventana actual y la anterior, así que un escáner que espacia sus sondas hasta el límite de la ventana también se cuenta.
- Cuenta un cliente IPv6 por su red, igual que el filtro de frecuencia.
- El bloqueo genera una [alerta](alerts.md) de tipo `probe_ban`.

## El catálogo {#the-catalogue}

`probes.DefaultGroups()` contiene los grupos, que se actualizan junto con el módulo:

| Grupo | Ejemplos |
|---|---|
| `dotfiles` | `.env`, `.env.*`, `.git/`, `.svn/`, `.aws/`, `.ssh/`, `.htpasswd`, `.DS_Store`, `.idea/`, a cualquier profundidad |
| `wordpress` | `wp-login.php`, `xmlrpc.php`, `wp-config.php*`, `wp-admin/`, `wp-includes/`, `wp-content/plugins/` |
| `db_admin` | `phpmyadmin*/`, `adminer*.php` a cualquier profundidad; `/pma/`, `/adminer/` desde la raíz |
| `server_info` | `phpinfo.php`, `info.php`, `server-status` |
| `cms` | Rutas de Drupal, Joomla, Magento, TYPO3 y otros CMS |
| `frameworks` | `_ignition/`, `telescope/`, `horizon/`, `_debugbar/`, `vendor/phpunit/`; `/actuator/` desde la raíz |
| `config_files` | `config.json`, `config.php.bak`, `web.config`, `docker-compose.yml`, `composer.json` |
| `backups` | `*.sql` y sus archivos comprimidos, `backup.zip`, `site.tar.gz`, copias de editores; `/backup/`, `/backups/` desde la raíz |
| `webshells` | `shell*.php`, `c99.php`, `wso*.php`, `alfa*.php` |
| `devices` | Rutas de routers, pasarelas VPN, Exchange, Tomcat, WebLogic y Solr |
| `php_files` | Cualquier URL `.php`, `.asp`, `.aspx` o `.jsp`; desactivado por defecto (`probes.DefaultOff()`) |

`probes.Groups(off)` los devuelve sin los grupos que indiques. Un sitio en Go no sirve ningún `.php`, así que normalmente puede activar `php_files`: pasa `probes.DefaultGroups()` completo.

## Escribir un patrón {#writing-a-pattern}

| Patrón | Coincide con |
|---|---|
| `/wp-login.php` | Esa ruta, desde la raíz. |
| `/wp-admin/` | Una `/` final: la ruta y todo lo que cuelga de ella. |
| `/*.sql` | `*` representa cualquier secuencia de caracteres dentro de un mismo segmento. |
| `**/.env` | Un primer segmento `**` coincide a cualquier profundidad: tanto `/.env` como `/api/.env`. |

No se distingue entre mayúsculas y minúsculas. Un patrón necesita al menos 3 caracteres además de `*` y `/`, y como máximo 8 asteriscos, para que ninguno pueda abarcar todas las rutas. Las rutas se comparan ya decodificadas y resueltas, así que `/%2eenv`, `//.env`, `/x/../.env`, `/.ENV` y `/.env.` equivalen todas a `/.env`. `probes.NewProbeCatalogue` devuelve un `*probes.InvalidProbePatternError` para un patrón que rechaza.

## Una ruta de tu aplicación siempre prevalece {#a-route-of-your-app-always-wins}

Una ruta que sirve tu aplicación nunca es una sonda, digan lo que digan los patrones. Pasa las rutas en `ProbeConfig.Routes`, un `probes.AppRoutes` (con un único método: devuelve la ruta que atiende una ruta solicitada, si la hay). `probes.NewStaticAppRoutes` recibe una lista de rutas, escritas como patrones. Una ruta que responde a cualquier cosa (el comodín de una aplicación de una sola página) no debe incluirse: entonces ninguna ruta de sonda sería «tuya». Las rutas que son tuyas pero que ninguna ruta de la aplicación atiende (una página que sirve un servidor web situado delante, un enlace antiguo que se mantiene activo) van en las excepciones del catálogo.

## Accesos que no provocan bloqueo {#hits-that-do-not-ban}

Igual que en el [honeypot](honeypot.md#hits-that-do-not-ban): una dirección interna se deniega pero nunca se bloquea; un bloqueo manual se mantiene tal cual; un cliente que usa el agente de usuario de un rastreador de confianza sin estar verificado queda bloqueado como máximo 10 minutos; y una petición que un navegador hace en nombre de otro sitio (un `<img>` en la página de otra persona que apunta a `/.env`) se deniega pero no se bloquea, salvo que `BanCrossSite` sea true ([Bloquear peticiones hechas para otros sitios](cross-site-bans.md)).

Mantén la etapa después de la regla de IP, las reglas almacenadas y los rastreadores de confianza; permite tus propios escáneres de seguridad antes de dirigirlos contra el sitio.
