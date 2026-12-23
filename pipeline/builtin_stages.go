package pipeline

import (
	"slices"

	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
)

// The ids of the built-in stages (BuiltinStages).
const (
	IDIP           = "ip"
	IDRuleList     = "rule_list"
	IDTrustedBots  = "trusted_bots"
	IDHoneypot     = "honeypot"
	IDProbes       = "probes"
	IDUserAgent    = "user_agent"
	IDHeader       = "header"
	IDRDNS         = "rdns"
	IDFrequency    = "frequency"
	IDCookie       = "cookie"
	IDReferer      = "referer"
	IDMultiSession = "multi_session"
	IDSessionLimit = "session_limit"
)

// BuiltinStages returns Shieldon's own stages, as nil pointers of their
// types (whose Describe needs no receiver), in the order they make sense
// in: the rules that allow first, then the honeypot and the scanner probes
// (which ban, so they wait for every stage that allows), the cheap rules
// that deny, the DNS rule, and the filters. A built-in stage the
// configuration leaves out is still offered on the Rule components page,
// switched off, at its place in this order.
//
// PHP BuiltinStages::CLASSES; the slice is fresh on every call.
func BuiltinStages() []inspection.DescribedStage {
	return []inspection.DescribedStage{
		(*checks.IPRule)(nil),
		(*checks.RuleListRule)(nil),
		(*checks.TrustedBotRule)(nil),
		(*checks.HoneypotRule)(nil),
		(*checks.ProbeRule)(nil),
		(*checks.UserAgentRule)(nil),
		(*checks.HeaderRule)(nil),
		(*checks.RDNSRule)(nil),
		(*filters.FrequencyFilter)(nil),
		(*filters.CookieFilter)(nil),
		(*filters.RefererFilter)(nil),
		(*filters.MultiSessionFilter)(nil),
		(*filters.SessionLimitFilter)(nil),
	}
}

// IsBuiltin reports whether typeName (inspection.TypeName) names one of
// BuiltinStages.
func IsBuiltin(typeName string) bool {
	return slices.ContainsFunc(BuiltinStages(), func(stage inspection.DescribedStage) bool {
		return inspection.TypeName(stage) == typeName
	})
}
