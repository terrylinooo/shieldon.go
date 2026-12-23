package pipeline

import (
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
)

// LayoutOf returns the layout of a pipeline the app built in code
// (inspection.NewInspectionPipeline): its stages, in their order and
// switched on, as the configured ones (a built-in by its type, any other
// stage as the app's, described by inspection.Describe), then every
// other built-in stage, switched off; nothing stored over them, and no
// component built in the panel. It is what the admin panel shows of a
// running firewall (panel.Firewall.Pipeline):
//
//	opts.Firewall.Pipeline = func(context.Context) (*pipeline.Layout, error) {
//		return pipeline.LayoutOf(p)
//	}
//
// It returns Arrange's error for a stage whose description does not fit.
func LayoutOf(p *inspection.InspectionPipeline) (*Layout, error) {
	var configured, builtins []Entry
	for _, stage := range BuiltinStages() {
		builtins = append(builtins, Entry{Stage: stage.Describe(), Source: enums.StageSourceBuiltin, TypeName: inspection.TypeName(stage)})
	}
	for _, stage := range p.Stages() {
		name := inspection.TypeName(stage)
		source := enums.StageSourceApp
		if IsBuiltin(name) {
			source = enums.StageSourceBuiltin
		}
		configured = append(configured, Entry{Stage: inspection.Describe(stage), Source: source, TypeName: name})
	}
	return Arrange(configured, builtins, nil, Stored{})
}
