package settings_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/settings"
)

// staticConfig is the static configuration of PHP SettingsTest's
// beforeEach.
func staticConfig() map[string]any {
	return map[string]any{
		"stages":  []any{`App\Stage`},
		"filters": map[string]any{"frequency": map[string]any{"per_second": "5", "per_minute": 60, "per_hour": nil}},
		"rules":   map[string]any{"ip": map[string]any{"allow": []any{"10.0.0.0/8"}, "deny_all": "false"}},
		"pages":   map[string]any{"contact_url": ""},
	}
}

func resolve(t *testing.T, static, stored map[string]any, schema *settings.Schema) *settings.Settings {
	t.Helper()
	s, err := settings.Resolve(static, stored, schema, "")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func get(s *settings.Settings, key string) any {
	v, _ := s.Get(key)
	return v
}

// PHP SettingsTest: "layers stored settings over the static configuration"
func TestLayersStoredSettingsOverTheStaticConfiguration(t *testing.T) {
	static := staticConfig()
	s := resolve(t, static, map[string]any{
		"filters.frequency.per_minute": 30,
		"bans.temporary_seconds":       nil,
		"pages.show_reason":            true,
	}, settings.DefaultSchema())

	if got := get(s, "filters.frequency"); !reflect.DeepEqual(got, map[string]any{"per_second": 5, "per_minute": 30, "per_hour": nil}) {
		t.Errorf("filters.frequency = %#v", got)
	}
	if got := get(s, "bans"); !reflect.DeepEqual(got, map[string]any{"temporary_seconds": nil}) {
		t.Errorf("bans = %#v", got)
	}
	if b, err := s.Bool("pages.show_reason", false); !b || err != nil {
		t.Errorf("pages.show_reason = %v, %v", b, err)
	}
	if got := get(s, "stages"); !reflect.DeepEqual(got, []any{`App\Stage`}) {
		t.Errorf("stages = %#v", got)
	}
	if !s.IsStored("filters.frequency.per_minute") || s.IsStored("filters.frequency.per_second") {
		t.Error("IsStored")
	}
	// The static configuration is left as it was.
	if !reflect.DeepEqual(static, staticConfig()) {
		t.Errorf("static changed: %#v", static)
	}
}

// PHP SettingsTest: "types static values of editable keys, so environment strings work"
func TestTypesStaticValuesOfEditableKeysSoEnvironmentStringsWork(t *testing.T) {
	s := resolve(t, staticConfig(), nil, settings.DefaultSchema())

	if v, err := s.NullableInt("filters.frequency.per_second", nil); err != nil || v == nil || *v != 5 {
		t.Errorf("per_second = %v, %v", v, err)
	}
	if b, err := s.Bool("rules.ip.deny_all", true); b || err != nil {
		t.Errorf("deny_all = %v, %v", b, err)
	}
	if v, ok := s.Get("pages.contact_url"); v != nil || !ok {
		t.Errorf("contact_url = %#v, %v", v, ok)
	}
	if v, err := s.Strings("rules.ip.allow"); !slices.Equal(v, []string{"10.0.0.0/8"}) || err != nil {
		t.Errorf("allow = %v, %v", v, err)
	}
	if _, ok := s.Get("filters.cookie.limit"); ok {
		t.Error("filters.cookie.limit is set")
	}
	if section, err := s.Section("filters.frequency"); err != nil || section["per_minute"] != 60 {
		t.Errorf("section = %v, %v", section, err)
	}
}

// PHP SettingsTest: "ignores stored keys the schema does not know"
func TestIgnoresStoredKeysTheSchemaDoesNotKnow(t *testing.T) {
	s := resolve(t, staticConfig(), map[string]any{"stages": []any{"Evil"}, "old.key": 1}, settings.DefaultSchema())
	if got := get(s, "stages"); !reflect.DeepEqual(got, []any{`App\Stage`}) {
		t.Errorf("stages = %#v", got)
	}
	if _, ok := s.Get("old"); ok {
		t.Error("old is set")
	}
}

// PHP SettingsTest: "refuses a stored or static value that does not fit"
func TestRefusesAStoredOrStaticValueThatDoesNotFit(t *testing.T) {
	cases := map[string]struct{ static, stored map[string]any }{
		"stored zero limit":           {nil, map[string]any{"filters.frequency.per_minute": 0}},
		"stored string list":          {nil, map[string]any{"rules.ip.deny": "not a list"}},
		"stored bad CIDR":             {nil, map[string]any{"rules.ip.deny": []any{"192.0.2.0/33"}}},
		"static bool":                 {map[string]any{"rules": map[string]any{"ip": map[string]any{"deny_all": "maybe"}}}, nil},
		"static float":                {map[string]any{"filters": map[string]any{"cookie": map[string]any{"limit": 1.5}}}, nil},
		"escalation windows reversed": {nil, map[string]any{"bans.escalation.within": 60, "bans.escalation.reset_after": 30}},
		"unknown driver name":         {nil, map[string]any{"captcha.driver": "../evil"}},
		"blank fragment":              {nil, map[string]any{"rules.user_agent.deny": []any{" "}}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := settings.Resolve(c.static, c.stored, settings.DefaultSchema(), ""); !errors.Is(err, settings.ErrInvalidArgument) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

// PHP SettingsTest: "reads typed values and refuses the wrong type"
func TestReadsTypedValuesAndRefusesTheWrongType(t *testing.T) {
	s := resolve(t, map[string]any{"custom": "text"}, nil, settings.DefaultSchema())
	if v, err := s.Int("filters.cookie.limit", 5); v != 5 || err != nil {
		t.Errorf("Int = %v, %v", v, err)
	}
	_, err := s.Int("custom", 1)
	if !errors.Is(err, settings.ErrInvalidArgument) || err.Error() != `Setting "custom" must be an integer.` {
		t.Errorf("err = %v", err)
	}
}

// PHP SettingsTest: "lets apps add settings"
func TestLetsAppsAddSettings(t *testing.T) {
	min, max := int64(1), int64(10)
	setting, err := settings.NewSetting("app.max_items", enums.SettingTypeInt, settings.Bounds{Min: &min, Max: &max})
	if err != nil {
		t.Fatal(err)
	}
	base := settings.DefaultSchema()
	schema := base.With(setting)
	if got := get(resolve(t, nil, map[string]any{"app.max_items": "7"}, schema), "app.max_items"); got != 7 {
		t.Errorf("app.max_items = %#v", got)
	}
	if !schema.Has("app.max_items") || base.Has("app.max_items") {
		t.Error("Has")
	}
	_, err = settings.Resolve(nil, map[string]any{"app.max_items": 11}, schema, "")
	if err == nil || !strings.Contains(err.Error(), "between 1 and 10") {
		t.Errorf("err = %v", err)
	}
}

func setting(t *testing.T, key string, typ enums.SettingType, bounds settings.Bounds) settings.Setting {
	t.Helper()
	s, err := settings.NewSetting(key, typ, bounds)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// PHP SettingsTest: "normalizes each type"
func TestNormalizesEachType(t *testing.T) {
	cases := []struct {
		typ     enums.SettingType
		in, out any
	}{
		{enums.SettingTypeBool, "on", true},
		{enums.SettingTypeBool, "0", false},
		{enums.SettingTypeInt, "-3", -3},
		{enums.SettingTypeNullableInt, nil, nil},
		{enums.SettingTypeString, "x", "x"},
		{enums.SettingTypeNullableString, "", nil},
		{enums.SettingTypeStrings, []any{"a", "b"}, []string{"a", "b"}},
		{enums.SettingTypeIPRanges, []string{"2001:db8::/32", "192.0.2.1"}, []string{"2001:db8::/32", "192.0.2.1"}},
	}
	for _, c := range cases {
		got, err := setting(t, "a.b", c.typ, settings.Bounds{}).Normalize(c.in)
		if err != nil || !reflect.DeepEqual(got, c.out) {
			t.Errorf("%s %#v = %#v, %v", c.typ, c.in, got, err)
		}
	}
}

// PHP SettingsTest: "refuses a value of the wrong type"
func TestRefusesAValueOfTheWrongType(t *testing.T) {
	cases := map[string]struct {
		typ     enums.SettingType
		in      any
		message string
	}{
		"string from an integer": {enums.SettingTypeString, 5, `Setting "a.b" must be a string of at most 2048 bytes.`},
		"string too long":        {enums.SettingTypeString, strings.Repeat("x", 2049), `Setting "a.b" must be a string of at most 2048 bytes.`},
		"list with an integer":   {enums.SettingTypeStrings, []any{"a", 5}, `Setting "a.b" must be a string of at most 2048 bytes.`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := setting(t, "a.b", c.typ, settings.Bounds{}).Normalize(c.in)
			var invalid *settings.InvalidSettingError
			if !errors.As(err, &invalid) || err.Error() != c.message || invalid.Key != "a.b" {
				t.Errorf("err = %v", err)
			}
		})
	}
}

// PHP SettingsTest: "refuses a list of strings that is not a list"
func TestRefusesAListOfStringsThatIsNotAList(t *testing.T) {
	for name, value := range map[string]any{
		"a string":             "text",
		"a map":                map[string]any{"a": "b"},
		"a list with a number": []any{"a", 1},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := resolve(t, map[string]any{"custom": value}, nil, settings.DefaultSchema()).Strings("custom")
			if err == nil || err.Error() != `Setting "custom" must be a list of strings.` {
				t.Errorf("err = %v", err)
			}
		})
	}
}

// PHP SettingsTest: "accepts only the choices of a setting that lists them"
func TestAcceptsOnlyTheChoicesOfASettingThatListsThem(t *testing.T) {
	one := setting(t, "a.b", enums.SettingTypeString, settings.Bounds{Choices: []string{"one", "two"}})
	many := setting(t, "a.c", enums.SettingTypeStrings, settings.Bounds{Choices: []string{"one", "two"}})

	if got, err := one.Normalize("two"); got != "two" || err != nil {
		t.Errorf("one = %v, %v", got, err)
	}
	if got, err := many.Normalize([]any{"two", "one"}); !reflect.DeepEqual(got, []string{"two", "one"}) || err != nil {
		t.Errorf("many = %v, %v", got, err)
	}
	if _, err := one.Normalize("three"); err == nil || err.Error() != `Setting "a.b" does not accept "three".` {
		t.Errorf("one three = %v", err)
	}
	if _, err := many.Normalize([]any{"one", "three"}); err == nil || err.Error() != `Setting "a.c" does not accept "three".` {
		t.Errorf("many three = %v", err)
	}
}

// PHP SettingsTest: "offers the notification events as choices"
func TestOffersTheNotificationEventsAsChoices(t *testing.T) {
	s, err := settings.DefaultSchema().Setting("notifications.events")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"ban_escalated", "temporary_ban", "manual_ban", "honeypot_ban", "probe_ban", "stage_ban"}
	if !slices.Equal(s.Choices(), want) {
		t.Errorf("Choices() = %v", s.Choices())
	}
}

// PHP SettingsTest: "refuses a key that is not editable"
func TestRefusesAKeyThatIsNotEditable(t *testing.T) {
	_, err := settings.DefaultSchema().Setting("stages")
	var invalid *settings.InvalidSettingError
	if !errors.As(err, &invalid) || invalid.Key != "" || !strings.Contains(err.Error(), "not a setting that can be changed") {
		t.Errorf("err = %v", err)
	}
}

// PHP SettingsTest: "reads names from a list or a string separated by commas"
func TestReadsNamesFromAListOrAStringSeparatedByCommas(t *testing.T) {
	cases := map[string]struct {
		in  any
		out []string
	}{
		"string": {" Cloudflare, aws,,cloudflare ", []string{"cloudflare", "aws"}},
		"list":   {[]any{"Google", "azure"}, []string{"google", "azure"}},
		"null":   {nil, []string{}},
		"empty":  {"", []string{}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := setting(t, "a.b", enums.SettingTypeNames, settings.Bounds{}).Normalize(c.in)
			if err != nil || !reflect.DeepEqual(got, c.out) {
				t.Errorf("got %#v, %v", got, err)
			}
		})
	}
}

// PHP SettingsTest: "refuses names that are not strings, or not among its choices"
func TestRefusesNamesThatAreNotStringsOrNotAmongItsChoices(t *testing.T) {
	s := setting(t, "a.b", enums.SettingTypeNames, settings.Bounds{Choices: []string{"one", "two"}})
	if got, err := s.Normalize("Two,one"); !reflect.DeepEqual(got, []string{"two", "one"}) || err != nil {
		t.Errorf("got %v, %v", got, err)
	}
	if _, err := s.Normalize("one,three,four"); err == nil || err.Error() != `Setting "a.b" does not accept "three", "four".` {
		t.Errorf("err = %v", err)
	}
	if _, err := s.Normalize([]any{1}); err == nil || err.Error() != `Setting "a.b" must be a list of names, or names separated by commas.` {
		t.Errorf("err = %v", err)
	}
	if _, err := s.Normalize(map[string]any{"a": "one"}); err == nil || !strings.Contains(err.Error(), "must be a list of names") {
		t.Errorf("err = %v", err)
	}
}

// PHP SettingsTest: "takes a secret as a string or null, and never quotes it"
func TestTakesASecretAsAStringOrNullAndNeverQuotesIt(t *testing.T) {
	s := setting(t, "a.b", enums.SettingTypeSecret, settings.Bounds{})
	for in, want := range map[string]any{"token": "token", "": nil, strings.Repeat("x", 65_536): strings.Repeat("x", 65_536)} {
		if got, err := s.Normalize(in); got != want || err != nil {
			t.Errorf("Normalize(%.10q) = %.10q, %v", in, got, err)
		}
	}
	if got, err := s.Normalize(nil); got != nil || err != nil {
		t.Errorf("Normalize(nil) = %v, %v", got, err)
	}
	const message = `Setting "a.b" must be a string of at most 65536 bytes, or null.`
	for _, in := range []any{[]any{"token"}, strings.Repeat("y", 65_537)} {
		if _, err := s.Normalize(in); err == nil || err.Error() != message {
			t.Errorf("err = %v", err)
		}
	}
}

// PHP SettingsTest: "lets the edge firewalls be set up at run time"
func TestLetsTheEdgeFirewallsBeSetUpAtRunTime(t *testing.T) {
	schema := settings.DefaultSchema()
	s := resolve(t, map[string]any{"edge": map[string]any{
		"drivers": "cloudflare,gcp", "max_entries": "50",
		"providers": map[string]any{"azure": map[string]any{"ipv6": "false"}},
	}}, nil, schema)

	if got := get(s, "edge.drivers"); !reflect.DeepEqual(got, []string{"cloudflare", "gcp"}) {
		t.Errorf("drivers = %#v", got)
	}
	if got := get(s, "edge.max_entries"); got != 50 {
		t.Errorf("max_entries = %#v", got)
	}
	if got, ok := s.Get("edge.providers.azure.ipv6"); got != false || !ok {
		t.Errorf("ipv6 = %#v", got)
	}
	if token, _ := schema.Setting("edge.providers.cloudflare.api_token"); token.Type() != enums.SettingTypeSecret {
		t.Errorf("api_token type = %s", token.Type())
	}
	if scope, _ := schema.Setting("edge.providers.aws.scope"); scope.Type() != enums.SettingTypeNullableString {
		t.Errorf("scope type = %s", scope.Type())
	}
	_, err := settings.Resolve(map[string]any{"edge": map[string]any{"max_entries": 0}}, nil, schema, "")
	var invalid *settings.InvalidSettingError
	if !errors.As(err, &invalid) || !strings.Contains(err.Error(), "between 1 and 1000000") {
		t.Errorf("err = %v", err)
	}
}

// PHP SettingsTest: "gives a credential in a Secret: the static one as it is, a stored one opened"
func TestGivesACredentialInASecretTheStaticOneAsItIsAStoredOneOpened(t *testing.T) {
	ctx := t.Context()
	box := fakes.ReversingSecretBox{}
	sealed, _ := box.Seal(ctx, "from-store")
	s := resolve(t,
		map[string]any{"edge": map[string]any{"providers": map[string]any{
			"cloudflare": map[string]any{"api_token": "from-config"},
			"aws":        map[string]any{"secret_access_key": "from-config"},
		}}},
		map[string]any{"edge.providers.aws.secret_access_key": sealed, "edge.providers.azure.client_secret": nil},
		settings.DefaultSchema(),
	)

	if secret, err := s.Secret(ctx, "edge.providers.cloudflare.api_token", nil); secret.Reveal() != "from-config" || err != nil {
		t.Errorf("cloudflare = %v", err)
	}
	if secret, err := s.Secret(ctx, "edge.providers.aws.secret_access_key", box); secret.Reveal() != "from-store" || err != nil {
		t.Errorf("aws = %v", err)
	}
	if secret, err := s.Secret(ctx, "edge.providers.azure.client_secret", nil); !secret.IsZero() || err != nil {
		t.Errorf("azure = %v", err)
	}
	if secret, err := s.Secret(ctx, "edge.providers.google.credentials", box); !secret.IsZero() || err != nil {
		t.Errorf("google = %v", err)
	}
}

// PHP SettingsTest: "refuses a stored credential it cannot open, naming it"
func TestRefusesAStoredCredentialItCannotOpenNamingIt(t *testing.T) {
	cases := map[string]struct {
		box     settings.SecretBox
		message string
	}{
		"sealed elsewhere": {fakes.ReversingSecretBox{}, `Setting "edge.providers.aws.secret_access_key" was stored encrypted with another key (was the encryption key, APP_KEY in Laravel, changed?) or altered: enter it again.`},
		"no box":           {nil, `Setting "edge.providers.aws.secret_access_key" is stored sealed and needs a SecretBox to be opened.`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := resolve(t, nil, map[string]any{"edge.providers.aws.secret_access_key": "not sealed"}, settings.DefaultSchema())
			_, err := s.Secret(t.Context(), "edge.providers.aws.secret_access_key", c.box)
			var unreadable *settings.UnreadableSecretError
			if !errors.As(err, &unreadable) || err.Error() != c.message || unreadable.Key != "edge.providers.aws.secret_access_key" {
				t.Errorf("err = %v", err)
			}
			if !errors.Is(err, settings.ErrUnreadableSecret) {
				t.Error("not ErrUnreadableSecret")
			}
		})
	}
}

// PHP SettingsTest: "refuses a credential that is not a string"
func TestRefusesACredentialThatIsNotAString(t *testing.T) {
	s := resolve(t, map[string]any{"custom": []any{"a"}}, nil, settings.DefaultSchema())
	_, err := s.Secret(t.Context(), "custom", nil)
	if !errors.Is(err, settings.ErrInvalidArgument) || err.Error() != `Setting "custom" must be a string or null.` {
		t.Errorf("err = %v", err)
	}
}

// PHP StageDescriptionTest: "describes every built-in stage with its own
// id, kind, verdicts, cost and options", the part that waited for the
// schema: each settings prefix of a built-in stage names settings there
// are.
func TestEveryBuiltInStageSettingsPrefixNamesSettings(t *testing.T) {
	var keys []string
	for _, s := range settings.DefaultSchema().All() {
		keys = append(keys, s.Key())
	}
	for _, stage := range pipeline.BuiltinStages() {
		d := inspection.Describe(stage)
		if len(d.Settings) == 0 {
			t.Errorf("%s has no settings", d.ID)
		}
		for _, prefix := range d.Settings {
			if !slices.ContainsFunc(keys, func(key string) bool { return strings.HasPrefix(key, prefix) }) {
				t.Errorf("%s: no setting starts with %q", d.ID, prefix)
			}
		}
	}
}
