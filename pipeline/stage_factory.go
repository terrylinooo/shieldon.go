package pipeline

import (
	"context"
	"slices"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/dns"
	"github.com/terrylinooo/shieldon.go/honeypot"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/ipnet"
	"github.com/terrylinooo/shieldon.go/probes"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/settings"
)

// How the catalog builds Shieldon's own stages from their sections of the
// settings in force (PHP StageFactory) and Config's stores.

// options reads the settings a stage is built from; the first error
// stays.
type options struct {
	s   *settings.Settings
	err error
}

func (o *options) keep(err error) {
	if o.err == nil {
		o.err = err
	}
}

func (o *options) strings(key string) []string {
	v, err := o.s.Strings(key)
	o.keep(err)
	return v
}

func (o *options) bool(key string, def bool) bool {
	v, err := o.s.Bool(key, def)
	o.keep(err)
	return v
}

func (o *options) int(key string, def int) int {
	v, err := o.s.Int(key, def)
	o.keep(err)
	return v
}

func (o *options) nullable(key string, def *int) *int {
	v, err := o.s.NullableInt(key, def)
	o.keep(err)
	return v
}

// banSeconds reads a ban's length: 0 or null bans for good (nil).
func (o *options) banSeconds(key string) *int64 {
	def := 86400
	seconds := o.nullable(key, &def)
	if seconds == nil || *seconds == 0 {
		return nil
	}
	n := int64(*seconds)
	return &n
}

// ipv6Prefix is the network an IPv6 client is counted by.
func (o *options) ipv6Prefix() int { return o.int("ipv6_prefix", ipnet.DefaultIPv6Prefix) }

// built returns the stage and the first error of reading its options or
// of building it.
func built[T inspection.Stage](o *options, stage T, err error) (inspection.Stage, error) {
	o.keep(err)
	if o.err != nil {
		return nil, o.err
	}
	return stage, nil
}

// MissingStoreError is a stage switched on without a store it needs:
// Store names the field of Config ("Counters").
type MissingStoreError struct {
	Store string
}

func (e *MissingStoreError) Error() string {
	return "it needs " + e.Store + ", which the catalog is not given (pipeline.Config." + e.Store + ")"
}

func missing(store string) error { return &MissingStoreError{Store: store} }

func (c *Catalog) clock() contracts.Clock {
	if c.cfg.Clock == nil {
		return clock.System{}
	}
	return c.cfg.Clock
}

func (c *Catalog) resolver() contracts.HostnameResolver {
	if c.cfg.Resolver == nil {
		return dns.NewSystemResolver()
	}
	return c.cfg.Resolver
}

// builtin returns how Shieldon builds its stage of an id.
func (c *Catalog) builtin(id string) Factory {
	return func(_ context.Context, b Build) (inspection.Stage, error) {
		o := &options{s: b.Settings}
		switch id {
		case IDIP:
			allow, deny := o.strings("rules.ip.allow"), o.strings("rules.ip.deny")
			stage, err := checks.NewIPRule(allow, deny, o.bool("rules.ip.deny_all", false))
			return built(o, stage, err)
		case IDRuleList:
			return c.ruleList(o)
		case IDTrustedBots:
			if c.cfg.Counters == nil {
				return nil, missing("Counters")
			}
			cfg := checks.DefaultTrustedBotConfig()
			if limits := c.cfg.TrustedBotLimits; limits != nil {
				cfg.LookupsPerClient, cfg.LookupsTotal = limits.LookupsPerClient, limits.LookupsTotal
				cfg.RememberVerified, cfg.RememberImpostors = limits.RememberVerified, limits.RememberImpostors
			}
			cfg.Bots = c.cfg.TrustedBots
			cfg.DenyImpostors = o.bool("rules.trusted_bots.deny_impostors", true)
			cfg.IPv6Prefix = o.ipv6Prefix()
			stage, err := checks.NewTrustedBotRule(c.resolver(), c.cfg.Counters, c.clock(), cfg)
			return built(o, stage, err)
		case IDHoneypot:
			var traps checks.TrapSource = noTraps{}
			if c.cfg.Traps != nil {
				traps = c.cfg.Traps
			}
			stage, err := checks.NewHoneypotRule(traps, checks.HoneypotConfig{
				BanSeconds:   o.banSeconds("honeypot.ban_seconds"),
				Crawlers:     c.crawlers(o, b, IDHoneypot),
				BanCrossSite: o.bool("honeypot.ban_cross_site", false),
			})
			return built(o, stage, err)
		case IDProbes:
			catalogue, err := c.ProbeCatalogue(b.Settings)
			if err != nil {
				return nil, err
			}
			stage, err := checks.NewProbeRule(catalogue, checks.ProbeConfig{
				BanSeconds: o.banSeconds("probes.ban_seconds"),
				BanAfter:   o.int("probes.ban_after", 3), BanWindow: o.int("probes.ban_window", 600),
				Crawlers: c.crawlers(o, b, IDProbes), BanCrossSite: o.bool("probes.ban_cross_site", false), Routes: c.cfg.Routes,
			})
			return built(o, stage, err)
		case IDUserAgent:
			deny := o.strings("rules.user_agent.deny")
			stage, err := checks.NewUserAgentRule(deny, o.bool("rules.user_agent.deny_empty", false))
			return built(o, stage, err)
		case IDHeader:
			stage, err := checks.NewHeaderRule(c.cfg.HeaderDeny, o.strings("rules.header.require"))
			return built(o, stage, err)
		case IDRDNS:
			deny := o.strings("rules.rdns.deny")
			requireHostname := o.bool("rules.rdns.require_hostname", false)
			stage, err := checks.NewRDNSRule(c.resolver(), deny, requireHostname, o.bool("rules.rdns.require_forward_match", false))
			return built(o, stage, err)
		}
		return c.filter(id, o)
	}
}

func (c *Catalog) ruleList(o *options) (inspection.Stage, error) {
	if c.cfg.Rules == nil {
		return nil, missing("Rules")
	}
	var escalation *rules.Escalation
	if o.bool("bans.escalation.enabled", false) {
		attempts, within := o.int("bans.escalation.attempts", 10), o.int("bans.escalation.within", 5)
		e, err := rules.NewEscalation(attempts, within, o.int("bans.escalation.reset_after", 1800))
		o.keep(err)
		escalation = &e
	}
	return built(o, checks.NewRuleListRule(c.cfg.Rules, c.clock(), escalation), nil)
}

// filter builds a filter: each counts in Config.Counters.
func (c *Catalog) filter(id string, o *options) (inspection.Stage, error) {
	counters := c.cfg.Counters
	if counters == nil {
		return nil, missing("Counters")
	}
	prefix := o.ipv6Prefix()
	switch id {
	case IDFrequency:
		stage, err := filters.NewFrequencyFilter(counters, c.clock(), filters.FrequencyConfig{
			PerSecond: o.nullable("filters.frequency.per_second", nil), PerMinute: o.nullable("filters.frequency.per_minute", nil),
			PerHour: o.nullable("filters.frequency.per_hour", nil), PerDay: o.nullable("filters.frequency.per_day", nil), IPv6Prefix: prefix,
		})
		return built(o, stage, err)
	case IDCookie:
		cfg := filters.DefaultCookieConfig()
		cfg.Limit, cfg.Window, cfg.IPv6Prefix = o.int("filters.cookie.limit", 5), o.int("filters.cookie.window", 3600), prefix
		stage, err := filters.NewCookieFilter(counters, c.clock(), cfg)
		return built(o, stage, err)
	case IDReferer:
		stage, err := filters.NewRefererFilter(counters, c.clock(), filters.RefererConfig{
			Limit: o.int("filters.referer.limit", 10), Window: o.int("filters.referer.window", 3600), IPv6Prefix: prefix,
		})
		return built(o, stage, err)
	case IDMultiSession:
		stage, err := filters.NewMultiSessionFilter(counters, filters.MultiSessionConfig{
			Limit: o.int("filters.multi_session.limit", 5), Window: o.int("filters.multi_session.window", 3600), IPv6Prefix: prefix,
		})
		return built(o, stage, err)
	}
	// IDSessionLimit, the last of BuiltinStages: builtin is made for
	// their ids only.
	stage, err := filters.NewSessionLimitFilter(counters, filters.SessionLimitConfig{
		Limit: o.int("filters.session_limit.limit", 1000), Period: o.int("filters.session_limit.period", 300), IPv6Prefix: prefix,
	})
	return built(o, stage, err)
}

// crawlers returns the crawlers a stage that bans spares a long ban:
// Config.TrustedBots while the trusted crawlers' stage runs before it and
// denies impostors, none otherwise.
func (c *Catalog) crawlers(o *options, b Build, id string) []checks.TrustedBot {
	if !o.bool("rules.trusted_bots.deny_impostors", true) || !b.RunsBefore(IDTrustedBots, id) {
		return nil
	}
	if c.cfg.TrustedBots != nil {
		return c.cfg.TrustedBots
	}
	return checks.DefaultTrustedBots()
}

// ProbeGroups returns every group the probes stage may check, switched off
// or not, by name: Config.ProbeGroups, probes.DefaultGroups() when nil.
func (c *Catalog) ProbeGroups() []probes.ProbeGroup {
	if c.cfg.ProbeGroups != nil {
		return slices.Clone(c.cfg.ProbeGroups)
	}
	return probes.DefaultGroups()
}

// Routes returns the app's routes (Config.Routes), nil when none is known.
func (c *Catalog) Routes() probes.AppRoutes { return c.cfg.Routes }

// OffProbeGroups returns the groups switched off (PHP
// StageFactory::offProbeGroups): probes.DefaultOff() less
// probes.enabled_groups, and probes.disabled_groups.
func OffProbeGroups(s *settings.Settings) []string {
	enabled, _ := s.Strings("probes.enabled_groups")
	disabled, _ := s.Strings("probes.disabled_groups")
	var off []string
	for _, name := range probes.DefaultOff() {
		if !slices.Contains(enabled, name) {
			off = append(off, name)
		}
	}
	for _, name := range disabled {
		if !slices.Contains(off, name) {
			off = append(off, name)
		}
	}
	return off
}

// ProbeCatalogue returns what the probes stage checks under s (PHP
// StageFactory::probeCatalogue): the administrator's own patterns first,
// then the groups not switched off, in their order, and the exceptions.
// It returns probes.NewProbeCatalogue's error for a pattern that does not
// fit.
func (c *Catalog) ProbeCatalogue(s *settings.Settings) (*probes.ProbeCatalogue, error) {
	o := &options{s: s}
	groups := []probes.ProbeGroup{{Name: probes.CustomGroup, Patterns: o.strings("probes.patterns")}}
	off := OffProbeGroups(s)
	for _, group := range c.ProbeGroups() {
		if !slices.Contains(off, group.Name) {
			groups = append(groups, group)
		}
	}
	exceptions := o.strings("probes.exceptions")
	if o.err != nil {
		return nil, o.err
	}
	return probes.NewProbeCatalogue(groups, exceptions)
}

// noTraps is a honeypot without its trap file: it denies nothing.
type noTraps struct{}

func (noTraps) Load() *honeypot.TrapSet { return nil }
