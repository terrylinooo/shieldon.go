package rules

import (
	"context"
	"time"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
)

// DefaultTemporaryBanSeconds is how long TemporaryBans bans by default.
const DefaultTemporaryBanSeconds = 3600

// TemporaryBans bans challenged visitors for a while, as 2.x did when a
// filter tripped.
//
// Without it a challenge lasts only as long as the filter window that
// tripped. With it the visitor stays challenged until the ban expires or
// they pass the challenge, and RuleListRule can escalate the ban when they
// keep hammering.
//
// A visitor that already has an active rule keeps it. The lookup and the
// save are two statements, not one atomic insert: two challenged requests
// from the same visitor at the same moment may both save a ban, the later
// one restarting it.
type TemporaryBans struct {
	rules   RuleRepository
	clock   contracts.Clock
	seconds int
}

// NewTemporaryBans returns bans of seconds (DefaultTemporaryBanSeconds in
// PHP's default). It returns an error wrapping ErrInvalidArgument when
// seconds is below one.
func NewTemporaryBans(rules RuleRepository, clock contracts.Clock, seconds int) (*TemporaryBans, error) {
	if seconds < 1 {
		return nil, invalid("A temporary ban must last at least one second, %d given.", seconds)
	}
	return &TemporaryBans{rules: rules, clock: clock, seconds: seconds}, nil
}

// Ban bans the visitor when the verdict challenges them, and returns the
// new ban, or nil when none was stored. A challenge from a stored rule
// (inspection.ContextStoredRule) costs nothing; any other costs one lookup,
// and one write for a visitor not banned yet.
func (b *TemporaryBans) Ban(ctx context.Context, visitor *inspection.Visitor, verdict *inspection.Verdict) (*Rule, error) {
	if verdict.Action() != enums.ActionChallenge || verdict.Reason() == "" {
		return nil, nil
	}
	if _, stored := verdict.ContextValue(inspection.ContextStoredRule); stored {
		return nil, nil
	}
	existing, err := b.rules.Find(ctx, visitor.IP())
	if err != nil || existing != nil {
		return nil, err
	}
	now := b.clock.Now()
	// Unix seconds, not now.Add: a time.Duration overflows past about 292
	// years, which PHP's modify('+N seconds') does not.
	expiresAt := time.Unix(now.Unix()+int64(b.seconds), int64(now.Nanosecond())).In(now.Location())
	ban, err := TemporaryDeny(visitor.IP(), verdict.Reason(), now, expiresAt)
	if err != nil {
		return nil, err
	}
	if err := b.rules.Save(ctx, ban); err != nil {
		return nil, err
	}
	return &ban, nil
}

// Announce returns the verdict for a visitor just banned. The ban outlasts
// the filter window that tripped, so retry_after becomes the ban's length
// (or stays the window's, when that is longer).
func (b *TemporaryBans) Announce(verdict *inspection.Verdict, ban Rule) *inspection.Verdict {
	window, _ := verdict.ContextValue(inspection.ContextRetryAfter)
	windowSeconds, _ := window.(int)
	left, ok := ban.SecondsLeft(b.clock.Now())
	if !ok {
		left = int64(b.seconds)
	}
	return verdict.WithContext(map[string]any{inspection.ContextRetryAfter: max(windowSeconds, int(left))})
}
