package checks_test

import (
	"reflect"
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
)

// PHP StageDescriptionTest: "describes every built-in stage with its own id, kind, verdicts, cost and options"
// PHP StageDescriptionTest: "gives every built-in stage an id of its own"
//
// Each built-in stage describes itself with a valid description, under the
// id, kind and cost PHP gives it. That each settings prefix names settings
// there are waits for the settings schema (stage 4); pipeline.BuiltinStages
// and IsBuiltin are checked in pipeline/pipeline_layout_test.go.
func TestEveryBuiltInStageDescribesItself(t *testing.T) {
	stages := []struct {
		stage inspection.DescribedStage
		id    string
		kind  enums.StageKind
		cost  enums.StageCost
	}{
		{(*checks.IPRule)(nil), "ip", enums.StageKindRule, enums.StageCostMemory},
		{(*checks.RuleListRule)(nil), "rule_list", enums.StageKindRule, enums.StageCostDatabase},
		{(*checks.TrustedBotRule)(nil), "trusted_bots", enums.StageKindRule, enums.StageCostDNS},
		{(*checks.HoneypotRule)(nil), "honeypot", enums.StageKindRule, enums.StageCostMemory},
		{(*checks.ProbeRule)(nil), "probes", enums.StageKindRule, enums.StageCostMemory},
		{(*checks.UserAgentRule)(nil), "user_agent", enums.StageKindRule, enums.StageCostMemory},
		{(*checks.HeaderRule)(nil), "header", enums.StageKindRule, enums.StageCostMemory},
		{(*checks.RDNSRule)(nil), "rdns", enums.StageKindRule, enums.StageCostDNS},
		{(*filters.FrequencyFilter)(nil), "frequency", enums.StageKindFilter, enums.StageCostCounters},
		{(*filters.CookieFilter)(nil), "cookie", enums.StageKindFilter, enums.StageCostCounters},
		{(*filters.RefererFilter)(nil), "referer", enums.StageKindFilter, enums.StageCostCounters},
		{(*filters.SessionLimitFilter)(nil), "session_limit", enums.StageKindFilter, enums.StageCostCounters},
		{(*filters.MultiSessionFilter)(nil), "multi_session", enums.StageKindFilter, enums.StageCostCounters},
	}
	seen := map[string]bool{}
	for _, c := range stages {
		d := c.stage.Describe()
		if !inspection.IsStageID(d.ID) || d.ID != c.id || d.Kind != c.kind || d.Cost != c.cost || seen[d.ID] {
			t.Errorf("%s: %+v", c.id, d)
		}
		seen[d.ID] = true
		valid, err := inspection.NewStageDescription(d)
		if err != nil || !reflect.DeepEqual(valid, d) {
			t.Errorf("%s: %v", c.id, err)
		}
		if d.Name == "" || d.Description == "" || len(d.Verdicts) == 0 || len(d.Settings) == 0 || !d.Described() {
			t.Errorf("%s: incomplete", c.id)
		}
		if !reflect.DeepEqual(inspection.Describe(c.stage), d) {
			t.Errorf("%s: Describe", c.id)
		}
	}
}
