package inspection_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
)

// The first two cases of PHP StageDescriptionTest ("describes every
// built-in stage ..." and "gives every built-in stage an id of its own")
// are in inspection/checks (stages_test.go) for the stages of this stage of
// the port; their settings-schema half waits for the Firewall.

// PHP StageDescriptionTest: "describes a plain stage by its class"
func TestStageDescriptionDescribesAPlainStageByItsType(t *testing.T) {
	stage := inspection.ForType(`App\Firewall\GeoRule`)
	if stage.ID != `App\Firewall\GeoRule` || stage.Name != "GeoRule" || stage.Described() || stage.Kind != enums.StageKindCustom || stage.Blocks() {
		t.Fatalf("%+v", stage)
	}
	if inspection.ShortName("Plain") != "Plain" || inspection.ShortName("example.com/app/firewall.GeoRule") != "GeoRule" {
		t.Fatal("short name")
	}
}

// PHP StageDescriptionTest: "keeps each verdict once and says what the stage can do"
func TestStageDescriptionKeepsEachVerdictOnce(t *testing.T) {
	stage, err := inspection.NewStageDescription(inspection.StageDescription{
		ID: "geo", Name: "Countries", Verdicts: []enums.Action{enums.ActionDeny, enums.ActionDeny, enums.ActionQueue},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stage.Verdicts, []enums.Action{enums.ActionDeny, enums.ActionQueue}) || stage.Can(enums.ActionAllow) || !stage.Blocks() {
		t.Fatalf("%+v", stage)
	}
	if stage.Kind != enums.StageKindCustom || !stage.Described() {
		t.Fatalf("%+v", stage)
	}
}

// PHP StageDescriptionTest: "falls back to its own name and description where a language has none"
func TestStageDescriptionFallsBackToItsOwnNameAndDescription(t *testing.T) {
	stage := inspection.StageDescription{
		ID: "geo", Name: "Countries", Description: "Denies countries.",
		Translations: map[string]inspection.Translation{"zh_TW": {Name: "國家"}},
	}
	if got := stage.Localized("zh_TW"); got != (inspection.Translation{Name: "國家", Description: "Denies countries."}) {
		t.Fatalf("%+v", got)
	}
	if got := stage.Localized("ja"); got != (inspection.Translation{Name: "Countries", Description: "Denies countries."}) {
		t.Fatalf("%+v", got)
	}
}

// PHP StageDescriptionTest: "refuses an id, a name or a description that does not fit"
func TestStageDescriptionRefusesAnIDANameOrADescriptionThatDoesNotFit(t *testing.T) {
	for name, d := range map[string]inspection.StageDescription{
		"an id with a space":   {ID: "geo rule", Name: "Geo"},
		"an empty id":          {ID: "", Name: "Geo"},
		"a blank name":         {ID: "geo", Name: " "},
		"a long name":          {ID: "geo", Name: strings.Repeat("a", 101)},
		"a long description":   {ID: "geo", Name: "Geo", Description: strings.Repeat("a", 2001)},
		"a long name in runes": {ID: "geo", Name: strings.Repeat("國", 101)},
	} {
		if _, err := inspection.NewStageDescription(d); !errors.Is(err, inspection.ErrInvalidArgument) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := inspection.NewStageDescription(inspection.StageDescription{ID: "geo", Name: strings.Repeat("國", 100)}); err != nil {
		t.Fatal(err)
	}
}

type plainStage struct{}

func (plainStage) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

type describedStage struct{ plainStage }

func (describedStage) Describe() inspection.StageDescription {
	return inspection.StageDescription{ID: "described", Name: "Described"}
}

// Go: type names stand in for PHP class names.
func TestStageDescriptionDescribesAStageByItsTypeName(t *testing.T) {
	const pkg = "github.com/terrylinooo/shieldon.go/inspection_test."
	if got := inspection.TypeName(plainStage{}); got != pkg+"plainStage" {
		t.Fatal(got)
	}
	if got := inspection.TypeName(&plainStage{}); got != pkg+"plainStage" {
		t.Fatal(got)
	}
	if got := inspection.TypeName(stageFunc(nil)); got != pkg+"stageFunc" {
		t.Fatal(got)
	}
	if got := inspection.Describe(plainStage{}); got.ID != pkg+"plainStage" || got.Name != "plainStage" || got.Described() {
		t.Fatalf("%+v", got)
	}
	if got := inspection.Describe(describedStage{}); got.ID != "described" {
		t.Fatalf("%+v", got)
	}
	if !inspection.IsStageID("geo.v2-x_y") || inspection.IsStageID("Geo") || inspection.IsStageID(pkg+"plainStage") {
		t.Fatal("IsStageID")
	}
	if _, err := inspection.NewStageDescription(inspection.ForType(pkg + "plainStage")); err != nil {
		t.Fatal(err)
	}
}

type stageFunc func()

func (stageFunc) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

type unnamedStage []int

func (unnamedStage) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return nil, nil
}

// Go: a stage whose type has no package path, as a builtin kind, falls
// back to the type's own spelling.
func TestStageDescriptionTypeNameOfABuiltinKind(t *testing.T) {
	var stage inspection.Stage = struct{ unnamedStage }{}
	if got := inspection.TypeName(stage); !strings.HasPrefix(got, "struct {") {
		t.Fatal(got)
	}
}
