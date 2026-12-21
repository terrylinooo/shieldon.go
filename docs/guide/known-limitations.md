# Known limitations

[All documentation](README.md)

What Shieldon for Go does not do, or does with a trade-off you should
know about before you rely on it.

- **Bans are per address, counts per network.** Temporary bans and
  escalation are per IP address, while the filters count IPv6 clients
  per `/64` (`IPv6Prefix` in each filter's config). A client rotating
  addresses inside its `/64` trips the filters again at once, since the
  count is shared, but each new address gets its own ban. Keying bans on
  the network would also ban everyone sharing it, and a permanent ban on
  a `/64` is too blunt to be a default.
- **The firewall fails closed.** If a store is down, requests through the
  middleware get a 503 instead of going through unchecked, unless you set
  `FailOpen` (see
  [The middleware](middleware.md#when-the-firewall-cannot-decide)).
- **DNS lookups hold a request.** The trusted crawler and reverse DNS
  rules wait for the resolver on a new address. The trusted crawler rule
  bounds its lookups per client and in all; the reverse DNS rule does
  not. Wrap the resolver in a `dns.CachedResolver`, keep its timeout
  short (for example `options timeout:1 attempts:1` in
  `/etc/resolv.conf`, or a local caching resolver), and give requests a
  deadline: a done context stops a lookup.
- **A cache counts loosely.** `cachestore.NewCounterStore` has no atomic
  increment, so two servers counting at once can lose a count now and
  then; the SQL counter store is exact.
- **The MySQL upsert uses `VALUES(column)`**, deprecated since MySQL
  8.0.20 but still supported, so MariaDB and MySQL 5.7 keep working.
- **Components** cannot read the query string or the body (a `Visitor`
  holds neither); write a [stage of your own](extending.md#your-own-stage)
  for those.
- **No admin panel, REST API or MCP server.** They are part of the PHP
  project's Laravel integration. The actions and settings they call are
  ported ([Configuration](configuration.md#actions)), so build the pages
  you need on top, or run the PHP panel on the same tables.
- **No fail2ban log.** The PHP project can write permanent bans to a log
  that fail2ban reads; this port does not. Use the
  [edge firewalls](edge-firewalls.md), or write such a log from a
  listener of `events.IPBanned` and `events.BanEscalated`.
- **Shieldon never changes the server's own firewall.** nftables and
  iptables are left alone by design: an application should not run as
  root.

## See also

- [CHANGELOG.md](../../CHANGELOG.md).
- [PORTING.md](../../PORTING.md): every intentional difference from PHP.
