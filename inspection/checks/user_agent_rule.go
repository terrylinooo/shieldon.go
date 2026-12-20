package checks

import (
	"context"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// UserAgentRule denies user agents that contain a listed fragment
// (case-insensitive).
//
// Fragments are plain text, not regular expressions, so a list entry can
// never break or slow down matching. With denyEmpty, a missing or blank
// User-Agent is denied too (2.x strict mode).
type UserAgentRule struct {
	deny      []string
	denyEmpty bool
}

var _ inspection.DescribedStage = (*UserAgentRule)(nil)

// NewUserAgentRule returns the rule. It returns an error wrapping
// ErrInvalidArgument when a fragment is blank.
func NewUserAgentRule(deny []string, denyEmpty bool) (*UserAgentRule, error) {
	list, err := fragmentsFrom(deny, "user agent")
	if err != nil {
		return nil, err
	}
	return &UserAgentRule{deny: list, denyEmpty: denyEmpty}, nil
}

// Describe says what the rule is.
func (*UserAgentRule) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:          "user_agent",
		Name:        "User agents",
		Description: "Denies requests whose User-Agent contains a listed fragment (case-insensitive), and an empty one when that is on. Checked in memory.",
		Kind:        enums.StageKindRule,
		Verdicts:    []enums.Action{enums.ActionDeny},
		Cost:        enums.StageCostMemory,
		Settings:    []string{"rules.user_agent."},
	}
}

// Inspect denies a listed or (with denyEmpty) empty user agent.
func (r *UserAgentRule) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	userAgent := phpstr.Trim(visitor.UserAgent())
	if userAgent == "" {
		if r.denyEmpty {
			return inspection.Deny(enums.ReasonUserAgentDenied, "empty user agent", nil, nil), nil
		}
		return nil, nil
	}
	if match, ok := findFragment(userAgent, r.deny); ok {
		return inspection.Deny(enums.ReasonUserAgentDenied, match, nil, nil), nil
	}
	return nil, nil
}
