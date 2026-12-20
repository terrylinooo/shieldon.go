package checks

import (
	"context"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/dns"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// RDNSRule denies visitors by the reverse DNS (PTR) hostname of their IP.
//
//   - deny lists domains; a hostname equal to or under one is denied.
//   - requireHostname denies addresses without a PTR record.
//   - requireForwardMatch denies hostnames whose A/AAAA records do not
//     point back to the visitor's IP (forward-confirmed reverse DNS).
//
// The two flags together are 2.x strict mode. Every inspection costs a DNS
// lookup, so give the rule a dns.CachedResolver; with nothing configured it
// does no lookup at all.
//
// The cache is keyed by address, so a client that rotates through many
// addresses (an IPv6 /64 with a slow reverse zone it controls) misses it on
// every request and holds a goroutine for the resolver's timeout each
// time. Unlike TrustedBotRule, this rule has no lookup budget: keep it off
// on sites reachable over IPv6 unless something in front of it (a CDN, a
// proxy rule) bounds how many new addresses one network can bring.
type RDNSRule struct {
	resolver            contracts.HostnameResolver
	deny                []string
	requireHostname     bool
	requireForwardMatch bool
}

var _ inspection.DescribedStage = (*RDNSRule)(nil)

// NewRDNSRule returns the rule. It returns an error wrapping
// ErrInvalidArgument when a domain is blank.
func NewRDNSRule(resolver contracts.HostnameResolver, deny []string, requireHostname, requireForwardMatch bool) (*RDNSRule, error) {
	list, err := fragmentsFrom(deny, "rDNS domain")
	if err != nil {
		return nil, err
	}
	return &RDNSRule{resolver: resolver, deny: list, requireHostname: requireHostname, requireForwardMatch: requireForwardMatch}, nil
}

// Describe says what the rule is.
func (*RDNSRule) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:          "rdns",
		Name:        "Reverse DNS",
		Description: "Denies visitors by the reverse DNS hostname of their address: a listed domain or one under it (without regard to letter case), and, when those options are on, no hostname or one that does not resolve back. A DNS lookup for each new address (then cached) with no budget, so a client rotating IPv6 addresses can hold workers in slow lookups: turn it on only behind a CDN or a proxy rate limit.",
		Kind:        enums.StageKindRule,
		Verdicts:    []enums.Action{enums.ActionDeny},
		Cost:        enums.StageCostDNS,
		Settings:    []string{"rules.rdns."},
	}
}

// Inspect looks the visitor's hostname up and denies it when it does not
// pass.
func (r *RDNSRule) Inspect(ctx context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	if len(r.deny) == 0 && !r.requireHostname && !r.requireForwardMatch {
		return nil, nil
	}
	hostname, err := r.resolver.Hostname(ctx, visitor.IP())
	if err != nil {
		return nil, err
	}
	if hostname == "" {
		if r.requireHostname || r.requireForwardMatch {
			return inspection.Deny(enums.ReasonRDNSDenied, "no reverse DNS record", nil, nil), nil
		}
		return nil, nil
	}
	for _, domain := range r.deny {
		if ipnet.HostnameWithin(hostname, domain) {
			return inspection.Deny(enums.ReasonRDNSDenied, hostname, nil, nil), nil
		}
	}
	if r.requireForwardMatch {
		back, err := dns.PointsBack(ctx, r.resolver, hostname, visitor.IP())
		if err != nil {
			return nil, err
		}
		if !back {
			return inspection.Deny(enums.ReasonRDNSDenied, hostname+" does not resolve back", nil, nil), nil
		}
	}
	return nil, nil
}
