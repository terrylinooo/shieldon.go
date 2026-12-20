package pipeline_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/pipeline"
)

func defaultStages() []any {
	return []any{ipRule, ruleListRule, trustedBotRule, userAgentRule, headerRule, frequency}
}

func switches(l *pipeline.Layout) map[string]bool {
	s := map[string]bool{}
	for _, e := range l.Entries() {
		s[e.ID()] = e.Enabled
	}
	return s
}

func expectIDs(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func expectSwitches(t *testing.T, l *pipeline.Layout, want map[string]bool) {
	t.Helper()
	got := switches(l)
	for id, on := range want {
		if got[id] != on {
			t.Fatalf("%s: %v", id, got[id])
		}
	}
}

// PHP PipelineLayoutTest: "runs the configured stages in their order, and offers the other built-ins switched off at their place"
func TestRunsTheConfiguredStagesInTheirOrderAndOffersTheOtherBuiltIns(t *testing.T) {
	l := layout(t, defaultStages(), nil, stored{})
	expectIDs(t, l.IDs(), []string{"ip", "rule_list", "trusted_bots", "honeypot", "probes", "user_agent", "header", "rdns", "frequency", "cookie", "referer", "multi_session", "session_limit"})
	expectIDs(t, ids(l.Enabled()), []string{"ip", "rule_list", "trusted_bots", "user_agent", "header", "frequency"})
	ip, _ := l.Find("ip")
	if l.Stored() || l.DiffersFromDefault() || ip.Source != enums.StageSourceBuiltin || ip.TypeName != inspection.TypeName(ipRule) {
		t.Fatal(l.Stored(), ip)
	}
}

// PHP PipelineLayoutTest: "keeps an unusual configured order, putting each left-out built-in after the built-in before it"
func TestKeepsAnUnusualConfiguredOrder(t *testing.T) {
	l := layout(t, []any{frequency, ipRule}, nil, stored{})
	expectIDs(t, l.IDs(), []string{"frequency", "cookie", "referer", "multi_session", "session_limit", "ip", "rule_list", "trusted_bots", "honeypot", "probes", "user_agent", "header", "rdns"})
}

// PHP PipelineLayoutTest: "lists an app stage under its id when it describes itself, under its class otherwise"
func TestListsAnAppStageUnderItsIDOrItsType(t *testing.T) {
	own := inspection.StageDescription{ID: "geo", Name: "Countries", Kind: enums.StageKindRule}
	l := layout(t, []any{ipRule, own, plainStage{}, frequency}, nil, stored{})
	plainID := inspection.TypeName(plainStage{})
	expectIDs(t, l.IDs()[:4], []string{"ip", "rule_list", "trusted_bots", "honeypot"})
	geo, _ := l.Find("geo")
	plain, found := l.Find(plainID)
	if geo.Source != enums.StageSourceApp || !found || plain.Stage.Described() || plain.Stage.Name != "plainStage" {
		t.Fatal(geo, plain)
	}
	if !l.IsEnabled("geo") || l.IsEnabled("missing") {
		t.Fatal("switches")
	}
	if _, found := l.Find("missing"); found {
		t.Fatal("missing found")
	}
}

// PHP PipelineLayoutTest: "runs a class listed twice once"
func TestRunsATypeListedTwiceOnce(t *testing.T) {
	if got := layout(t, []any{ipRule, ipRule}, nil, stored{}).IDs(); len(got) != 13 {
		t.Fatal(got)
	}
}

// PHP PipelineLayoutTest: "puts new components before the first filter, switched off"
func TestPutsNewComponentsBeforeTheFirstFilterSwitchedOff(t *testing.T) {
	l := layout(t, defaultStages(), compList(t, 3, 7), stored{})
	expectIDs(t, l.IDs(), []string{"ip", "rule_list", "trusted_bots", "honeypot", "probes", "user_agent", "header", "rdns", "component:3", "component:7", "frequency", "cookie", "referer", "multi_session", "session_limit"})
	c3, _ := l.Find("component:3")
	if l.IsEnabled("component:3") || c3.Source != enums.StageSourcePanel || c3.Component == nil {
		t.Fatal(c3)
	}
}

// PHP PipelineLayoutTest: "puts components last when there is no filter at all"
func TestPutsComponentsLastWhenThereIsNoFilterAtAll(t *testing.T) {
	c := component(t, 1, "", "")
	e := componentEntry(t, c)
	e.Enabled = true
	l, err := pipeline.Arrange([]pipeline.Entry{entry(ipRule)}, nil, []pipeline.Entry{e}, pipeline.Stored{})
	if err != nil {
		t.Fatal(err)
	}
	expectIDs(t, l.IDs(), []string{"ip", "component:1"})
}

// PHP PipelineLayoutTest: "keeps a stored order and its switches"
func TestKeepsAStoredOrderAndItsSwitches(t *testing.T) {
	order := []string{"rule_list", "ip", "trusted_bots", "honeypot", "probes", "component:3", "user_agent", "header", "rdns", "frequency", "cookie", "referer", "multi_session", "session_limit"}
	l := layout(t, defaultStages(), compList(t, 3), stored{order: order, disabled: []string{"header"}, enabled: []string{"component:3"}})
	expectIDs(t, l.IDs(), order)
	if !l.Stored() || len(l.Unknown()) != 0 || !l.DiffersFromDefault() {
		t.Fatal(l.Stored(), l.Unknown())
	}
	expectSwitches(t, l, map[string]bool{"rule_list": true, "component:3": true, "header": false, "frequency": true})
}

// PHP PipelineLayoutTest: "puts a stage the stored order does not know after the stage before it in the default order, with its default switch"
func TestPutsAStageTheStoredOrderDoesNotKnowAfterTheStageBeforeIt(t *testing.T) {
	// Stored before HeaderRule and the session limit were configured, and before component 9 was built.
	order := []string{"ip", "rule_list", "trusted_bots", "user_agent", "frequency"}
	l := layout(t, append(defaultStages(), sessionLimit), compList(t, 9), stored{order: order, disabled: []string{}})
	expectIDs(t, l.IDs(), []string{"ip", "rule_list", "trusted_bots", "honeypot", "probes", "user_agent", "header", "rdns", "component:9", "frequency", "cookie", "referer", "multi_session", "session_limit"})
	expectSwitches(t, l, map[string]bool{"header": true, "rdns": false, "component:9": false, "session_limit": true})
}

// PHP PipelineLayoutTest: "puts a new stage first when nothing before it in the default order is stored"
func TestPutsANewStageFirstWhenNothingBeforeItIsStored(t *testing.T) {
	l := layout(t, defaultStages(), nil, stored{order: []string{"frequency", "rule_list"}})
	expectIDs(t, l.IDs(), []string{"ip", "frequency", "cookie", "referer", "multi_session", "session_limit", "rule_list", "trusted_bots", "honeypot", "probes", "user_agent", "header", "rdns"})
}

// PHP PipelineLayoutTest: "drops stages the stored order or switches name that are gone, and lists them"
func TestDropsStagesTheStoredSettingsNameThatAreGone(t *testing.T) {
	l := layout(t, defaultStages(), nil, stored{order: []string{`App\Gone`, "ip", "ip", "component:4"}, disabled: []string{"component:5", `App\Gone`}})
	expectIDs(t, l.Unknown(), []string{`App\Gone`, "component:4", "component:5"})
	if slices.Contains(l.IDs(), `App\Gone`) || len(l.IDs()) != 13 {
		t.Fatal(l.IDs())
	}
}

// PHP PipelineLayoutTest: "switches a stage off from the stored switches even without a stored order"
func TestSwitchesAStageOffFromTheStoredSwitchesEvenWithoutAStoredOrder(t *testing.T) {
	l := layout(t, defaultStages(), compList(t, 2), stored{disabled: []string{"ip"}})
	if l.IsEnabled("ip") || !l.Stored() || l.Moved() || !l.DiffersFromDefault() {
		t.Fatal("switch")
	}
	if got := l.Overrides(); !reflect.DeepEqual(got, pipeline.Overrides{Enabled: []string{}, Disabled: []string{"ip"}}) {
		t.Fatal(got)
	}
}

// PHP PipelineLayoutTest: "lets a stage switched off win over the same stage switched on"
func TestLetsAStageSwitchedOffWinOverTheSameStageSwitchedOn(t *testing.T) {
	if layout(t, defaultStages(), nil, stored{disabled: []string{"rdns"}, enabled: []string{"rdns"}}).IsEnabled("rdns") {
		t.Fatal("on")
	}
}

// PHP PipelineLayoutTest: "follows the configuration after a save for every stage the page did not switch"
func TestFollowsTheConfigurationAfterASaveForEveryStageThePageDidNotSwitch(t *testing.T) {
	// Saved once with the default stages, moving the header rule up and switching the cookie filter on.
	saved := layout(t, defaultStages(), nil, stored{})
	order := saved.IDs()
	order[5], order[6] = order[6], order[5]
	rearranged, err := saved.Rearranged(order, []string{"honeypot", "probes", "rdns", "referer", "multi_session", "session_limit"})
	if err != nil {
		t.Fatal(err)
	}
	values := rearranged.ToSettings().Values
	if !reflect.DeepEqual(values, map[string][]string{"pipeline.order": order, "pipeline.enabled": {"cookie"}}) {
		t.Fatal(values)
	}

	// Then the configuration gains the session limit and loses the header and the user agent rules.
	later := layout(t, []any{ipRule, ruleListRule, trustedBotRule, frequency, sessionLimit}, nil,
		stored{order: values[pipeline.SettingOrder], enabled: values[pipeline.SettingEnabled]})
	if !later.IsEnabled("session_limit") || later.IsEnabled("header") || later.IsEnabled("user_agent") || !later.IsEnabled("cookie") {
		t.Fatal(switches(later))
	}
	expectIDs(t, later.IDs()[:7], []string{"ip", "rule_list", "trusted_bots", "honeypot", "probes", "header", "user_agent"})
}

// PHP PipelineLayoutTest: "keeps a switch the page made against the configuration when the configuration changes"
func TestKeepsASwitchThePageMadeWhenTheConfigurationChanges(t *testing.T) {
	// The page switched the header rule off; the configuration still lists it, then lists it no more.
	off := layout(t, defaultStages(), nil, stored{disabled: []string{"header"}})
	gone := layout(t, []any{ipRule, frequency}, nil, stored{disabled: []string{"header"}})
	if off.IsEnabled("header") || gone.IsEnabled("header") {
		t.Fatal("on")
	}
	if got := gone.Overrides(); len(got.Enabled) != 0 || len(got.Disabled) != 0 {
		t.Fatal(got)
	}
}

// PHP PipelineLayoutTest: "stores nothing for an order and switches that are the configuration's"
func TestStoresNothingForAnOrderAndSwitchesThatAreTheConfigurations(t *testing.T) {
	l := layout(t, defaultStages(), compList(t, 3), stored{})
	same, err := l.Rearranged(l.IDs(), []string{"honeypot", "probes", "rdns", "component:3", "cookie", "referer", "multi_session", "session_limit"})
	if err != nil {
		t.Fatal(err)
	}
	want := pipeline.Settings{Values: map[string][]string{}, Forget: []string{"pipeline.order", "pipeline.enabled", "pipeline.disabled"}}
	if same.Stored() || !reflect.DeepEqual(same.ToSettings(), want) {
		t.Fatal(same.ToSettings())
	}
}

// PHP PipelineLayoutTest: "goes back to the configuration"
func TestGoesBackToTheConfiguration(t *testing.T) {
	l := layout(t, defaultStages(), compList(t, 3), stored{order: []string{"frequency", "ip"}, disabled: []string{"ip"}, enabled: []string{"component:3", `App\Gone`}})
	reset := l.Reset()
	if !l.Stored() || !slices.Equal(l.Unknown(), []string{`App\Gone`}) {
		t.Fatal(l.Unknown())
	}
	if reset.Stored() || len(reset.Unknown()) != 0 || !slices.Equal(reset.IDs(), reset.Defaults()) || reset.DiffersFromDefault() {
		t.Fatal("reset")
	}
}

// PHP PipelineLayoutTest: "rearranges every stage, and stores the whole order with the switches"
func TestRearrangesEveryStageAndStoresTheWholeOrderWithTheSwitches(t *testing.T) {
	l := layout(t, defaultStages(), []*components.Component{component(t, 3, enums.ComponentActionAllow, "")}, stored{})
	order := slices.Clone(l.IDs())
	slices.Reverse(order)
	next, err := l.Rearranged(order, []string{"frequency"})
	if err != nil {
		t.Fatal(err)
	}
	expectIDs(t, next.IDs(), order)
	if !next.Stored() || !next.Moved() || !next.IsEnabled("component:3") || !next.IsEnabled("rdns") {
		t.Fatal("switches")
	}
	want := pipeline.Settings{Values: map[string][]string{
		"pipeline.order":    order,
		"pipeline.enabled":  {"session_limit", "multi_session", "referer", "cookie", "component:3", "rdns", "probes", "honeypot"},
		"pipeline.disabled": {"frequency"},
	}, Forget: []string{}}
	if got := next.ToSettings(); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	same, err := l.Rearranged(l.IDs(), []string{"honeypot", "probes", "rdns", "cookie", "referer", "multi_session", "session_limit", "component:3"})
	if err != nil || same.DiffersFromDefault() {
		t.Fatal(err)
	}
}

// PHP PipelineLayoutTest: "refuses an order that does not name every stage once"
//
// The cases "not a string" and "a switch that is not a string" have no Go
// counterpart: Rearranged takes []string.
func TestRefusesAnOrderThatDoesNotNameEveryStageOnce(t *testing.T) {
	cases := []struct {
		name            string
		order, disabled []string
		message         string
	}{
		{"a stage missing", []string{"ip"}, nil, "The order must name every stage of the pipeline once."},
		{"a stage twice", []string{"ip", "ip", "rule_list", "trusted_bots", "user_agent", "header", "rdns", "frequency", "cookie", "referer", "multi_session"}, nil, "The order must name every stage of the pipeline once."},
		{"an unknown stage", []string{"ip", "rule_list", "trusted_bots", "user_agent", "header", "rdns", "frequency", "cookie", "referer", "multi_session", "session_limit", `App\Gone`}, nil, "The order must name every stage of the pipeline once."},
		{"switching off a stage there is not", nil, []string{`App\Gone`}, "Only a stage of the pipeline can be switched off."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := layout(t, defaultStages(), nil, stored{})
			order := c.order
			if order == nil {
				order = l.IDs()
			}
			_, err := l.Rearranged(order, c.disabled)
			if !errors.Is(err, pipeline.ErrInvalidArgument) || err.Error() != c.message {
				t.Fatal(err)
			}
		})
	}
}

// Go: Arrange refuses a description that does not fit, as PHP's
// StageDescription constructor does, wherever the entry comes from.
func TestArrangeRefusesADescriptionThatDoesNotFit(t *testing.T) {
	bad := pipeline.Entry{Stage: inspection.StageDescription{ID: "bad id", Name: "Bad"}}
	good := []pipeline.Entry{entry(ipRule)}
	for _, c := range []struct {
		name                        string
		configured, builtins, panel []pipeline.Entry
	}{
		{"configured", []pipeline.Entry{bad}, nil, nil},
		{"built-in", good, []pipeline.Entry{bad}, nil},
		{"component", good, nil, []pipeline.Entry{bad}},
	} {
		if _, err := pipeline.Arrange(c.configured, c.builtins, c.panel, pipeline.Stored{}); !errors.Is(err, inspection.ErrInvalidArgument) {
			t.Fatalf("%s: %v", c.name, err)
		}
	}
}

// Go: an empty stored order is a stored one; every stage follows the
// default order.
func TestAnEmptyStoredOrderIsStored(t *testing.T) {
	l := layout(t, defaultStages(), nil, stored{order: []string{}})
	if !l.Stored() || l.Moved() {
		t.Fatal("stored")
	}
}

// PHP StageDescriptionTest: "gives every built-in stage an id of its own"
// (the BuiltinStages part; the stages' own descriptions are checked in
// inspection/checks).
func TestGivesEveryBuiltInStageAnIDOfItsOwn(t *testing.T) {
	seen := map[string]bool{}
	for _, stage := range pipeline.BuiltinStages() {
		id := stage.Describe().ID
		if seen[id] {
			t.Fatal(id)
		}
		seen[id] = true
	}
	if !pipeline.IsBuiltin(inspection.TypeName(pipeline.BuiltinStages()[0])) || pipeline.IsBuiltin(inspection.TypeName(plainStage{})) {
		t.Fatal("IsBuiltin")
	}
}

func compList(t *testing.T, ids ...int64) []*components.Component {
	var list []*components.Component
	for _, id := range ids {
		list = append(list, component(t, id, "", ""))
	}
	return list
}
