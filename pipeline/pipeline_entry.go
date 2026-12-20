package pipeline

import (
	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
)

// Entry (PHP PipelineEntry) is one stage of the pipeline as the Rule
// components page shows it: what it is, where it comes from, and whether
// it runs. A Go stage has its TypeName (inspection.TypeName, PHP's class);
// a component built in the panel its Component.
//
// Arrange checks each entry's description (inspection.NewStageDescription)
// and keeps it normalized.
type Entry struct {
	Stage     inspection.StageDescription
	Source    enums.StageSource
	Enabled   bool
	TypeName  string
	Component *components.Component
}

// ID returns the stage's id.
func (e Entry) ID() string { return e.Stage.ID }

// Switched returns the entry switched on or off.
func (e Entry) Switched(enabled bool) Entry {
	e.Enabled = enabled
	return e
}
