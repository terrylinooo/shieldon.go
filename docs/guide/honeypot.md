# Honeypot

[All documentation](README.md)

Scanners pull API endpoints out of a site's scripts and try them. The
honeypot gives them some to find: decoy URLs that look like payment,
order and account endpoints, hidden in your built JavaScript, that no
person ever requests.

![The honeypot: a TrapGenerator writes decoy paths to shieldon-honeypot.json; your build puts decoy code naming them in your built JavaScript; a scanner that requests a decoy is denied and banned, while a cross-site browser request is denied and logged but not banned by default.](../images/honeypot.svg)

## Setting it up

Make the trap file once with `honeypot.TrapGenerator` and save it with
`honeypot.TrapFile`. Put `checks.HoneypotRule` in the pipeline below the
IP rule, the stored rules and the trusted crawlers, and give the
firewall a `rules.RequestedBans` to store the bans the stage asks for:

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

Your build must put the paths in your scripts: `traps.Load().Traps()`
lists them (`Load` returns nil when the file is missing or unusable, and
`Problem()` says why). The generator's third argument can refuse paths
your app serves. Every request must reach the firewall, routed or not,
so wrap your whole router with the [middleware](middleware.md).

## What a trap does

A request to a trap, with any method, is denied and the address banned
for `BanSeconds` (a day by default; nil for good, which also pushes it to
the [edge firewalls](edge-firewalls.md)). It is logged with the reason
`honeypot` and [alerted](alerts.md) as `honeypot_ban`.

## Hits that do not ban

Some hits are denied without a ban, so nobody can turn the honeypot on
your own visitors:

- A browser's request that is not the site's own script fetching: only
  `Sec-Fetch-Site` `same-origin` (or `none`), `Sec-Fetch-Dest` `empty`,
  `Sec-Fetch-Mode` `cors` (or `same-origin`) and no `Sec-Purpose` are
  banned. An `<img>` on another site pointing at a trap, a link to one,
  and an `<a ping>` or `<link rel=prefetch>` in HTML your users post ban
  nobody. A request without any of these headers (scanners, scripts,
  command-line clients) is banned, unless it sends `Sec-Purpose`.

  The headers are the client's word: a scanner that sends
  `Sec-Fetch-Site: cross-site` with every request escapes the ban (each
  request to a trap is still denied). `BanCrossSite: true` bans such
  requests too, at the price of the attack the default prevents: any page
  your visitors open could then put a trap in an `<img>` and get them
  banned. See [Ban requests made for other sites](cross-site-bans.md).
- An internal address (loopback, private, CGNAT). Behind a proxy you have
  not told the middleware about, every client looks like the proxy;
  banning it would ban everyone. Trust your proxies first.
- A client that claims a crawler's user agent the trusted crawlers stage
  could not verify is banned for 10 minutes at most (pass the crawlers in
  `Crawlers`, with that stage above the honeypot).

## Managing the traps

To rotate the traps, write a new file, rebuild your front end and deploy
both together. The stage reads a new or edited trap file on the next
request. Keep the file with your deploy, so every server has the same
traps.

## See also

- [Scanner probes](scanner-probes.md): the other stage that bans scanners.
- [How it works](how-it-works.md#bans).
