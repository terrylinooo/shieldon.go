package checks

import (
	"context"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// IPRule holds allow and deny lists of IP addresses and CIDR ranges, IPv4
// and IPv6.
//
// The allow list wins: an allowed visitor skips every later stage. With
// denyAll, every visitor not on the allow list is denied (2.x strict
// mode).
type IPRule struct {
	allow   ipnet.IPSet
	deny    ipnet.IPSet
	denyAll bool
}

var _ inspection.DescribedStage = (*IPRule)(nil)

// NewIPRule returns the rule. It returns an error wrapping
// ErrInvalidArgument when an entry is not a valid address or range.
func NewIPRule(allow, deny []string, denyAll bool) (*IPRule, error) {
	allowed, err := ipnet.NewIPSet(allow)
	if err != nil {
		return nil, invalidFrom(err)
	}
	denied, err := ipnet.NewIPSet(deny)
	if err != nil {
		return nil, invalidFrom(err)
	}
	return &IPRule{allow: allowed, deny: denied, denyAll: denyAll}, nil
}

// Describe says what the rule is.
func (*IPRule) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:          "ip",
		Name:        "IP addresses",
		Description: "Allows the addresses and ranges on its allow list, which then skip every later stage, and denies those on its deny list, or every address not allowed when that is on. Checked in memory.",
		Kind:        enums.StageKindRule,
		Verdicts:    []enums.Action{enums.ActionAllow, enums.ActionDeny},
		Cost:        enums.StageCostMemory,
		Settings:    []string{"rules.ip."},
	}
}

// Inspect allows, denies or passes the visitor.
func (r *IPRule) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	if match, ok := r.allow.Match(visitor.IP()); ok {
		return inspection.Allow(enums.ReasonIPAllowed, match), nil
	}
	if match, ok := r.deny.Match(visitor.IP()); ok {
		return inspection.Deny(enums.ReasonIPDenied, match, nil, nil), nil
	}
	if r.denyAll {
		return inspection.Deny(enums.ReasonIPDenied, "not on the allow list", nil, nil), nil
	}
	return nil, nil
}
