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

// f is a finding as the PHP tests write it: problem, stage, other ("" for
// null).
type f [3]string

// judged returns the findings when only stages are on, in that order:
// types and descriptions are configured, components built in the panel.
func judged(t *testing.T, stages []any, temporaryBans bool) []f {
	t.Helper()
	var comps []*components.Component
	var configured []any
	var on []string
	for _, stage := range stages {
		switch s := stage.(type) {
		case *components.Component:
			comps = append(comps, s)
			id, _ := s.StageID()
			on = append(on, id)
		default:
			configured = append(configured, s)
			on = append(on, entry(s).ID())
		}
	}
	l := layout(t, configured, comps, stored{})
	var off []string
	for _, id := range l.IDs() {
		if !slices.Contains(on, id) {
			off = append(off, id)
		}
	}
	rearranged, err := l.Rearranged(slices.Concat(on, off), off)
	if err != nil {
		t.Fatal(err)
	}
	out := []f{}
	for _, finding := range pipeline.Judge(rearranged, temporaryBans) {
		out = append(out, f{string(finding.Problem), finding.Stage, finding.Other})
	}
	return out
}

func expectFindings(t *testing.T, got, want []f) {
	t.Helper()
	if want == nil {
		want = []f{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func partners() inspection.StageDescription {
	return inspection.StageDescription{ID: "app.partners", Name: "Partners", Kind: enums.StageKindRule, Verdicts: []enums.Action{enums.ActionAllow}, Cost: enums.StageCostMemory}
}

// PHP OrderJudgeTest: "finds nothing wrong with the default order"
func TestFindsNothingWrongWithTheDefaultOrder(t *testing.T) {
	l := layout(t, []any{ipRule, ruleListRule, trustedBotRule, honeypotRule, userAgentRule, headerRule, frequency}, nil, stored{})
	if got := pipeline.Judge(l, true); got == nil || len(got) != 0 {
		t.Fatal(got)
	}
}

// PHP OrderJudgeTest: "refuses a stage that allows after a filter"
func TestRefusesAStageThatAllowsAfterAFilter(t *testing.T) {
	for _, c := range []struct {
		name  string
		stage any
		id    string
	}{
		{"the IP rule", ipRule, "ip"},
		{"the stored rules", ruleListRule, "rule_list"},
		{"trusted crawlers", trustedBotRule, "trusted_bots"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := judged(t, []any{frequency, c.stage}, false); !slices.Contains(got, f{"allow_after_filter", c.id, "frequency"}) {
				t.Fatal(got)
			}
		})
	}
}

// PHP OrderJudgeTest: "only warns of a component or an app stage that allows after a filter, which may be meant"
func TestOnlyWarnsOfACustomStageThatAllowsAfterAFilter(t *testing.T) {
	// Count everyone, let the API past the cookie check, then check the cookie.
	expectFindings(t, judged(t, []any{frequency, component(t, 4, enums.ComponentActionAllow, ""), cookie}, false), []f{{"custom_allow_after_filter", "component:4", "frequency"}})
	expectFindings(t, judged(t, []any{frequency, partners()}, false), []f{{"custom_allow_after_filter", "app.partners", "frequency"}})
	if enums.OrderProblemCustomAllowAfterFilter.Severity() != enums.FindingSeverityWarning {
		t.Fatal("severity")
	}
}

// PHP OrderJudgeTest: "refuses the stored rules after a rule that blocks, other than the IP rule"
func TestRefusesTheStoredRulesAfterARuleThatBlocks(t *testing.T) {
	expectFindings(t, judged(t, []any{ipRule, userAgentRule, ruleListRule}, false), []f{{"manual_rules_shadowed", "rule_list", "user_agent"}})
	expectFindings(t, judged(t, []any{ipRule, component(t, 2, "", ""), ruleListRule}, false), []f{{"manual_rules_shadowed", "rule_list", "component:2"}})
	expectFindings(t, judged(t, []any{ipRule, ruleListRule}, false), nil)
}

// PHP OrderJudgeTest: "refuses a built-in stage that allows before the stored rules, which lets banned addresses in"
func TestRefusesABuiltInStageThatAllowsBeforeTheStoredRules(t *testing.T) {
	expectFindings(t, judged(t, []any{trustedBotRule, ruleListRule}, false), []f{{"bans_skipped", "trusted_bots", "rule_list"}})
}

// PHP OrderJudgeTest: "warns of a component or an app stage that allows before the stored rules"
func TestWarnsOfACustomStageThatAllowsBeforeTheStoredRules(t *testing.T) {
	expectFindings(t, judged(t, []any{ipRule, component(t, 1, enums.ComponentActionAllow, ""), ruleListRule}, false), []f{{"custom_bans_skipped", "component:1", "rule_list"}})
	expectFindings(t, judged(t, []any{ipRule, partners(), ruleListRule}, false), []f{{"custom_bans_skipped", "app.partners", "rule_list"}})
	expectFindings(t, judged(t, []any{ipRule, ruleListRule, component(t, 1, enums.ComponentActionAllow, "")}, false), nil)
}

// PHP OrderJudgeTest: "warns of a component or an app stage that allows before the IP rule, which skips its deny list"
func TestWarnsOfACustomStageThatAllowsBeforeTheIPRule(t *testing.T) {
	expectFindings(t, judged(t, []any{component(t, 1, enums.ComponentActionAllow, ""), ipRule}, false), []f{{"custom_allow_before_ip", "component:1", "ip"}})
}

// PHP OrderJudgeTest: "refuses the IP rule after a rule that blocks, other than the stored rules"
func TestRefusesTheIPRuleAfterARuleThatBlocks(t *testing.T) {
	expectFindings(t, judged(t, []any{headerRule, ipRule}, false), []f{{"allow_list_shadowed", "ip", "header"}})
}

// PHP OrderJudgeTest: "warns of the stored rules before the IP rule, where a ban wins over the allow list"
func TestWarnsOfTheStoredRulesBeforeTheIPRule(t *testing.T) {
	expectFindings(t, judged(t, []any{ruleListRule, ipRule}, false), []f{{"bans_over_allow_list", "rule_list", "ip"}})
}

// PHP OrderJudgeTest: "warns of a stage that blocks before the trusted crawlers"
func TestWarnsOfAStageThatBlocksBeforeTheTrustedCrawlers(t *testing.T) {
	expectFindings(t, judged(t, []any{ipRule, ruleListRule, userAgentRule, component(t, 3, enums.ComponentActionChallenge, ""), trustedBotRule}, false), []f{
		{"crawlers_blocked", "user_agent", "trusted_bots"},
		{"crawlers_blocked", "component:3", "trusted_bots"},
	})
	expectFindings(t, judged(t, []any{ipRule, ruleListRule, trustedBotRule, userAgentRule}, false), nil)
}

// PHP OrderJudgeTest: "warns of the honeypot before a stage that allows, once"
func TestWarnsOfTheHoneypotBeforeAStageThatAllowsOnce(t *testing.T) {
	// Before the trusted crawlers: this finding, not crawlers_blocked as well.
	expectFindings(t, judged(t, []any{ipRule, ruleListRule, honeypotRule, trustedBotRule}, false), []f{{"ban_before_allow", "honeypot", "trusted_bots"}})
	if got := judged(t, []any{ipRule, ruleListRule, honeypotRule, component(t, 5, enums.ComponentActionAllow, ""), trustedBotRule}, false); !slices.Contains(got, f{"ban_before_allow", "honeypot", "component:5"}) {
		t.Fatal(got)
	}
	expectFindings(t, judged(t, []any{ipRule, ruleListRule, trustedBotRule, honeypotRule, partners()}, false), []f{{"ban_before_allow", "honeypot", "app.partners"}})
	expectFindings(t, judged(t, []any{ipRule, ruleListRule, trustedBotRule, partners(), honeypotRule}, false), nil)
	if enums.OrderProblemBanBeforeAllow.Severity() != enums.FindingSeverityWarning || enums.OrderProblemBanBeforeAllow.NeedsConfirmation() {
		t.Fatal("ban_before_allow")
	}
}

// PHP OrderJudgeTest: "warns of an app stage that asks for bans before a stage that allows, as of the honeypot"
func TestWarnsOfAnAppStageThatAsksForBansBeforeAStageThatAllows(t *testing.T) {
	tarpit := inspection.StageDescription{ID: "app.tarpit", Name: "Tarpit", Kind: enums.StageKindRule, Verdicts: []enums.Action{enums.ActionDeny}, Cost: enums.StageCostMemory, Bans: true}
	blocker := inspection.StageDescription{ID: "app.blocker", Name: "Blocker", Kind: enums.StageKindRule, Verdicts: []enums.Action{enums.ActionDeny}, Cost: enums.StageCostMemory}
	expectFindings(t, judged(t, []any{ipRule, ruleListRule, tarpit, trustedBotRule}, false), []f{{"ban_before_allow", "app.tarpit", "trusted_bots"}})
	// A stage that only denies is told it blocks the crawlers instead.
	expectFindings(t, judged(t, []any{ipRule, ruleListRule, blocker, trustedBotRule}, false), []f{{"crawlers_blocked", "app.blocker", "trusted_bots"}})
	if !honeypotRule.Describe().Bans || trustedBotRule.Describe().Bans {
		t.Fatal("bans")
	}
}

// PHP OrderJudgeTest: "refuses the honeypot before the allow list or the stored rules"
func TestRefusesTheHoneypotBeforeTheAllowListOrTheStoredRules(t *testing.T) {
	expectFindings(t, judged(t, []any{honeypotRule, ipRule, ruleListRule}, false), []f{
		{"allow_list_shadowed", "ip", "honeypot"},
		{"manual_rules_shadowed", "rule_list", "honeypot"},
	})
	expectFindings(t, judged(t, []any{ipRule, honeypotRule, ruleListRule}, false), []f{{"manual_rules_shadowed", "rule_list", "honeypot"}})
}

// PHP OrderJudgeTest: "warns of the honeypot below a filter or a DNS rule"
func TestWarnsOfTheHoneypotBelowAFilterOrADNSRule(t *testing.T) {
	expectFindings(t, judged(t, []any{ipRule, frequency, honeypotRule}, false), []f{{"deny_after_filter", "honeypot", "frequency"}})
	expectFindings(t, judged(t, []any{ipRule, rdnsRule, honeypotRule}, false), []f{{"costly_before_cheap", "rdns", "honeypot"}})
}

// PHP OrderJudgeTest: "warns of a stage that denies or challenges after a filter"
func TestWarnsOfAStageThatDeniesOrChallengesAfterAFilter(t *testing.T) {
	expectFindings(t, judged(t, []any{ipRule, frequency, component(t, 2, "", "")}, false), []f{{"deny_after_filter", "component:2", "frequency"}})
	expectFindings(t, judged(t, []any{ipRule, frequency, component(t, 2, enums.ComponentActionChallenge, "")}, false), []f{{"deny_after_filter", "component:2", "frequency"}})
}

// PHP OrderJudgeTest: "warns of a DNS rule before a cheaper rule that denies"
func TestWarnsOfADNSRuleBeforeACheaperRuleThatDenies(t *testing.T) {
	expectFindings(t, judged(t, []any{rdnsRule, userAgentRule}, false), []f{{"costly_before_cheap", "rdns", "user_agent"}})
	expectFindings(t, judged(t, []any{userAgentRule, rdnsRule}, false), nil)
	// The crawler rule allows, so it belongs early whatever it costs.
	expectFindings(t, judged(t, []any{trustedBotRule, userAgentRule}, false), nil)
}

// PHP OrderJudgeTest: "warns of the online limit without the frequency filter before it"
func TestWarnsOfTheOnlineLimitWithoutTheFrequencyFilterBeforeIt(t *testing.T) {
	expectFindings(t, judged(t, []any{sessionLimit, frequency}, false), []f{{"session_limit_unguarded", "session_limit", "frequency"}})
	expectFindings(t, judged(t, []any{frequency, sessionLimit}, false), nil)
}

// PHP OrderJudgeTest: "warns when the stored rules are off while temporary bans are on"
func TestWarnsWhenTheStoredRulesAreOffWhileTemporaryBansAreOn(t *testing.T) {
	expectFindings(t, judged(t, []any{ipRule}, true), []f{{"stored_rules_off", "rule_list", ""}})
	expectFindings(t, judged(t, []any{ipRule}, false), nil)
	// Go: a layout without the stored rules at all has nothing to warn of.
	l, err := pipeline.Arrange([]pipeline.Entry{entry(ipRule)}, nil, nil, pipeline.Stored{})
	if err != nil {
		t.Fatal(err)
	}
	if got := pipeline.Judge(l, true); len(got) != 0 {
		t.Fatal(got)
	}
}

// PHP OrderJudgeTest: "asks for a confirmation only for an order that opens the site up"
func TestAsksForAConfirmationOnlyForAnOrderThatOpensTheSiteUp(t *testing.T) {
	var confirm []enums.OrderProblem
	for _, problem := range enums.OrderProblems() {
		if problem.NeedsConfirmation() {
			confirm = append(confirm, problem)
		}
	}
	want := []enums.OrderProblem{enums.OrderProblemCustomBansSkipped, enums.OrderProblemCustomAllowBeforeIP, enums.OrderProblemStoredRulesOff, enums.OrderProblemNothingEnabled}
	if !reflect.DeepEqual(confirm, want) {
		t.Fatal(confirm)
	}
}

// PHP OrderJudgeTest: "warns when every stage is off"
func TestWarnsWhenEveryStageIsOff(t *testing.T) {
	l := layout(t, []any{ipRule}, nil, stored{})
	off, err := l.Rearranged(l.IDs(), l.IDs())
	if err != nil {
		t.Fatal(err)
	}
	if got := pipeline.Judge(off, false); !reflect.DeepEqual(got, []pipeline.OrderFinding{{Problem: enums.OrderProblemNothingEnabled}}) {
		t.Fatal(got)
	}
}

// PHP OrderJudgeTest: "judges an app stage by what it says it does, and leaves a plain one alone"
func TestJudgesAnAppStageByWhatItSaysItDoesAndLeavesAPlainOneAlone(t *testing.T) {
	counter := inspection.StageDescription{ID: "quota", Name: "Quota", Kind: enums.StageKindFilter, Verdicts: []enums.Action{enums.ActionChallenge}, Cost: enums.StageCostCounters}
	expectFindings(t, judged(t, []any{counter, ipRule}, false), []f{{"allow_after_filter", "ip", "quota"}})
	expectFindings(t, judged(t, []any{plainStage{}, ipRule}, false), nil)
}

// PHP OrderJudgeTest: "lists errors before warnings"
func TestListsErrorsBeforeWarnings(t *testing.T) {
	expectFindings(t, judged(t, []any{frequency, userAgentRule, ipRule}, false), []f{
		{"allow_after_filter", "ip", "frequency"},
		{"allow_list_shadowed", "ip", "user_agent"},
		{"deny_after_filter", "user_agent", "frequency"},
	})
	if enums.OrderProblemAllowListShadowed.Severity() != enums.FindingSeverityError ||
		enums.OrderProblemDenyAfterFilter.Severity() != enums.FindingSeverityWarning ||
		(pipeline.OrderFinding{Problem: enums.OrderProblemCostlyBeforeCheap}).IsError() {
		t.Fatal("severity")
	}
}

// PHP OrderJudgeTest: "only judges the stages that are on"
func TestOnlyJudgesTheStagesThatAreOn(t *testing.T) {
	// The frequency filter comes first but is off.
	l := layout(t, []any{ipRule, frequency}, nil, stored{})
	var off []string
	for _, id := range l.IDs() {
		if id != "ip" {
			off = append(off, id)
		}
	}
	order := []string{"frequency", "ip"}
	for _, id := range off {
		if id != "frequency" {
			order = append(order, id)
		}
	}
	rearranged, err := l.Rearranged(order, off)
	if err != nil {
		t.Fatal(err)
	}
	if got := pipeline.Judge(rearranged, false); len(got) != 0 {
		t.Fatal(got)
	}
}

// Go (PHP PipelineRefused): the refusal lists the errors, with their
// stages, and keeps every finding.
func TestPipelineRefusedListsTheErrors(t *testing.T) {
	findings := []pipeline.OrderFinding{
		{Problem: enums.OrderProblemAllowAfterFilter, Stage: "ip", Other: "frequency"},
		{Problem: enums.OrderProblemDenyAfterFilter, Stage: "user_agent", Other: "frequency"},
		{Problem: enums.OrderProblemManualRulesShadowed, Stage: "rule_list"},
		{Problem: enums.OrderProblemBansSkipped},
	}
	err := &pipeline.RefusedError{Findings: findings}
	if err.Error() != "This order of the pipeline is refused: allow_after_filter (ip), manual_rules_shadowed (rule_list), bans_skipped." {
		t.Fatal(err.Error())
	}
	if !errors.Is(err, pipeline.ErrInvalidArgument) || len(err.Findings) != 4 {
		t.Fatal("wrap")
	}
}
