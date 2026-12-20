package checks

import (
	"context"
	"fmt"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/probes"
)

// ProbeConfig sets a ProbeRule.
type ProbeConfig struct {
	// BanSeconds is how long a client that keeps probing is banned; nil
	// for good.
	BanSeconds *int64
	// BanAfter is how many probes from one client within BanWindow seconds
	// ban it; 1 bans at the first.
	BanAfter  int
	BanWindow int
	// Crawlers are the bots whose unverified claim gets a short ban only
	// (Tripwire); none by default.
	Crawlers []TrustedBot
	// BanCrossSite says whether a browser's request made for another site
	// bans too (Tripwire).
	BanCrossSite bool
	// Routes are the app's routes, which win over any pattern; nil for
	// none.
	Routes probes.AppRoutes
}

// DefaultProbeConfig returns PHP's defaults: a ban of a day after 3 probes
// within 10 minutes, no crawlers, cross-site requests not banned, no
// routes.
func DefaultProbeConfig() ProbeConfig {
	day := int64(86400)
	return ProbeConfig{BanSeconds: &day, BanAfter: 3, BanWindow: 600}
}

// ProbeRule denies a request for a path vulnerability scanners try (/.env,
// /.git/, /wp-login.php, /phpmyadmin/, /backup.sql, /shell.php...),
// whatever the method, and asks for a ban of the client that keeps doing
// it.
//
// The paths are the catalogue's (probes.ProbeCatalogue): the groups the
// platform's configuration switches on, the administrator's own patterns
// and exceptions. A path the app serves is never a probe, whatever a
// pattern says: with Routes, a request a route of the app answers (not a
// fallback, not a catch-all) passes. Without it, only the exceptions say
// which paths are the app's.
//
// Each probe is denied. The ban waits for BanAfter probes from the client
// within BanWindow seconds (inspection.BanRequest.WaitingFor, counted by
// rules.RequestedBans over the current window and the one before, an IPv6
// client by its network): a person who follows one stale link, or types
// one wrong address, is not banned, while a scanner tries dozens of paths
// in a minute. The ban lasts BanSeconds (nil for good). The rest is the
// honeypot's (Tripwire).
//
// Run it after the stages that allow (the IP allow list, the stored rules,
// the trusted crawlers), as the honeypot: who they let in skips it. Cost:
// a map lookup per segment of the path for the patterns with a star-free
// segment, a glob match of each pattern with a star in every segment, and
// a route lookup only for a path a pattern matches.
type ProbeRule struct {
	catalogue *probes.ProbeCatalogue
	routes    probes.AppRoutes
	tripwire  *Tripwire
}

var _ inspection.DescribedStage = (*ProbeRule)(nil)

// NewProbeRule returns the rule. It returns an error wrapping
// inspection.ErrInvalidArgument when a ban setting is out of range.
func NewProbeRule(catalogue *probes.ProbeCatalogue, cfg ProbeConfig) (*ProbeRule, error) {
	ban := inspection.BanForGood()
	if cfg.BanSeconds != nil {
		var err error
		if ban, err = inspection.BanFor(*cfg.BanSeconds); err != nil {
			return nil, err
		}
	}
	ban, err := ban.WaitingFor(cfg.BanAfter, cfg.BanWindow)
	if err != nil {
		return nil, err
	}
	return &ProbeRule{catalogue: catalogue, routes: cfg.Routes, tripwire: NewTripwire(ban, cfg.Crawlers, cfg.BanCrossSite)}, nil
}

// Describe says what the rule is.
func (*ProbeRule) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:          "probes",
		Name:        "Scanner probes",
		Description: "Denies a request for a path vulnerability scanners try (.env and other dotfiles, WordPress, phpMyAdmin, backups, web shells and more, in groups you switch on), whatever the method, when no route of your app answers it: your own routes always win. After 3 such requests within 10 minutes (by default) the address is banned for a day. A browser's request made for another site, such as an image on someone else's page, is denied but not banned unless you switch that on. Keep it below the IP allow list, the stored rules and the trusted crawlers, which let their visitors skip it. Checked in memory.",
		Kind:        enums.StageKindRule,
		Verdicts:    []enums.Action{enums.ActionDeny},
		Cost:        enums.StageCostMemory,
		Settings:    []string{"probes."},
		Bans:        true,
	}
}

// Tripwire returns the tripwire the rule trips.
func (r *ProbeRule) Tripwire() *Tripwire { return r.tripwire }

// Inspect denies a probe no route of the app answers.
func (r *ProbeRule) Inspect(_ context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	match, ok := r.catalogue.Find(visitor.NormalizedPath())
	if !ok || !match.IsProbe() {
		return nil, nil
	}
	if r.routes != nil {
		if _, answered := r.routes.Answering(visitor); answered {
			return nil, nil
		}
	}
	return r.tripwire.Trip(visitor, enums.ReasonScanProbe, fmt.Sprintf("%s (%s: %s)", match.Path, match.Group, match.Pattern)), nil
}
