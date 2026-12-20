package enums

// TrialOutcome is what happened to one stage in a dry run of the pipeline
// (pipeline.PipelineTrial).
type TrialOutcome string

const (
	// TrialOutcomeOff: switched off; it does not run.
	TrialOutcomeOff TrialOutcome = "off"
	// TrialOutcomeSkipped: not run, because it counts, stores or looks
	// something up, or says nothing of its cost.
	TrialOutcomeSkipped TrialOutcome = "skipped"
	// TrialOutcomePassed: run, and handed the request on.
	TrialOutcomePassed TrialOutcome = "passed"
	// TrialOutcomeDecided: run, and gave the verdict.
	TrialOutcomeDecided TrialOutcome = "decided"
	// TrialOutcomeNotReached: after the stage that decided; never reached.
	TrialOutcomeNotReached TrialOutcome = "not_reached"
)

// TrialOutcomes returns every TrialOutcome in declaration order.
func TrialOutcomes() []TrialOutcome {
	return []TrialOutcome{
		TrialOutcomeOff, TrialOutcomeSkipped, TrialOutcomePassed, TrialOutcomeDecided, TrialOutcomeNotReached,
	}
}

// ParseTrialOutcome returns the TrialOutcome whose value is s.
func ParseTrialOutcome(s string) (TrialOutcome, bool) { return parse(s, TrialOutcomes()) }
