package enums

// StageKind is what sort of stage of the inspection pipeline something is.
type StageKind string

const (
	// StageKindRule decides from what one request looks like.
	StageKindRule StageKind = "rule"
	// StageKindFilter counts requests per client over time and challenges
	// or queues those over a limit.
	StageKindFilter StageKind = "filter"
	// StageKindCustom is an app's own stage, or a component built in the
	// panel.
	StageKindCustom StageKind = "custom"
)

// StageKinds returns every StageKind in declaration order.
func StageKinds() []StageKind { return []StageKind{StageKindRule, StageKindFilter, StageKindCustom} }

// ParseStageKind returns the StageKind whose value is s.
func ParseStageKind(s string) (StageKind, bool) { return parse(s, StageKinds()) }
