package rules

import (
	"context"
	"fmt"
	"time"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// InternalRanges returns the ranges whose addresses are never banned: where
// proxies, load balancers and the host itself sit, not visitors from the
// internet (PHP RequestedBans::INTERNAL).
func InternalRanges() []string {
	return []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.168.0.0/16",
		"::/128", "::1/128", "fc00::/7", "fe80::/10",
	}
}

// RequestedBans stores the bans deny verdicts ask for (a deny with an
// inspection.BanRequest), as the honeypot asks for one for a client that
// requested a decoy URL, and the scanner probes for one that keeps probing.
//
// The stage that asks stays free of side effects; the Firewall stores the
// ban, as it stores TemporaryBans', and announces it. The ban is a deny,
// not a temporary ban: a CAPTCHA cannot lift it.
//
// An internal address (InternalRanges) is denied but never banned. A rule
// the address already has wins when it is an allow, a manual ban (whatever
// its length) or a ban that lasts at least as long; a temporary ban or a
// shorter automatic ban is replaced. A verdict giving
// enums.ReasonManualBan is never stored.
//
// A ban that waits for several requests (BanRequest.After) is counted in
// the counter store, by reason and client (an IPv4 address, or the IPv6
// network of ipv6Prefix bits), in windows of BanRequest.Within seconds
// aligned to the epoch. The requests of the window and of the one before
// are added up. Once the sum reaches After, each address of the client is
// asked to be banned once a window (a counter claimed atomically), so
// requests arriving together store one ban. Without a counter store, the
// first request bans.
type RequestedBans struct {
	rules      RuleRepository
	clock      contracts.Clock
	counters   contracts.CounterStore
	ipv6Prefix int
	internal   []ipnet.IPRange
}

// NewRequestedBans returns the ban writer. counters may be nil: then a ban
// that waits for several requests is stored at the first. ipv6Prefix is
// the IPv6 network those requests are counted by, as the filters'
// (ipnet.DefaultIPv6Prefix in PHP's default).
func NewRequestedBans(rules RuleRepository, clock contracts.Clock, counters contracts.CounterStore, ipv6Prefix int) *RequestedBans {
	var internal []ipnet.IPRange
	for _, notation := range InternalRanges() {
		r, _ := ipnet.ParseRange(notation)
		internal = append(internal, r)
	}
	return &RequestedBans{rules: rules, clock: clock, counters: counters, ipv6Prefix: ipv6Prefix, internal: internal}
}

// Ban stores the ban the verdict asks for and returns it, or nil when it
// asks for none, the address is internal, the ban waits for more requests
// or the address keeps the rule it has.
func (b *RequestedBans) Ban(ctx context.Context, visitor *inspection.Visitor, verdict *inspection.Verdict) (*Rule, error) {
	request := verdict.Ban()
	if request == nil || !b.Asks(visitor, verdict) {
		return nil, nil
	}
	due, err := b.due(ctx, visitor, verdict.Reason(), *request)
	if err != nil || !due {
		return nil, err
	}
	now := b.clock.Now()
	var expiresAt time.Time
	if seconds, ok := request.Seconds(); ok {
		expiresAt = time.Unix(now.Unix()+seconds, 0).UTC()
	}
	existing, err := b.rules.Find(ctx, visitor.IP())
	if err != nil {
		return nil, err
	}
	if existing != nil && keeps(*existing, expiresAt) {
		return nil, nil
	}
	// A visitor's address is valid and the expiry, if any, is after now:
	// no error.
	ban, _ := Deny(visitor.IP(), verdict.Reason(), now, expiresAt)
	if err := b.rules.Save(ctx, ban); err != nil {
		return nil, err
	}
	return &ban, nil
}

// Asks reports whether the verdict asks for a ban this would store, the
// address's current rule aside: a deny with a BanRequest, not a stored
// rule's own verdict, not the reason of a manual ban, and not for an
// internal address. The panel's dry run asks it too.
func (b *RequestedBans) Asks(visitor *inspection.Visitor, verdict *inspection.Verdict) bool {
	_, stored := verdict.ContextValue(inspection.ContextStoredRule)
	return verdict.Ban() != nil &&
		verdict.Action() == enums.ActionDeny &&
		verdict.Reason() != "" &&
		verdict.Reason() != enums.ReasonManualBan &&
		!stored &&
		!b.IsInternal(visitor.IP())
}

// IsInternal reports whether ip is in an InternalRanges range.
func (b *RequestedBans) IsInternal(ip string) bool {
	for _, r := range b.internal {
		if r.Contains(ip) {
			return true
		}
	}
	return false
}

// Announce returns the verdict for a visitor just banned: retry_after is
// how long the ban lasts, and is left out for a ban for good.
func (b *RequestedBans) Announce(verdict *inspection.Verdict, ban Rule) *inspection.Verdict {
	seconds, ok := ban.SecondsLeft(b.clock.Now())
	if !ok {
		return verdict
	}
	return verdict.WithContext(map[string]any{inspection.ContextRetryAfter: int(seconds)})
}

// due reports whether this request is the one the ban waits for.
func (b *RequestedBans) due(ctx context.Context, visitor *inspection.Visitor, reason enums.Reason, request inspection.BanRequest) (bool, error) {
	within, waits := request.Within()
	if request.After() < 2 || !waits || b.counters == nil {
		return true, nil
	}
	window := b.clock.Now().Unix() / int64(within)
	client := ipnet.ClientKey(visitor.IP(), b.ipv6Prefix)
	key := func(window int64, who string) string {
		return fmt.Sprintf("shieldon:ban_after:%s:%d:%d:%s", reason, within, window, who)
	}
	// Kept for two windows: the next one adds it up too.
	current, err := b.counters.Increment(ctx, key(window, client), 2*within)
	if err != nil {
		return false, err
	}
	previous, err := b.counters.Get(ctx, key(window-1, client))
	if err != nil || current+previous < request.After() {
		return false, err
	}
	asked, err := b.counters.Increment(ctx, key(window, "asked:"+visitor.IP()), within)
	return asked == 1, err
}

// keeps reports whether existing stays instead of a ban until expiresAt
// (zero: for good).
func keeps(existing Rule, expiresAt time.Time) bool {
	switch existing.Type() {
	case enums.RuleTypeAllow:
		return true
	case enums.RuleTypeDeny:
		// A manual ban stays whatever its length: it keeps its reason, and
		// its place at the edge.
		return existing.Reason() == enums.ReasonManualBan ||
			existing.ExpiresAt().IsZero() ||
			(!expiresAt.IsZero() && !existing.ExpiresAt().Before(expiresAt))
	}
	return false
}
