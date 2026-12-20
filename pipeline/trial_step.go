package pipeline

import (
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
)

// TrialStep is what one stage did in a dry run of the pipeline. Verdict is
// set for the stage that decided only.
type TrialStep struct {
	Stage   string
	Outcome enums.TrialOutcome
	Verdict *inspection.Verdict
}
