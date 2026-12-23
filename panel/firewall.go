package panel

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/settings"
	"github.com/terrylinooo/shieldon.go/storage"
)

// Firewall is what the panel's pages show of the firewall it runs beside:
// the stores the firewall, the middleware and the edge sync use (give the
// panel the same ones: setup.Shieldon.PanelOptions does), and how it is
// set up. Every field is optional.
type Firewall struct {
	// Rules, Logs, Settings and EdgeState are the firewall's stores: the
	// rules (Rules page, the dashboard's counts), the firewall log (Logs
	// page, the dashboard), the settings stored at run time over Defaults
	// (Settings page) and what the edge sync recorded (the dashboard's
	// edge card, each ban's place at the edge). nil: an empty store in
	// memory.
	Rules     rules.RuleRepository
	Logs      logs.Repository
	Settings  contracts.SettingsRepository
	EdgeState edge.StateRepository
	// Schema is the settings that can be changed at run time. nil:
	// settings.DefaultSchema() (with a Catalog read through a
	// settings.Loader: the loader's), whose notifications.events also
	// takes "approval_requested" (an API key's write waiting for
	// approval), as the PHP package adds it.
	Schema *settings.Schema
	// Defaults are the settings' values when none is stored, by dotted
	// key ("bans.temporary_seconds"): the Settings page's "default", and
	// what "Use config value" brings back. nil: DefaultSettings() (with a
	// Catalog read through a settings.Loader: the loader's).
	Defaults map[string]any
	// SettingsSecrets opens the credentials stored in Settings (sealed by
	// actions.UpdateSettings), to build the edge providers. nil: AES-256-GCM
	// under a key derived from Options.SecretKey (SettingsBox); give the
	// edge sync the same box.
	SettingsSecrets settings.SecretBox
	// Catalog is the stages the firewall runs (pipeline.Catalog, whose
	// Pipeline the firewall is built on: setup.Shieldon.Catalog), with the
	// components built in the panel. The dashboard's stages, the System
	// page's pipeline checks and the Rule components page read it, and
	// the page's dry run builds its stages as the firewall does, so the
	// panel shows what the firewall runs and the order and switches it
	// stores are in force. Settings and Rules, when nil, are the stores
	// the catalog reads (its settings.Loader's, Catalog.Loader, and
	// pipeline.Config.Rules); New refuses a Settings or Rules other than
	// those, which the firewall would never read. The pages read the
	// settings through the catalog's loader (Catalog.Loader), with its
	// defaults and its schema: New refuses a Defaults or a Schema other
	// than the loader's, and takes the loader's when they are nil. nil:
	// Pipeline's stages, or none.
	Catalog *pipeline.Catalog
	// Pipeline is a pipeline the app built in code and runs instead of a
	// catalog's (shieldon.NewFirewall over inspection.NewInspectionPipeline),
	// when Catalog is nil: the pages show its stages, but the order and the
	// switches stored on the Rule components page do not reach it, which
	// the System page warns of. A catalog's pipeline (Catalog.Pipeline,
	// setup.Shieldon.Pipeline) is refused here: give its Catalog. nil,
	// with Catalog nil: no pipeline is known (the dashboard lists no
	// stage, the System page skips its checks).
	Pipeline *inspection.InspectionPipeline
	// Disabled says the firewall is switched off (the dashboard's
	// "Firewall: Off"); LogsDisabled that blocked requests are not logged.
	Disabled     bool
	LogsDisabled bool
	// TrustedEdge is the edge network the client address is read behind
	// (httpx.ForEdge's), "" for none: the Edge firewalls page shows it.
	// "": the edge of Options.Visitors (VisitorFactory.Edge); New refuses
	// one other than that, which the factory would not read the client
	// behind.
	TrustedEdge enums.TrustedEdge
	// TrustedBots tells a verified crawler, which the edge never blocks
	// (edge.NewSafety's) while edge.skip_trusted_bots is on. nil: the
	// trusted crawlers stage the firewall runs (Catalog's trusted_bots,
	// its IsVerified), none while it is switched off or without a
	// Catalog.
	TrustedBots edge.TrustedBotFunc
	// EdgeHTTP sends the System page's network checks to the edge
	// providers. nil: edge.NewHTTPSender(nil).
	EdgeHTTP edge.Sender
	// CaptchaDrivers are the CAPTCHA drivers the Settings page offers.
	// nil: DefaultCaptchaDrivers.
	CaptchaDrivers []string
	// Environment is what the System page says of the runtime's
	// configuration: setup.Shieldon.PanelOptions fills it.
	Environment Environment

	// EdgeRanges returns the ranges an edge network connects from, as the
	// trusted-proxy presets read them: the Edge firewalls page lists and
	// searches them. nil: the ranges Shieldon ships
	// (httpx.ShippedEdgeRanges), and for the edge of Options.Visitors
	// the ranges that factory trusts (VisitorFactory.EdgeRanges). An app
	// that refreshes them into a directory gives
	// httpx.LoadEdgeRanges(edge, directory); the System page warns when
	// those of the factory's edge are not the ones the factory trusts
	// (a refresh it has not read yet).
	EdgeRanges func(ctx context.Context, edge enums.TrustedEdge) httpx.ProxyRanges
}

// DefaultCaptchaDrivers are the CAPTCHA drivers of package captcha, by the
// names the settings give them.
var DefaultCaptchaDrivers = []string{"image", "pow", "slider", "recaptcha", "recaptcha_v3", "turnstile"}

// approvalRequested is the alert event of an API key's write waiting for
// approval, which the PHP package adds to notifications.events.
const approvalRequested = "approval_requested"

// DefaultSettings returns the settings' values when none is stored, by
// dotted key: the defaults of the PHP package's config/shieldon.php,
// which the stages of this module take when built without options. A
// credential has none.
func DefaultSettings() map[string]any {
	return map[string]any{
		"bans.escalation.attempts":             10,
		"bans.escalation.enabled":              false,
		"bans.escalation.reset_after":          1800,
		"bans.escalation.within":               5,
		"bans.temporary_seconds":               3600,
		"captcha.driver":                       "image",
		"edge.drivers":                         []string{},
		"edge.dry_run":                         false,
		"edge.max_entries":                     1000,
		"edge.never_block":                     []string{},
		"edge.providers.aws.access_key_id":     nil,
		"edge.providers.aws.ipv4_set_id":       nil,
		"edge.providers.aws.ipv4_set_name":     nil,
		"edge.providers.aws.ipv6_set_id":       nil,
		"edge.providers.aws.ipv6_set_name":     nil,
		"edge.providers.aws.region":            nil,
		"edge.providers.aws.scope":             "REGIONAL",
		"edge.providers.azure.client_id":       nil,
		"edge.providers.azure.ipv6":            false,
		"edge.providers.azure.match_variable":  nil,
		"edge.providers.azure.policy_name":     nil,
		"edge.providers.azure.policy_type":     "front_door",
		"edge.providers.azure.resource_group":  nil,
		"edge.providers.azure.subscription_id": nil,
		"edge.providers.azure.tenant_id":       nil,
		"edge.providers.cloudflare.account_id": nil,
		"edge.providers.cloudflare.list_id":    nil,
		"edge.providers.google.ipv4_group":     nil,
		"edge.providers.google.ipv6_group":     nil,
		"edge.providers.google.location":       "global",
		"edge.providers.google.project_id":     nil,
		"edge.skip_trusted_bots":               true,
		"edge.sync_on_change":                  true,
		"filters.cookie.limit":                 5,
		"filters.cookie.window":                3600,
		"filters.frequency.per_day":            5000,
		"filters.frequency.per_hour":           1000,
		"filters.frequency.per_minute":         60,
		"filters.frequency.per_second":         5,
		"filters.multi_session.limit":          5,
		"filters.multi_session.window":         3600,
		"filters.referer.limit":                10,
		"filters.referer.window":               3600,
		"filters.session_limit.limit":          1000,
		"filters.session_limit.period":         300,
		"honeypot.ban_cross_site":              false,
		"honeypot.ban_seconds":                 86400,
		"logs.retention_days":                  30,
		"notifications.events":                 []string{"ban_escalated", approvalRequested},
		"pages.contact_url":                    nil,
		"pages.show_reason":                    false,
		"probes.ban_after":                     3,
		"probes.ban_cross_site":                false,
		"probes.ban_seconds":                   86400,
		"probes.ban_window":                    600,
		"probes.disabled_groups":               []string{},
		"probes.enabled_groups":                []string{},
		"probes.exceptions":                    []string{},
		"probes.patterns":                      []string{},
		"rules.header.require":                 []string{},
		"rules.ip.allow":                       []string{},
		"rules.ip.deny":                        []string{},
		"rules.ip.deny_all":                    false,
		"rules.rdns.deny":                      []string{"webcrawler.link"},
		"rules.rdns.require_forward_match":     false,
		"rules.rdns.require_hostname":          false,
		"rules.trusted_bots.deny_impostors":    true,
		"rules.user_agent.deny":                []string{"Ahrefs", "roger", "moz.com", "MJ12bot", "findlinks", "Semrush", "domain", "copyright", "archive"},
		"rules.user_agent.deny_empty":          false,
	}
}

// PanelSchema returns schema (nil: settings.DefaultSchema()) with
// "approval_requested" among the choices of notifications.events, as the
// PHP package extends whichever schema is bound.
func PanelSchema(schema *settings.Schema) *settings.Schema {
	if schema == nil {
		schema = settings.DefaultSchema()
	}
	events, err := schema.Setting("notifications.events")
	if err != nil || slices.Contains(events.Choices(), approvalRequested) {
		return schema
	}
	bounds := settings.Bounds{Choices: append(events.Choices(), approvalRequested)}
	// The key and the type are the schema's own, so they are valid.
	extended, _ := settings.NewSetting(events.Key(), events.Type(), bounds)
	return schema.With(extended)
}

// firewall is Firewall with its defaults.
type firewall struct {
	Firewall
	// loader reads the settings in force over Settings, as the catalog's
	// settings.Loader reads them for the firewall (the same store).
	loader *settings.Loader
	// catalog is Catalog, or one of Pipeline's stages, or of none.
	catalog *pipeline.Catalog
	// known says the app gives the firewall's pipeline (Catalog or
	// Pipeline); handBuilt that it is Pipeline, which the stored order and
	// switches do not reach.
	known, handBuilt bool
	// visitors is Options.Visitors.
	visitors *httpx.VisitorFactory
}

// behindEdge takes the trusted edge and its ranges from the visitor
// factory, which reads the client's address behind them: the Edge
// firewalls page then shows what the factory trusts. A trusted edge given
// beside a factory that reads none, or another one, is refused.
func behindEdge(f Firewall, visitors *httpx.VisitorFactory) (Firewall, error) {
	if visitors == nil {
		return f, nil
	}
	behind := visitors.Edge()
	switch {
	case f.TrustedEdge != "" && behind == "":
		return f, invalidFirewall(fmt.Sprintf("Firewall.TrustedEdge is %s, but Options.Visitors reads the client's address behind no edge network: build it with httpx.ForEdge(%q, ...), or leave TrustedEdge empty", f.TrustedEdge, string(f.TrustedEdge)))
	case f.TrustedEdge != "" && f.TrustedEdge != behind:
		return f, invalidFirewall(fmt.Sprintf("Firewall.TrustedEdge is %s, but Options.Visitors reads the client's address behind %s: leave TrustedEdge empty, and the panel shows the factory's", f.TrustedEdge, behind))
	case behind == "":
		return f, nil
	}
	f.TrustedEdge = behind
	if f.EdgeRanges == nil {
		trusted, _ := visitors.EdgeRanges()
		f.EdgeRanges = func(_ context.Context, edge enums.TrustedEdge) httpx.ProxyRanges {
			if edge == behind {
				ranges := trusted
				ranges.Edge, ranges.Ranges = behind, slices.Clone(trusted.Ranges)
				return ranges
			}
			return httpx.ShippedEdgeRanges(edge, "")
		}
	}
	return f, nil
}

func newFirewall(f Firewall, secret []byte, c contracts.Clock) (firewall, error) {
	if f.Pipeline != nil && f.Pipeline.Resolved() && f.Catalog == nil {
		return firewall{}, invalidFirewall("Firewall.Pipeline resolves its stages from a pipeline.Catalog (Catalog.Pipeline, setup.Shieldon.Pipeline): give that catalog as Firewall.Catalog instead, so the pages read the stages it runs")
	}
	if f.Catalog != nil {
		if err := f.sharesCatalogStores(); err != nil {
			return firewall{}, err
		}
	}
	if f.Rules == nil {
		f.Rules = storage.NewInMemoryRuleRepository(c)
	}
	if f.Logs == nil {
		f.Logs = storage.NewInMemoryLogRepository()
	}
	if f.Settings == nil {
		f.Settings = storage.NewInMemorySettingsRepository()
	}
	if f.EdgeState == nil {
		f.EdgeState = storage.NewInMemoryEdgeStateRepository()
	}
	f.Schema = PanelSchema(f.Schema)
	if f.Defaults == nil {
		f.Defaults = DefaultSettings()
	}
	if f.SettingsSecrets == nil {
		f.SettingsSecrets = SettingsBox(secret)
	}
	if f.EdgeRanges == nil {
		f.EdgeRanges = func(_ context.Context, edge enums.TrustedEdge) httpx.ProxyRanges {
			return httpx.ShippedEdgeRanges(edge, "")
		}
	}
	if f.CaptchaDrivers == nil {
		f.CaptchaDrivers = DefaultCaptchaDrivers
	}
	fw := firewall{Firewall: f, catalog: f.Catalog, known: f.Catalog != nil, loader: settings.NewLoader(f.Settings, f.Defaults, f.Schema)}
	if fw.catalog != nil && fw.catalog.Loader() != nil {
		// The pages read the settings as the firewall does: through the
		// catalog's own loader, its defaults and its schema.
		fw.loader = fw.catalog.Loader()
		fw.Schema = PanelSchema(fw.loader.Schema())
	}
	if fw.catalog == nil {
		cfg := pipeline.Config{Settings: fw.loader, Clock: c}
		if f.Pipeline != nil {
			fw.known, fw.handBuilt = true, true
			for _, stage := range f.Pipeline.Stages() {
				cfg.Stages = append(cfg.Stages, pipeline.Instance(stage))
			}
		}
		catalog, err := pipeline.NewCatalog(cfg)
		if err != nil {
			return firewall{}, fmt.Errorf("panel: Firewall.Pipeline: %w", err)
		}
		fw.catalog = catalog
	}
	return fw, nil
}

// sharesCatalogStores checks that the panel writes the settings and the
// rules where Catalog reads them, taking Catalog's for those not given:
// a panel over another store would switch stages the firewall never
// sees.
func (f *Firewall) sharesCatalogStores() error {
	if loader := f.Catalog.Loader(); loader != nil {
		if err := agreesWith(loader, f.Defaults, f.Schema); err != nil {
			return err
		}
		store, ok := loader.Store().(contracts.SettingsRepository)
		switch {
		case f.Settings == nil && ok:
			f.Settings = store
		case f.Settings == nil:
			return invalidFirewall("Firewall.Catalog reads its settings from a store the panel cannot store them in (no contracts.SettingsRepository): build its settings.Loader over the panel's Settings store")
		case f.Settings != nil && !same(f.Settings, loader.Store()):
			return invalidFirewall("Firewall.Settings is not the store Firewall.Catalog reads its settings from: the order and switches stored here would not reach the firewall; give the same store, or leave Settings nil")
		}
	}
	if catalogRules := f.Catalog.Rules(); catalogRules != nil {
		switch {
		case f.Rules == nil:
			f.Rules = catalogRules
		case !same(f.Rules, catalogRules):
			return invalidFirewall("Firewall.Rules is not the store Firewall.Catalog's rule list reads: give the same store, or leave Rules nil")
		}
	}
	return nil
}

// agreesWith checks that the Defaults and the Schema given to the panel,
// when given, are those of the loader the catalog reads the settings
// through: the panel reads them through that loader, so others would
// show defaults and settings the firewall does not have.
func agreesWith(loader *settings.Loader, defaults map[string]any, schema *settings.Schema) error {
	theirs := PanelSchema(loader.Schema())
	if schema != nil && !slices.EqualFunc(PanelSchema(schema).All(), theirs.All(), sameSetting) {
		return invalidFirewall("Firewall.Schema is not the schema Firewall.Catalog reads its settings with: give the catalog's loader the same schema, or leave Schema nil")
	}
	if defaults == nil {
		return nil
	}
	given, err := settings.Resolve(settings.Nest(defaults), nil, loader.Schema(), "")
	if err != nil {
		return invalidFirewall("Firewall.Defaults: " + err.Error())
	}
	inForce, err := loader.Defaults()
	if err != nil {
		return invalidFirewall("Firewall.Catalog's settings defaults: " + err.Error())
	}
	if !reflect.DeepEqual(given.All(), inForce.All()) {
		return invalidFirewall("Firewall.Defaults are not the defaults Firewall.Catalog reads its settings over: give the catalog's loader the same defaults, or leave Defaults nil")
	}
	return nil
}

// sameSetting reports whether two settings have the same key, type and
// bounds a page shows.
func sameSetting(a, b settings.Setting) bool {
	aMin, aHasMin := a.Min()
	bMin, bHasMin := b.Min()
	aMax, aHasMax := a.Max()
	bMax, bHasMax := b.Max()
	return a.Key() == b.Key() && a.Type() == b.Type() && slices.Equal(a.Choices(), b.Choices()) &&
		aMin == bMin && aHasMin == bHasMin && aMax == bMax && aHasMax == bHasMax
}

// same reports whether two stores are the same one. Stores of a type
// that cannot be compared are never the same.
func same(a, b any) bool {
	if a == nil || b == nil || reflect.TypeOf(a) != reflect.TypeOf(b) || !reflect.TypeOf(a).Comparable() {
		return false
	}
	return a == b
}

func invalidFirewall(message string) error {
	return errors.Join(ErrInvalidOptions, errors.New(message))
}

// SettingsBox returns the box the panel opens the stored credentials with
// when Firewall.SettingsSecrets is nil: AES-256-GCM under a key derived
// from the panel's secret key. Give actions.UpdateSettings and the edge
// sync the same box.
func SettingsBox(secretKey []byte) settings.SecretBox {
	// A derived key is 32 bytes, which AES-256 takes.
	box, _ := settings.NewAESGCMBox(derive(secretKey, "settings secrets"))
	return box
}

// settings returns the settings in force, read as the firewall reads
// them.
func (f *firewall) settings(ctx context.Context) (*settings.Settings, error) {
	return f.loader.Load(ctx)
}

// defaultSettings returns the settings as the defaults give them, none
// stored.
func (f *firewall) defaultSettings() (*settings.Settings, error) {
	return f.loader.Defaults()
}
