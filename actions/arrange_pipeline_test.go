package actions_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/settings"
	"github.com/terrylinooo/shieldon.go/storage"
)

type arrangeFixture struct {
	store   *storage.InMemorySettingsRepository
	events  *fakes.RecordingDispatcher
	arrange *actions.ArrangePipeline
	layout  *pipeline.Layout
}

func newArrangeFixture(t *testing.T) *arrangeFixture {
	f := &arrangeFixture{store: storage.NewInMemorySettingsRepository(), events: &fakes.RecordingDispatcher{}}
	f.arrange = actions.NewArrangePipeline(actions.NewUpdateSettings(f.store, settings.DefaultSchema(), actions.UpdateSettingsConfig{Events: f.events}))
	f.layout = layout(t, (*checks.IPRule)(nil), (*checks.RuleListRule)(nil), (*filters.FrequencyFilter)(nil))
	return f
}

func without(ids []string, drop ...string) []string {
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return slices.Contains(drop, id) })
}

// PHP ArrangePipelineTest: "stores the order and the stages switched against the configuration, and returns the warnings"
func TestStoresTheOrderAndTheStagesSwitchedAgainstTheConfigurationAndReturnsTheWarnings(t *testing.T) {
	f := newArrangeFixture(t)
	order := []string{"rule_list", "ip", "trusted_bots", "honeypot", "probes", "user_agent", "header", "rdns", "frequency", "session_limit", "cookie", "referer", "multi_session"}
	off := []string{"trusted_bots", "honeypot", "probes", "user_agent", "header", "rdns", "frequency", "cookie", "referer", "multi_session"}

	next, findings, err := f.arrange.Arrange(t.Context(), f.layout, order, off, true)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(next.IDs(), order) {
		t.Errorf("IDs() = %v", next.IDs())
	}
	want := map[string]any{"pipeline.order": order, "pipeline.enabled": []any{"session_limit"}, "pipeline.disabled": []any{"frequency"}}
	stored := must(f.store.All(t.Context()))
	if len(stored) != 3 || !reflect.DeepEqual(stored["pipeline.enabled"], want["pipeline.enabled"]) || !reflect.DeepEqual(stored["pipeline.disabled"], want["pipeline.disabled"]) {
		t.Errorf("stored = %#v", stored)
	}
	var problems []enums.OrderProblem
	for _, finding := range findings {
		problems = append(problems, finding.Problem)
	}
	if !slices.Equal(problems, []enums.OrderProblem{enums.OrderProblemBansOverAllowList, enums.OrderProblemSessionLimitUnguarded}) {
		t.Errorf("problems = %v", problems)
	}
	// PHP lists the keys in the order of PipelineLayout::toSettings(); Go
	// sorts them (see PORTING.md).
	if want := []any{&events.SettingsUpdated{Stored: []string{"pipeline.disabled", "pipeline.enabled", "pipeline.order"}, Forgotten: []string{}}}; !reflect.DeepEqual(f.events.Events, want) {
		t.Errorf("events = %#v", f.events.Events[0])
	}
}

// PHP ArrangePipelineTest: "forgets what is the configuration's again"
func TestForgetsWhatIsTheConfigurationsAgain(t *testing.T) {
	f := newArrangeFixture(t)
	ids := f.layout.IDs()
	must2(f.arrange.Arrange(t.Context(), f.layout, append([]string{"rule_list"}, without(ids, "rule_list")...), []string{"frequency"}, false))
	next, _, err := f.arrange.Arrange(t.Context(), f.layout, ids, without(ids, "ip", "rule_list", "frequency"), false)
	if err != nil {
		t.Fatal(err)
	}
	if stored := must(f.store.All(t.Context())); len(stored) != 0 || next.Stored() {
		t.Errorf("stored = %v, %v", stored, next.Stored())
	}
}

func must2[A, B any](a A, b B, err error) (A, B) {
	if err != nil {
		panic(err)
	}
	return a, b
}

// PHP ArrangePipelineTest: "refuses an order with an error, storing nothing"
func TestRefusesAnOrderWithAnErrorStoringNothing(t *testing.T) {
	f := newArrangeFixture(t)
	order := append([]string{"frequency"}, without(f.layout.IDs(), "frequency")...)
	_, _, err := f.arrange.Arrange(t.Context(), f.layout, order, nil, false)
	var refused *pipeline.RefusedError
	if !errors.As(err, &refused) || refused.Findings[0].Problem != enums.OrderProblemAllowAfterFilter || !strings.Contains(err.Error(), "allow_after_filter (ip)") {
		t.Fatalf("err = %v", err)
	}
	if stored := must(f.store.All(t.Context())); len(stored) != 0 {
		t.Errorf("stored = %v", stored)
	}
}

// PHP ArrangePipelineTest: "refuses an order that does not name every stage once"
func TestRefusesAnOrderThatDoesNotNameEveryStageOnce(t *testing.T) {
	_, _, err := newArrangeFixture(t).arrange.Arrange(t.Context(), newArrangeFixture(t).layout, []string{"ip"}, nil, false)
	if !errors.Is(err, pipeline.ErrInvalidArgument) || !strings.Contains(err.Error(), "every stage") {
		t.Errorf("err = %v", err)
	}
}

func TestArrangeReturnsTheSettingsStoreError(t *testing.T) {
	f := newArrangeFixture(t)
	f.arrange = actions.NewArrangePipeline(actions.NewUpdateSettings(failingSettings{}, settings.DefaultSchema(), actions.UpdateSettingsConfig{}))
	if _, _, err := f.arrange.Arrange(t.Context(), f.layout, f.layout.IDs(), []string{"frequency"}, false); err == nil || err.Error() != "store down" {
		t.Errorf("err = %v", err)
	}
}
