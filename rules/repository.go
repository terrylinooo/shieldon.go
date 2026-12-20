package rules

import (
	"context"
	"time"

	"github.com/terrylinooo/shieldon.go/enums"
)

// RuleRepository holds the stored allow and deny decisions, one per IP
// address (2.x rule table). PHP Contracts\RuleRepository; it lives here
// because it names Rule.
//
// IP addresses are passed in canonical form (ipnet.Canonical, as
// Visitor.IP and Rule.IP hold them). A rule whose expiry has passed is
// treated as missing by every method except Prune, which deletes it.
// Implementations read the current time from their Clock. Every method
// returns an error when the store fails or ctx is done.
type RuleRepository interface {
	// Find returns the active rule for an IP address, or nil when there is
	// none.
	Find(ctx context.Context, ip string) (*Rule, error)

	// Save stores a rule, replacing any rule for the same IP address.
	Save(ctx context.Context, rule Rule) error

	// Delete deletes the rule for an IP address, active or expired, and
	// reports whether there was one. Given types, the rule is deleted only
	// when it is of one of them, in the same write.
	Delete(ctx context.Context, ip string, types ...enums.RuleType) (bool, error)

	// RecordAttempt counts one more request from a visitor covered by an
	// active rule and returns the new attempt count, atomically.
	//
	// The count goes up by one when the previous attempt (or, before the
	// first, the rule's creation) was at most within seconds ago, drops to
	// zero when it was more than resetAfter seconds ago, and stays the same
	// in between. Either way the attempt time becomes now. Returns zero and
	// changes nothing when there is no active rule.
	RecordAttempt(ctx context.Context, ip string, within, resetAfter int) (int, error)

	// Escalate turns the active temporary ban of an IP address into a
	// permanent one, Rule.Escalated at the current time, in one conditional
	// write. Returns false and changes nothing when the address has no
	// active temporary ban: a rule saved meanwhile is never overwritten.
	Escalate(ctx context.Context, ip string) (bool, error)

	// Lift deletes the active temporary ban of an IP address, as passing a
	// challenge does, in one conditional write. Returns false and changes
	// nothing when the address has no active temporary ban.
	Lift(ctx context.Context, ip string) (bool, error)

	// List returns active rules, newest first, of ruleType ("" for any).
	// Limit is 1 to 1000 (storage.MaxLimit, checked by storage.CheckPaging,
	// which store implementations call) and offset at least 0.
	List(ctx context.Context, ruleType enums.RuleType, limit, offset int) ([]Rule, error)

	// Count returns the number of active rules of ruleType ("" for any).
	Count(ctx context.Context, ruleType enums.RuleType) (int, error)

	// EdgeBans returns active bans the edge firewalls get, newest first (as
	// List): with manual, the Deny rules with enums.ReasonManualBan,
	// whatever their expiry; without, the other Deny rules that never
	// expire. Pages go by key: after is the last rule of the previous page
	// (nil for the first).
	EdgeBans(ctx context.Context, manual bool, limit int, after *Rule) ([]Rule, error)

	// CountEdgeBans returns the number of rules EdgeBans gives, both kinds.
	CountEdgeBans(ctx context.Context) (int, error)

	// Prune deletes every rule that expired at or before cutoff, usually
	// the current time, and returns how many were deleted. Meant for a
	// scheduled clean-up, not the request path.
	Prune(ctx context.Context, cutoff time.Time) (int, error)
}
