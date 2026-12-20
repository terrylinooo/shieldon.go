package pipeline

import (
	"context"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
)

// Trial (PHP PipelineTrial) is a dry run of the pipeline for a sample
// request, for the Components page's tester: which stage would decide,
// and why.
//
// Only the stages checked in memory run (enums.StageCostMemory: the IP,
// user agent and header rules, the honeypot and the probes, the components
// built in the panel, and an app's stage that says so), since they read
// the request alone and keep nothing. Every other stage is skipped rather
// than run: it would count the sample as a request, store a ban, or look
// up DNS. The result says which were skipped before the decision, as a
// real request could have been decided there.
type Trial struct {
	build func(Entry) (inspection.Stage, error)
}

// TrialResult is the outcome of a dry run: the step of every stage in
// order, the verdict, the stage that gave it ("" when every stage passed),
// and the stages skipped before it.
type TrialResult struct {
	Steps   []TrialStep
	Verdict *inspection.Verdict
	Stage   string
	Skipped []string
}

// NewTrial returns a dry run that builds the stage of an entry
// that may run with build.
func NewTrial(build func(Entry) (inspection.Stage, error)) *Trial {
	return &Trial{build: build}
}

// Run runs the layout on the sample visitor. An error from build or from a
// stage stops the run and is returned.
func (t *Trial) Run(ctx context.Context, layout *Layout, visitor *inspection.Visitor) (TrialResult, error) {
	var result TrialResult
	for _, entry := range layout.entries {
		id := entry.ID()
		switch {
		case result.Verdict != nil && entry.Enabled:
			result.Steps = append(result.Steps, TrialStep{Stage: id, Outcome: enums.TrialOutcomeNotReached})
		case !entry.Enabled:
			result.Steps = append(result.Steps, TrialStep{Stage: id, Outcome: enums.TrialOutcomeOff})
		case entry.Stage.Cost != enums.StageCostMemory:
			result.Steps = append(result.Steps, TrialStep{Stage: id, Outcome: enums.TrialOutcomeSkipped})
			result.Skipped = append(result.Skipped, id)
		default:
			stage, err := t.build(entry)
			if err != nil {
				return TrialResult{}, err
			}
			verdict, err := stage.Inspect(ctx, visitor)
			if err != nil {
				return TrialResult{}, err
			}
			if verdict == nil {
				result.Steps = append(result.Steps, TrialStep{Stage: id, Outcome: enums.TrialOutcomePassed})
				continue
			}
			result.Steps = append(result.Steps, TrialStep{Stage: id, Outcome: enums.TrialOutcomeDecided, Verdict: verdict})
			result.Verdict = verdict
			result.Stage = id
		}
	}
	if result.Verdict == nil {
		result.Verdict = inspection.Undecided()
	}
	return result, nil
}
