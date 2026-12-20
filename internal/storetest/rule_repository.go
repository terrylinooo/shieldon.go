package storetest

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/rules"
)

// RuleRepository runs the RuleRepository contract (PHP
// ruleRepositoryContract). Errors for a page out of bounds must wrap
// invalidArgument.
func RuleRepository(t *testing.T, invalidArgument error, newRepo func(t *testing.T) (rules.RuleRepository, *clock.Frozen)) {
	var none *rules.Rule
	noRules := []rules.Rule{}

	// Go only: PHP cannot build a rule without an address, type and reason.
	t.Run("refuses the zero rule", func(t *testing.T) {
		r, _ := newRepo(t)
		ctx := t.Context()
		fails(t, "save", r.Save(ctx, rules.Rule{}), invalidArgument)
		want(t, "count", 0)(r.Count(ctx, ""))
	})

	t.Run("finds nothing for an unknown address", func(t *testing.T) {
		r, _ := newRepo(t)
		ctx := t.Context()
		want(t, "find", none)(r.Find(ctx, "192.0.2.1"))
		want(t, "count", 0)(r.Count(ctx, ""))
		want(t, "list", noRules)(r.List(ctx, "", 50, 0))
	})

	t.Run("stores and finds a rule exactly as saved", func(t *testing.T) {
		r, _ := newRepo(t)
		ctx := t.Context()
		rule := must[rules.Rule](t)(rules.NewRule("2001:db8::1", enums.RuleTypeTemporaryDeny, enums.ReasonMinutelyLimit, at(-10), at(3600), 3, at(-2)))
		ok(t, r.Save(ctx, rule))
		want(t, "find", &rule)(r.Find(ctx, "2001:db8::1"))
		want(t, "find other", none)(r.Find(ctx, "2001:db8::2"))
	})

	t.Run("stores a rule that never expires", func(t *testing.T) {
		r, c := newRepo(t)
		ctx := t.Context()
		rule := must[rules.Rule](t)(rules.Deny("192.0.2.1", enums.ReasonManualBan, at(0), time.Time{}))
		ok(t, r.Save(ctx, rule))
		advance(c, 10*365*86400)
		want(t, "find", &rule)(r.Find(ctx, "192.0.2.1"))
	})

	t.Run("replaces the rule of the same address", func(t *testing.T) {
		r, _ := newRepo(t)
		ctx := t.Context()
		ok(t, r.Save(ctx, must[rules.Rule](t)(rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, at(0), at(60)))))
		allow := must[rules.Rule](t)(rules.Allow("192.0.2.1", at(0), time.Time{}))
		ok(t, r.Save(ctx, allow))
		want(t, "find", &allow)(r.Find(ctx, "192.0.2.1"))
		want(t, "count", 1)(r.Count(ctx, ""))
	})

	t.Run("treats a rule as gone from the second it expires", func(t *testing.T) {
		r, c := newRepo(t)
		ctx := t.Context()
		rule := must[rules.Rule](t)(rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, at(0), at(60)))
		ok(t, r.Save(ctx, rule))
		advance(c, 59)
		want(t, "find", &rule)(r.Find(ctx, "192.0.2.1"))
		want(t, "count", 1)(r.Count(ctx, ""))
		advance(c, 1)
		want(t, "find", none)(r.Find(ctx, "192.0.2.1"))
		want(t, "count", 0)(r.Count(ctx, ""))
		want(t, "list", noRules)(r.List(ctx, "", 50, 0))
		want(t, "attempt", 0)(r.RecordAttempt(ctx, "192.0.2.1", 5, 1800))
	})

	t.Run("deletes a rule, active or expired, and says whether there was one", func(t *testing.T) {
		r, c := newRepo(t)
		ctx := t.Context()
		ok(t, r.Save(ctx, must[rules.Rule](t)(rules.Deny("192.0.2.1", enums.ReasonManualBan, at(0), time.Time{}))))
		ok(t, r.Save(ctx, must[rules.Rule](t)(rules.TemporaryDeny("192.0.2.2", enums.ReasonMinutelyLimit, at(0), at(1)))))
		advance(c, 5)
		want(t, "delete active", true)(r.Delete(ctx, "192.0.2.1"))
		want(t, "delete expired", true)(r.Delete(ctx, "192.0.2.2"))
		want(t, "delete again", false)(r.Delete(ctx, "192.0.2.1"))
		want(t, "find", none)(r.Find(ctx, "192.0.2.1"))
	})

	t.Run("deletes a rule only when it is of one of the given types", func(t *testing.T) {
		r, _ := newRepo(t)
		ctx := t.Context()
		ok(t, r.Save(ctx, must[rules.Rule](t)(rules.Deny("192.0.2.1", enums.ReasonManualBan, at(0), time.Time{}))))
		ok(t, r.Save(ctx, must[rules.Rule](t)(rules.Allow("192.0.2.2", at(0), time.Time{}))))
		want(t, "delete deny as allow", false)(r.Delete(ctx, "192.0.2.1", enums.RuleTypeAllow))
		eq(t, "type", must[*rules.Rule](t)(r.Find(ctx, "192.0.2.1")).Type(), enums.RuleTypeDeny)
		want(t, "delete allow as bans", false)(r.Delete(ctx, "192.0.2.2", enums.RuleTypeDeny, enums.RuleTypeTemporaryDeny))
		eq(t, "type", must[*rules.Rule](t)(r.Find(ctx, "192.0.2.2")).Type(), enums.RuleTypeAllow)
		want(t, "delete deny", true)(r.Delete(ctx, "192.0.2.1", enums.RuleTypeDeny, enums.RuleTypeTemporaryDeny))
		want(t, "delete allow", true)(r.Delete(ctx, "192.0.2.2", enums.RuleTypeAllow))
		want(t, "count", 0)(r.Count(ctx, ""))
	})

	t.Run("counts attempts made in quick succession", func(t *testing.T) {
		r, c := newRepo(t)
		ctx := t.Context()
		ok(t, r.Save(ctx, must[rules.Rule](t)(rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, at(0), at(3600)))))
		// The first attempt is measured from the rule's creation.
		advance(c, 5)
		want(t, "first", 1)(r.RecordAttempt(ctx, "192.0.2.1", 5, 1800))
		advance(c, 5)
		want(t, "second", 2)(r.RecordAttempt(ctx, "192.0.2.1", 5, 1800))
		found := must[*rules.Rule](t)(r.Find(ctx, "192.0.2.1"))
		eq(t, "attempts", found.Attempts(), 2)
		eq(t, "last attempt", found.LastAttemptAt(), at(10))
	})

	t.Run("keeps the count after a pause and resets it after a long one", func(t *testing.T) {
		r, c := newRepo(t)
		ctx := t.Context()
		ok(t, r.Save(ctx, must[rules.Rule](t)(rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, at(0), at(86400)))))
		must[int](t)(r.RecordAttempt(ctx, "192.0.2.1", 5, 1800))
		must[int](t)(r.RecordAttempt(ctx, "192.0.2.1", 5, 1800))
		advance(c, 6)
		want(t, "after a pause", 2)(r.RecordAttempt(ctx, "192.0.2.1", 5, 1800))
		advance(c, 1800)
		want(t, "after the reset window", 2)(r.RecordAttempt(ctx, "192.0.2.1", 5, 1800))
		advance(c, 1801)
		want(t, "after a long pause", 0)(r.RecordAttempt(ctx, "192.0.2.1", 5, 1800))
		eq(t, "last attempt", must[*rules.Rule](t)(r.Find(ctx, "192.0.2.1")).LastAttemptAt(), at(3607))
	})

	t.Run("records no attempt without a rule", func(t *testing.T) {
		r, _ := newRepo(t)
		ctx := t.Context()
		want(t, "attempt", 0)(r.RecordAttempt(ctx, "192.0.2.1", 5, 1800))
		want(t, "find", none)(r.Find(ctx, "192.0.2.1"))
	})

	t.Run("escalates an active temporary ban to a permanent one", func(t *testing.T) {
		r, c := newRepo(t)
		ctx := t.Context()
		ban := must[rules.Rule](t)(rules.NewRule("192.0.2.1", enums.RuleTypeTemporaryDeny, enums.ReasonMinutelyLimit, at(-10), at(3600), 9, at(-1)))
		ok(t, r.Save(ctx, ban))
		escalated := ban.Escalated(at(0))
		want(t, "escalate", true)(r.Escalate(ctx, "192.0.2.1"))
		want(t, "find", &escalated)(r.Find(ctx, "192.0.2.1"))
		want(t, "escalate again", false)(r.Escalate(ctx, "192.0.2.1"))
		advance(c, 10*365*86400)
		eq(t, "type", must[*rules.Rule](t)(r.Find(ctx, "192.0.2.1")).Type(), enums.RuleTypeDeny)
	})

	t.Run("escalates nothing but an active temporary ban", func(t *testing.T) {
		r, c := newRepo(t)
		ctx := t.Context()
		allow := must[rules.Rule](t)(rules.Allow("192.0.2.1", at(-10), time.Time{}))
		deny := must[rules.Rule](t)(rules.Deny("192.0.2.2", enums.ReasonManualBan, at(-10), at(60)))
		expired := must[rules.Rule](t)(rules.TemporaryDeny("192.0.2.3", enums.ReasonMinutelyLimit, at(-10), at(0)))
		ok(t, r.Save(ctx, allow))
		ok(t, r.Save(ctx, deny))
		ok(t, r.Save(ctx, expired))
		for _, ip := range []string{"192.0.2.1", "192.0.2.2", "192.0.2.3", "192.0.2.4"} {
			want(t, "escalate "+ip, false)(r.Escalate(ctx, ip))
		}
		want(t, "allow", &allow)(r.Find(ctx, "192.0.2.1"))
		want(t, "deny", &deny)(r.Find(ctx, "192.0.2.2"))
		want(t, "missing", none)(r.Find(ctx, "192.0.2.4"))
		advance(c, -1)
		want(t, "expired", &expired)(r.Find(ctx, "192.0.2.3"))
	})

	t.Run("lifts an active temporary ban and nothing else", func(t *testing.T) {
		r, c := newRepo(t)
		ctx := t.Context()
		allow := must[rules.Rule](t)(rules.Allow("192.0.2.2", at(-10), time.Time{}))
		deny := must[rules.Rule](t)(rules.Deny("192.0.2.3", enums.ReasonManualBan, at(-10), at(60)))
		expired := must[rules.Rule](t)(rules.TemporaryDeny("192.0.2.4", enums.ReasonMinutelyLimit, at(-10), at(0)))
		ok(t, r.Save(ctx, must[rules.Rule](t)(rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, at(-10), at(3600)))))
		ok(t, r.Save(ctx, allow))
		ok(t, r.Save(ctx, deny))
		ok(t, r.Save(ctx, expired))
		want(t, "lift", true)(r.Lift(ctx, "192.0.2.1"))
		want(t, "find lifted", none)(r.Find(ctx, "192.0.2.1"))
		for _, ip := range []string{"192.0.2.1", "192.0.2.2", "192.0.2.3", "192.0.2.4", "192.0.2.5"} {
			want(t, "lift "+ip, false)(r.Lift(ctx, ip))
		}
		want(t, "allow", &allow)(r.Find(ctx, "192.0.2.2"))
		want(t, "deny", &deny)(r.Find(ctx, "192.0.2.3"))
		advance(c, -1)
		want(t, "expired", &expired)(r.Find(ctx, "192.0.2.4"))
	})

	t.Run("lists active rules newest first, then by address", func(t *testing.T) {
		r, _ := newRepo(t)
		ctx := t.Context()
		b := must[rules.Rule](t)(rules.Deny("192.0.2.2", enums.ReasonManualBan, at(-10), time.Time{}))
		a := must[rules.Rule](t)(rules.Deny("192.0.2.1", enums.ReasonManualBan, at(-10), time.Time{}))
		newest := must[rules.Rule](t)(rules.Allow("2001:db8::1", at(-5), time.Time{}))
		temporary := must[rules.Rule](t)(rules.TemporaryDeny("192.0.2.3", enums.ReasonHourlyLimit, at(-20), at(60)))
		for _, rule := range []rules.Rule{b, a, newest, temporary, must[rules.Rule](t)(rules.TemporaryDeny("192.0.2.4", enums.ReasonHourlyLimit, at(-20), at(-1)))} {
			ok(t, r.Save(ctx, rule))
		}
		want(t, "list", []rules.Rule{newest, a, b, temporary})(r.List(ctx, "", 50, 0))
		want(t, "page", []rules.Rule{a, b})(r.List(ctx, "", 2, 1))
		want(t, "deny", []rules.Rule{a, b})(r.List(ctx, enums.RuleTypeDeny, 50, 0))
		want(t, "temporary", []rules.Rule{temporary})(r.List(ctx, enums.RuleTypeTemporaryDeny, 50, 0))
		want(t, "count", 4)(r.Count(ctx, ""))
		want(t, "count allow", 1)(r.Count(ctx, enums.RuleTypeAllow))
	})

	t.Run("gives the bans the edge gets, manual or for good, newest first, paged by key", func(t *testing.T) {
		r, _ := newRepo(t)
		ctx := t.Context()
		manual := must[rules.Rule](t)(rules.Deny("192.0.2.1", enums.ReasonManualBan, at(-10), at(60)))
		manualB := must[rules.Rule](t)(rules.Deny("192.0.2.2", enums.ReasonManualBan, at(-10), time.Time{}))
		older := must[rules.Rule](t)(rules.Deny("192.0.2.3", enums.ReasonManualBan, at(-30), time.Time{}))
		forGood := must[rules.Rule](t)(rules.Deny("198.51.100.1", enums.ReasonHoneypot, at(-5), time.Time{}))
		for _, rule := range []rules.Rule{
			manual, manualB, older, forGood,
			must[rules.Rule](t)(rules.Deny("198.51.100.2", enums.ReasonHoneypot, at(-1), at(86400))),
			must[rules.Rule](t)(rules.Deny("198.51.100.3", enums.ReasonManualBan, at(-50), at(-1))),
			must[rules.Rule](t)(rules.TemporaryDeny("198.51.100.4", enums.ReasonHourlyLimit, at(-1), at(60))),
			must[rules.Rule](t)(rules.Allow("198.51.100.5", at(-1), time.Time{})),
		} {
			ok(t, r.Save(ctx, rule))
		}
		want(t, "manual", []rules.Rule{manual, manualB, older})(r.EdgeBans(ctx, true, 10, nil))
		want(t, "after manual", []rules.Rule{manualB})(r.EdgeBans(ctx, true, 1, &manual))
		want(t, "after manualB", []rules.Rule{older})(r.EdgeBans(ctx, true, 10, &manualB))
		want(t, "after older", noRules)(r.EdgeBans(ctx, true, 10, &older))
		want(t, "for good", []rules.Rule{forGood})(r.EdgeBans(ctx, false, 10, nil))
		want(t, "count", 4)(r.CountEdgeBans(ctx))

		// A newer ban saved, or the page's last deleted, between pages changes nothing after it.
		ok(t, r.Save(ctx, must[rules.Rule](t)(rules.Deny("192.0.2.9", enums.ReasonManualBan, at(0), time.Time{}))))
		must[bool](t)(r.Delete(ctx, "192.0.2.1"))
		want(t, "after manual, changed", []rules.Rule{manualB, older})(r.EdgeBans(ctx, true, 10, &manual))
	})

	// PHP compares with DesiredBlocklist::pushes() (stage 7); its rule is
	// spelled out here: a Deny that never expires or is a manual ban.
	t.Run("gives as edge bans exactly the rules DesiredBlocklist::pushes() says go to the edge", func(t *testing.T) {
		r, _ := newRepo(t)
		ctx := t.Context()
		for i, reason := range enums.Reasons() {
			for j, expiresIn := range []*int64{nil, ptr(int64(60)), ptr(int64(-1))} {
				expiry := time.Time{}
				temporaryExpiry := at(60)
				if expiresIn != nil {
					expiry, temporaryExpiry = at(*expiresIn), at(*expiresIn)
				}
				ok(t, r.Save(ctx, must[rules.Rule](t)(rules.Deny(fmt.Sprintf("192.0.%d.%d", j, i), reason, at(int64(-10-i)), expiry))))
				ok(t, r.Save(ctx, must[rules.Rule](t)(rules.TemporaryDeny(fmt.Sprintf("198.51.%d.%d", j, i), reason, at(int64(-10-i)), temporaryExpiry))))
			}
			expiry := at(600)
			if i%2 == 0 {
				expiry = time.Time{}
			}
			ok(t, r.Save(ctx, must[rules.Rule](t)(rules.Deny(fmt.Sprintf("203.0.113.%d", i), reason, at(int64(-i)), expiry))))
		}
		ok(t, r.Save(ctx, must[rules.Rule](t)(rules.Allow("2001:db8::1", at(-1), time.Time{}))))

		var pushed, edgeIPs []string
		for _, rule := range must[[]rules.Rule](t)(r.List(ctx, "", 1000, 0)) {
			if rule.Type() == enums.RuleTypeDeny && (rule.ExpiresAt().IsZero() || rule.Reason() == enums.ReasonManualBan) {
				pushed = append(pushed, rule.IP())
			}
		}
		for _, manual := range []bool{true, false} {
			for _, rule := range must[[]rules.Rule](t)(r.EdgeBans(ctx, manual, 1000, nil)) {
				edgeIPs = append(edgeIPs, rule.IP())
			}
		}
		slices.Sort(pushed)
		slices.Sort(edgeIPs)
		eq(t, "edge bans", slices.Compact(edgeIPs), slices.Compact(pushed))
		want(t, "count", len(pushed))(r.CountEdgeBans(ctx))
	})

	t.Run("rejects a page out of bounds", func(t *testing.T) {
		r, _ := newRepo(t)
		for _, page := range [][2]int{{0, 0}, {1001, 0}, {10, -1}} {
			_, err := r.List(t.Context(), "", page[0], page[1])
			fails(t, fmt.Sprintf("list %v", page), err, invalidArgument)
		}
		_, err := r.EdgeBans(t.Context(), true, 0, nil)
		fails(t, "edge bans", err, invalidArgument)
	})

	t.Run("prunes rules expired at or before a time", func(t *testing.T) {
		r, _ := newRepo(t)
		ctx := t.Context()
		active := must[rules.Rule](t)(rules.TemporaryDeny("192.0.2.3", enums.ReasonMinutelyLimit, at(-100), at(1)))
		permanent := must[rules.Rule](t)(rules.Deny("192.0.2.4", enums.ReasonManualBan, at(-100), time.Time{}))
		ok(t, r.Save(ctx, must[rules.Rule](t)(rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, at(-100), at(-1)))))
		ok(t, r.Save(ctx, must[rules.Rule](t)(rules.TemporaryDeny("192.0.2.2", enums.ReasonMinutelyLimit, at(-100), at(0)))))
		ok(t, r.Save(ctx, active))
		ok(t, r.Save(ctx, permanent))
		want(t, "prune", 2)(r.Prune(ctx, at(0)))
		want(t, "prune again", 0)(r.Prune(ctx, at(0)))
		want(t, "list", []rules.Rule{active, permanent})(r.List(ctx, "", 50, 0))
	})
}

func ptr[V any](v V) *V { return &v }
