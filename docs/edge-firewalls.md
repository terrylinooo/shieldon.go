# Edge firewalls

[All documentation](README.md)

Shieldon decides who is banned; an edge firewall (Cloudflare, AWS WAF,
Google Cloud Armor, Azure WAF) can drop those clients before they reach
your server. Package `edge` pushes the permanent bans there. No cloud SDK
is needed: the drivers talk to the providers' REST APIs through any
`*http.Client`, and sign their requests themselves (AWS SigV4, Google's
service account JWT, Azure's client credentials).

- [What is pushed](#what-is-pushed)
- [Running the sync](#running-the-sync)
- [Providers](#providers)
- [The real client IP behind an edge](#the-real-client-ip-behind-an-edge)

## What is pushed

- **Permanent bans and manual bans**: every manual ban (with or without
  an expiry), temporary bans escalated to permanent ones, and bans for
  good a stage asked for. A ban a stage asked for with an expiry is not
  pushed.
- **Temporary bans stay in the application.** The firewall challenges
  those visitors, and solving the CAPTCHA lifts the ban, which a client
  dropped at the edge could never do.
- **Manual bans first, then the most recent, up to a cap**
  (`NewDesiredBlocklist`'s `maxEntries`), so automatic bans never take a
  manual ban's place. Keep the cap within the provider's limit.

An entry is never pushed when it shares any address with a
special-purpose range (private, loopback, link-local, CGNAT,
documentation, multicast, reserved), the `neverBlock` list you give
`edge.NewSafety` (your servers, load balancers, office), the IP allow
list (`allowed`), or a crawler the trusted crawlers stage verified (pass
`trustedBotRule.IsVerified` as `NewSafety`'s third argument).

## Running the sync

Each run reads the provider's list, compares it with the bans that should
be there and applies the difference, so lifted and expired bans leave the
list, and a failed run, an outage or a hand edit is put right by the next
run. Shieldon removes whatever it did not put there, so **give Shieldon a
list of its own**, blocked by one WAF rule. Run it from cron, for example
every five minutes, never on the request path:

```go
ctx := context.Background()
var ruleStore rules.RuleRepository // your rule store

safety, err := edge.NewSafety([]string{"198.51.100.10", "2001:db8::10"}, []string{"127.0.0.1"}, nil)
if err != nil {
	log.Fatal(err)
}
desired, err := edge.NewDesiredBlocklist(ruleStore, safety, 5000)
if err != nil {
	log.Fatal(err)
}
providers := edge.FromSettings(edge.NewHTTPSender(nil), map[string]any{
	"cloudflare_api_token":  os.Getenv("SHIELDON_CLOUDFLARE_API_TOKEN"),
	"cloudflare_account_id": os.Getenv("SHIELDON_CLOUDFLARE_ACCOUNT_ID"),
	"cloudflare_list_id":    os.Getenv("SHIELDON_CLOUDFLARE_LIST_ID"),
}, nil, nil)
sync, err := edge.NewSync(desired, providers)
if err != nil {
	log.Fatal(err)
}
dryRun := len(os.Args) > 1 && os.Args[1] == "--dry-run"
for _, result := range sync.Run(ctx, dryRun) {
	fmt.Println(result.Summary())
}
```

- `Run` never fails as a whole: each provider's `edge.SyncResult` says
  what changed and, on failure, why, with the credentials redacted.
  `dryRun` computes the difference and changes nothing.
- Run one sync at a time per list.
- `actions.SyncEdge` runs the same sync, records each result in an edge
  state store (`sqlstore.NewEdgeStateRepository`) and dispatches
  `events.EdgeSynced`. `actions.KeepOffEdge` adds ranges to the stored
  `edge.never_block` setting.

## Providers

`edge.FromSettings` builds the drivers from flat settings, as they come
from the environment; a provider whose settings are all empty is left
out, one set but malformed is left out and reported. The setup steps and
limits below are each provider's; their links are in the PHP project's
[edge firewalls guide](https://terrylinooo.github.io/shieldon/3.x/edge-firewalls.html#providers).

### Cloudflare

One account-level **IP list**, used by one **WAF custom rule** on each
zone.

1. Create a custom list of type IP in the account, for example
   `shieldon_bans`. Use it for nothing else.
2. Add a WAF custom rule to the zone, expression
   `ip.src in $shieldon_bans`, action Block.
3. Create an API token with the single permission **Account Filter Lists
   Edit** for that account.
4. Set `cloudflare_api_token`, `cloudflare_account_id` and
   `cloudflare_list_id`.

An IP list takes IPv4 ranges from /8 to /32 and IPv6 from /12 to /128.
List items across all custom lists: 10,000 on Free, Pro and Business,
500,000 on Enterprise.

### AWS WAF

Two **IP sets**, one `IPV4` and one `IPV6`, each referenced by a Block
rule of the web ACL.

1. Create the IP sets in the web ACL's Region (for CloudFront, scope
   `CLOUDFRONT` in `us-east-1`). Use them for nothing else.
2. Add a rule to the web ACL: "IP set" match on each set, action Block.
3. Create an IAM identity for the sync allowed only `wafv2:GetIPSet` and
   `wafv2:UpdateIPSet` on the two sets' ARNs.
4. Set `aws_access_key_id`, `aws_secret_access_key`, `aws_region`,
   `aws_ipv4_set_name` with `aws_ipv4_set_id`, `aws_ipv6_set_name` with
   `aws_ipv6_set_id`, and `aws_scope` (`REGIONAL`, the default, or
   `CLOUDFRONT`). With temporary credentials, also `aws_session_token`.

10,000 addresses per IP set: keep the cap within 10,000 per version.
China and isolated Regions are refused.

### Google Cloud Armor

Network Security **address groups** (one IPv4, one IPv6), referenced by
one deny rule of a global backend security policy. They need Cloud Armor
Enterprise.

1. Enable the Network Security API.
2. Create the groups with `gcloud network-security address-groups create`
   (`--type IPv4` or `IPv6`, `--purpose CLOUD_ARMOR`, a `--capacity`).
3. Add a deny rule:
   `evaluateAddressGroup('shieldon-v4', origin.ip) || evaluateAddressGroup('shieldon-v6', origin.ip)`.
4. Create a service account and a JSON key, with a custom role holding
   only `networksecurity.addressGroups.get`,
   `networksecurity.addressGroups.update` and
   `networksecurity.operations.get`.
5. Set `google_credentials` (the JSON key, or the path of the file
   holding it), `google_ipv4_group` and/or `google_ipv6_group`, and
   optionally `google_project_id` and `google_location` (`global`).

### Azure WAF

Custom rules with an `IPMatch` condition in a **Front Door** or an
**Application Gateway** WAF policy. The driver owns the rules named
`ShieldonBans1`, `ShieldonBans2`, ... with the priorities from 90 up, and
leaves every other rule of the policy as it reads it.

1. Keep the priorities `azure_first_priority` to
   `azure_first_priority + azure_max_rules - 1` free in the policy.
2. Register an app in Entra ID with a client secret, and give its service
   principal, on the policy only, the policy type's `read` and `write`
   permissions.
3. Set `azure_tenant_id`, `azure_client_id`, `azure_client_secret`,
   `azure_subscription_id`, `azure_resource_group`, `azure_policy_name`
   and `azure_policy_type` (`front_door`, the default, or
   `application_gateway`).

On Front Door the driver matches `SocketAddr`, the address a client
cannot forge; read the client with `httpx.ForEdge(enums.TrustedEdgeAzure, ...)`,
which reads `X-Azure-SocketIP`, so the rule and the firewall agree.
Application Gateway's `IPMatch` takes IPv4 only.

## The real client IP behind an edge

Behind an edge, the connection comes from the edge: every ban would fall
on the edge's address. Build the visitors with `httpx.ForEdge` (see
[The middleware](middleware.md#behind-a-cdn-or-a-load-balancer)): the
edge's header is read only when the connection comes from the edge's
published ranges or the proxies you list, walking `X-Forwarded-For` from
the right.

The ranges ship with the module, with their publication date. To use
fresher ones, fetch them from a scheduled job (Cloudflare's and AWS's are
published; `httpx.EdgeSource` gives the URL, `httpx.ParseEdgeRanges`
reads the answer), write them with `httpx.WriteEdgeRanges` into a
directory every server reads, and load them with `httpx.LoadEdgeRanges`.
An AWS Application Load Balancer has no published ranges: add its
subnets to the proxies.
