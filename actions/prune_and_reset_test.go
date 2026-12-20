package actions_test

import (
	"context"
	"errors"
	"math"
	"net/url"
	"reflect"
	"testing"
	"time"

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/internal/fakes/fakecaptcha"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

type pruneFixture struct {
	clock  *clock.Frozen
	rules  *storage.InMemoryRuleRepository
	logs   *storage.InMemoryLogRepository
	events *fakes.RecordingDispatcher
	prune  *actions.PruneExpired
}

func newPruneFixture(t *testing.T) *pruneFixture {
	f := &pruneFixture{clock: clock.NewFrozenAt(1_728_000_000), logs: storage.NewInMemoryLogRepository(), events: &fakes.RecordingDispatcher{}}
	f.rules = storage.NewInMemoryRuleRepository(f.clock)
	f.prune = actions.NewPruneExpired(f.rules, f.logs, f.clock, f.events)
	now := f.clock.Now()
	r, err := rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, now.Add(-2*time.Hour), now.Add(-time.Hour))
	save(t, f.rules, r, err)
	r, err = rules.TemporaryDeny("192.0.2.2", enums.ReasonMinutelyLimit, now, now.Add(time.Hour))
	save(t, f.rules, r, err)
	r, err = rules.Deny("192.0.2.3", enums.ReasonManualBan, now.AddDate(-1, 0, 0), time.Time{})
	save(t, f.rules, r, err)
	for _, daysAgo := range []int{40, 31, 29, 0} {
		entry := must(logs.NewEntry("192.0.2.9", enums.ActionDeny, enums.ReasonIPDenied, now.AddDate(0, 0, -daysAgo)))
		if err := f.logs.Append(t.Context(), entry); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func logCount(t *testing.T, repo logs.Repository) int {
	return must(repo.Count(t.Context(), must(logs.NewQuery())))
}

func days(n int) *int { return &n }

// PHP PruneExpiredTest: "deletes expired rules and logs older than the retention"
func TestDeletesExpiredRulesAndLogsOlderThanTheRetention(t *testing.T) {
	f := newPruneFixture(t)
	pruned := must(f.prune.Prune(t.Context(), days(30)))
	if *pruned != (events.ExpiredPruned{Rules: 1, Logs: 2}) {
		t.Errorf("pruned = %+v", pruned)
	}
	if n := must(f.rules.Count(t.Context(), "")); n != 2 || logCount(t, f.logs) != 2 {
		t.Errorf("rules %d, logs %d", n, logCount(t, f.logs))
	}
	if !reflect.DeepEqual(f.events.Events, []any{pruned}) {
		t.Errorf("events = %v", f.events.Events)
	}
}

// PHP PruneExpiredTest: "keeps every log entry without a retention"
func TestKeepsEveryLogEntryWithoutARetention(t *testing.T) {
	f := newPruneFixture(t)
	if pruned := must(f.prune.Prune(t.Context(), nil)); *pruned != (events.ExpiredPruned{Rules: 1}) || logCount(t, f.logs) != 4 {
		t.Errorf("pruned = %+v, logs %d", pruned, logCount(t, f.logs))
	}
}

// PHP PruneExpiredTest: "refuses a retention below one day or beyond a hundred years"
func TestRefusesARetentionBelowOneDayOrBeyondAHundredYears(t *testing.T) {
	f := newPruneFixture(t)
	for _, n := range []int{0, actions.MaxLogDays + 1, math.MaxInt} {
		if _, err := f.prune.Prune(t.Context(), days(n)); !errors.Is(err, actions.ErrInvalidArgument) {
			t.Errorf("%d: %v", n, err)
		}
	}
}

// failingRules is a rule store whose Prune, Find or Lift fail.
type failingRules struct {
	rules.RuleRepository
	failFind bool
}

func (failingRules) Prune(context.Context, time.Time) (int, error) {
	return 0, errors.New("rules down")
}
func (f failingRules) Find(ctx context.Context, ip string) (*rules.Rule, error) {
	if f.failFind {
		return nil, errors.New("find failed")
	}
	return nil, nil
}
func (failingRules) Lift(context.Context, string) (bool, error) {
	return false, errors.New("lift failed")
}

type failingLogs struct{ logs.Repository }

func (failingLogs) Prune(context.Context, time.Time) (int, error) { return 0, errors.New("logs down") }

func TestPruneReturnsTheStoresErrors(t *testing.T) {
	f := newPruneFixture(t)
	if _, err := actions.NewPruneExpired(failingRules{}, f.logs, f.clock, nil).Prune(t.Context(), nil); err == nil || err.Error() != "rules down" {
		t.Errorf("rules: %v", err)
	}
	if _, err := actions.NewPruneExpired(f.rules, failingLogs{}, f.clock, nil).Prune(t.Context(), days(1)); err == nil || err.Error() != "logs down" {
		t.Errorf("logs: %v", err)
	}
}

// PHP ResetCountersTest: "starts the counts of an address over, sessions included, and leaves other addresses alone"
func TestStartsTheCountsOfAnAddressOverSessionsIncludedAndLeavesOtherAddressesAlone(t *testing.T) {
	c := clock.NewFrozenAt(1_728_000_000)
	counters := storage.NewInMemoryCounterStore(c)
	sessionConfig := filters.DefaultMultiSessionConfig()
	sessionConfig.Limit = 1
	frequencyConfig := filters.DefaultFrequencyConfig()
	perMinute := 2
	frequencyConfig.PerMinute = &perMinute
	pipe := inspection.NewInspectionPipeline(
		must(filters.NewMultiSessionFilter(counters, sessionConfig)),
		must(filters.NewFrequencyFilter(counters, c, frequencyConfig)),
	)
	firewall := shieldon.NewFirewall(pipe, shieldon.WithClock(c))
	recorded := &fakes.RecordingDispatcher{}
	visit := func(ip, session string) enums.Action { return action(t, firewall, visitor(t, ip, session)) }

	for range 3 {
		visit("192.0.2.1", "s1")
		visit("192.0.2.2", "s1")
	}
	if got := visit("192.0.2.1", "s2"); got != enums.ActionChallenge {
		t.Fatalf("before: %s", got)
	}
	if err := actions.NewResetCounters(pipe, recorded).Reset(t.Context(), "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if got := visit("192.0.2.1", "s2"); got != enums.ActionAllow {
		t.Errorf("after: %s", got)
	}
	if got := visit("192.0.2.2", "s1"); got != enums.ActionChallenge {
		t.Errorf("other: %s", got)
	}
	if !reflect.DeepEqual(recorded.Events, []any{&events.CountersReset{IP: "192.0.2.1"}}) {
		t.Errorf("events = %v", recorded.Events)
	}
}

// PHP ResetCountersTest: "refuses an invalid address"
func TestResetCountersRefusesAnInvalidAddress(t *testing.T) {
	err := actions.NewResetCounters(inspection.NewInspectionPipeline(), nil).Reset(t.Context(), "example.com")
	if !errors.Is(err, actions.ErrInvalidArgument) || !errors.Is(err, inspection.ErrInvalidArgument) {
		t.Errorf("err = %v", err)
	}
}

// resettable is a stage whose reset fails.
type resettable struct{}

func (resettable) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}
func (resettable) Reset(context.Context, *inspection.Visitor) error {
	return errors.New("reset failed")
}

func TestResetCountersReturnsTheStagesError(t *testing.T) {
	err := actions.NewResetCounters(inspection.NewInspectionPipeline(resettable{}), nil).Reset(t.Context(), "192.0.2.1")
	if err == nil || err.Error() != "reset failed" {
		t.Errorf("err = %v", err)
	}
}

type challengeFixture struct {
	clock    *clock.Frozen
	rules    *storage.InMemoryRuleRepository
	pipeline *inspection.InspectionPipeline
	firewall *shieldon.Firewall
	events   *fakes.RecordingDispatcher
	resolve  *actions.ResolveChallenge
	captcha  *fakecaptcha.Captcha
	visitor  *inspection.Visitor
}

func newChallengeFixture(t *testing.T) *challengeFixture {
	f := &challengeFixture{clock: clock.NewFrozenAt(1_728_000_000), events: &fakes.RecordingDispatcher{}, captcha: &fakecaptcha.Captcha{}}
	f.rules = storage.NewInMemoryRuleRepository(f.clock)
	config := filters.DefaultFrequencyConfig()
	perMinute := 2
	config.PerMinute = &perMinute
	f.pipeline = inspection.NewInspectionPipeline(
		checks.NewRuleListRule(f.rules, f.clock, nil),
		must(filters.NewFrequencyFilter(storage.NewInMemoryCounterStore(f.clock), f.clock, config)),
	)
	f.firewall = shieldon.NewFirewall(f.pipeline, shieldon.WithClock(f.clock), shieldon.WithTemporaryBans(must(rules.NewTemporaryBans(f.rules, f.clock, 3600))))
	f.resolve = actions.NewResolveChallenge(f.rules, f.pipeline, f.events, nil)
	f.visitor = visitor(t, "192.0.2.1", "")
	return f
}

func (f *challengeFixture) answer(t *testing.T, answer string) enums.ChallengeOutcome {
	return must(f.resolve.Resolve(t.Context(), f.visitor, f.captcha, url.Values{"answer": {answer}}))
}

// PHP ResolveChallengeTest: "lifts the temporary ban of a visitor who passes, and lets the next request through"
func TestLiftsTheTemporaryBanOfAVisitorWhoPassesAndLetsTheNextRequestThrough(t *testing.T) {
	f := newChallengeFixture(t)
	var verdicts []enums.Action
	for range 4 {
		verdicts = append(verdicts, action(t, f.firewall, f.visitor))
	}
	want := []enums.Action{enums.ActionAllow, enums.ActionAllow, enums.ActionChallenge, enums.ActionChallenge}
	if !reflect.DeepEqual(verdicts, want) || find(t, f.rules, "192.0.2.1").Type() != enums.RuleTypeTemporaryDeny {
		t.Fatalf("verdicts = %v", verdicts)
	}
	if got := f.answer(t, "human"); got != enums.ChallengeOutcomePassed {
		t.Fatalf("outcome = %s", got)
	}
	if find(t, f.rules, "192.0.2.1") != nil {
		t.Error("the ban stayed")
	}
	// Still inside the minute that tripped: the counts started over.
	verdicts = nil
	for range 3 {
		verdicts = append(verdicts, action(t, f.firewall, f.visitor))
	}
	if !reflect.DeepEqual(verdicts, []enums.Action{enums.ActionAllow, enums.ActionAllow, enums.ActionChallenge}) {
		t.Errorf("after: %v", verdicts)
	}
	if !reflect.DeepEqual(f.events.Events, []any{&events.CaptchaPassed{Visitor: f.visitor, BanLifted: true}}) {
		t.Errorf("events = %v", f.events.Events)
	}
}

// PHP ResolveChallengeTest: "keeps the ban when the answer is wrong"
func TestKeepsTheBanWhenTheAnswerIsWrong(t *testing.T) {
	f := newChallengeFixture(t)
	now := f.clock.Now()
	r, err := rules.TemporaryDeny("192.0.2.1", enums.ReasonMinutelyLimit, now, now.Add(time.Hour))
	ban := save(t, f.rules, r, err)
	if got := f.answer(t, "bot"); got != enums.ChallengeOutcomeFailed {
		t.Errorf("outcome = %s", got)
	}
	if got := find(t, f.rules, "192.0.2.1"); !reflect.DeepEqual(*got, ban) {
		t.Errorf("stored = %+v", got)
	}
	if got := action(t, f.firewall, f.visitor); got != enums.ActionChallenge || len(f.events.Events) != 0 {
		t.Errorf("action %s, events %v", got, f.events.Events)
	}
}

// PHP ResolveChallengeTest: "never lifts a permanent ban, and does not ask the CAPTCHA"
func TestNeverLiftsAPermanentBanAndDoesNotAskTheCAPTCHA(t *testing.T) {
	f := newChallengeFixture(t)
	r, err := rules.Deny("192.0.2.1", enums.ReasonManualBan, f.clock.Now(), time.Time{})
	ban := save(t, f.rules, r, err)
	if got := f.answer(t, "human"); got != enums.ChallengeOutcomeDenied || f.captcha.Verified() != 0 {
		t.Errorf("outcome %s, verified %d", got, f.captcha.Verified())
	}
	if got := find(t, f.rules, "192.0.2.1"); !reflect.DeepEqual(*got, ban) {
		t.Errorf("stored = %+v", got)
	}
}

// PHP ResolveChallengeTest: "resets the counts of a visitor challenged by a filter alone"
func TestResetsTheCountsOfAVisitorChallengedByAFilterAlone(t *testing.T) {
	f := newChallengeFixture(t)
	firewall := shieldon.NewFirewall(f.pipeline, shieldon.WithClock(f.clock))
	for range 3 {
		action(t, firewall, f.visitor)
	}
	if got := f.answer(t, "human"); got != enums.ChallengeOutcomePassed {
		t.Fatalf("outcome = %s", got)
	}
	if got := action(t, firewall, f.visitor); got != enums.ActionAllow {
		t.Errorf("action = %s", got)
	}
	if !reflect.DeepEqual(f.events.Events, []any{&events.CaptchaPassed{Visitor: f.visitor, BanLifted: false}}) {
		t.Errorf("events = %v", f.events.Events)
	}
}

// PHP ResolveChallengeTest: "leaves other visitors alone"
func TestResolveLeavesOtherVisitorsAlone(t *testing.T) {
	f := newChallengeFixture(t)
	now := f.clock.Now()
	r, err := rules.TemporaryDeny("192.0.2.2", enums.ReasonMinutelyLimit, now, now.Add(time.Minute))
	other := save(t, f.rules, r, err)
	f.answer(t, "human")
	if got := find(t, f.rules, "192.0.2.2"); !reflect.DeepEqual(*got, other) {
		t.Errorf("stored = %+v", got)
	}
}

// erringCaptcha fails every check with an error.
type erringCaptcha struct{ *fakecaptcha.Captcha }

func (erringCaptcha) Verify(context.Context, *inspection.Visitor, url.Values) (bool, error) {
	return true, errors.New("provider down")
}

func TestResolveTreatsACheckErrorAsAFailureAndReturnsTheStoresErrors(t *testing.T) {
	ctx := t.Context()
	f := newChallengeFixture(t)
	logged := &logRecorder{}
	resolve := actions.NewResolveChallenge(f.rules, f.pipeline, nil, logged.logger())
	if got := must(resolve.Resolve(ctx, f.visitor, erringCaptcha{}, nil)); got != enums.ChallengeOutcomeFailed || !logged.has("provider down") {
		t.Errorf("outcome %s, log %q", got, logged.String())
	}
	if got := must(actions.NewResolveChallenge(f.rules, f.pipeline, nil, nil).Resolve(ctx, f.visitor, erringCaptcha{}, nil)); got != enums.ChallengeOutcomeFailed {
		t.Errorf("outcome without a logger: %s", got)
	}
	answer := url.Values{"answer": {"human"}}
	for want, repo := range map[string]failingRules{"find failed": {failFind: true}, "lift failed": {}} {
		if _, err := actions.NewResolveChallenge(repo, f.pipeline, nil, nil).Resolve(ctx, f.visitor, f.captcha, answer); err == nil || err.Error() != want {
			t.Errorf("%s: %v", want, err)
		}
	}
	if _, err := actions.NewResolveChallenge(f.rules, inspection.NewInspectionPipeline(resettable{}), nil, nil).Resolve(ctx, f.visitor, f.captcha, answer); err == nil || err.Error() != "reset failed" {
		t.Errorf("reset: %v", err)
	}
}
