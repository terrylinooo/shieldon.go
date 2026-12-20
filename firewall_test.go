package shieldon_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

// fixedStage is PHP FirewallTest's stage(): it returns its verdict and
// notes its name in a shared log.
type fixedStage struct {
	verdict *inspection.Verdict
	log     *[]string
	name    string
}

func (s fixedStage) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	if s.log != nil {
		*s.log = append(*s.log, s.name)
	}
	return s.verdict, nil
}

func stage(verdict *inspection.Verdict, log *[]string, name string) inspection.Stage {
	return fixedStage{verdict: verdict, log: log, name: name}
}

func visitor(t *testing.T, p inspection.VisitorParams) *inspection.Visitor {
	t.Helper()
	v, err := inspection.NewVisitor(p)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func inspect(t *testing.T, f *shieldon.Firewall, v *inspection.Visitor) *inspection.Verdict {
	t.Helper()
	verdict, err := f.Inspect(context.Background(), v)
	if err != nil {
		t.Fatal(err)
	}
	return verdict
}

func pipelineOf(stages ...inspection.Stage) *inspection.InspectionPipeline {
	return inspection.NewInspectionPipeline(stages...)
}

// PHP FirewallTest: "allows a visitor when no stage objects"
func TestAllowsAVisitorWhenNoStageObjects(t *testing.T) {
	f := shieldon.NewFirewall(pipelineOf(stage(nil, nil, ""), stage(nil, nil, "")))
	if got := inspect(t, f, visitor(t, inspection.VisitorParams{IP: "203.0.113.7"})); got.Action() != enums.ActionAllow {
		t.Fatal(got.Action())
	}
}

// PHP FirewallTest: "stops at the first stage that returns a verdict"
func TestStopsAtTheFirstStageThatReturnsAVerdict(t *testing.T) {
	var log []string
	p := pipelineOf(
		stage(nil, &log, "first"),
		stage(inspection.Deny(enums.ReasonIPDenied, "", nil, nil), &log, "second"),
		stage(inspection.Allow("", ""), &log, "third"),
	)
	verdict, _ := p.Inspect(context.Background(), visitor(t, inspection.VisitorParams{IP: "203.0.113.7"}))
	if verdict.Action() != enums.ActionDeny || verdict.Reason() != enums.ReasonIPDenied || !reflect.DeepEqual(log, []string{"first", "second"}) {
		t.Fatal(verdict.Action(), log)
	}
}

// PHP FirewallTest: "lets an allowlist stage short-circuit later stages"
func TestLetsAnAllowlistStageShortCircuitLaterStages(t *testing.T) {
	var log []string
	p := pipelineOf(
		stage(inspection.Allow(enums.ReasonIPAllowed, ""), &log, "allowlist"),
		stage(inspection.Deny(enums.ReasonSecondlyLimit, "", nil, nil), &log, "rate"),
	)
	verdict, _ := p.Inspect(context.Background(), visitor(t, inspection.VisitorParams{IP: "203.0.113.7"}))
	if verdict.Reason() != enums.ReasonIPAllowed || !reflect.DeepEqual(log, []string{"allowlist"}) {
		t.Fatal(verdict.Reason(), log)
	}
}

// PHP FirewallTest: "dispatches VisitorBlocked only for blocking verdicts"
func TestDispatchesVisitorBlockedOnlyForBlockingVerdicts(t *testing.T) {
	recorded := &fakes.RecordingDispatcher{}
	v := visitor(t, inspection.VisitorParams{IP: "203.0.113.7"})
	inspect(t, shieldon.NewFirewall(pipelineOf(stage(nil, nil, "")), shieldon.WithEvents(recorded)), v)
	if len(recorded.Events) != 0 {
		t.Fatal(recorded.Events)
	}
	inspect(t, shieldon.NewFirewall(pipelineOf(stage(inspection.Queue(enums.ReasonOnlineLimitReached, nil), nil, "")), shieldon.WithEvents(recorded)), v)
	if len(recorded.Events) != 1 {
		t.Fatal(recorded.Events)
	}
	if blocked, ok := recorded.Events[0].(*events.VisitorBlocked); !ok || blocked.Visitor != v {
		t.Fatal(recorded.Events[0])
	}
}

// resettable is a stage that keeps counts.
type resettable struct{ reset []string }

func (*resettable) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

func (r *resettable) Reset(_ context.Context, v *inspection.Visitor) error {
	r.reset = append(r.reset, v.IP())
	return nil
}

// PHP FirewallTest: "resets only the stages that keep counts"
func TestResetsOnlyTheStagesThatKeepCounts(t *testing.T) {
	r := &resettable{}
	if err := pipelineOf(stage(nil, nil, ""), r).Reset(context.Background(), visitor(t, inspection.VisitorParams{IP: "203.0.113.7"})); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.reset, []string{"203.0.113.7"}) {
		t.Fatal(r.reset)
	}
}

// PHP FirewallTest: "shows visitors only the whitelisted context keys"
func TestShowsVisitorsOnlyTheWhitelistedContextKeys(t *testing.T) {
	verdict := inspection.Challenge(enums.ReasonMinutelyLimit, "internal note", map[string]any{
		"limit": 60, "period": 60, "retry_after": 42, inspection.ContextStoredRule: "temporary_deny",
	})
	queued := inspection.Queue(enums.ReasonOnlineLimitReached, map[string]any{"position": 3, "limit": 10})
	if !reflect.DeepEqual(verdict.VisibleContext(), map[string]any{"retry_after": 42}) ||
		!reflect.DeepEqual(queued.VisibleContext(), map[string]any{"position": 3}) {
		t.Fatal(verdict.VisibleContext(), queued.VisibleContext())
	}
}

func newRules(t *testing.T, c *clock.Frozen) *storage.InMemoryRuleRepository {
	t.Helper()
	return storage.NewInMemoryRuleRepository(c)
}

func temporaryBans(t *testing.T, r rules.RuleRepository, c *clock.Frozen, seconds int) *rules.TemporaryBans {
	t.Helper()
	b, err := rules.NewTemporaryBans(r, c, seconds)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// PHP FirewallTest: "returns and dispatches the verdict with the temporary ban's length"
func TestReturnsAndDispatchesTheVerdictWithTheTemporaryBansLength(t *testing.T) {
	c := clock.NewFrozenAt(1_700_000_000)
	recorded := &fakes.RecordingDispatcher{}
	f := shieldon.NewFirewall(
		pipelineOf(stage(inspection.Challenge(enums.ReasonMinutelyLimit, "", map[string]any{"retry_after": 40}), nil, "")),
		shieldon.WithEvents(recorded),
		shieldon.WithTemporaryBans(temporaryBans(t, newRules(t, c), c, 3600)),
	)
	verdict := inspect(t, f, visitor(t, inspection.VisitorParams{IP: "203.0.113.7"}))
	if !reflect.DeepEqual(verdict.VisibleContext(), map[string]any{"retry_after": 3600}) {
		t.Fatal(verdict.VisibleContext())
	}
	if recorded.Events[1].(*events.VisitorBlocked).Verdict != verdict {
		t.Fatal("dispatched another verdict")
	}
}

// PHP FirewallTest: "announces a new temporary ban, then the blocked visitor, with the time of the request"
func TestAnnouncesANewTemporaryBanThenTheBlockedVisitor(t *testing.T) {
	ctx := context.Background()
	c := clock.NewFrozenAt(1_700_000_000)
	r := newRules(t, c)
	recorded := &fakes.RecordingDispatcher{}
	v := visitor(t, inspection.VisitorParams{IP: "203.0.113.7"})
	f := shieldon.NewFirewall(
		pipelineOf(checks.NewRuleListRule(r, c, nil), stage(inspection.Challenge(enums.ReasonMinutelyLimit, "", nil), nil, "")),
		shieldon.WithEvents(recorded),
		shieldon.WithTemporaryBans(temporaryBans(t, r, c, 600)),
		shieldon.WithClock(c),
	)
	inspect(t, f, v)
	if len(recorded.Events) != 2 {
		t.Fatal(recorded.Events)
	}
	banned, ok := recorded.Events[0].(*events.IPBanned)
	stored, _ := r.Find(ctx, "203.0.113.7")
	if !ok || banned.Manual || stored == nil || !reflect.DeepEqual(banned.Rule, *stored) {
		t.Fatal(recorded.Events[0])
	}
	blocked, ok := recorded.Events[1].(*events.VisitorBlocked)
	if retry, _ := blocked.Verdict.ContextValue("retry_after"); !ok || retry != 600 || !blocked.OccurredAt.Equal(c.Now()) {
		t.Fatal(retry, blocked.OccurredAt)
	}

	// The stored ban challenges the next request; no second ban is announced.
	inspect(t, f, v)
	if len(recorded.Events) != 3 {
		t.Fatal(recorded.Events)
	}
	if _, ok := recorded.Events[2].(*events.VisitorBlocked); !ok {
		t.Fatal(recorded.Events[2])
	}
}

// PHP FirewallTest: "announces a ban that escalated"
func TestAnnouncesABanThatEscalated(t *testing.T) {
	ctx := context.Background()
	c := clock.NewFrozenAt(1_700_000_000)
	r := newRules(t, c)
	recorded := &fakes.RecordingDispatcher{}
	v := visitor(t, inspection.VisitorParams{IP: "203.0.113.7"})
	now := c.Now()
	ban, _ := rules.TemporaryDeny("203.0.113.7", enums.ReasonHourlyLimit, now, now.Add(600*time.Second))
	if err := r.Save(ctx, ban); err != nil {
		t.Fatal(err)
	}
	escalation, _ := rules.NewEscalation(2, 5, 1800)
	f := shieldon.NewFirewall(pipelineOf(checks.NewRuleListRule(r, c, &escalation)), shieldon.WithEvents(recorded), shieldon.WithClock(c))

	inspect(t, f, v)
	c.Advance(time.Second)
	verdict := inspect(t, f, v)

	var escalated []*events.BanEscalated
	for _, e := range recorded.Events {
		if b, ok := e.(*events.BanEscalated); ok {
			escalated = append(escalated, b)
		}
	}
	if verdict.Action() != enums.ActionDeny || len(escalated) != 1 || len(verdict.VisibleContext()) != 0 {
		t.Fatal(verdict.Action(), escalated)
	}
	e := escalated[0]
	if e.Visitor != v || e.Reason != enums.ReasonHourlyLimit || e.Attempts != 2 || !e.OccurredAt.Equal(c.Now()) {
		t.Fatalf("%+v", e)
	}
}

// PHP FirewallTest: "takes a second look with one stage alone at an undecided verdict, stored and dispatched as the pipeline's is"
func TestTakesASecondLookWithOneStageAloneAtAnUndecidedVerdict(t *testing.T) {
	ctx := context.Background()
	var log []string
	recorded := &fakes.RecordingDispatcher{}
	f := shieldon.NewFirewall(pipelineOf(stage(nil, &log, "pipeline")), shieldon.WithEvents(recorded))
	v := visitor(t, inspection.VisitorParams{IP: "203.0.113.7"})
	previous := inspect(t, f, v)
	again, err := f.InspectWith(ctx, stage(nil, &log, "again"), v, previous)
	if err != nil || !previous.Undecided() || !again.Undecided() || len(recorded.Events) != 0 {
		t.Fatal(err)
	}
	verdict, err := f.InspectWith(ctx, stage(inspection.Deny(enums.ReasonScanProbe, "", nil, nil), &log, "again"), v, previous)
	if err != nil || verdict.Reason() != enums.ReasonScanProbe || !reflect.DeepEqual(log, []string{"pipeline", "again", "again"}) {
		t.Fatal(err, log)
	}
	if len(recorded.Events) != 1 {
		t.Fatal(recorded.Events)
	}
	if _, ok := recorded.Events[0].(*events.VisitorBlocked); !ok {
		t.Fatal(recorded.Events[0])
	}
}

// PHP FirewallTest: "never overrides a verdict a stage gave, an allow without a reason included"
func TestNeverOverridesAVerdictAStageGave(t *testing.T) {
	for name, previous := range map[string]*inspection.Verdict{
		"an allow without a reason": inspection.Allow("", ""),
		"an allow list":             inspection.Allow(enums.ReasonIPAllowed, ""),
		"a deny":                    inspection.Deny(enums.ReasonIPDenied, "", nil, nil),
	} {
		t.Run(name, func(t *testing.T) {
			var log []string
			recorded := &fakes.RecordingDispatcher{}
			f := shieldon.NewFirewall(pipelineOf(), shieldon.WithEvents(recorded))
			got, err := f.InspectWith(context.Background(), stage(inspection.Deny(enums.ReasonScanProbe, "", nil, nil), &log, "again"), visitor(t, inspection.VisitorParams{IP: "203.0.113.7"}), previous)
			if err != nil || got != previous || len(log) != 0 || len(recorded.Events) != 0 {
				t.Fatal(err, log)
			}
		})
	}
}

// Go only: a nil previous verdict (what Inspect returns with an error) is
// refused, the stage never run, rather than panic.
func TestInspectWithRefusesANilPreviousVerdict(t *testing.T) {
	var log []string
	recorded := &fakes.RecordingDispatcher{}
	f := shieldon.NewFirewall(pipelineOf(), shieldon.WithEvents(recorded))
	got, err := f.InspectWith(context.Background(), stage(inspection.Deny(enums.ReasonScanProbe, "", nil, nil), &log, "again"), visitor(t, inspection.VisitorParams{IP: "203.0.113.7"}), nil)
	if got != nil || !errors.Is(err, shieldon.ErrNoPreviousVerdict) || !errors.Is(err, inspection.ErrInvalidArgument) || len(log) != 0 || len(recorded.Events) != 0 {
		t.Fatal(got, err, log)
	}
}

// PHP FirewallTest: "tells the pipeline's undecided allow from a stage's"
func TestTellsThePipelinesUndecidedAllowFromAStages(t *testing.T) {
	ctx := context.Background()
	v := visitor(t, inspection.VisitorParams{IP: "203.0.113.7"})
	undecided, _ := pipelineOf(stage(nil, nil, "")).Inspect(ctx, v)
	allowed, _ := pipelineOf(stage(inspection.Allow("", ""), nil, "")).Inspect(ctx, v)
	if !undecided.Undecided() || allowed.Undecided() || !inspection.Undecided().WithContext(map[string]any{"x": 1}).Undecided() {
		t.Fatal("undecided")
	}
}

// failingDispatcher fails on its n-th dispatch.
type failingDispatcher struct {
	n, calls int
}

var errDispatch = errors.New("listener failed")

func (d *failingDispatcher) Dispatch(context.Context, any) error {
	d.calls++
	if d.calls == d.n {
		return errDispatch
	}
	return nil
}

// failingStage fails.
type failingStage struct{}

var errStage = errors.New("stage failed")

func (failingStage) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, errStage
}

// failingRules fails on every write.
type failingRules struct{ rules.RuleRepository }

var errStore = errors.New("store failed")

func (failingRules) Find(context.Context, string) (*rules.Rule, error) { return nil, errStore }

// Go: an error from a stage, a store or a listener stops the inspection and
// is returned.
func TestFirewallReturnsTheErrors(t *testing.T) {
	ctx := context.Background()
	c := clock.NewFrozenAt(1_700_000_000)
	v := visitor(t, inspection.VisitorParams{IP: "203.0.113.7"})
	challenge := stage(inspection.Challenge(enums.ReasonMinutelyLimit, "", nil), nil, "")
	ban, _ := inspection.BanFor(60)
	deny := stage(inspection.Deny(enums.ReasonHoneypot, "", nil, &ban), nil, "")
	escalated := stage(inspection.Deny(enums.ReasonHourlyLimit, "", map[string]any{inspection.ContextEscalated: 10}, nil), nil, "")

	if _, err := shieldon.NewFirewall(pipelineOf(failingStage{})).Inspect(ctx, v); !errors.Is(err, errStage) {
		t.Fatal(err)
	}
	if _, err := shieldon.NewFirewall(pipelineOf()).InspectWith(ctx, failingStage{}, v, inspection.Undecided()); !errors.Is(err, errStage) {
		t.Fatal(err)
	}
	broken := failingRules{newRules(t, c)}
	if _, err := shieldon.NewFirewall(pipelineOf(challenge), shieldon.WithTemporaryBans(temporaryBans(t, broken, c, 60))).Inspect(ctx, v); !errors.Is(err, errStore) {
		t.Fatal(err)
	}
	if _, err := shieldon.NewFirewall(pipelineOf(deny), shieldon.WithRequestedBans(rules.NewRequestedBans(broken, c, nil, 64))).Inspect(ctx, v); !errors.Is(err, errStore) {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		s    inspection.Stage
		n    int
	}{
		{"temporary ban announced", challenge, 1},
		{"requested ban announced", deny, 1},
		{"escalation", escalated, 1},
		{"blocked", escalated, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRules(t, c)
			f := shieldon.NewFirewall(pipelineOf(tc.s),
				shieldon.WithEvents(&failingDispatcher{n: tc.n}),
				shieldon.WithTemporaryBans(temporaryBans(t, r, c, 60)),
				shieldon.WithRequestedBans(rules.NewRequestedBans(r, c, nil, 64)),
				shieldon.WithClock(c),
			)
			if verdict, err := f.Inspect(ctx, v); verdict != nil || !errors.Is(err, errDispatch) {
				t.Fatal(verdict, err)
			}
		})
	}
}

// Go: bans are stored without a dispatcher, and an escalation count that
// is not an int, or a verdict without a reason, announces no escalation.
func TestFirewallWithoutEventsAndOddEscalations(t *testing.T) {
	ctx := context.Background()
	c := clock.NewFrozenAt(1_700_000_000)
	r := newRules(t, c)
	v := visitor(t, inspection.VisitorParams{IP: "203.0.113.7"})
	f := shieldon.NewFirewall(pipelineOf(stage(inspection.Challenge(enums.ReasonMinutelyLimit, "", nil), nil, "")),
		shieldon.WithTemporaryBans(temporaryBans(t, r, c, 60)), shieldon.WithClock(c))
	inspect(t, f, v)
	if stored, _ := r.Find(ctx, "203.0.113.7"); stored == nil {
		t.Fatal("not banned")
	}
	ban, _ := inspection.BanFor(60)
	g := shieldon.NewFirewall(pipelineOf(stage(inspection.Deny(enums.ReasonHoneypot, "", nil, &ban), nil, "")),
		shieldon.WithRequestedBans(rules.NewRequestedBans(r, c, nil, 64)))
	inspect(t, g, visitor(t, inspection.VisitorParams{IP: "203.0.113.8"}))
	if stored, _ := r.Find(ctx, "203.0.113.8"); stored == nil {
		t.Fatal("not banned")
	}
	for _, verdict := range []*inspection.Verdict{
		inspection.Deny(enums.ReasonHourlyLimit, "", map[string]any{inspection.ContextEscalated: "10"}, nil),
		inspection.Deny("", "", map[string]any{inspection.ContextEscalated: 10}, nil),
	} {
		recorded := &fakes.RecordingDispatcher{}
		inspect(t, shieldon.NewFirewall(pipelineOf(stage(verdict, nil, "")), shieldon.WithEvents(recorded)), v)
		if len(recorded.Events) != 1 {
			t.Fatal(recorded.Events)
		}
		if _, ok := recorded.Events[0].(*events.VisitorBlocked); !ok {
			t.Fatal(recorded.Events[0])
		}
	}
}
