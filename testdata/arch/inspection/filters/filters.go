package filters

import (
	"context"

	"github.com/terrylinooo/shieldon.go/inspection"
)

var (
	_ inspection.DescribedStage = (*Pointer)(nil)
	_ inspection.Stage          = Value{}
)

type Pointer struct{}

func (*Pointer) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

type Value struct{}

func (Value) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

type Unasserted struct{}

func (*Unasserted) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

// helper is unexported: not a stage the pipeline is handed.
type helper struct{}

func (helper) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}
