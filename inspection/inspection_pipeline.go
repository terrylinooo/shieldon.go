package inspection

import "context"

// InspectionPipeline runs stages in order until one returns a verdict.
//
// A visitor that passes every stage is allowed, undecided (Undecided): no
// stage said so.
type InspectionPipeline struct {
	stages []Stage
}

// NewInspectionPipeline returns a pipeline of the stages, in order.
func NewInspectionPipeline(stages ...Stage) *InspectionPipeline {
	return &InspectionPipeline{stages: append([]Stage(nil), stages...)}
}

// Stages returns the stages, in order.
func (p *InspectionPipeline) Stages() []Stage { return append([]Stage(nil), p.stages...) }

// Inspect runs the stages until one returns a verdict or an error.
func (p *InspectionPipeline) Inspect(ctx context.Context, visitor *Visitor) (*Verdict, error) {
	for _, stage := range p.stages {
		verdict, err := stage.Inspect(ctx, visitor)
		if err != nil {
			return nil, err
		}
		if verdict != nil {
			return verdict, nil
		}
	}
	return Undecided(), nil
}

// Reset resets the counts every Resettable stage keeps for the visitor,
// after they passed a challenge. Other stages are left as they are. The
// first error stops the reset and is returned.
func (p *InspectionPipeline) Reset(ctx context.Context, visitor *Visitor) error {
	for _, stage := range p.stages {
		if r, ok := stage.(Resettable); ok {
			if err := r.Reset(ctx, visitor); err != nil {
				return err
			}
		}
	}
	return nil
}
