package rules

import (
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// Rule is a stored decision about one IP address: a manual allow or ban,
// or an automatic temporary ban, with an optional expiry.
//
// Times are kept to the second, in UTC, as every store keeps them. The
// zero time.Time stands for PHP's null (no expiry, no attempt yet).
// Attempts counts the requests a banned visitor kept sending in quick
// succession; see RuleRepository.RecordAttempt.
type Rule struct {
	ip            string
	ruleType      enums.RuleType
	reason        enums.Reason
	createdAt     time.Time
	expiresAt     time.Time
	attempts      int
	lastAttemptAt time.Time
}

// NewRule returns a rule. A zero expiresAt never expires; a zero
// lastAttemptAt means no attempt was counted yet. It returns an error
// wrapping ErrInvalidArgument when the IP is not valid, the type or the
// reason is not one of enums.RuleTypes or enums.Reasons (PHP's enum types
// cannot hold such a value), the expiry is not after the creation time or
// attempts is negative.
func NewRule(ip string, ruleType enums.RuleType, reason enums.Reason, createdAt, expiresAt time.Time, attempts int, lastAttemptAt time.Time) (Rule, error) {
	canonical, ok := ipnet.Canonical(ip)
	if !ok {
		return Rule{}, invalid(`"%s" is not a valid IP address.`, ip)
	}
	if _, ok := enums.ParseRuleType(string(ruleType)); !ok {
		return Rule{}, invalid(`"%s" is not a valid rule type.`, ruleType)
	}
	if _, ok := enums.ParseReason(string(reason)); !ok {
		return Rule{}, invalid(`"%s" is not a valid reason.`, reason)
	}
	r := Rule{
		ip:            canonical,
		ruleType:      ruleType,
		reason:        reason,
		createdAt:     clock.Truncate(createdAt),
		expiresAt:     truncateNullable(expiresAt),
		attempts:      attempts,
		lastAttemptAt: truncateNullable(lastAttemptAt),
	}
	if !r.expiresAt.IsZero() && !r.expiresAt.After(r.createdAt) {
		return Rule{}, invalid("A rule must expire after it is created.")
	}
	if attempts < 0 {
		return Rule{}, invalid("Attempts cannot be negative, %d given.", attempts)
	}
	return r, nil
}

// Allow returns an allow of ip from now until expiresAt (zero: for good).
func Allow(ip string, now, expiresAt time.Time) (Rule, error) {
	return NewRule(ip, enums.RuleTypeAllow, enums.ReasonIPAllowed, now, expiresAt, 0, time.Time{})
}

// Deny returns a ban of ip from now until expiresAt (zero: for good).
func Deny(ip string, reason enums.Reason, now, expiresAt time.Time) (Rule, error) {
	return NewRule(ip, enums.RuleTypeDeny, reason, now, expiresAt, 0, time.Time{})
}

// TemporaryDeny returns a temporary ban of ip from now until expiresAt.
func TemporaryDeny(ip string, reason enums.Reason, now, expiresAt time.Time) (Rule, error) {
	return NewRule(ip, enums.RuleTypeTemporaryDeny, reason, now, expiresAt, 0, time.Time{})
}

// IsZero reports whether r is the zero Rule, which NewRule never returns;
// repositories refuse to store it.
func (r Rule) IsZero() bool { return r.ip == "" }

// IP returns the address in canonical form (ipnet.Canonical).
func (r Rule) IP() string { return r.ip }

// Type returns what the rule does.
func (r Rule) Type() enums.RuleType { return r.ruleType }

// Reason returns why.
func (r Rule) Reason() enums.Reason { return r.reason }

// CreatedAt returns when the rule was made.
func (r Rule) CreatedAt() time.Time { return r.createdAt }

// ExpiresAt returns when the rule stops applying, or the zero time when it
// never does.
func (r Rule) ExpiresAt() time.Time { return r.expiresAt }

// Attempts returns the attempts counted.
func (r Rule) Attempts() int { return r.attempts }

// LastAttemptAt returns when the last attempt was counted, or the zero time
// before the first one.
func (r Rule) LastAttemptAt() time.Time { return r.lastAttemptAt }

// IsActiveAt reports whether the rule applies at now: it never expires, or
// expires after now's second.
func (r Rule) IsActiveAt(now time.Time) bool {
	return r.expiresAt.IsZero() || r.expiresAt.Unix() > now.Unix()
}

// SecondsLeft returns the seconds until the rule expires, at least one, and
// false when it never does.
func (r Rule) SecondsLeft(now time.Time) (int64, bool) {
	if r.expiresAt.IsZero() {
		return 0, false
	}
	return max(1, r.expiresAt.Unix()-now.Unix()), true
}

// AfterAttempt returns this rule after one more attempt at now; see
// RuleRepository.RecordAttempt.
func (r Rule) AfterAttempt(now time.Time, within, resetAfter int) Rule {
	since := r.lastAttemptAt
	if since.IsZero() {
		since = r.createdAt
	}
	gap := now.Unix() - since.Unix()
	switch {
	case gap <= int64(within):
		r.attempts++
	case gap > int64(resetAfter):
		r.attempts = 0
	}
	r.lastAttemptAt = clock.Truncate(now)
	return r
}

// Escalated returns this rule turned into a permanent ban for the same
// reason, with its attempt count reset, as 2.x did when a temporary ban
// escalated. The attempt at now that triggered the escalation is its last
// attempt.
func (r Rule) Escalated(now time.Time) Rule {
	now = clock.Truncate(now)
	return Rule{ip: r.ip, ruleType: enums.RuleTypeDeny, reason: r.reason, createdAt: now, lastAttemptAt: now}
}

func truncateNullable(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return clock.Truncate(t)
}
