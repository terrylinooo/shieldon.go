package settings

import (
	"fmt"
	"regexp"
	"slices"
	"sort"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/probes"
)

const (
	// MaxEdgeEntries is the most bans pushed to one provider that may be
	// set ("edge.max_entries").
	MaxEdgeEntries = 1_000_000
	// MaxLogDays is the longest log retention that may be set, a hundred
	// years: enough for any retention, small enough to subtract (PHP
	// PruneExpired::MAX_LOG_DAYS; actions.MaxLogDays is the same).
	MaxLogDays = 36_500
)

// EdgeProviderField is one field of a built-in edge provider, stored under
// "edge.providers.<Provider>.<Field>"; edge.FromSettings reads it as
// "<Provider>_<Field>".
type EdgeProviderField struct {
	Provider string
	Field    string
	Type     enums.SettingType
}

// EdgeProviderFields returns the fields of the built-in edge providers, in
// PHP's order (SettingsSchema::EDGE_PROVIDERS).
func EdgeProviderFields() []EdgeProviderField {
	secret, str, boolean := enums.SettingTypeSecret, enums.SettingTypeNullableString, enums.SettingTypeBool
	return []EdgeProviderField{
		{"cloudflare", "api_token", secret},
		{"cloudflare", "account_id", str},
		{"cloudflare", "list_id", str},
		{"aws", "access_key_id", str},
		{"aws", "secret_access_key", secret},
		{"aws", "session_token", secret},
		{"aws", "region", str},
		{"aws", "scope", str},
		{"aws", "ipv4_set_name", str},
		{"aws", "ipv4_set_id", str},
		{"aws", "ipv6_set_name", str},
		{"aws", "ipv6_set_id", str},
		{"google", "credentials", secret},
		{"google", "project_id", str},
		{"google", "location", str},
		{"google", "ipv4_group", str},
		{"google", "ipv6_group", str},
		{"azure", "tenant_id", str},
		{"azure", "client_id", str},
		{"azure", "client_secret", secret},
		{"azure", "subscription_id", str},
		{"azure", "resource_group", str},
		{"azure", "policy_name", str},
		{"azure", "policy_type", str},
		{"azure", "match_variable", str},
		{"azure", "ipv6", boolean},
	}
}

// OrderedPair names two integer settings where the first must not exceed
// the second.
type OrderedPair struct {
	Lower, Upper string
}

// Schema is which settings may be edited at run time (stored in a
// contracts.SettingsRepository, for example from an admin panel), and what
// each accepts (PHP SettingsSchema).
//
// Keys follow the layout of the static configuration, so a stored value
// replaces the static one under the same key. Anything that names a type,
// a connection, a file or a route stays static on purpose: a panel must
// not be able to load code or move data. The edge firewalls' credentials
// are the one kind of credential that may be stored (SettingTypeSecret),
// sealed, so an administrator can set up an edge without a deploy. Apps
// add their own settings with With. A Schema is immutable.
type Schema struct {
	settings map[string]Setting
	keys     []string
	ordered  []OrderedPair
}

// NewSchema returns a schema of the settings (a later one replaces an
// earlier one with the same key) and the pairs of integer keys where the
// first must not exceed the second.
func NewSchema(settings []Setting, ordered []OrderedPair) *Schema {
	byKey := make(map[string]Setting, len(settings))
	for _, s := range settings {
		byKey[s.key] = s
	}
	keys := make([]string, 0, len(byKey))
	for key := range byKey {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return &Schema{settings: byKey, keys: keys, ordered: slices.Clone(ordered)}
}

var (
	nonBlank      = regexp.MustCompile(`\S`)
	captchaDriver = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	headerName    = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
)

func ptr(i int64) *int64 { return &i }

// DefaultSchema returns the settings Shieldon's own stages, pages and
// listeners read (PHP SettingsSchema::defaults()).
func DefaultSchema() *Schema {
	positive := func(key string) Setting { return define(key, enums.SettingTypeInt, Bounds{Min: ptr(1)}) }
	limit := func(key string) Setting { return define(key, enums.SettingTypeNullableInt, Bounds{Min: ptr(1)}) }
	boolean := func(key string) Setting { return define(key, enums.SettingTypeBool, Bounds{}) }
	fragments := func(key string) Setting {
		return define(key, enums.SettingTypeStrings, Bounds{Pattern: nonBlank})
	}
	strs := func(key string, pattern Matcher) Setting {
		return define(key, enums.SettingTypeStrings, Bounds{Pattern: pattern})
	}
	banSeconds := Bounds{Min: ptr(0), Max: ptr(inspection.MaxBanSeconds)}
	stageIDs := MatchFunc(inspection.IsAnyStageID)
	groups := MatchFunc(probes.IsGroupName)
	patterns := MatchFunc(probes.IsPatternSyntax)

	settings := []Setting{
		define("rules.ip.allow", enums.SettingTypeIPRanges, Bounds{}),
		define("rules.ip.deny", enums.SettingTypeIPRanges, Bounds{}),
		boolean("rules.ip.deny_all"),
		boolean("rules.trusted_bots.deny_impostors"),
		fragments("rules.user_agent.deny"),
		boolean("rules.user_agent.deny_empty"),
		strs("rules.header.require", headerName),
		fragments("rules.rdns.deny"),
		boolean("rules.rdns.require_hostname"),
		boolean("rules.rdns.require_forward_match"),
		limit("filters.frequency.per_second"),
		limit("filters.frequency.per_minute"),
		limit("filters.frequency.per_hour"),
		limit("filters.frequency.per_day"),
		positive("filters.cookie.limit"),
		positive("filters.cookie.window"),
		positive("filters.referer.limit"),
		positive("filters.referer.window"),
		positive("filters.multi_session.limit"),
		positive("filters.multi_session.window"),
		positive("filters.session_limit.limit"),
		positive("filters.session_limit.period"),
		// How long a client that requests a decoy URL is banned; null or
		// 0 for good.
		define("honeypot.ban_seconds", enums.SettingTypeNullableInt, banSeconds),
		// Whether a browser's request made for another site bans too
		// (the tripwire).
		boolean("honeypot.ban_cross_site"),
		// The scanner probes (checks.ProbeRule): the changes from the
		// catalogue's defaults, groups on by default switched off and
		// groups of probes.DefaultOff switched on (a name the catalogue
		// lacks changes nothing), the administrator's own patterns and
		// exceptions, and the ban.
		strs("probes.disabled_groups", groups),
		strs("probes.enabled_groups", groups),
		strs("probes.patterns", patterns),
		strs("probes.exceptions", patterns),
		define("probes.ban_seconds", enums.SettingTypeNullableInt, banSeconds),
		define("probes.ban_after", enums.SettingTypeInt, Bounds{Min: ptr(1), Max: ptr(inspection.MaxBanAfter)}),
		define("probes.ban_window", enums.SettingTypeInt, Bounds{Min: ptr(1), Max: ptr(inspection.MaxBanWithin)}),
		boolean("probes.ban_cross_site"),
		limit("bans.temporary_seconds"),
		boolean("bans.escalation.enabled"),
		positive("bans.escalation.attempts"),
		positive("bans.escalation.within"),
		positive("bans.escalation.reset_after"),
		define("captcha.driver", enums.SettingTypeString, Bounds{Pattern: captchaDriver}),
		// Not checked here: the pages leave a bad link out and log it, so
		// a typo never turns them into an error page.
		define("pages.contact_url", enums.SettingTypeNullableString, Bounds{}),
		boolean("pages.show_reason"),
		define("logs.retention_days", enums.SettingTypeNullableInt, Bounds{Min: ptr(1), Max: ptr(MaxLogDays)}),
		define("notifications.events", enums.SettingTypeStrings, Bounds{Choices: []string{
			"ban_escalated", "temporary_ban", "manual_ban", "honeypot_ban", "probe_ban", "stage_ban",
		}}),
		// Not limited to the built-in drivers: the edge setup reports a
		// name it does not know, so a typo never fails a request.
		define("edge.drivers", enums.SettingTypeNames, Bounds{}),
		boolean("edge.dry_run"),
		define("edge.max_entries", enums.SettingTypeInt, Bounds{Min: ptr(1), Max: ptr(MaxEdgeEntries)}),
		define("edge.never_block", enums.SettingTypeIPRanges, Bounds{}),
		boolean("edge.skip_trusted_bots"),
		boolean("edge.sync_on_change"),
		// The pipeline's order and the stages switched on or off against
		// the configuration (pipeline.Layout), stored by the Rule
		// components page. An id only picks among the stages the
		// configuration and the panel offer: none is loaded by its name.
		strs("pipeline.order", stageIDs),
		strs("pipeline.enabled", stageIDs),
		strs("pipeline.disabled", stageIDs),
	}
	// The fields of the edge providers. Their values are checked by the
	// drivers when they are built, not here, so a value the drivers read
	// loosely (a scope in lower case) keeps working.
	for _, f := range EdgeProviderFields() {
		settings = append(settings, define(fmt.Sprintf("edge.providers.%s.%s", f.Provider, f.Field), f.Type, Bounds{}))
	}
	return NewSchema(settings, []OrderedPair{{"bans.escalation.within", "bans.escalation.reset_after"}})
}

// With returns this schema with more settings, replacing any with the
// same key.
func (s *Schema) With(settings ...Setting) *Schema {
	return NewSchema(append(s.All(), settings...), s.ordered)
}

// Has reports whether key is an editable setting.
func (s *Schema) Has(key string) bool {
	_, ok := s.settings[key]
	return ok
}

// Setting returns the setting of a key. It returns an
// *InvalidSettingError, with no Key (there is no such setting), when the
// key is not an editable setting.
func (s *Schema) Setting(key string) (Setting, error) {
	setting, ok := s.settings[key]
	if !ok {
		return Setting{}, invalidSetting("", nil, `"%s" is not a setting that can be changed at run time.`, key)
	}
	return setting, nil
}

// All returns every setting, sorted by key.
func (s *Schema) All() []Setting {
	all := make([]Setting, 0, len(s.keys))
	for _, key := range s.keys {
		all = append(all, s.settings[key])
	}
	return all
}

// AssertConsistent checks the rules that span several settings, reading
// each resolved value with value. It returns an *InvalidSettingError,
// keyed by the lower setting, when a rule is broken.
func (s *Schema) AssertConsistent(value func(key string) (any, bool)) error {
	for _, pair := range s.ordered {
		low, _ := value(pair.Lower)
		high, _ := value(pair.Upper)
		l, lok := low.(int)
		h, hok := high.(int)
		if lok && hok && l > h {
			return invalidSetting(pair.Lower, nil, `Setting "%s" must not be greater than "%s".`, pair.Lower, pair.Upper)
		}
	}
	return nil
}
