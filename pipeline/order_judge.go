package pipeline

import "github.com/terrylinooo/shieldon.go/enums"

// Judge judges an order of the pipeline before it is stored, so the Rule
// components page refuses an order that breaks a promise and warns of one
// that is merely questionable (PHP OrderJudge::judge). Only the stages
// switched on count. A stage that does not describe itself is never
// judged: nothing is known of it.
//
// temporaryBans says whether challenged visitors are banned for a while
// (bans.temporary_seconds is set). The findings come errors first, then
// warnings, each in pipeline order; the slice is empty, not nil, when
// there are none.
//
// Generic rules, from what each stage says it does (its
// inspection.StageDescription: kind, verdicts, cost), whoever wrote it:
//
//   - AllowAfterFilter (error) / CustomAllowAfterFilter (warning): a stage
//     that can allow after a filter. An error for Shieldon's own stages, a
//     warning for a component or an app stage, which may mean it.
//   - DenyAfterFilter (warning): a stage that denies or challenges, not a
//     filter and not one that allows, after a filter.
//   - CostlyBeforeCheap (warning): a stage that looks up DNS and does not
//     allow before a stage checked in memory that denies.
//   - NothingEnabled (warning): every stage switched off.
//
// Rules on Shieldon's stages by id (the ID constants), each about what an
// administrator expects of them:
//
//   - ManualRulesShadowed (error): rule_list after a stage that denies or
//     challenges (not a filter), other than ip.
//   - BansSkipped (error) / CustomBansSkipped (warning): a stage that can
//     allow, other than ip, before rule_list: who it lets in skips the
//     manual and temporary bans. An error for Shieldon's own (the trusted
//     crawlers), a warning for a component or an app stage.
//   - AllowListShadowed (error): ip after a stage that denies or challenges
//     (not a filter), other than rule_list.
//   - BansOverAllowList (warning): rule_list before ip.
//   - CustomAllowBeforeIP (warning): a component or an app stage that can
//     allow before ip: who it lets in skips the IP deny list.
//   - CrawlersBlocked (warning): a stage that denies or challenges (not a
//     filter), other than ip, rule_list and a stage that asks for bans,
//     before trusted_bots.
//   - BanBeforeAllow (warning): a stage that asks for bans
//     (StageDescription.Bans, such as honeypot and probes) before a stage
//     that can allow, other than ip and rule_list (which find
//     AllowListShadowed and ManualRulesShadowed): who that stage lets in is
//     banned instead. It stands for CrawlersBlocked too.
//   - SessionLimitUnguarded (warning): session_limit without frequency
//     before it.
//   - StoredRulesOff (warning): rule_list switched off while temporary bans
//     are on.
//
// The warnings that loosen the firewall (CustomBansSkipped,
// CustomAllowBeforeIP, StoredRulesOff, NothingEnabled) are let through only
// with a recent password confirmation (enums.OrderProblem's
// NeedsConfirmation).
func Judge(layout *Layout, temporaryBans bool) []OrderFinding {
	enabled := layout.Enabled()
	position := map[string]int{}
	for index, entry := range enabled {
		position[entry.ID()] = index
	}
	before := func(index int, id string) bool {
		at, ok := position[id]
		return ok && index < at
	}

	var findings []OrderFinding
	if len(enabled) == 0 {
		findings = append(findings, OrderFinding{Problem: enums.OrderProblemNothingEnabled})
	}
	filter := ""
	frequency := false
	for index, entry := range enabled {
		stage := entry.Stage
		id := entry.ID()
		custom := entry.Source != enums.StageSourceBuiltin
		allows := stage.Can(enums.ActionAllow)
		blocker := stage.Kind != enums.StageKindFilter && stage.Blocks()
		find := func(problem enums.OrderProblem, other string) {
			findings = append(findings, OrderFinding{Problem: problem, Stage: id, Other: other})
		}

		if filter != "" && allows {
			find(pick(custom, enums.OrderProblemCustomAllowAfterFilter, enums.OrderProblemAllowAfterFilter), filter)
		} else if filter != "" && blocker {
			find(enums.OrderProblemDenyAfterFilter, filter)
		}
		if allows && id != IDIP && before(index, IDRuleList) {
			find(pick(custom, enums.OrderProblemCustomBansSkipped, enums.OrderProblemBansSkipped), IDRuleList)
		}
		if allows && custom && before(index, IDIP) {
			find(enums.OrderProblemCustomAllowBeforeIP, IDIP)
		}
		if blocker && !allows && !stage.Bans && id != IDIP && id != IDRuleList && before(index, IDTrustedBots) {
			find(enums.OrderProblemCrawlersBlocked, IDTrustedBots)
		}
		if allowing := allowAfter(enabled, index); stage.Bans && allowing != "" {
			find(enums.OrderProblemBanBeforeAllow, allowing)
		}
		if blocking := blockerBefore(enabled, index, IDIP); id == IDRuleList && blocking != "" {
			find(enums.OrderProblemManualRulesShadowed, blocking)
		}
		if id == IDRuleList && before(index, IDIP) {
			find(enums.OrderProblemBansOverAllowList, IDIP)
		}
		if blocking := blockerBefore(enabled, index, IDRuleList); id == IDIP && blocking != "" {
			find(enums.OrderProblemAllowListShadowed, blocking)
		}
		if cheaper := cheapDenyAfter(enabled, index); stage.Cost == enums.StageCostDNS && !allows && cheaper != "" {
			find(enums.OrderProblemCostlyBeforeCheap, cheaper)
		}
		if id == IDSessionLimit && !frequency {
			find(enums.OrderProblemSessionLimitUnguarded, IDFrequency)
		}
		frequency = frequency || id == IDFrequency
		if filter == "" && stage.Kind == enums.StageKindFilter {
			filter = id
		}
	}

	if _, configured := layout.Find(IDRuleList); temporaryBans && configured && !layout.IsEnabled(IDRuleList) {
		findings = append(findings, OrderFinding{Problem: enums.OrderProblemStoredRulesOff, Stage: IDRuleList})
	}

	sorted := make([]OrderFinding, 0, len(findings))
	for _, errorsFirst := range []bool{true, false} {
		for _, finding := range findings {
			if finding.IsError() == errorsFirst {
				sorted = append(sorted, finding)
			}
		}
	}
	return sorted
}

func pick(custom bool, ifCustom, otherwise enums.OrderProblem) enums.OrderProblem {
	if custom {
		return ifCustom
	}
	return otherwise
}

// blockerBefore returns the first stage before index that denies or
// challenges and is not a filter (filters are left to AllowAfterFilter),
// other than except and, when except is ip, other than a stage that can
// allow (left to BansSkipped); "" when there is none.
func blockerBefore(enabled []Entry, index int, except string) string {
	for _, entry := range enabled[:index] {
		if entry.ID() != except && entry.Stage.Kind != enums.StageKindFilter && entry.Stage.Blocks() &&
			!(except == IDIP && entry.Stage.Can(enums.ActionAllow)) {
			return entry.ID()
		}
	}
	return ""
}

// allowAfter returns the first stage after index that can allow, other
// than ip and rule_list; "" when there is none.
func allowAfter(enabled []Entry, index int) string {
	for _, entry := range enabled[index+1:] {
		if entry.Stage.Can(enums.ActionAllow) && entry.ID() != IDIP && entry.ID() != IDRuleList {
			return entry.ID()
		}
	}
	return ""
}

// cheapDenyAfter returns the first stage after index that is checked in
// memory and denies; "" when there is none.
func cheapDenyAfter(enabled []Entry, index int) string {
	for _, entry := range enabled[index+1:] {
		if entry.Stage.Cost == enums.StageCostMemory && entry.Stage.Kind != enums.StageKindFilter && entry.Stage.Can(enums.ActionDeny) {
			return entry.ID()
		}
	}
	return ""
}
