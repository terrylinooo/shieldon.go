package actions

import (
	"context"

	"github.com/terrylinooo/shieldon.go/pipeline"
)

// ArrangePipeline is an administrator putting the stages of the pipeline
// in another order or switching some on or off (PHP ArrangePipeline; the
// panel's Rule components page).
//
// The new layout is judged first (pipeline.Judge): an order with an error
// is refused and nothing is stored. Otherwise only what differs from the
// configuration is stored, through UpdateSettings (Layout.ToSettings: the
// order when it moved, the stages switched on or off against the
// configuration), so every server reads it from the next request on and
// the configuration still decides everything else.
type ArrangePipeline struct {
	settings *UpdateSettings
}

// NewArrangePipeline returns the action.
func NewArrangePipeline(settings *UpdateSettings) *ArrangePipeline {
	return &ArrangePipeline{settings: settings}
}

// Arrange stores order (every stage id, once, in the new order) and
// disabled (the ids of the stages to switch off) over current, and
// returns the layout now in force and the judge's warnings. temporaryBans
// says whether temporary bans are on (for
// enums.OrderProblemStoredRulesOff).
//
// It returns a *pipeline.RefusedError when the judge finds an error, an
// error wrapping pipeline.ErrInvalidArgument when the order does not name
// every stage once, and the errors of UpdateSettings.Update.
func (a *ArrangePipeline) Arrange(ctx context.Context, current *pipeline.Layout, order, disabled []string, temporaryBans bool) (*pipeline.Layout, []pipeline.OrderFinding, error) {
	next, err := current.Rearranged(order, disabled)
	if err != nil {
		return nil, nil, err
	}
	findings := pipeline.Judge(next, temporaryBans)
	for _, finding := range findings {
		if finding.IsError() {
			return nil, nil, &pipeline.RefusedError{Findings: findings}
		}
	}
	stored := next.ToSettings()
	values := make(map[string]any, len(stored.Values))
	for key, ids := range stored.Values {
		values[key] = ids
	}
	if _, err := a.settings.Update(ctx, values, stored.Forget); err != nil {
		return nil, nil, err
	}
	return next, findings, nil
}
