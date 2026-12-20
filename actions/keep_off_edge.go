package actions

import (
	"context"
	"time"

	"github.com/terrylinooo/shieldon.go/edge"
)

// NeverBlockSetting is the run-time setting KeepOffEdge adds to.
const NeverBlockSetting = "edge.never_block"

// KeepOffEdge is an administrator keeping addresses off the edge firewalls
// while the firewall still bans them (PHP KeepOffEdge): they are added to
// the "edge.never_block" run-time setting (through UpdateSettings, so the
// change is stored, checked and announced like any other), and the next
// sync removes them from every provider.
//
// The list in force is kept, the configuration's included, so storing it
// never drops an address the static configuration gave.
type KeepOffEdge struct {
	update *UpdateSettings
}

// NewKeepOffEdge returns the action.
func NewKeepOffEdge(update *UpdateSettings) *KeepOffEdge {
	return &KeepOffEdge{update: update}
}

// Keep adds ranges (addresses and CIDR ranges) and returns the list now in
// force. Addresses it covers already are not added again; nothing is
// stored when none is new.
//
// It returns an error wrapping ErrInvalidArgument when an entry is not an
// address or range, and the errors of UpdateSettings.Update (the settings
// in force are malformed, or refuse the list).
func (a *KeepOffEdge) Keep(ctx context.Context, ranges []string) ([]string, error) {
	current, err := a.update.Update(ctx, nil, nil)
	if err != nil {
		return nil, err
	}
	list := neverBlock(current.Get(NeverBlockSetting))
	known := map[string]bool{}
	// The settings in force hold valid ranges only.
	for _, r := range list {
		entry, _ := edge.NewEntry(r, "", time.Time{})
		known[entry.CIDR()] = true
	}
	var added []string
	for _, r := range ranges {
		entry, err := edge.NewEntry(r, "", time.Time{})
		if err != nil {
			return nil, refused(err)
		}
		if !known[entry.CIDR()] {
			known[entry.CIDR()] = true
			added = append(added, entry.Notation())
		}
	}
	if len(added) == 0 {
		return list, nil
	}
	next, err := a.update.Update(ctx, map[string]any{NeverBlockSetting: append(list, added...)}, nil)
	if err != nil {
		return nil, err
	}
	return neverBlock(next.Get(NeverBlockSetting)), nil
}

// neverBlock reads the list in force: its strings, or none.
func neverBlock(value any, _ bool) []string {
	list, _ := value.([]string)
	return append([]string{}, list...)
}
