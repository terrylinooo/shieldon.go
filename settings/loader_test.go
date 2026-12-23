package settings_test

import (
	"context"
	"errors"
	"testing"

	"github.com/terrylinooo/shieldon.go/settings"
	"github.com/terrylinooo/shieldon.go/storage"
)

// failingStore cannot be read.
type failingStore struct{}

var errUnreadable = errors.New("unreadable")

func (failingStore) All(context.Context) (map[string]any, error) { return nil, errUnreadable }

// The loader reads the store on every load: a change stored since is in
// force at the next.
func TestTheLoaderReadsTheStoreEachTime(t *testing.T) {
	ctx := context.Background()
	store := storage.NewInMemorySettingsRepository()
	schema := settings.DefaultSchema()
	loader := settings.NewLoader(store, map[string]any{"rules.ip.deny_all": false, "app.name": "shop"}, schema)
	if loader.Schema() != schema {
		t.Fatal("not its schema")
	}
	s, err := loader.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if on, _ := s.Bool("rules.ip.deny_all", true); on || s.IsStored("rules.ip.deny_all") {
		t.Fatal("the default")
	}
	if name, _ := s.Get("app.name"); name != "shop" {
		t.Fatal(name)
	}
	if err := store.Put(ctx, map[string]any{"rules.ip.deny_all": true}); err != nil {
		t.Fatal(err)
	}
	if s, _ = loader.Load(ctx); !s.IsStored("rules.ip.deny_all") {
		t.Fatal("not stored")
	}
	if loader.Store() != store {
		t.Fatal("not its store")
	}
	if d, err := loader.Defaults(); err != nil || d.IsStored("rules.ip.deny_all") {
		t.Fatalf("the defaults: %v", err)
	}
	if l := settings.NewLoader(store, nil, nil); l.Schema() == nil {
		t.Fatal("no schema")
	} else if _, err := l.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.NewLoader(failingStore{}, nil, settings.DefaultSchema()).Load(ctx); !errors.Is(err, errUnreadable) {
		t.Fatal(err)
	}
}
