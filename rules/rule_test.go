package rules_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/rules"
)

func at(ts int64) time.Time { return clock.At(ts) }

func mustRule(t *testing.T) func(rules.Rule, error) rules.Rule {
	return func(r rules.Rule, err error) rules.Rule {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
}

// PHP RuleTest: "keeps the address in canonical form and times to the second"
func TestRuleKeepsTheAddressInCanonicalFormAndTimesToTheSecond(t *testing.T) {
	must := mustRule(t)
	taipei := time.FixedZone("+08:00", 8*3600)
	rule := must(rules.NewRule("2001:DB8:0:0::1", enums.RuleTypeDeny, enums.ReasonManualBan, time.Date(2026, 1, 1, 10, 0, 0, 750_000_000, taipei), time.Time{}, 0, time.Time{}))
	if rule.IP() != "2001:db8::1" || !rule.CreatedAt().Equal(time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC)) || rule.CreatedAt().Location() != time.UTC {
		t.Fatalf("%v %v", rule.IP(), rule.CreatedAt())
	}
	if got := must(rules.Allow("::ffff:192.0.2.1", at(0), time.Time{})).IP(); got != "192.0.2.1" {
		t.Fatal(got)
	}
	if rule.Type() != enums.RuleTypeDeny || rule.Reason() != enums.ReasonManualBan || !rule.ExpiresAt().IsZero() || rule.Attempts() != 0 || !rule.LastAttemptAt().IsZero() {
		t.Fatalf("%+v", rule)
	}
}

// PHP RuleTest: "rejects an invalid rule"
func TestRuleRejectsAnInvalidRule(t *testing.T) {
	for _, c := range []struct {
		err     error
		message string
	}{
		{second(rules.Allow("example.com", at(0), time.Time{})), `"example.com" is not a valid IP address.`},
		{second(rules.TemporaryDeny("192.0.2.1", enums.ReasonManualBan, at(10), at(10))), "A rule must expire after it is created."},
		{second(rules.NewRule("192.0.2.1", enums.RuleTypeDeny, enums.ReasonManualBan, at(0), time.Time{}, -1, time.Time{})), "Attempts cannot be negative, -1 given."},
		// Go only: PHP's enum types cannot hold these values.
		{second(rules.NewRule("192.0.2.1", "bogus", enums.ReasonManualBan, at(0), time.Time{}, 0, time.Time{})), `"bogus" is not a valid rule type.`},
		{second(rules.Deny("192.0.2.1", "", at(0), time.Time{})), `"" is not a valid reason.`},
	} {
		if !errors.Is(c.err, rules.ErrInvalidArgument) || c.err.Error() != c.message {
			t.Errorf("%v", c.err)
		}
	}
}

func second(_ rules.Rule, err error) error { return err }

func TestRuleIsZeroOnlyWhenNotBuilt(t *testing.T) {
	if !(rules.Rule{}).IsZero() || mustRule(t)(rules.Allow("192.0.2.1", at(0), time.Time{})).IsZero() {
		t.Fatal("IsZero is wrong")
	}
}

// PHP RuleTest: "is active until the second it expires"
func TestRuleIsActiveUntilTheSecondItExpires(t *testing.T) {
	must := mustRule(t)
	rule := must(rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, at(0), at(60)))
	if !rule.IsActiveAt(at(59)) || rule.IsActiveAt(at(60)) {
		t.Fatal("active")
	}
	if left, ok := rule.SecondsLeft(at(15)); !ok || left != 45 {
		t.Fatal(left)
	}
	if left, ok := rule.SecondsLeft(at(90)); !ok || left != 1 {
		t.Fatal(left)
	}
	if _, ok := must(rules.Deny("192.0.2.1", enums.ReasonManualBan, at(0), time.Time{})).SecondsLeft(at(5)); ok {
		t.Fatal("a ban for good has seconds left")
	}
}

// PHP RuleTest: "escalates to a permanent ban for the same reason"
func TestRuleEscalatesToAPermanentBanForTheSameReason(t *testing.T) {
	must := mustRule(t)
	rule := must(rules.NewRule("192.0.2.1", enums.RuleTypeTemporaryDeny, enums.ReasonDailyLimit, at(0), at(60), 9, at(20)))
	want := must(rules.NewRule("192.0.2.1", enums.RuleTypeDeny, enums.ReasonDailyLimit, at(21), time.Time{}, 0, at(21)))
	if got := rule.Escalated(at(21)); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
}

// Go: RuleRepository.RecordAttempt's arithmetic, which the repository
// contract tests of stage 4 check through every store.
func TestRuleCountsAttemptsInQuickSuccession(t *testing.T) {
	must := mustRule(t)
	rule := must(rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, at(0), at(3600)))
	rule = rule.AfterAttempt(at(5), 5, 1800)
	if rule.Attempts() != 1 || !rule.LastAttemptAt().Equal(at(5)) {
		t.Fatal("first quick attempt counts from the creation")
	}
	rule = rule.AfterAttempt(at(100), 5, 1800)
	if rule.Attempts() != 1 {
		t.Fatal("a pause in between keeps the count")
	}
	rule = rule.AfterAttempt(at(1901), 5, 1800)
	if rule.Attempts() != 0 || !rule.LastAttemptAt().Equal(at(1901)) {
		t.Fatal("a long pause starts over")
	}
}

// PHP RuleTest: "validates escalation settings"
func TestRuleValidatesEscalationSettings(t *testing.T) {
	for _, c := range [][3]int{{0, 5, 1800}, {10, 0, 1800}, {10, 5, 0}, {10, 60, 30}} {
		if _, err := rules.NewEscalation(c[0], c[1], c[2]); !errors.Is(err, rules.ErrInvalidArgument) {
			t.Errorf("%v: %v", c, err)
		}
	}
	_, err := rules.NewEscalation(0, 5, 1800)
	if err.Error() != "Escalation attempts must be at least 1, 0 given." {
		t.Fatal(err)
	}
	_, err = rules.NewEscalation(10, 60, 30)
	if err.Error() != "Escalation resetAfter must not be shorter than within." {
		t.Fatal(err)
	}
	escalation, err := rules.NewEscalation(3, 2, 2)
	if err != nil || escalation.Attempts() != 3 || escalation.Within() != 2 || escalation.ResetAfter() != 2 {
		t.Fatalf("%+v %v", escalation, err)
	}
	if d := rules.DefaultEscalation(); d.Attempts() != 10 || d.Within() != 5 || d.ResetAfter() != 1800 {
		t.Fatalf("%+v", d)
	}
}
