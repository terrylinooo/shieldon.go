package checks

import (
	"context"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/honeypot"
	"github.com/terrylinooo/shieldon.go/inspection"
)

// TrapSource gives a HoneypotRule its traps: a *honeypot.TrapFile, read
// when a request reaches the stage, or a *honeypot.TrapSet itself. Load
// returns nil when there are none.
type TrapSource interface {
	Load() *honeypot.TrapSet
}

var (
	_ TrapSource = (*honeypot.TrapFile)(nil)
	_ TrapSource = (*honeypot.TrapSet)(nil)
)

// HoneypotConfig sets a HoneypotRule.
type HoneypotConfig struct {
	// BanSeconds is how long a client that requests a trap is banned; nil
	// for good.
	BanSeconds *int64
	// Crawlers are the bots whose unverified claim gets a short ban only
	// (Tripwire); none by default.
	Crawlers []TrustedBot
	// BanCrossSite says whether a browser's request made for another site
	// bans too (Tripwire).
	BanCrossSite bool
}

// DefaultHoneypotConfig returns PHP's defaults: a ban of a day, no
// crawlers, cross-site requests not banned.
func DefaultHoneypotConfig() HoneypotConfig {
	day := int64(86400)
	return HoneypotConfig{BanSeconds: &day}
}

// HoneypotRule bans clients that request a decoy URL (a trap, see
// honeypot.TrapSet).
//
// The traps are made by the generate command and put into the site's
// scripts by its front-end build, where no person sees them and no page
// links to them. Scanners that pull URLs out of scripts, and bots that try
// them, are the only ones asking. Such a request is denied and asks the
// Firewall for a ban of BanSeconds (nil for good) through the verdict
// (inspection.BanRequest, stored by rules.RequestedBans); the stage itself
// stores nothing, so the panel's dry run can run it.
//
// The paths are public, so the honeypot shares the scanner probes'
// defences (Tripwire): a browser's request made for another site is
// denied but not banned unless BanCrossSite, a script's fetch from the
// site itself and a request without Sec-Fetch headers are banned, and a
// client that claims to be one of Crawlers but reached this stage
// unverified is banned for ClaimedCrawlerSeconds at most.
//
// Run it after the stages that allow: an address on the IP allow list, one
// allowed on the Rules page and a verified crawler skip it. No crawler is
// exempt unless given: pass them (DefaultTrustedBots, or the trusted
// crawlers' stage's own list) only when that stage runs above this one and
// denies impostors, as otherwise anyone may claim a name.
//
// With no traps (the file is missing or does not hold a valid trap set),
// it lets everyone through. Cost: a stat of the trap file and two map
// lookups per request, plus parsing the file once after each change.
type HoneypotRule struct {
	traps    TrapSource
	tripwire *Tripwire
}

var _ inspection.DescribedStage = (*HoneypotRule)(nil)

// NewHoneypotRule returns the rule. It returns an error wrapping
// ErrInvalidArgument when BanSeconds is out of range.
func NewHoneypotRule(traps TrapSource, cfg HoneypotConfig) (*HoneypotRule, error) {
	ban := inspection.BanForGood()
	if cfg.BanSeconds != nil {
		seconds := *cfg.BanSeconds
		if seconds < 1 || seconds > inspection.MaxBanSeconds {
			return nil, invalid("A honeypot ban must last between 1 and %d seconds (null for good), %d given.", inspection.MaxBanSeconds, seconds)
		}
		ban, _ = inspection.BanFor(seconds)
	}
	return &HoneypotRule{traps: traps, tripwire: NewTripwire(ban, cfg.Crawlers, cfg.BanCrossSite)}, nil
}

// Describe says what the rule is.
func (*HoneypotRule) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:          "honeypot",
		Name:        "Honeypot",
		Description: "Bans a client that requests one of the decoy URLs your front-end build hides in its scripts (made by honeypot.TrapGenerator and saved with honeypot.TrapFile), whatever the method: no person follows them, so only scanners and bots that pull URLs out of scripts ask for them. The request is denied and the address banned for a day by default; a browser's request made for another site, such as an image on someone else's page, is denied but not banned unless you switch that on. Keep it below the allow list, the stored rules and the trusted crawlers, which let their visitors skip it; a client claiming to be a crawler it could not verify is banned for 10 minutes at most. Does nothing until the trap file exists. Checked in memory.",
		Kind:        enums.StageKindRule,
		Verdicts:    []enums.Action{enums.ActionDeny},
		Cost:        enums.StageCostMemory,
		Settings:    []string{"honeypot."},
		Bans:        true,
	}
}

// Tripwire returns the tripwire the rule trips.
func (r *HoneypotRule) Tripwire() *Tripwire { return r.tripwire }

// Inspect denies a request for a trap.
func (r *HoneypotRule) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	traps := r.traps.Load()
	if traps == nil {
		return nil, nil
	}
	trap, ok := traps.Match(visitor)
	if !ok {
		return nil, nil
	}
	return r.tripwire.Trip(visitor, enums.ReasonHoneypot, trap.Path), nil
}
