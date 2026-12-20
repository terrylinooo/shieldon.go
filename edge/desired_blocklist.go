package edge

import (
	"context"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/rules"
)

// DesiredBlocklistPage is the number of rules read per page.
const DesiredBlocklistPage = 500

// DefaultMaxEntries is the most entries pushed to one provider unless
// NewDesiredBlocklist is given another cap.
const DefaultMaxEntries = 1000

// DesiredBlocklist works out what an edge firewall should block (PHP
// DesiredBlocklist): the site's active permanent bans (enums.RuleTypeDeny
// rules: manual bans, with or without an expiry, escalated bans, and bans
// a stage asked for without an expiry), without the addresses Safety
// protects, at most maxEntries of them: the manual bans first, then the
// others, each most recent first, so automatic bans never push an
// administrator's off the edge.
//
// A ban a stage asked for with an expiry (the honeypot's day, say) stays
// with the firewall: it ends soon, and a flood of them would fill the
// edge's list. Such bans are never read either: RuleRepository.EdgeBans
// gives only the bans pushed, page by page by key, so a sync reads at most
// what the cap lets through (and the bans excluded on the way), however
// many automatic bans there are.
//
// Temporary bans (enums.RuleTypeTemporaryDeny) are never pushed: the
// firewall challenges those visitors, and a CAPTCHA they solve lifts the
// ban, which an edge that drops them would never let them reach.
type DesiredBlocklist struct {
	rules      rules.RuleRepository
	safety     *Safety
	maxEntries int
}

// NewDesiredBlocklist returns the blocklist of the bans in repo, without
// what safety protects (nil: the reserved ranges only), at most maxEntries
// of them: keep it within the provider's own limit (see "Provider limits"
// in the package documentation); DefaultMaxEntries is PHP's default. It
// returns an *InvalidSettingError (key "max_entries") when maxEntries is
// below one.
func NewDesiredBlocklist(repo rules.RuleRepository, safety *Safety, maxEntries int) (*DesiredBlocklist, error) {
	if maxEntries < 1 {
		return nil, invalidSetting("max_entries", "max_entries must be at least 1, %d given.", maxEntries)
	}
	if safety == nil {
		// Nothing to parse but the reserved ranges, so it cannot fail.
		safety, _ = NewSafety(nil, nil, nil)
	}
	return &DesiredBlocklist{rules: repo, safety: safety, maxEntries: maxEntries}, nil
}

// For returns the set edge should hold, in its own form
// (Blocklist.Normalize). It returns the error of the rule repository or
// of a safety check: nothing is pushed then, rather than a set built on
// half the facts.
func (d *DesiredBlocklist) For(ctx context.Context, edge Blocklist) (DesiredSet, error) {
	entries := entryMap{at: map[string]placed{}}
	var excluded []ExclusionCount
	examined := 0

	// The manual bans, then the rest; only the bans pushed are read
	// (RuleRepository.EdgeBans), page by page by key, up to the cap.
	for _, manual := range []bool{true, false} {
		var after *rules.Rule
		for {
			page, err := d.rules.EdgeBans(ctx, manual, DesiredBlocklistPage, after)
			if err != nil {
				return DesiredSet{}, err
			}
			if len(page) > 0 {
				last := page[len(page)-1]
				after = &last
			}
			for _, rule := range page {
				if entries.len() >= d.maxEntries {
					// The rest are not examined: an upper bound of the bans
					// the cap keeps out, without the cost of checking them.
					total, err := d.rules.CountEdgeBans(ctx)
					if err != nil {
						return DesiredSet{}, err
					}
					return DesiredSet{Entries: entries.list(), Excluded: excluded, OverCap: max(0, total-examined)}, nil
				}
				examined++
				entry, ok := edge.Normalize(EntryFromRule(rule))
				// A driver may merge addresses into one range.
				if ok && entries.has(entry.CIDR()) {
					continue
				}
				why := enums.EdgeExclusionUnsupported
				if ok {
					if why, err = d.safety.Exclusion(ctx, entry); err != nil {
						return DesiredSet{}, err
					}
				}
				if why != "" {
					excluded = countExclusion(excluded, string(why))
					continue
				}
				entries.put(entry)
			}
			if len(page) != DesiredBlocklistPage {
				break
			}
		}
	}
	return DesiredSet{Entries: entries.list(), Excluded: excluded}, nil
}

func countExclusion(counts []ExclusionCount, why string) []ExclusionCount {
	for i := range counts {
		if counts[i].Why == why {
			counts[i].Count++
			return counts
		}
	}
	return append(counts, ExclusionCount{Why: why, Count: 1})
}

// Pushes reports whether a ban stored now goes to the edge: a permanent
// ban, that is, not one a stage asked for with an expiry.
func Pushes(rule rules.Rule) bool {
	return rule.Type() == enums.RuleTypeDeny && (rule.ExpiresAt().IsZero() || rule.Reason() == enums.ReasonManualBan)
}
