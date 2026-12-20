package checks_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

type ruleListFixture struct {
	clock   *clock.Frozen
	rules   *storage.InMemoryRuleRepository
	stage   *checks.RuleListRule
	visitor *inspection.Visitor
}

func newRuleListFixture(t *testing.T) ruleListFixture {
	f := ruleListFixture{clock: clock.NewFrozenAt(1_700_000_000)}
	f.rules = storage.NewInMemoryRuleRepository(f.clock)
	escalation := must[rules.Escalation](t)(rules.NewEscalation(3, 5, 1800))
	f.stage = checks.NewRuleListRule(f.rules, f.clock, &escalation)
	f.visitor = ip(t, "192.0.2.1")
	return f
}

func (f ruleListFixture) save(t *testing.T, rule rules.Rule, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if err := f.rules.Save(context.Background(), rule); err != nil {
		t.Fatal(err)
	}
}

func (f ruleListFixture) find(t *testing.T) *rules.Rule {
	t.Helper()
	rule, err := f.rules.Find(context.Background(), "192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}
	return rule
}

func (f ruleListFixture) after(seconds int) time.Time {
	return f.clock.Now().Add(time.Duration(seconds) * time.Second)
}

// PHP RuleListRuleTest: "passes a visitor without a rule on"
func TestRuleListRulePassesAVisitorWithoutARuleOn(t *testing.T) {
	f := newRuleListFixture(t)
	if inspect(t, f.stage, f.visitor) != nil {
		t.Fatal("decided")
	}
}

// PHP RuleListRuleTest: "allows a visitor with an allow rule"
func TestRuleListRuleAllowsAVisitorWithAnAllowRule(t *testing.T) {
	f := newRuleListFixture(t)
	r, err := rules.Allow("192.0.2.1", f.clock.Now(), time.Time{})
	f.save(t, r, err)
	if v := inspect(t, f.stage, f.visitor); v.Action() != enums.ActionAllow || v.Reason() != enums.ReasonIPAllowed || v.Detail() != "rule list" {
		t.Fatalf("%+v", v)
	}
}

// PHP RuleListRuleTest: "denies a banned visitor, with the time left when the ban expires"
func TestRuleListRuleDeniesABannedVisitorWithTheTimeLeft(t *testing.T) {
	f := newRuleListFixture(t)
	r, err := rules.Deny("192.0.2.1", enums.ReasonManualBan, f.clock.Now(), f.after(600))
	f.save(t, r, err)
	v := inspect(t, f.stage, f.visitor)
	if v.Action() != enums.ActionDeny || v.Reason() != enums.ReasonManualBan || !reflect.DeepEqual(v.Context(), map[string]any{"retry_after": 600, "stored_rule": "deny"}) {
		t.Fatalf("%v", v.Context())
	}
	r, err = rules.Deny("192.0.2.1", enums.ReasonManualBan, f.clock.Now(), time.Time{})
	f.save(t, r, err)
	if got := inspect(t, f.stage, f.visitor).Context(); !reflect.DeepEqual(got, map[string]any{"stored_rule": "deny"}) {
		t.Fatal(got)
	}
}

// PHP RuleListRuleTest: "matches the visitor by canonical address"
func TestRuleListRuleMatchesTheVisitorByCanonicalAddress(t *testing.T) {
	f := newRuleListFixture(t)
	r, err := rules.Deny("2001:db8::1", enums.ReasonManualBan, f.clock.Now(), time.Time{})
	f.save(t, r, err)
	if v := inspect(t, f.stage, ip(t, "2001:DB8:0::1")); v == nil || v.Action() != enums.ActionDeny {
		t.Fatal("not matched")
	}
}

// PHP RuleListRuleTest: "challenges a temporarily banned visitor for the stored reason"
func TestRuleListRuleChallengesATemporarilyBannedVisitorForTheStoredReason(t *testing.T) {
	f := newRuleListFixture(t)
	r, err := rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, f.clock.Now(), f.after(3600))
	f.save(t, r, err)
	f.clock.Advance(100 * time.Second)
	v := inspect(t, f.stage, f.visitor)
	if v.Action() != enums.ActionChallenge || v.Reason() != enums.ReasonMinutelyLimit || !reflect.DeepEqual(v.Context(), map[string]any{"retry_after": 3500, "stored_rule": "temporary_deny"}) {
		t.Fatalf("%v", v.Context())
	}
}

// PHP RuleListRuleTest: "ignores an expired rule"
func TestRuleListRuleIgnoresAnExpiredRule(t *testing.T) {
	f := newRuleListFixture(t)
	r, err := rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, f.clock.Now(), f.after(60))
	f.save(t, r, err)
	f.clock.Advance(60 * time.Second)
	if inspect(t, f.stage, f.visitor) != nil {
		t.Fatal("expired rule applied")
	}
}

// PHP RuleListRuleTest: "escalates a temporary ban to a permanent one after rapid attempts"
func TestRuleListRuleEscalatesATemporaryBanToAPermanentOneAfterRapidAttempts(t *testing.T) {
	f := newRuleListFixture(t)
	r, err := rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, f.clock.Now(), f.after(3600))
	f.save(t, r, err)
	if inspect(t, f.stage, f.visitor).Action() != enums.ActionChallenge {
		t.Fatal("first")
	}
	f.clock.Advance(5 * time.Second)
	if inspect(t, f.stage, f.visitor).Action() != enums.ActionChallenge {
		t.Fatal("second")
	}
	f.clock.Advance(5 * time.Second)
	v := inspect(t, f.stage, f.visitor)
	if v.Action() != enums.ActionDeny || v.Reason() != enums.ReasonMinutelyLimit || v.Detail() != "rule list, escalated after 3 attempts" ||
		!reflect.DeepEqual(v.Context(), map[string]any{"stored_rule": "deny", "escalated_after": 3}) {
		t.Fatalf("%+v %v", v, v.Context())
	}
	stored := f.find(t)
	if stored.Type() != enums.RuleTypeDeny || !stored.ExpiresAt().IsZero() || stored.Attempts() != 0 || !stored.LastAttemptAt().Equal(f.clock.Now()) {
		t.Fatalf("%+v", stored)
	}
	// A day later the ban still holds; the temporary one would have expired.
	f.clock.Advance(24 * time.Hour)
	if inspect(t, f.stage, f.visitor).Action() != enums.ActionDeny {
		t.Fatal("ban lifted")
	}
}

// PHP RuleListRuleTest: "does not escalate a visitor who waits between attempts"
func TestRuleListRuleDoesNotEscalateAVisitorWhoWaitsBetweenAttempts(t *testing.T) {
	f := newRuleListFixture(t)
	r, err := rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, f.clock.Now(), f.after(3600))
	f.save(t, r, err)
	for range 10 {
		f.clock.Advance(6 * time.Second)
		if inspect(t, f.stage, f.visitor).Action() != enums.ActionChallenge {
			t.Fatal("escalated")
		}
	}
	if f.find(t).Attempts() != 0 {
		t.Fatal(f.find(t).Attempts())
	}
}

// PHP RuleListRuleTest: "never escalates without an escalation policy, the default as in 2.x"
func TestRuleListRuleNeverEscalatesWithoutAnEscalationPolicy(t *testing.T) {
	f := newRuleListFixture(t)
	stage := checks.NewRuleListRule(f.rules, f.clock, nil)
	r, err := rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, f.clock.Now(), f.after(3600))
	f.save(t, r, err)
	for range 20 {
		if inspect(t, stage, f.visitor).Action() != enums.ActionChallenge {
			t.Fatal("escalated")
		}
	}
	if !f.find(t).LastAttemptAt().IsZero() {
		t.Fatal("attempt recorded")
	}
}

// racingRules lets a test act between the calls RuleListRule makes, and
// fail one of them.
type racingRules struct {
	rules.RuleRepository
	afterRecord func()
	failFind    error
	failRecord  error
	failEscal   error
}

func (r *racingRules) Find(ctx context.Context, ip string) (*rules.Rule, error) {
	if r.failFind != nil {
		return nil, r.failFind
	}
	return r.RuleRepository.Find(ctx, ip)
}

func (r *racingRules) RecordAttempt(ctx context.Context, ip string, within, resetAfter int) (int, error) {
	if r.failRecord != nil {
		return 0, r.failRecord
	}
	attempts, err := r.RuleRepository.RecordAttempt(ctx, ip, within, resetAfter)
	if r.afterRecord != nil {
		r.afterRecord()
	}
	return attempts, err
}

func (r *racingRules) Escalate(ctx context.Context, ip string) (bool, error) {
	if r.failEscal != nil {
		return false, r.failEscal
	}
	return r.RuleRepository.Escalate(ctx, ip)
}

// PHP RuleListRuleTest: "leaves a rule replaced while the attempt was recorded as it is"
func TestRuleListRuleLeavesARuleReplacedWhileTheAttemptWasRecordedAsItIs(t *testing.T) {
	f := newRuleListFixture(t)
	// An admin allows the address between Find and the escalation.
	racing := &racingRules{RuleRepository: f.rules, afterRecord: func() {
		r, err := rules.Allow("192.0.2.1", clock.At(1_700_000_000), time.Time{})
		f.save(t, r, err)
	}}
	escalation := must[rules.Escalation](t)(rules.NewEscalation(1, 5, 1800))
	stage := checks.NewRuleListRule(racing, f.clock, &escalation)
	r, err := rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, f.clock.Now(), f.after(3600))
	f.save(t, r, err)
	if inspect(t, stage, f.visitor).Action() != enums.ActionChallenge || f.find(t).Type() != enums.RuleTypeAllow {
		t.Fatal("replaced rule changed")
	}
}

// Go: a failing store stops the rule with its error.
func TestRuleListRuleReturnsTheStoreError(t *testing.T) {
	failure := errors.New("store down")
	escalation := rules.DefaultEscalation()
	for name, racing := range map[string]*racingRules{
		"find":     {failFind: failure},
		"record":   {failRecord: failure},
		"escalate": {failEscal: failure},
	} {
		f := newRuleListFixture(t)
		racing.RuleRepository = f.rules
		r, err := rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, f.clock.Now(), f.after(3600))
		f.save(t, r, err)
		one := must[rules.Escalation](t)(rules.NewEscalation(1, escalation.Within(), escalation.ResetAfter()))
		stage := checks.NewRuleListRule(racing, f.clock, &one)
		if v, err := stage.Inspect(context.Background(), f.visitor); v != nil || !errors.Is(err, failure) {
			t.Errorf("%s: %v %v", name, v, err)
		}
	}
}
