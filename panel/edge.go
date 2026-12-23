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
	e := &edgeSetup{f: f, settings: s, names: edgeNames(s), built: map[string]edge.Blocklist{}, problems: map[string]string{}}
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
		bots = e.f.TrustedBots
	}
	return edge.NewSafety(neverBlock, allowed, bots)
}

// ruleEdge is where one permanent ban stands with the edge firewalls.
type ruleEdge struct {
	State     string            `json:"state"`
	Reason    *string           `json:"reason"`
	Providers map[string]string `json:"providers"`
}

// forRules returns where each permanent ban of list stands with each
// driver switched on (PHP EdgeStatus::forRules), by address: held after
// the provider's last sync ("synced"), kept off it ("excluded", with the
// reason), or not there yet ("pending"). Rules that are never pushed are
// left out, and all of them without a driver.
func (e *edgeSetup) forRules(ctx context.Context, list []rules.Rule) (map[string]*ruleEdge, error) {
	type pushed struct {
		ip    string
		entry edge.Entry
		own   map[string]*edge.Entry // by driver: as it stores it, nil when it cannot
	}
	var bans []pushed
	var cidrs []string
	for _, rule := range list {
		if len(e.names) == 0 || rule.Type() != enums.RuleTypeDeny {
			continue
		}
		b := pushed{ip: rule.IP(), entry: edge.EntryFromRule(rule), own: map[string]*edge.Entry{}}
		for _, name := range e.names {
			entry := b.entry
			if driver, ok := e.built[name]; ok {
				normalized, holds := driver.Normalize(entry)
				if !holds {
					b.own[name] = nil
					cidrs = append(cidrs, entry.CIDR())
					continue
				}
				entry = normalized
			}
			b.own[name] = &entry
			cidrs = append(cidrs, entry.CIDR())
		}
		bans = append(bans, b)
	}
	states := map[string]*ruleEdge{}
	if len(bans) == 0 {
		return states, nil
	}
	holders, err := e.f.EdgeState.Holders(ctx, compact(cidrs))
	if err != nil {
		return nil, err
	}
	safety, _ := e.safety()
	for _, b := range bans {
		state := &ruleEdge{Providers: map[string]string{}}
		synced, pending := 0, false
		for _, name := range e.names {
			entry := b.own[name]
			why, err := exclusion(ctx, safety, entry)
			if err != nil {
				return nil, err
			}
			held := entry != nil && slices.Contains(holders[entry.CIDR()], name)
			if state.Reason == nil && why != "" {
				state.Reason = &why
			}
			switch {
			case held:
				state.Providers[name] = "synced"
				synced++
			case why != "":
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
		states[b.ip] = state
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
