package panel

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/settings"
)

// The edge firewalls as the settings in force set them up (PHP
// EdgeSetup, EdgeStatus): which are switched on, their drivers built from
// the settings (the credentials opened), the safety exclusions, and where
// each permanent ban stands with them. Nothing here calls a provider but
// the System page's network checks.

// edgeDrivers are the built-in edge firewalls, by name, with their
// services.
var edgeDrivers = []struct{ name, provider string }{
	{"cloudflare", edge.CloudflareProvider},
	{"aws", edge.AWSWAFProvider},
	{"google", edge.GoogleProvider},
	{"azure", edge.AzureWAFProvider},
}

// edgeAliases are other names a driver is listed by.
var edgeAliases = map[string]string{"gcp": "google"}

// providerOf returns the service of a built-in driver, "" for another
// name.
func providerOf(name string) string {
	for _, d := range edgeDrivers {
		if d.name == name {
			return d.provider
		}
	}
	return ""
}

// edgeNames returns the drivers edge.drivers lists, lower-case and each
// once, aliases taken for their drivers.
func edgeNames(s *settings.Settings) []string {
	listed, _ := s.Strings("edge.drivers")
	var names []string
	for _, name := range listed {
		name = strings.ToLower(strings.TrimSpace(name))
		if alias, ok := edgeAliases[name]; ok {
			name = alias
		}
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// edgeSetup is the edge firewalls of one request's settings.
type edgeSetup struct {
	f        *firewall
	settings *settings.Settings
	names    []string
	built    map[string]edge.Blocklist
	problems map[string]string
}

// edge returns the edge setup of s, its drivers built.
func (f *firewall) edge(ctx context.Context, s *settings.Settings) *edgeSetup {
	return f.edgeOf(ctx, s, edgeNames(s))
}

// edgeOf returns the edge setup of s for the drivers names, switched on or
// not, built.
func (f *firewall) edgeOf(ctx context.Context, s *settings.Settings, names []string) *edgeSetup {
	e := &edgeSetup{f: f, settings: s, names: names, built: map[string]edge.Blocklist{}, problems: map[string]string{}}
	values := map[string]any{}
	for _, name := range e.names {
		if providerOf(name) == "" {
			e.problems[name] = fmt.Sprintf(`"%s" is not an edge driver; use cloudflare, aws, google, azure.`, name)
			continue
		}
		if err := e.values(ctx, name, values); err != nil {
			e.problems[name] = describeEdge(err)
		}
	}
	report := func(err error, name string) error {
		e.problems[name] = describeEdge(err)
		return nil
	}
	for _, p := range edge.FromSettings(f.EdgeHTTP, values, report, nil) {
		e.built[p.Name] = p.Blocklist
	}
	for _, name := range e.names {
		if _, done := e.built[name]; !done && e.problems[name] == "" {
			e.problems[name] = fmt.Sprintf("The %s edge has no credentials: set them on the panel's Edge firewalls page (edge.providers.%s).", providerOf(name), name)
		}
	}
	return e
}

// values adds the settings of driver name to values, as edge.FromSettings
// reads them ("cloudflare_api_token"), its credentials opened.
func (e *edgeSetup) values(ctx context.Context, name string, values map[string]any) error {
	fields := map[string]any{}
	for _, field := range settings.EdgeProviderFields() {
		if field.Provider != name {
			continue
		}
		key := "edge.providers." + name + "." + field.Field
		if field.Type != enums.SettingTypeSecret {
			fields[name+"_"+field.Field], _ = e.settings.Get(key)
			continue
		}
		var box settings.SecretBox
		if e.settings.IsStored(key) {
			box = e.f.SettingsSecrets
		}
		secret, err := e.settings.Secret(ctx, key, box)
		if err != nil {
			return err
		}
		if !secret.IsZero() {
			fields[name+"_"+field.Field] = secret.Reveal()
		}
	}
	for key, value := range fields {
		values[key] = value
	}
	return nil
}

// describeEdge says what went wrong, safe to show: it never quotes a
// credential.
func describeEdge(err error) string {
	var invalid *settings.InvalidSettingError
	var unreadable *settings.UnreadableSecretError
	var finding healthError
	if errors.As(err, &invalid) || errors.As(err, &unreadable) || errors.As(err, &finding) {
		return err.Error()
	}
	return edge.Describe(err)
}

// safety returns the exclusions in force, or nil when they cannot be
// built (a malformed list, which the System page's checks report).
func (e *edgeSetup) safety() (*edge.Safety, error) {
	neverBlock, _ := e.settings.Strings("edge.never_block")
	allowed, _ := e.settings.Strings("rules.ip.allow")
	var bots edge.TrustedBotFunc
	if skip, _ := e.settings.Bool("edge.skip_trusted_bots", true); skip {
		bots = e.f.trustedBots()
	}
	return edge.NewSafety(neverBlock, allowed, bots)
}

// verifier is the trusted crawlers stage (*checks.TrustedBotRule).
type verifier interface {
	IsVerified(ctx context.Context, ip string) (bool, error)
}

// trustedBots returns what tells a verified crawler: TrustedBots, or the
// trusted crawlers stage among those the firewall runs (resolved once,
// when the first address is asked of), none while it is switched off.
func (f *firewall) trustedBots() edge.TrustedBotFunc {
	if f.TrustedBots != nil {
		return f.TrustedBots
	}
	var (
		resolved bool
		stage    verifier
	)
	return func(ctx context.Context, ip string) (bool, error) {
		if !resolved {
			stages, err := f.catalog.ResolveStages(ctx)
			if err != nil {
				return false, err
			}
			resolved = true
			for _, s := range stages {
				if v, ok := s.(verifier); ok {
					stage = v
					break
				}
			}
		}
		if stage == nil {
			return false, nil
		}
		return stage.IsVerified(ctx, ip)
	}
}

// ruleEdge is where one permanent ban stands with the edge firewalls.
type ruleEdge struct {
	State     string            `json:"state"`
	Reason    *string           `json:"reason"`
	Providers map[string]string `json:"providers"`
}

// providerState is where one permanent ban stands with one driver: held
// after its last sync, why it is kept off ("" for no reason), and its
// entry as the driver stores it (as the ban gives it when the driver
// cannot hold it).
type providerState struct {
	held   bool
	reason string
	cidr   string
}

// classify returns where each permanent ban of list stands with each of
// names (PHP EdgeStatus::classify), by address then by driver: each ban's
// entry as the built driver stores it (as it is for a driver that could
// not be built), whether the driver held it after its last sync, and why
// it is kept off. Rules that are never pushed are left out, and all of
// them without a name.
func (e *edgeSetup) classify(ctx context.Context, list []rules.Rule, names []string) (map[string]map[string]providerState, error) {
	type own struct {
		entry edge.Entry
		holds bool
	}
	type pushed struct {
		ip  string
		own map[string]own // by driver
	}
	var bans []pushed
	var cidrs []string
	for _, rule := range list {
		if len(names) == 0 || rule.Type() != enums.RuleTypeDeny {
			continue
		}
		b := pushed{ip: rule.IP(), own: map[string]own{}}
		for _, name := range names {
			o := own{entry: edge.EntryFromRule(rule), holds: true}
			if driver, ok := e.built[name]; ok {
				o.entry, o.holds = driver.Normalize(o.entry)
			}
			cidrs = append(cidrs, o.entry.CIDR())
			b.own[name] = o
		}
		bans = append(bans, b)
	}
	states := map[string]map[string]providerState{}
	if len(bans) == 0 {
		return states, nil
	}
	holders, err := e.f.EdgeState.Holders(ctx, compact(cidrs))
	if err != nil {
		return nil, err
	}
	safety, _ := e.safety()
	for _, b := range bans {
		states[b.ip] = map[string]providerState{}
		for _, name := range names {
			o := b.own[name]
			entry := &o.entry
			if !o.holds {
				entry = nil
			}
			why, err := exclusion(ctx, safety, entry)
			if err != nil {
				return nil, err
			}
			cidr := o.entry.CIDR()
			states[b.ip][name] = providerState{reason: why, cidr: cidr, held: o.holds && slices.Contains(holders[cidr], name)}
		}
	}
	return states, nil
}

// forRules returns where each permanent ban of list stands with each
// driver switched on (PHP EdgeStatus::forRules), by address: held after
// the provider's last sync ("synced"), kept off it ("excluded", with the
// reason), or not there yet ("pending"). Rules that are never pushed are
// left out, and all of them without a driver.
func (e *edgeSetup) forRules(ctx context.Context, list []rules.Rule) (map[string]*ruleEdge, error) {
	classified, err := e.classify(ctx, list, e.names)
	if err != nil {
		return nil, err
	}
	states := map[string]*ruleEdge{}
	for ip, byDriver := range classified {
		state := &ruleEdge{Providers: map[string]string{}}
		synced, pending := 0, false
		for _, name := range e.names {
			p := byDriver[name]
			if state.Reason == nil && p.reason != "" {
				why := p.reason
				state.Reason = &why
			}
			switch {
			case p.held:
				state.Providers[name] = "synced"
				synced++
			case p.reason != "":
				state.Providers[name] = "excluded"
			default:
				state.Providers[name] = "pending"
				pending = true
			}
		}
		switch {
		case synced == len(e.names):
			state.State = "synced"
		case synced > 0:
			state.State = "partial"
		case !pending:
			state.State = "excluded"
		default:
			state.State = "pending"
		}
		states[ip] = state
	}
	return states, nil
}

// exclusion returns why entry is kept off the edge: "unsupported" when the
// driver cannot hold it (nil), a safety exclusion, or "" for none.
func exclusion(ctx context.Context, safety *edge.Safety, entry *edge.Entry) (string, error) {
	if entry == nil {
		return string(enums.EdgeExclusionUnsupported), nil
	}
	if safety == nil {
		return "", nil
	}
	why, err := safety.Exclusion(ctx, *entry)
	return string(why), err
}

// compact returns list sorted, each once.
func compact(list []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(list)))
}
