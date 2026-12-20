package checks

import (
	"context"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// HeaderFragments is one entry of a HeaderRule's deny list: a header name
// and the fragments that deny it.
type HeaderFragments struct {
	Name      string
	Fragments []string
}

// HeaderRule denies requests by their headers.
//
//   - deny maps a header name to fragments; a header containing one of
//     them (case-insensitive) is denied.
//   - require lists headers every browser sends, such as Accept,
//     Accept-Language and Accept-Encoding (2.x strict mode); a request that
//     lacks one of them, or sends it blank, is denied.
type HeaderRule struct {
	deny    []HeaderFragments
	require []string
}

var _ inspection.DescribedStage = (*HeaderRule)(nil)

// NewHeaderRule returns the rule. deny is checked in its order; a name
// given twice (letter case aside) keeps its first place and its last
// fragments, as a PHP array does. It returns an error wrapping
// ErrInvalidArgument when a header name or fragment is blank.
func NewHeaderRule(deny []HeaderFragments, require []string) (*HeaderRule, error) {
	rule := &HeaderRule{}
	for _, entry := range deny {
		name, err := headerName(entry.Name)
		if err != nil {
			return nil, err
		}
		fragments, err := fragmentsFrom(entry.Fragments, "header")
		if err != nil {
			return nil, err
		}
		replaced := false
		for i := range rule.deny {
			if rule.deny[i].Name == name {
				rule.deny[i].Fragments, replaced = fragments, true
			}
		}
		if !replaced {
			rule.deny = append(rule.deny, HeaderFragments{Name: name, Fragments: fragments})
		}
	}
	for _, name := range require {
		lower, err := headerName(name)
		if err != nil {
			return nil, err
		}
		rule.require = append(rule.require, lower)
	}
	return rule, nil
}

// Describe says what the rule is.
func (*HeaderRule) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:          "header",
		Name:        "Headers",
		Description: "Denies a request when a header on the deny list contains one of its strings, or a required header is missing or blank. Header names and strings are compared without regard to letter case, and a string matches anywhere in the value, as plain text. Both lists are empty by default. Checked in memory.",
		Kind:        enums.StageKindRule,
		Verdicts:    []enums.Action{enums.ActionDeny},
		Cost:        enums.StageCostMemory,
		Settings:    []string{"rules.header."},
	}
}

// Inspect denies a listed header value or a missing required header.
func (r *HeaderRule) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	for _, entry := range r.deny {
		if value, ok := visitor.Header(entry.Name); ok {
			if _, found := findFragment(value, entry.Fragments); found {
				return inspection.Deny(enums.ReasonHeaderDenied, entry.Name, nil, nil), nil
			}
		}
	}
	for _, name := range r.require {
		if value, _ := visitor.Header(name); phpstr.Trim(value) == "" {
			return inspection.Deny(enums.ReasonHeaderDenied, "missing "+name, nil, nil), nil
		}
	}
	return nil, nil
}

func headerName(name string) (string, error) {
	if phpstr.Trim(name) == "" {
		return "", invalid("Header names must be non-blank strings.")
	}
	return phpstr.Lower(phpstr.Trim(name)), nil
}
