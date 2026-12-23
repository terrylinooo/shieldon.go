package panel

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/access"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/auth"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/settings"
	"github.com/terrylinooo/shieldon.go/storage"
)

// contractDir is the port's copy of the PHP repository's contracts/panel.
const contractDir = "../contracts/panel"

// contractSeed is what this stage loads of contracts/panel/seed.json: the
// frozen instant, the client, the accounts, the two-factor policy, the
// rules, the firewall log, the audit log, the stored settings, the
// pipeline (over the seed's components) and the edge's state.
type contractSeed struct {
	Now    time.Time `json:"now"`
	Client struct {
		IP        string `json:"ip"`
		UserAgent string `json:"user_agent"`
	} `json:"client"`
	Users           []seedUser       `json:"users"`
	TwoFactorPolicy []enums.Role     `json:"two_factor_policy"`
	Rules           []seedRule       `json:"rules"`
	Logs            []seedLog        `json:"logs"`
	Audit           []seedAudit      `json:"audit"`
	Settings        map[string]any   `json:"settings"`
	Components      []map[string]any `json:"components"`
	Pipeline        pipeline.Stored  `json:"pipeline"`
	Edge            struct {
		Syncs      []seedSync `json:"syncs"`
		Cloudflare struct {
			Items []string `json:"items"`
		} `json:"cloudflare"`
	} `json:"edge"`
}

// seedRule is one of the seed's rules.
type seedRule struct {
	IP            string         `json:"ip"`
	Type          enums.RuleType `json:"type"`
	Reason        enums.Reason   `json:"reason"`
	CreatedAt     time.Time      `json:"created_at"`
	ExpiresAt     *time.Time     `json:"expires_at"`
	Attempts      int            `json:"attempts"`
	LastAttemptAt *time.Time     `json:"last_attempt_at"`
}

// seedLog is one of the seed's firewall log entries.
type seedLog struct {
	ID         int64        `json:"id"`
	IP         string       `json:"ip"`
	Action     enums.Action `json:"action"`
	Reason     enums.Reason `json:"reason"`
	Detail     *string      `json:"detail"`
	Method     string       `json:"method"`
	Path       string       `json:"path"`
	UserAgent  string       `json:"user_agent"`
	OccurredAt time.Time    `json:"occurred_at"`
}

// seedAudit is one of the seed's audit entries.
type seedAudit struct {
	ID    int64 `json:"id"`
	Actor struct {
		Type enums.AuditActorType `json:"type"`
		ID   *string              `json:"id"`
		Name string               `json:"name"`
	} `json:"actor"`
	Event     string         `json:"event"`
	Resource  string         `json:"resource"`
	Target    *string        `json:"target"`
	Before    map[string]any `json:"before"`
	After     map[string]any `json:"after"`
	IP        *string        `json:"ip"`
	UserAgent *string        `json:"user_agent"`
	CreatedAt time.Time      `json:"created_at"`
}

// seedSync is one of the seed's edge syncs.
type seedSync struct {
	Name       string         `json:"name"`
	Provider   string         `json:"provider"`
	SyncedAt   time.Time      `json:"synced_at"`
	Added      int            `json:"added"`
	Removed    int            `json:"removed"`
	Unchanged  int            `json:"unchanged"`
	Duplicates int            `json:"duplicates"`
	OverCap    int            `json:"over_cap"`
	Excluded   map[string]int `json:"excluded"`
	Error      *string        `json:"error"`
	Held       []string       `json:"held"`
}

// orZero is a nullable time.
func orZero(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func orEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// seedUser is one of the seed's accounts.
type seedUser struct {
	ID          int64     `json:"id"`
	Username    string    `json:"username"`
	Name        string    `json:"name"`
	Role        string    `json:"role"`
	Permissions *[]string `json:"permissions"`
	Password    string    `json:"password"`
	TwoFactor   *struct {
		Secret        string     `json:"secret"`
		ConfirmedAt   *time.Time `json:"confirmed_at"`
		RecoveryCodes []string   `json:"recovery_codes"`
	} `json:"two_factor"`
	LastLoginAt *time.Time `json:"last_login_at"`
	LastLoginIP *string    `json:"last_login_ip"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func readJSON(t testing.TB, path string, into any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func readSeed(t testing.TB) contractSeed {
	t.Helper()
	var seed contractSeed
	readJSON(t, filepath.Join(contractDir, "seed.json"), &seed)
	return seed
}

// seeded returns a panel over freshly loaded seed accounts and policy, at
// the seed's now (README "Replaying the cases": each section into the
// port's own stores, as it stores such a record: the passwords hashed,
// the TOTP secrets sealed, the recovery codes hashed).
//
// The firewall's sections go into the firewall's stores the panel reads:
// the rules, the log entries in their order (so they get the seed's ids),
// the audit entries likewise, the settings through actions.UpdateSettings
// (the credential sealed), the edge syncs as the sync records them; the
// pipeline is the built-in stages and the seed's components with the
// seed's order and switches stored over them, and the edge's Cloudflare
// list answers the network checks with the seed's items.
func seeded(t testing.TB, seed contractSeed, changes ...func(*Options)) *fixture {
	t.Helper()
	return seededOn(t, seed, memoryStores, changes...)
}

// seededOn is seeded over the stores stores gives.
func seededOn(t testing.TB, seed contractSeed, stores storesFunc, changes ...func(*Options)) *fixture {
	t.Helper()
	changes = append([]func(*Options){func(o *Options) {
		o.TwoFactorPolicy = NewMemoryTwoFactorPolicy(seed.TwoFactorPolicy...)
		withCatalog(t, o, seedSpecs(), nil)
		token, _ := seed.Settings["edge.providers.cloudflare.api_token"].(string)
		o.Firewall.EdgeHTTP = &fakeEdge{items: seed.Edge.Cloudflare.Items, token: token}
	}}, changes...)
	f := newFixtureOn(t, stores, changes...)
	f.clock.Set(seed.Now)
	ctx := context.Background()
	for _, u := range seed.Users {
		role, _ := enums.ParseRole(u.Role)
		permissions := access.Grant(role, nil).List()
		if u.Permissions != nil {
			permissions = *u.Permissions
		}
		hash, _ := testHasher.Hash(u.Password)
		a := Account{
			Username: u.Username, Name: u.Name, Role: role, Permissions: permissions, PasswordHash: hash,
			CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
		}
		if u.TwoFactor != nil {
			a.TwoFactor = TwoFactor{Secret: f.panel.box.seal(u.TwoFactor.Secret), RecoveryCodes: auth.HashRecoveryCodes(u.TwoFactor.RecoveryCodes)}
			if u.TwoFactor.ConfirmedAt != nil {
				a.TwoFactor.ConfirmedAt = *u.TwoFactor.ConfirmedAt
			}
		}
		if u.LastLoginAt != nil {
			a.LastLoginAt = *u.LastLoginAt
		}
		if u.LastLoginIP != nil {
			a.LastLoginIP = *u.LastLoginIP
		}
		if id, err := f.accounts.Insert(ctx, a); err != nil || id != u.ID {
			t.Fatalf("seed %s: %d, %v", u.Username, id, err)
		}
	}
	loadFirewall(t, f, seed)
	return f
}

// loadFirewall loads the firewall's sections of the seed.
func loadFirewall(t testing.TB, f *fixture, seed contractSeed) {
	t.Helper()
	ctx := context.Background()
	fw := &f.panel.firewall
	for _, r := range seed.Rules {
		rule, err := rules.NewRule(r.IP, r.Type, r.Reason, r.CreatedAt, orZero(r.ExpiresAt), r.Attempts, orZero(r.LastAttemptAt))
		if err == nil {
			err = fw.Rules.Save(ctx, rule)
		}
		if err != nil {
			t.Fatalf("seed rule %s: %v", r.IP, err)
		}
	}
	for _, l := range seed.Logs {
		entry, err := logs.NewEntry(l.IP, l.Action, l.Reason, l.OccurredAt,
			logs.WithDetail(orEmpty(l.Detail)), logs.WithMethod(l.Method), logs.WithPath(l.Path), logs.WithUserAgent(l.UserAgent))
		if err == nil {
			err = fw.Logs.Append(ctx, entry)
		}
		if err != nil {
			t.Fatalf("seed log %d: %v", l.ID, err)
		}
	}
	for _, a := range seed.Audit {
		err := f.panel.audit.Record(ctx, AuditEntry{
			ActorType: a.Actor.Type, ActorID: orEmpty(a.Actor.ID), ActorName: a.Actor.Name, Event: a.Event, Resource: a.Resource,
			Target: orEmpty(a.Target), Before: a.Before, After: a.After, IP: orEmpty(a.IP), UserAgent: orEmpty(a.UserAgent), At: a.CreatedAt,
		})
		if err != nil {
			t.Fatalf("seed audit %d: %v", a.ID, err)
		}
	}
	update := actions.NewUpdateSettings(fw.Settings, fw.Schema, actions.UpdateSettingsConfig{Static: settings.Nest(fw.Defaults), Secrets: fw.SettingsSecrets})
	values := map[string]any{}
	for key, value := range seed.Settings {
		// JSON's numbers are whole here: the settings' integers.
		if n, ok := value.(float64); ok {
			value = int(n)
		}
		values[key] = value
	}
	values[pipeline.SettingOrder] = seed.Pipeline.Order
	values[pipeline.SettingEnabled] = seed.Pipeline.Enabled
	values[pipeline.SettingDisabled] = seed.Pipeline.Disabled
	if _, err := update.Update(ctx, values, nil); err != nil {
		t.Fatalf("seed settings: %v", err)
	}
	for _, values := range seed.Components {
		c, err := components.FromValues(values)
		if err == nil {
			c, err = fw.catalog.Components().Add(ctx, c)
		}
		if err != nil || c.ID() != int64(values["id"].(float64)) {
			t.Fatalf("seed component %v: %v", values["id"], err)
		}
	}
	for _, s := range seed.Edge.Syncs {
		result := edge.SyncResult{
			Name: s.Name, Provider: s.Provider, Added: s.Added, Removed: s.Removed, Unchanged: s.Unchanged,
			Duplicates: s.Duplicates, OverCap: s.OverCap, Error: orEmpty(s.Error), Held: s.Held,
		}
		for _, why := range slices.Sorted(maps.Keys(s.Excluded)) {
			result.Excluded = append(result.Excluded, edge.ExclusionCount{Why: why, Count: s.Excluded[why]})
		}
		if err := fw.EdgeState.Record(ctx, result, s.SyncedAt); err != nil {
			t.Fatalf("seed edge sync %s: %v", s.Name, err)
		}
	}
}

// seedStages are the stages the PHP package's config/shieldon.php
// switches on, in its order.
var seedStages = []string{"ip", "rule_list", "trusted_bots", "honeypot", "probes", "user_agent", "header", "frequency"}

// seedSpecs are the stages of seedStages, configured in its order; the
// components and the order and switches stored over them are loaded into
// the stores (loadFirewall).
func seedSpecs() []pipeline.Spec {
	var specs []pipeline.Spec
	for _, id := range seedStages {
		specs = append(specs, pipeline.Builtin(id))
	}
	return specs
}

// withCatalog gives the panel the catalog of specs over its settings,
// rules and counters (each made here when not given yet), with the
// components of repo (nil: an empty store in memory), as setup gives the
// firewall's.
func withCatalog(t testing.TB, o *Options, specs []pipeline.Spec, repo components.Repository) {
	t.Helper()
	fw := &o.Firewall
	if fw.Settings == nil {
		fw.Settings = storage.NewInMemorySettingsRepository()
	}
	if fw.Rules == nil {
		fw.Rules = storage.NewInMemoryRuleRepository(o.Clock)
	}
	if o.Counters == nil {
		o.Counters = storage.NewInMemoryCounterStore(o.Clock)
	}
	defaults := fw.Defaults
	if defaults == nil {
		defaults = DefaultSettings()
	}
	catalog, err := pipeline.NewCatalog(pipeline.Config{
		Stages: specs, Components: repo, Settings: settings.NewLoader(fw.Settings, defaults, PanelSchema(fw.Schema)),
		Rules: fw.Rules, Counters: o.Counters, Clock: o.Clock,
	})
	if err != nil {
		t.Fatal(err)
	}
	fw.Catalog = catalog
}

// recatalog gives a panel's firewall another catalog over its stores.
func recatalog(t testing.TB, f *firewall, specs []pipeline.Spec, repo components.Repository) {
	t.Helper()
	o := &Options{Firewall: Firewall{Settings: f.Settings, Rules: f.Rules, Defaults: f.Defaults, Schema: f.Schema}, Clock: clock.System{}}
	withCatalog(t, o, specs, repo)
	f.catalog, f.known = o.Firewall.Catalog, true
}

// breakSettings has the pages read the settings from a store that fails,
// the firewall's catalog still reading the one it was built on.
func breakSettings(f *firewall) {
	f.Settings = brokenSettings{f.Settings}
	f.loader = settings.NewLoader(f.Settings, f.Defaults, f.Schema)
}
