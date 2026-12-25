package checks

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/dns"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// TrustedBotConfig sets a TrustedBotRule.
type TrustedBotConfig struct {
	// Bots are the crawlers trusted; nil is DefaultTrustedBots.
	Bots []TrustedBot
	// DenyImpostors denies a client that claims a bot it is not.
	DenyImpostors bool
	// LookupsPerClient and LookupsTotal ration fresh verifications a
	// minute; a nil LookupsTotal is no global limit.
	LookupsPerClient int
	LookupsTotal     *int
	IPv6Prefix       int
	// RememberVerified and RememberImpostors are how long, in seconds, an
	// outcome is remembered.
	RememberVerified  int
	RememberImpostors int
}

// DefaultTrustedBotConfig returns PHP's defaults: the default bots,
// impostors denied, 10 lookups a client and 100 in all a minute, IPv6
// clients by /64, verified clients remembered for an hour and impostors
// for 5 minutes.
func DefaultTrustedBotConfig() TrustedBotConfig {
	total := 100
	return TrustedBotConfig{
		DenyImpostors:     true,
		LookupsPerClient:  10,
		LookupsTotal:      &total,
		IPv6Prefix:        ipnet.DefaultIPv6Prefix,
		RememberVerified:  3600,
		RememberImpostors: 300,
	}
}

// TrustedBotRule lets verified search engine and social network crawlers
// through.
//
// A visitor whose User-Agent claims to be a trusted bot is verified with
// forward-confirmed reverse DNS: the IP's PTR hostname must be under one of
// the bot's domains, and that hostname must resolve back to the IP.
//
//   - Verified: allowed, skipping every later stage (detail: the bot name).
//   - Claimed but not verified: denied as an impostor, unless
//     DenyImpostors is off, in which case the visitor continues down the
//     pipeline.
//   - Not claiming a bot: no DNS lookup, next stage.
//
// DNS lookups block for as long as the resolver waits, and anyone can send
// a Googlebot User-Agent from an address whose reverse zone they control
// and leave unanswered. So lookups are rationed:
//
//   - Each outcome is remembered per address in the CounterStore, verified
//     ones for RememberVerified seconds and impostors for
//     RememberImpostors (shorter, so a transient DNS failure does not lock
//     a real crawler out for long). A remembered address costs no lookup
//     and no budget.
//   - Fresh verifications are limited per client (an IPv4 address or an
//     IPv6 network of IPv6Prefix bits) to LookupsPerClient a minute, and
//     across all clients to LookupsTotal a minute (nil for no global
//     limit).
//   - A claim over budget is not verified and not denied: the visitor
//     continues down the pipeline like any other, so the later filters
//     still apply and a real crawler arriving in a burst is not shut out.
//
// The budgets only hold if the CounterStore is shared by every request
// that can reach this rule.
type TrustedBotRule struct {
	resolver          contracts.HostnameResolver
	counters          contracts.CounterStore
	bots              []TrustedBot
	minute            *filters.Window
	denyImpostors     bool
	lookupsPerClient  int
	lookupsTotal      *int
	ipv6Prefix        int
	rememberVerified  int
	rememberImpostors int
}

var _ inspection.DescribedStage = (*TrustedBotRule)(nil)

// NewTrustedBotRule returns the rule. It returns an error wrapping
// ErrInvalidArgument when a number is out of range.
func NewTrustedBotRule(resolver contracts.HostnameResolver, counters contracts.CounterStore, clock contracts.Clock, cfg TrustedBotConfig) (*TrustedBotRule, error) {
	if err := ipnet.ValidateIPv6Prefix(cfg.IPv6Prefix); err != nil {
		return nil, invalidFrom(err)
	}
	if cfg.LookupsPerClient < 1 || (cfg.LookupsTotal != nil && *cfg.LookupsTotal < 1) {
		return nil, invalid("Trusted bot lookup limits must be at least 1.")
	}
	if cfg.RememberVerified < 1 || cfg.RememberImpostors < 1 {
		return nil, invalid("Trusted bot verifications must be remembered for at least one second.")
	}
	bots := cfg.Bots
	if bots == nil {
		bots = DefaultTrustedBots()
	}
	minute, _ := filters.NewWindow(counters, clock, 60)
	var total *int
	if cfg.LookupsTotal != nil {
		total = new(int)
		*total = *cfg.LookupsTotal
	}
	return &TrustedBotRule{
		resolver:          resolver,
		counters:          counters,
		bots:              append([]TrustedBot(nil), bots...),
		minute:            minute,
		denyImpostors:     cfg.DenyImpostors,
		lookupsPerClient:  cfg.LookupsPerClient,
		lookupsTotal:      total,
		ipv6Prefix:        cfg.IPv6Prefix,
		rememberVerified:  cfg.RememberVerified,
		rememberImpostors: cfg.RememberImpostors,
	}, nil
}

// Describe says what the rule is.
func (*TrustedBotRule) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:          "trusted_bots",
		Name:        "Trusted crawlers",
		Description: "Lets search engine and social network crawlers through once reverse and forward DNS confirm them, and they skip every later stage; a client that only borrows a crawler's user agent is denied. Only clients claiming to be a crawler cost a DNS lookup, rationed per client and in all, and each outcome is remembered in the counter store.",
		Kind:        enums.StageKindRule,
		Verdicts:    []enums.Action{enums.ActionAllow, enums.ActionDeny},
		Cost:        enums.StageCostDNS,
		Settings:    []string{"rules.trusted_bots."},
	}
}

// Inspect verifies a visitor that claims to be a trusted bot.
func (r *TrustedBotRule) Inspect(ctx context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	var claimed []TrustedBot
	for _, bot := range r.bots {
		if bot.IsClaimedBy(visitor.UserAgent()) {
			claimed = append(claimed, bot)
		}
	}
	if len(claimed) == 0 {
		return nil, nil
	}
	ip := visitor.IP()
	for _, bot := range claimed {
		verified, err := r.counters.Get(ctx, verifiedKey(bot, ip))
		if err != nil {
			return nil, err
		}
		if verified > 0 {
			return inspection.Allow(enums.ReasonTrustedBot, bot.Name()), nil
		}
	}
	impostor, err := r.counters.Get(ctx, impostorKey(claimed, ip))
	if err != nil {
		return nil, err
	}
	if impostor > 0 {
		return r.impostor(claimed, "not verified recently"), nil
	}
	within, err := r.withinBudget(ctx, ip)
	if err != nil || !within {
		return nil, err
	}
	hostname, err := r.resolver.Hostname(ctx, ip)
	if err != nil {
		return nil, err
	}
	if hostname != "" {
		for _, bot := range claimed {
			if !bot.Owns(hostname) {
				continue
			}
			back, err := dns.PointsBack(ctx, r.resolver, hostname, ip)
			if err != nil {
				return nil, err
			}
			if back {
				if _, err := r.counters.Increment(ctx, verifiedKey(bot, ip), r.rememberVerified); err != nil {
					return nil, err
				}
				return inspection.Allow(enums.ReasonTrustedBot, bot.Name()), nil
			}
		}
	}
	if _, err := r.counters.Increment(ctx, impostorKey(claimed, ip), r.rememberImpostors); err != nil {
		return nil, err
	}
	if hostname == "" {
		hostname = "none"
	}
	return r.impostor(claimed, "rDNS "+hostname), nil
}

// IsVerified reports whether ip was verified as one of the bots recently
// (within RememberVerified seconds). No DNS lookup: only what Inspect
// remembered, so an edge firewall never blocks a crawler the site let
// through.
func (r *TrustedBotRule) IsVerified(ctx context.Context, ip string) (bool, error) {
	canonical, ok := ipnet.Canonical(ip)
	if !ok {
		return false, nil
	}
	for _, bot := range r.bots {
		verified, err := r.counters.Get(ctx, verifiedKey(bot, canonical))
		if err != nil || verified > 0 {
			return verified > 0, err
		}
	}
	return false, nil
}

// withinBudget counts one fresh verification and says whether it may go
// ahead.
func (r *TrustedBotRule) withinBudget(ctx context.Context, ip string) (bool, error) {
	hits, _, err := r.minute.Hit(ctx, "bot-lookups", ipnet.ClientKey(ip, r.ipv6Prefix))
	if err != nil || hits > r.lookupsPerClient {
		return false, err
	}
	if r.lookupsTotal == nil {
		return true, nil
	}
	hits, _, err = r.minute.Hit(ctx, "bot-lookups", "all")
	return err == nil && hits <= *r.lookupsTotal, err
}

func (r *TrustedBotRule) impostor(claimed []TrustedBot, why string) *inspection.Verdict {
	if !r.denyImpostors {
		return nil
	}
	names := make([]string, len(claimed))
	for i, bot := range claimed {
		names[i] = bot.Name()
	}
	return inspection.Deny(enums.ReasonFakeTrustedBot, fmt.Sprintf("claims %s, %s", strings.Join(names, ", "), why), nil, nil)
}

// verifiedKey hashes the bot's name with its domains: names come from the
// config and may contain any character, and editing a bot's domains starts
// its verifications afresh.
func verifiedKey(bot TrustedBot, ip string) string {
	return "shieldon:bot:ok:" + fingerprint([]TrustedBot{bot}) + ":" + ip
}

// impostorKey is keyed by the claimed bots as well as the address, so an
// address that failed as Googlebot may still verify as Bingbot. A client
// can dodge this cache by changing the bots it claims, but each fresh
// claim still spends its lookup budget.
func impostorKey(claimed []TrustedBot, ip string) string {
	return "shieldon:bot:fake:" + fingerprint(claimed) + ":" + ip
}

func fingerprint(bots []TrustedBot) string {
	parts := make([]string, len(bots))
	for i, bot := range bots {
		parts[i] = bot.name + "\x00" + strings.Join(bot.domains, "\x00")
	}
	// SHA-1 as PHP's sha1(): a cache key, not a secret.
	sum := sha1.Sum([]byte(strings.Join(parts, "\x01"))) // NOSONAR
	return hex.EncodeToString(sum[:])[:16]
}
