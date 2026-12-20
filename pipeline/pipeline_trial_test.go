package pipeline_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/honeypot"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/pipeline"
)

// trialFixture is the beforeEach of PHP PipelineTrialTest: a trial that
// builds the components, an IP rule denying 203.0.113.0/24 and a user
// agent rule denying curl, and notes what it built.
type trialFixture struct {
	built []string
	trial *pipeline.Trial
}

func newTrialFixture() *trialFixture {
	f := &trialFixture{}
	f.trial = pipeline.NewTrial(func(entry pipeline.Entry) (inspection.Stage, error) {
		f.built = append(f.built, entry.ID())
		switch {
		case entry.Component != nil:
			return components.NewStage(entry.Component), nil
		case entry.TypeName == inspection.TypeName(ipRule):
			return checks.NewIPRule(nil, []string{"203.0.113.0/24"}, false)
		}
		return checks.NewUserAgentRule([]string{"curl"}, false)
	})
	return f
}

func outcomes(steps []pipeline.TrialStep) map[string]string {
	out := map[string]string{}
	for _, step := range steps {
		out[step.Stage] = string(step.Outcome)
	}
	return out
}

func sample(t *testing.T, userAgent, path string) *inspection.Visitor {
	t.Helper()
	v, err := inspection.NewVisitor(inspection.VisitorParams{IP: "198.51.100.7", UserAgent: userAgent, Path: path})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func run(t *testing.T, trial *pipeline.Trial, l *pipeline.Layout, v *inspection.Visitor) pipeline.TrialResult {
	t.Helper()
	result, err := trial.Run(context.Background(), l, v)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// PHP PipelineTrialTest: "runs only the stages checked in memory, and says which decided"
func TestRunsOnlyTheStagesCheckedInMemoryAndSaysWhichDecided(t *testing.T) {
	f := newTrialFixture()
	l := layout(t, []any{ipRule, ruleListRule, userAgentRule, frequency}, compList(t, 1), stored{})
	l, err := l.Rearranged(l.IDs(), []string{"honeypot", "probes", "rdns", "cookie", "referer", "multi_session", "session_limit"})
	if err != nil {
		t.Fatal(err)
	}
	result := run(t, f.trial, l, sample(t, "curl/8.0", "/admin/users"))
	if result.Verdict.Action() != enums.ActionDeny || result.Verdict.Reason() != enums.ReasonUserAgentDenied || result.Stage != "user_agent" {
		t.Fatal(result.Verdict.Action(), result.Verdict.Reason(), result.Stage)
	}
	expectIDs(t, result.Skipped, []string{"rule_list", "trusted_bots"})
	want := map[string]string{
		"ip": "passed", "rule_list": "skipped", "trusted_bots": "skipped", "honeypot": "off", "probes": "off",
		"user_agent": "decided", "header": "not_reached", "rdns": "off", "component:1": "not_reached",
		"frequency": "not_reached", "cookie": "off", "referer": "off", "multi_session": "off", "session_limit": "off",
	}
	if got := outcomes(result.Steps); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	var order []string
	for _, step := range result.Steps {
		order = append(order, step.Stage)
	}
	expectIDs(t, order, l.IDs())
	expectIDs(t, f.built, []string{"ip", "user_agent"})
}

// PHP PipelineTrialTest: "lets a request every stage passes through"
func TestLetsARequestEveryStagePassesThrough(t *testing.T) {
	f := newTrialFixture()
	l := layout(t, []any{ipRule}, []*components.Component{component(t, 2, enums.ComponentActionAllow, "")}, stored{})
	result := run(t, f.trial, l, sample(t, "Mozilla/5.0", "/"))
	if !result.Verdict.IsAllowed() || !result.Verdict.Undecided() || result.Verdict.Reason() != "" || result.Stage != "" {
		t.Fatal(result)
	}
	if outcomes(result.Steps)["component:2"] != string(enums.TrialOutcomeOff) {
		t.Fatal(outcomes(result.Steps))
	}
}

// PHP PipelineTrialTest: "shows a component deciding with its name"
func TestShowsAComponentDecidingWithItsName(t *testing.T) {
	f := newTrialFixture()
	l := layout(t, nil, []*components.Component{component(t, 5, enums.ComponentActionChallenge, "Admin area")},
		stored{order: []string{"component:5"}, enabled: []string{"component:5"}})
	result := run(t, f.trial, l, sample(t, "", "/admin"))
	if result.Stage != "component:5" || result.Verdict.Action() != enums.ActionChallenge || result.Verdict.Detail() != "Admin area" {
		t.Fatal(result.Stage, result.Verdict.Action())
	}
	i := slices.IndexFunc(result.Steps, func(s pipeline.TrialStep) bool { return s.Verdict != nil })
	if i < 0 || result.Steps[i].Verdict.Reason() != enums.ReasonCustomRule {
		t.Fatal(i)
	}
}

// PHP PipelineTrialTest: "runs the honeypot, which is checked in memory, and says the ban it would ask for without storing one"
func TestRunsTheHoneypotAndSaysTheBanItWouldAskFor(t *testing.T) {
	trap, err := honeypot.NewTrap("/checkout/paypal/capture/b81d04f6a2", "paypal", "checkoutPaypalCapture")
	if err != nil {
		t.Fatal(err)
	}
	traps, err := honeypot.NewTrapSet([]honeypot.Trap{trap}, time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	hour := int64(3600)
	trial := pipeline.NewTrial(func(entry pipeline.Entry) (inspection.Stage, error) {
		if entry.ID() == "honeypot" {
			return checks.NewHoneypotRule(traps, checks.HoneypotConfig{BanSeconds: &hour})
		}
		return checks.NewIPRule(nil, nil, false)
	})
	l := layout(t, []any{ipRule, honeypotRule}, nil, stored{})
	result := run(t, trial, l, sample(t, "curl/8.0", "/checkout/paypal/capture/b81d04f6a2"))

	// The trial has no rule store to write to: the ban is only described.
	ban := result.Verdict.Ban()
	if result.Stage != "honeypot" || result.Verdict.Reason() != enums.ReasonHoneypot || ban == nil {
		t.Fatal(result.Stage, result.Verdict.Reason())
	}
	if seconds, ok := ban.Seconds(); !ok || seconds != 3600 || outcomes(result.Steps)["honeypot"] != "decided" {
		t.Fatal(seconds)
	}
}

// Go: an error building a stage, or from a stage, stops the run.
func TestTrialReturnsTheErrors(t *testing.T) {
	boom := errors.New("boom")
	l := layout(t, []any{ipRule}, nil, stored{})
	build := pipeline.NewTrial(func(pipeline.Entry) (inspection.Stage, error) { return nil, boom })
	if _, err := build.Run(context.Background(), l, sample(t, "", "/")); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	failing := pipeline.NewTrial(func(pipeline.Entry) (inspection.Stage, error) { return failingStage{boom}, nil })
	if _, err := failing.Run(context.Background(), l, sample(t, "", "/")); !errors.Is(err, boom) {
		t.Fatal(err)
	}
}

type failingStage struct{ err error }

func (s failingStage) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, s.err
}
