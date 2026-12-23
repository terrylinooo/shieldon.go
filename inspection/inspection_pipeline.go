package inspection

import "context"

// InspectionPipeline runs stages in order until one returns a verdict.
//
// A visitor that passes every stage is allowed, undecided (Undecided): no
// stage said so.
//
// Its stages are fixed (NewInspectionPipeline), or resolved for each
// request (NewResolvedPipeline): pipeline.Catalog's Pipeline runs the
// stages the stored layout switches on, as the Rule components page
// arranges them.
type InspectionPipeline struct {
	stages   []Stage
	resolver StageResolver
}

// StageResolver gives the stages to run for a request, in order:
// pipeline.Catalog is one.
type StageResolver interface {
	ResolveStages(ctx context.Context) ([]Stage, error)
}

// NewInspectionPipeline returns a pipeline of the stages, in order.
func NewInspectionPipeline(stages ...Stage) *InspectionPipeline {
	return &InspectionPipeline{stages: append([]Stage(nil), stages...)}
}

// NewResolvedPipeline returns a pipeline that asks resolver for its stages
// on every Inspect and Reset, so a change of the stages is in force from
// the next request on. An error of the resolver stops Inspect and Reset
// and is returned.
func NewResolvedPipeline(resolver StageResolver) *InspectionPipeline {
	return &InspectionPipeline{resolver: resolver}
}

// Stages returns the stages, in order: none for a resolved pipeline,
// whose stages are its resolver's (ResolveStages).
func (p *InspectionPipeline) Stages() []Stage { return append([]Stage(nil), p.stages...) }

// Resolved reports whether the pipeline resolves its stages per request
// (NewResolvedPipeline).
func (p *InspectionPipeline) Resolved() bool { return p.resolver != nil }

func (p *InspectionPipeline) current(ctx context.Context) ([]Stage, error) {
	if p.resolver != nil {
		return p.resolver.ResolveStages(ctx)
	}
	return p.stages, nil
}

// Inspect runs the stages until one returns a verdict or an error.
func (p *InspectionPipeline) Inspect(ctx context.Context, visitor *Visitor) (*Verdict, error) {
	stages, err := p.current(ctx)
	if err != nil {
		return nil, err
	}
	for _, stage := range stages {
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
	stages, err := p.current(ctx)
	if err != nil {
		return err
	}
	for _, stage := range stages {
		if r, ok := stage.(Resettable); ok {
			if err := r.Reset(ctx, visitor); err != nil {
				return err
			}
		}
	}
	return nil
}
