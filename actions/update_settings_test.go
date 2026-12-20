package actions_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/settings"
	"github.com/terrylinooo/shieldon.go/storage"
)

type updateFixture struct {
	store  *storage.InMemorySettingsRepository
	events *fakes.RecordingDispatcher
	update *actions.UpdateSettings
}

func newUpdateFixture() *updateFixture {
	f := &updateFixture{store: storage.NewInMemorySettingsRepository(), events: &fakes.RecordingDispatcher{}}
	f.update = actions.NewUpdateSettings(f.store, settings.DefaultSchema(), actions.UpdateSettingsConfig{
		Static: map[string]any{"bans": map[string]any{"escalation": map[string]any{"within": 5, "reset_after": 1800}}},
		Events: f.events,
	})
	return f
}

func stored(t *testing.T, store *storage.InMemorySettingsRepository) map[string]any {
	t.Helper()
	return must(store.All(t.Context()))
}

func get(s *settings.Settings, key string) any {
	v, _ := s.Get(key)
	return v
}

// PHP UpdateSettingsTest: "stores typed values and returns the settings in force"
func TestStoresTypedValuesAndReturnsTheSettingsInForce(t *testing.T) {
	f := newUpdateFixture()
	s := must(f.update.Update(t.Context(), map[string]any{"filters.frequency.per_minute": "30", "pages.show_reason": "true"}, nil))

	if got := stored(t, f.store); !reflect.DeepEqual(got, map[string]any{"filters.frequency.per_minute": 30, "pages.show_reason": true}) {
		t.Errorf("stored = %#v", got)
	}
	if get(s, "filters.frequency.per_minute") != 30 || get(s, "bans.escalation.reset_after") != 1800 {
		t.Errorf("settings = %#v", s.All())
	}
	if want := []any{&events.SettingsUpdated{Stored: []string{"filters.frequency.per_minute", "pages.show_reason"}}}; !reflect.DeepEqual(f.events.Events, want) {
		t.Errorf("events = %#v", f.events.Events[0])
	}
}

// PHP UpdateSettingsTest: "forgets keys so the static value applies again"
func TestForgetsKeysSoTheStaticValueAppliesAgain(t *testing.T) {
	f := newUpdateFixture()
	must(f.update.Update(t.Context(), map[string]any{"bans.escalation.within": 10, "filters.cookie.limit": 3}, nil))
	s := must(f.update.Update(t.Context(), nil, []string{"bans.escalation.within"}))
	if got := stored(t, f.store); !reflect.DeepEqual(got, map[string]any{"filters.cookie.limit": 3}) {
		t.Errorf("stored = %#v", got)
	}
	if get(s, "bans.escalation.within") != 5 {
		t.Errorf("within = %v", get(s, "bans.escalation.within"))
	}
}

// PHP UpdateSettingsTest: "writes nothing when a value is refused, naming the setting at fault"
func TestWritesNothingWhenAValueIsRefusedNamingTheSettingAtFault(t *testing.T) {
	cases := map[string]struct {
		values map[string]any
		forget []string
		key    string
	}{
		"not editable":                       {map[string]any{"stages": []any{"Evil"}}, nil, ""},
		"out of range":                       {map[string]any{"filters.cookie.limit": 2, "filters.cookie.window": 0}, nil, "filters.cookie.window"},
		"inconsistent with the static value": {map[string]any{"bans.escalation.within": 3600}, nil, "bans.escalation.within"},
		"forget an unknown key":              {nil, []string{"database.connection"}, ""},
		"store and forget":                   {map[string]any{"filters.cookie.limit": 4}, []string{"filters.cookie.limit"}, "filters.cookie.limit"},
		"a retention beyond a hundred years": {map[string]any{"logs.retention_days": 36_501}, nil, "logs.retention_days"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newUpdateFixture()
			_ = f.store.Put(t.Context(), map[string]any{"filters.cookie.limit": 3})
			_, err := f.update.Update(t.Context(), c.values, c.forget)
			var invalid *settings.InvalidSettingError
			if !errors.As(err, &invalid) || invalid.Key != c.key {
				t.Fatalf("err = %v", err)
			}
			if got := stored(t, f.store); !reflect.DeepEqual(got, map[string]any{"filters.cookie.limit": 3}) || len(f.events.Events) != 0 {
				t.Errorf("stored = %#v, events %v", got, f.events.Events)
			}
		})
	}
}

// PHP UpdateSettingsTest: "writes nothing and announces nothing when nothing changes"
func TestWritesNothingAndAnnouncesNothingWhenNothingChanges(t *testing.T) {
	f := newUpdateFixture()
	_ = f.store.Put(t.Context(), map[string]any{"filters.cookie.limit": 3})
	if s := must(f.update.Update(t.Context(), map[string]any{}, nil)); get(s, "filters.cookie.limit") != 3 || len(f.events.Events) != 0 {
		t.Errorf("limit %v, events %v", get(s, "filters.cookie.limit"), f.events.Events)
	}
}

// PHP UpdateSettingsTest: "lets a check refuse the settings before they are written"
func TestLetsACheckRefuseTheSettingsBeforeTheyAreWritten(t *testing.T) {
	f := newUpdateFixture()
	var seen [][]string
	update := actions.NewUpdateSettings(f.store, settings.DefaultSchema(), actions.UpdateSettingsConfig{
		Events: f.events,
		Check: func(_ context.Context, next *settings.Settings, changed []string) error {
			seen = append(seen, changed)
			if get(next, "captcha.driver") == "nope" {
				return errors.New("no such driver")
			}
			return nil
		},
	})
	must(update.Update(t.Context(), map[string]any{"captcha.driver": "turnstile", "filters.cookie.limit": 3}, nil))
	if _, err := update.Update(t.Context(), map[string]any{"captcha.driver": "nope"}, nil); err == nil || err.Error() != "no such driver" {
		t.Errorf("err = %v", err)
	}
	if got := stored(t, f.store); !reflect.DeepEqual(got, map[string]any{"captcha.driver": "turnstile", "filters.cookie.limit": 3}) {
		t.Errorf("stored = %#v", got)
	}
	if !reflect.DeepEqual(seen, [][]string{{"captcha.driver", "filters.cookie.limit"}, {"captcha.driver"}}) || len(f.events.Events) != 1 {
		t.Errorf("seen %v, events %v", seen, f.events.Events)
	}
}

// PHP UpdateSettingsTest: "stores a credential sealed, and gives it back sealed"
func TestStoresACredentialSealedAndGivesItBackSealed(t *testing.T) {
	f := newUpdateFixture()
	box := fakes.ReversingSecretBox{}
	update := actions.NewUpdateSettings(f.store, settings.DefaultSchema(), actions.UpdateSettingsConfig{Events: f.events, Secrets: box})
	s := must(update.Update(t.Context(), map[string]any{"edge.providers.cloudflare.api_token": "token", "edge.providers.aws.session_token": ""}, nil))

	if got := stored(t, f.store); !reflect.DeepEqual(got, map[string]any{"edge.providers.aws.session_token": nil, "edge.providers.cloudflare.api_token": "sealed:nekot"}) {
		t.Errorf("stored = %#v", got)
	}
	if get(s, "edge.providers.cloudflare.api_token") != "sealed:nekot" {
		t.Errorf("settings hold %v", get(s, "edge.providers.cloudflare.api_token"))
	}
	if secret := must(s.Secret(t.Context(), "edge.providers.cloudflare.api_token", box)); secret.Reveal() != "token" {
		t.Error("not opened")
	}
}

// PHP UpdateSettingsTest: "refuses to store a credential in clear"
func TestRefusesToStoreACredentialInClear(t *testing.T) {
	_, err := newUpdateFixture().update.Update(t.Context(), map[string]any{"edge.providers.cloudflare.api_token": "token"}, nil)
	var invalid *settings.InvalidSettingError
	if !errors.As(err, &invalid) || err.Error() != `Setting "edge.providers.cloudflare.api_token" is a secret and is stored only encrypted, which needs a SecretBox.` {
		t.Errorf("err = %v", err)
	}
}

// PHP UpdateSettingsTest: "clears a credential without a box"
func TestClearsACredentialWithoutABox(t *testing.T) {
	f := newUpdateFixture()
	must(f.update.Update(t.Context(), map[string]any{"edge.providers.cloudflare.api_token": nil}, nil))
	if got := stored(t, f.store); !reflect.DeepEqual(got, map[string]any{"edge.providers.cloudflare.api_token": nil}) {
		t.Errorf("stored = %#v", got)
	}
}

// failingSettings is a settings store whose every call fails, or only the
// writes (readOK).
type failingSettings struct {
	readOK bool
}

func (f failingSettings) All(context.Context) (map[string]any, error) {
	if f.readOK {
		return nil, nil
	}
	return nil, errors.New("store down")
}
func (failingSettings) Get(context.Context, string) (any, bool, error) { return nil, false, nil }
func (failingSettings) Put(context.Context, map[string]any) error      { return errors.New("store down") }
func (f failingSettings) Forget(context.Context, ...string) error {
	return errors.New("forget failed")
}

func TestUpdateReturnsTheStoresAndTheBoxsErrors(t *testing.T) {
	ctx := t.Context()
	schema := settings.DefaultSchema()
	if _, err := actions.NewUpdateSettings(failingSettings{}, schema, actions.UpdateSettingsConfig{}).Update(ctx, nil, nil); err == nil || err.Error() != "store down" {
		t.Errorf("All: %v", err)
	}
	if _, err := actions.NewUpdateSettings(failingSettings{readOK: true}, schema, actions.UpdateSettingsConfig{}).Update(ctx, map[string]any{"pages.show_reason": true}, nil); err == nil || err.Error() != "store down" {
		t.Errorf("Put: %v", err)
	}
	if _, err := actions.NewUpdateSettings(failingSettings{readOK: true}, schema, actions.UpdateSettingsConfig{}).Update(ctx, nil, []string{"pages.show_reason"}); err == nil || err.Error() != "forget failed" {
		t.Errorf("Forget: %v", err)
	}
	if _, err := actions.NewUpdateSettings(storage.NewInMemorySettingsRepository(), schema, actions.UpdateSettingsConfig{}).Update(ctx, map[string]any{"pages.show_reason": "maybe"}, nil); err == nil {
		t.Error("a bad value was accepted")
	}
	update := actions.NewUpdateSettings(storage.NewInMemorySettingsRepository(), schema, actions.UpdateSettingsConfig{Events: failingDispatcher{}})
	if s, err := update.Update(ctx, map[string]any{"pages.show_reason": true}, []string{"pages.contact_url", "pages.contact_url"}); s == nil || err == nil || err.Error() != "listener failed" {
		t.Errorf("listener: %v, %v", s, err)
	}
	var changed []string
	update = actions.NewUpdateSettings(storage.NewInMemorySettingsRepository(), schema, actions.UpdateSettingsConfig{Check: func(_ context.Context, _ *settings.Settings, c []string) error {
		changed = c
		return nil
	}})
	must(update.Update(ctx, map[string]any{"pages.show_reason": true}, []string{"pages.contact_url", "pages.contact_url"}))
	if !slices.Equal(changed, []string{"pages.show_reason", "pages.contact_url"}) {
		t.Errorf("changed = %v", changed)
	}
}
