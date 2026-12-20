package enums

// StageSource is where a stage of the inspection pipeline comes from.
type StageSource string

const (
	// StageSourceBuiltin: one of Shieldon's own rules and filters.
	StageSourceBuiltin StageSource = "builtin"
	// StageSourceApp: a stage of the app's own, listed in the configured
	// stages.
	StageSourceApp StageSource = "app"
	// StageSourcePanel: a component built in the panel from conditions.
	StageSourcePanel StageSource = "panel"
)

// StageSources returns every StageSource in declaration order.
func StageSources() []StageSource {
	return []StageSource{StageSourceBuiltin, StageSourceApp, StageSourcePanel}
}

// ParseStageSource returns the StageSource whose value is s.
func ParseStageSource(s string) (StageSource, bool) { return parse(s, StageSources()) }
