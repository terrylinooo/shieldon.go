package inspection

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

const (
	// MaxStageName is the longest name, in characters.
	MaxStageName = 100
	// MaxStageDescription is the longest description, in characters.
	MaxStageDescription = 2000
)

var (
	// stageID is the id a DescribedStage may take: lower case letters,
	// digits, "_", "." and "-", starting with a letter. Type names and
	// "component:" ids stay apart from it.
	stageID = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)
	// anyStageID is any id of the pipeline: a DescribedStage's, a type
	// name (PHP: a class name; Go adds "/" for package paths), or
	// "component:<n>".
	anyStageID = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.:\\/-]{0,190}$`)
)

// Translation is a stage's name and description in one language; an empty
// field falls back to the stage's own.
type Translation struct {
	Name        string
	Description string
}

// StageDescription is what a stage of the inspection pipeline is: its id,
// its name and an explanation for people, and what the order judge needs
// to know about it (its kind, the verdicts it can return and its cost).
//
// A stage that does not describe itself (a plain Stage) gets ForType: its
// type name as id and name, and nothing known about what it does.
type StageDescription struct {
	ID          string
	Name        string
	Description string
	// Kind is enums.StageKindCustom when empty.
	Kind enums.StageKind
	// Verdicts are the actions the stage can return.
	Verdicts []enums.Action
	// Cost is "" when unknown (PHP null).
	Cost enums.StageCost
	// Settings are the settings the stage reads, as prefixes of their keys
	// ("rules.ip."); the panel shows them on the stage's card.
	Settings []string
	// Translations are the name and description in other languages, by
	// locale ("zh_TW").
	Translations map[string]Translation
	// Plain is true for a plain Stage (ForType): nothing is known about its
	// verdicts and cost. PHP's $described is its opposite.
	Plain bool
	// Bans says whether its denies may ask the Firewall to ban the visitor
	// (Deny with a BanRequest), which the order check warns about below a
	// stage that can allow.
	Bans bool
}

// NewStageDescription checks d and returns it normalized: Kind defaults to
// enums.StageKindCustom and each verdict is kept once, in order. It returns
// an error wrapping ErrInvalidArgument when the id, the name or the
// description does not fit.
func NewStageDescription(d StageDescription) (StageDescription, error) {
	if !anyStageID.MatchString(d.ID) {
		return StageDescription{}, invalid(`"%s" is not a stage id: use letters, digits, "_", ".", ":", "\" and "-".`, d.ID)
	}
	if phpstr.Trim(d.Name) == "" || utf8.RuneCountInString(d.Name) > MaxStageName || utf8.RuneCountInString(d.Description) > MaxStageDescription {
		return StageDescription{}, invalid(`Stage "%s" needs a name of at most %d characters and a description of at most %d.`, d.ID, MaxStageName, MaxStageDescription)
	}
	if d.Kind == "" {
		d.Kind = enums.StageKindCustom
	}
	var verdicts []enums.Action
	for _, verdict := range d.Verdicts {
		if !slices.Contains(verdicts, verdict) {
			verdicts = append(verdicts, verdict)
		}
	}
	d.Verdicts = verdicts
	return d, nil
}

// IsStageID reports whether id is one a DescribedStage may take: lower
// case letters, digits, "_", "." and "-", starting with a letter, 64 at
// most.
func IsStageID(id string) bool { return stageID.MatchString(id) }

// ForType returns what is known of a plain Stage: its type name as id
// ("example.com/app/firewall.GeoRule") and its short name as name.
func ForType(name string) StageDescription {
	return StageDescription{ID: name, Name: ShortName(name), Kind: enums.StageKindCustom, Plain: true}
}

// ShortName returns a type name without its package: what follows the
// last "\", "/" or ".".
func ShortName(name string) string {
	if i := strings.LastIndexAny(name, `\/.`); i >= 0 {
		return name[i+1:]
	}
	return name
}

// TypeName returns the qualified name of the stage's type, a pointer's
// element type for a pointer: "example.com/app/firewall.GeoRule".
func TypeName(stage Stage) string {
	t := reflect.TypeOf(stage)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.PkgPath() == "" {
		return t.String()
	}
	return t.PkgPath() + "." + t.Name()
}

// Describe returns the stage's own description when it is a
// DescribedStage, and ForType(TypeName(stage)) otherwise.
func Describe(stage Stage) StageDescription {
	if d, ok := stage.(DescribedStage); ok {
		return d.Describe()
	}
	return ForType(TypeName(stage))
}

// Described reports whether the stage described itself (PHP $described).
func (d StageDescription) Described() bool { return !d.Plain }

// Can reports whether the stage can return action.
func (d StageDescription) Can(action enums.Action) bool { return slices.Contains(d.Verdicts, action) }

// Blocks reports whether it can deny, challenge or queue a visitor.
func (d StageDescription) Blocks() bool {
	return d.Can(enums.ActionDeny) || d.Can(enums.ActionChallenge) || d.Can(enums.ActionQueue)
}

// Localized returns the name and the description in locale, falling back
// to their own.
func (d StageDescription) Localized(locale string) Translation {
	t := d.Translations[locale]
	if t.Name == "" {
		t.Name = d.Name
	}
	if t.Description == "" {
		t.Description = d.Description
	}
	return t
}

// IsAnyStageID reports whether id may name a stage of the pipeline (PHP
// StageDescription::ANY_ID): a DescribedStage's id, a type name, or
// "component:<n>". The settings that store the pipeline's order and
// switches hold only such ids.
func IsAnyStageID(id string) bool { return anyStageID.MatchString(id) }
