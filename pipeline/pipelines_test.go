package pipeline_test

import (
	"context"
	"testing"

	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/pipeline"
)

// The test helpers of PHP tests/Core/Fakes/Pipelines.php: they build
// pipeline layouts as the Laravel catalog does.

// plainStage is a stage that does not describe itself (PHP's stdClass in
// the tests).
type plainStage struct{}

func (plainStage) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

// The built-in stages, as PHP's classes.
var (
	ipRule         = (*checks.IPRule)(nil)
	ruleListRule   = (*checks.RuleListRule)(nil)
	trustedBotRule = (*checks.TrustedBotRule)(nil)
	honeypotRule   = (*checks.HoneypotRule)(nil)
	userAgentRule  = (*checks.UserAgentRule)(nil)
	headerRule     = (*checks.HeaderRule)(nil)
	rdnsRule       = (*checks.RDNSRule)(nil)
	frequency      = (*filters.FrequencyFilter)(nil)
	cookie         = (*filters.CookieFilter)(nil)
	sessionLimit   = (*filters.SessionLimitFilter)(nil)
)

// entry is Pipelines::entry(): a stage type (a nil pointer or a value of
// it) or the description of an app stage.
func entry(stage any) pipeline.Entry {
	if d, ok := stage.(inspection.StageDescription); ok {
		return pipeline.Entry{Stage: d, Source: enums.StageSourceApp, Enabled: true}
	}
	s := stage.(inspection.Stage)
	name := inspection.TypeName(s)
	source := enums.StageSourceApp
	if pipeline.IsBuiltin(name) {
		source = enums.StageSourceBuiltin
	}
	return pipeline.Entry{Stage: inspection.Describe(s), Source: source, Enabled: true, TypeName: name}
}

// componentEntry is a component built in the panel, as the catalog lists
// it.
func componentEntry(t *testing.T, component *components.Component) pipeline.Entry {
	t.Helper()
	d, err := component.Describe()
	if err != nil {
		t.Fatal(err)
	}
	return pipeline.Entry{Stage: d, Source: enums.StageSourcePanel, Component: component}
}

// stored lists what is stored over the configuration (PHP's named
// arguments order, disabled, enabled).
type stored struct {
	order, disabled, enabled []string
}

// layout is Pipelines::layout().
func layout(t *testing.T, configured []any, comps []*components.Component, s stored) *pipeline.Layout {
	t.Helper()
	var conf, builtins, panel []pipeline.Entry
	for _, stage := range configured {
		conf = append(conf, entry(stage))
	}
	for _, stage := range pipeline.BuiltinStages() {
		builtins = append(builtins, entry(stage))
	}
	for _, c := range comps {
		panel = append(panel, componentEntry(t, c))
	}
	l, err := pipeline.Arrange(conf, builtins, panel, pipeline.Stored{Order: s.order, Enabled: s.enabled, Disabled: s.disabled})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// component is Pipelines::component(): a component denying (or doing
// action to) /admin.
func component(t *testing.T, id int64, action enums.ComponentAction, name string) *components.Component {
	t.Helper()
	if name == "" {
		name = "Block admin"
	}
	if action == "" {
		action = enums.ComponentActionDeny
	}
	condition, err := components.NewCondition(enums.ConditionFieldPath, enums.ConditionOperatorPrefix, "/admin", "", false)
	if err != nil {
		t.Fatal(err)
	}
	c, err := components.NewComponent(name, "", enums.ComponentMatchAll, action, []*components.Condition{condition})
	if err == nil {
		c, err = c.WithID(id)
	}
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func ids(entries []pipeline.Entry) []string {
	out := []string{}
	for _, e := range entries {
		out = append(out, e.ID())
	}
	return out
}
