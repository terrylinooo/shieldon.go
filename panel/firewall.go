package panel

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/probes"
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
	// settings.DefaultSchema(), whose notifications.events also takes
	// "approval_requested" (an API key's write waiting for approval), as
	// the PHP package adds it.
	Schema *settings.Schema
	// Defaults are the settings' values when none is stored, by dotted
	// key ("bans.temporary_seconds"): the Settings page's "default", and
	// what "Use config value" brings back. nil: DefaultSettings().
	Defaults map[string]any
	// SettingsSecrets opens the credentials stored in Settings (sealed by
	// actions.UpdateSettings), to build the edge providers. nil: AES-256-GCM
	// under a key derived from Options.SecretKey (SettingsBox); give the
	// edge sync the same box.
	SettingsSecrets settings.SecretBox
	// Pipeline returns the inspection pipeline as it runs, for the
	// dashboard's stages and the System page's checks. nil: not known
	// (the dashboard lists no stage).
	Pipeline func(ctx context.Context) (*pipeline.Layout, error)
	// Disabled says the firewall is switched off (the dashboard's
	// "Firewall: Off"); LogsDisabled that blocked requests are not logged.
	Disabled     bool
	LogsDisabled bool
	// TrustedEdge is the edge network the client address is read behind
	// (httpx.ForEdge's), "" for none: the Edge firewalls page shows it.
	TrustedEdge enums.TrustedEdge
	// TrustedBots tells a verified crawler, which the edge never blocks
	// (edge.NewSafety's). nil: none is checked here.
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

	// Components keeps the components built in the panel, which the Rule
	// components page shows in the pipeline (switched on or off by the
	// stored pipeline settings). nil: an empty store in memory.
	Components components.Repository
	// AppStage returns the app's own stage of an id (a stage of Pipeline
	// that is not Shieldon's), for the Rule components page's dry run,
	// which runs the stages checked in memory; nil, or a nil stage: the
	// dry run cannot try that stage and fails. The built-in stages and the
	// components are built by the panel from the settings.
	AppStage func(id string) inspection.Stage
	// Traps are the honeypot's traps, as the app's honeypot stage reads
	// them (a *honeypot.TrapFile): the dry run's honeypot. nil: none, so
	// it denies nothing.
	Traps checks.TrapSource
	// Routes are the app's routes, which win over a probe pattern: the
	// probe tester says which answers a path, and the dry run's probes
	// stage lets it through. nil: none known.
	Routes probes.AppRoutes
	// ProbeGroups are the scanner probes' groups the configuration gives,
	// before the settings switch them off. nil: probes.DefaultGroups().
	ProbeGroups []probes.ProbeGroup
	// Crawlers are the trusted crawlers the honeypot and the probes spare
	// a long ban while the trusted crawlers' stage runs before them. nil:
	// checks.DefaultTrustedBots().
	Crawlers []checks.TrustedBot
	// HeaderDeny is the headers' deny list the configuration gives
	// (checks.NewHeaderRule's), for the dry run's header stage.
	HeaderDeny []checks.HeaderFragments
	// EdgeRanges returns the ranges an edge network connects from, as the
	// trusted-proxy presets read them: the Edge firewalls page lists and
	// searches them. nil: the ranges Shieldon ships
	// (httpx.ShippedEdgeRanges). An app that refreshes them into a
	// directory gives httpx.LoadEdgeRanges(edge, directory).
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
	defaults map[string]any // nested, for settings.Resolve
}

func newFirewall(f Firewall, secret []byte, c contracts.Clock) firewall {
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
	if f.Components == nil {
		f.Components = storage.NewInMemoryComponentRepository()
	}
	if f.EdgeRanges == nil {
		f.EdgeRanges = func(_ context.Context, edge enums.TrustedEdge) httpx.ProxyRanges {
			return httpx.ShippedEdgeRanges(edge, "")
		}
	}
	if f.CaptchaDrivers == nil {
		f.CaptchaDrivers = DefaultCaptchaDrivers
	}
	return firewall{Firewall: f, defaults: nest(f.Defaults)}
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

// nest turns settings by dotted key into the nested configuration
// settings.Resolve layers the stored ones over.
func nest(flat map[string]any) map[string]any {
	nested := map[string]any{}
	for _, key := range slices.Sorted(maps.Keys(flat)) {
		level := nested
		parts := strings.Split(key, ".")
		for _, part := range parts[:len(parts)-1] {
			next, ok := level[part].(map[string]any)
			if !ok {
				next = map[string]any{}
				level[part] = next
			}
			level = next
		}
		level[parts[len(parts)-1]] = flat[key]
	}
	return nested
}

// settings returns the settings in force: the stored ones over the
// defaults.
func (f *firewall) settings(ctx context.Context) (*settings.Settings, error) {
	stored, err := f.Settings.All(ctx)
	if err != nil {
		return nil, err
	}
	return settings.Resolve(f.defaults, stored, f.Schema, "")
}

// defaultSettings returns the settings as the defaults give them, none
// stored.
func (f *firewall) defaultSettings() (*settings.Settings, error) {
	return settings.Resolve(f.defaults, nil, f.Schema, "")
}
