# Scanner probes

[All documentation](README.md)

Vulnerability scanners try the same paths on every site: `/.env`,
`/.git/config`, `/wp-login.php`, `/phpmyadmin/`, `/backup.sql`, a web
shell's name. `checks.ProbeRule` denies those requests and bans a client
that keeps trying.

## Setting it up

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

![How a scanner probe reaches the firewall: the middleware wraps the whole router, so every request, routed or not, is inspected before routing; the scanner probes stage denies a path in the catalogue with a 403 and bans at the third probe within 10 minutes, while a path listed in ProbeConfig.Routes always reaches your handler.](../images/probes.svg)

The stage only sees the requests that reach it, and most probes are for
paths no route serves: wrap your whole router with the
[middleware](middleware.md), not single routes.

## What it does

A request for a probe path, with any method, is denied (reason
`scan_probe`), and the client is banned once it has made `BanAfter` such
requests within `BanWindow` seconds (3 within 10 minutes by default) for
`BanSeconds` (a day; nil for good, which also pushes it to the
[edge firewalls](edge-firewalls.md)). The count only spares a person who
followed one stale link, where a scanner tries dozens.

- The count is kept in the counter store given to `RequestedBans`, so it
  is shared by your servers when the store is. Without a counter store, a
  ban is stored at the first probe.
- It adds up the current window and the one before, so a scanner pacing
  its probes to the window's edge is still counted.
- It counts an IPv6 client by its network, as the frequency filter does.
- The ban is [alerted](alerts.md) as `probe_ban`.

## The catalogue

`probes.DefaultGroups()` holds the groups, updated with the module:

| Group | Examples |
|---|---|
| `dotfiles` | `.env`, `.env.*`, `.git/`, `.svn/`, `.aws/`, `.ssh/`, `.htpasswd`, `.DS_Store`, `.idea/`, at any depth |
| `wordpress` | `wp-login.php`, `xmlrpc.php`, `wp-config.php*`, `wp-admin/`, `wp-includes/`, `wp-content/plugins/` |
| `db_admin` | `phpmyadmin*/`, `adminer*.php` at any depth; `/pma/`, `/adminer/` from the root |
| `server_info` | `phpinfo.php`, `info.php`, `server-status` |
| `cms` | Drupal, Joomla, Magento, TYPO3 and other CMS paths |
| `frameworks` | `_ignition/`, `telescope/`, `horizon/`, `_debugbar/`, `vendor/phpunit/`; `/actuator/` from the root |
| `config_files` | `config.json`, `config.php.bak`, `web.config`, `docker-compose.yml`, `composer.json` |
| `backups` | `*.sql` and its archives, `backup.zip`, `site.tar.gz`, editor copies; `/backup/`, `/backups/` from the root |
| `webshells` | `shell*.php`, `c99.php`, `wso*.php`, `alfa*.php` |
| `devices` | router, VPN gateway, Exchange, Tomcat, WebLogic and Solr paths |
| `php_files` | any `.php`, `.asp`, `.aspx` or `.jsp` URL; off by default (`probes.DefaultOff()`) |

`probes.Groups(off)` returns them without the groups you name. A Go
site serves no `.php`, so it can usually switch `php_files` on: pass
`probes.DefaultGroups()` whole.

## Writing a pattern

| Pattern | Matches |
|---|---|
| `/wp-login.php` | That path, from the root. |
| `/wp-admin/` | A trailing `/`: the path and everything below it. |
| `/*.sql` | `*` stands for any characters within one segment. |
| `**/.env` | A first segment `**` matches at any depth: `/.env`, `/api/.env` alike. |

Letter case is ignored. A pattern needs at least 3 characters besides
`*` and `/`, and at most 8 stars, so none can take every path. Paths are
compared decoded and resolved, so `/%2eenv`, `//.env`, `/x/../.env`,
`/.ENV` and `/.env.` are all `/.env`. `probes.NewProbeCatalogue` returns
an `*probes.InvalidProbePatternError` for a pattern it refuses.

## A route of your app always wins

A path your app serves is never a probe, whatever the patterns say.
Pass the routes as `ProbeConfig.Routes`, a `probes.AppRoutes` (one
method: the route that answers a path, if any). `probes.NewStaticAppRoutes`
takes a list of paths, written as patterns. A route that answers
anything (a single-page app's catch-all) must not be listed: then no
probe path would be "yours". Paths that are yours but no route of the
app answers (a page a web server in front serves, an old link kept
alive) go in the catalogue's exceptions.

## Hits that do not ban

As for the [honeypot](honeypot.md#hits-that-do-not-ban): an internal
address is denied but never banned; a manual ban stays as it is; a
client that claims a trusted crawler's user agent without being verified
is banned for 10 minutes at most; and a browser's request made for
another site (an `<img>` on someone's page pointing at `/.env`) is denied
but not banned unless `BanCrossSite` is true
([Ban requests made for other sites](cross-site-bans.md)).

Keep the stage below the IP rule, the stored rules and the trusted
crawlers; allow your own security scanners before you point them at the
site.
