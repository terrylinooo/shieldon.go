package components

import (
	"context"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
)

// Stage (PHP ComponentStage) runs a component built in the panel as a
// stage of the pipeline. A request that matches it gets the component's
// action, with the reason enums.ReasonCustomRule and the component's name
// as the detail, so the logs say which component decided. Anything else
// goes on to the next stage.
//
// Its conditions were checked and their ranges parsed when the Component
// was made, so inspecting costs only the comparisons.
type Stage struct {
	component *Component
}

var _ inspection.Stage = (*Stage)(nil)

// NewStage returns the stage that runs component.
func NewStage(component *Component) *Stage {
	return &Stage{component: component}
}

// Component returns the component it runs.
func (s *Stage) Component() *Component { return s.component }

// Inspect gives the component's action to a request that matches it, and
// nil to any other. It never fails.
func (s *Stage) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	if !s.component.Matches(visitor) {
		return nil, nil
	}
	name := s.component.name
	switch s.component.action {
	case enums.ComponentActionAllow:
		return inspection.Allow(enums.ReasonCustomRule, name), nil
	case enums.ComponentActionDeny:
		return inspection.Deny(enums.ReasonCustomRule, name, nil, nil), nil
	}
	// enums.ComponentActionChallenge, the only action left: NewComponent
	// refuses any other.
	return inspection.Challenge(enums.ReasonCustomRule, name, nil), nil
}
