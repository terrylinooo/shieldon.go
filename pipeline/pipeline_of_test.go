package pipeline_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/pipeline"
)

// geoRule is a stage of the app's own.
type geoRule struct{}

func (geoRule) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

// typed is a stage whose type name (generic) is not a valid id.
type typed[T any] struct{}

func (typed[T]) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

// Go: the layout of a pipeline built in code is its stages, switched on,
// then the other built-in stages, switched off.
func TestLayoutOfAPipelineBuiltInCode(t *testing.T) {
	p := inspection.NewInspectionPipeline((*checks.IPRule)(nil), geoRule{}, (*filters.FrequencyFilter)(nil))
	l, err := pipeline.LayoutOf(p)
	if err != nil {
		t.Fatal(err)
	}
	app := inspection.TypeName(geoRule{})
	var on []string
	for _, e := range l.Enabled() {
		on = append(on, e.ID())
	}
	if !slices.Equal(on, []string{pipeline.IDIP, app, pipeline.IDFrequency}) || l.Stored() || len(l.Entries()) != len(pipeline.BuiltinStages())+1 {
		t.Fatalf("%v of %v", on, l.IDs())
	}
	if e, _ := l.Find(app); e.Source != enums.StageSourceApp || e.TypeName != app {
		t.Fatalf("%+v", e)
	}
	if e, _ := l.Find(pipeline.IDIP); e.Source != enums.StageSourceBuiltin {
		t.Fatalf("%+v", e)
	}
	if _, err := pipeline.LayoutOf(inspection.NewInspectionPipeline(typed[int]{})); !errors.Is(err, inspection.ErrInvalidArgument) {
		t.Fatal(err)
	}
}
