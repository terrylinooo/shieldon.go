package panel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/enums"
)

// accountStoreSuite is what every AccountStore does.
func accountStoreSuite(t *testing.T, open func(t *testing.T) AccountStore) {
	ctx := context.Background()
	at := seedNow.Add(-time.Hour)

	t.Run("numbers the accounts from 1 and keeps every field", func(t *testing.T) {
		store := open(t)
		step := int64(59000000)
		full := Account{
			ID: 99, Username: "Ada", Name: "Ada Admin", Role: enums.RoleOwner, Permissions: []string{"rules:view"},
			PasswordHash: "$pbkdf2-sha256$i=1$AA$AA",
			TwoFactor:    TwoFactor{Secret: "sealed", ConfirmedAt: at, RecoveryCodes: []string{"h1", "h2"}, LastStep: &step},
			LastLoginAt:  at, LastLoginIP: "198.51.100.7", CreatedAt: at, UpdatedAt: at,
		}
		id, err := store.Insert(ctx, full)
		if err != nil || id != 1 {
			t.Fatalf("got %d, %v", id, err)
		}
		got, found, err := store.Find(ctx, 1)
		full.ID, full.Username = 1, "ada"
		if err != nil || !found || !reflect.DeepEqual(got, full) {
			t.Fatalf("got %+v, %v, %v", got, found, err)
		}
		// What comes out shares nothing with what is stored.
		got.Permissions[0], got.TwoFactor.RecoveryCodes[0], *got.TwoFactor.LastStep = "x", "x", 1
		again, _, _ := store.Find(ctx, 1)
		if !reflect.DeepEqual(again, full) {
			t.Fatalf("the stored account changed: %+v", again)
		}
		if id, err := store.Insert(ctx, Account{Username: "bob", CreatedAt: at, UpdatedAt: at}); err != nil || id != 2 {
			t.Fatalf("got %d, %v", id, err)
		}
		bare, _, _ := store.Find(ctx, 2)
		if bare.TwoFactor.LastStep != nil || bare.TwoFactor.Enabled() || !bare.LastLoginAt.IsZero() || bare.LastLoginIP != "" {
			t.Fatalf("got %+v", bare)
		}
	})

	t.Run("finds by username in any case, and refuses one taken", func(t *testing.T) {
		store := open(t)
		_, _ = store.Insert(ctx, Account{Username: "vera", Role: enums.RoleViewer})
		if a, found, err := store.FindByUsername(ctx, "VERA"); err != nil || !found || a.ID != 1 {
			t.Fatalf("got %+v, %v, %v", a, found, err)
		}
		if _, found, err := store.FindByUsername(ctx, "nobody"); err != nil || found {
			t.Fatalf("got %v, %v", found, err)
		}
		if _, found, err := store.Find(ctx, 7); err != nil || found {
			t.Fatalf("got %v, %v", found, err)
		}
		if _, err := store.Insert(ctx, Account{Username: "Vera"}); !errors.Is(err, ErrUsernameTaken) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("lists by username", func(t *testing.T) {
		store := open(t)
		if all, err := store.All(ctx); err != nil || len(all) != 0 {
			t.Fatalf("got %v, %v", all, err)
		}
		for _, name := range []string{"otto", "ada", "vera"} {
			_, _ = store.Insert(ctx, Account{Username: name})
		}
		all, err := store.All(ctx)
		if err != nil || len(all) != 3 || all[0].Username != "ada" || all[1].Username != "otto" || all[2].Username != "vera" || all[0].ID != 2 {
			t.Fatalf("got %+v, %v", all, err)
		}
	})

	t.Run("changes the password, the second factor and the last sign-in", func(t *testing.T) {
		store := open(t)
		_, _ = store.Insert(ctx, Account{Username: "ada", PasswordHash: "old", CreatedAt: at, UpdatedAt: at})
		later := at.Add(time.Minute)
		if err := store.SetPassword(ctx, 1, "new", later); err != nil {
			t.Fatal(err)
		}
		step := int64(5)
		if err := store.SetTwoFactor(ctx, 1, TwoFactor{Secret: "s", ConfirmedAt: later, RecoveryCodes: []string{"h"}, LastStep: &step}, later); err != nil {
			t.Fatal(err)
		}
		step = 6
		if err := store.RecordLogin(ctx, 1, later.Add(time.Minute), "203.0.113.9"); err != nil {
			t.Fatal(err)
		}
		a, _, _ := store.Find(ctx, 1)
		if a.PasswordHash != "new" || !a.UpdatedAt.Equal(later) || a.TwoFactor.Secret != "s" || *a.TwoFactor.LastStep != 5 ||
			!a.LastLoginAt.Equal(later.Add(time.Minute)) || a.LastLoginIP != "203.0.113.9" || !a.CreatedAt.Equal(at) {
			t.Fatalf("got %+v", a)
		}
		for name, err := range map[string]error{
			"password":   store.SetPassword(ctx, 9, "x", later),
			"two-factor": store.SetTwoFactor(ctx, 9, TwoFactor{}, later),
			"login":      store.RecordLogin(ctx, 9, later, ""),
		} {
			if !errors.Is(err, ErrNoAccount) {
				t.Errorf("%s: got %v", name, err)
			}
		}
	})
}

func TestMemoryAccountStore(t *testing.T) {
	accountStoreSuite(t, func(*testing.T) AccountStore { return NewMemoryAccountStore() })
}

func TestFileAccountStore(t *testing.T) {
	accountStoreSuite(t, func(t *testing.T) AccountStore {
		return NewFileAccountStore(filepath.Join(t.TempDir(), "nested", "accounts.json"))
	})
}

func TestTheAccountFileOutlivesItsStore(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "accounts.json")
	_, _ = NewFileAccountStore(path).Insert(ctx, Account{Username: "ada", Role: enums.RoleOwner})
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("got %v, %v", info, err)
	}
	if a, found, err := NewFileAccountStore(path).FindByUsername(ctx, "ada"); err != nil || !found || a.Role != enums.RoleOwner {
		t.Fatalf("got %+v, %v, %v", a, found, err)
	}
	data, _ := os.ReadFile(path)
	for _, want := range []string{`"version": 1`, `"next_id": 2`, `"two_factor_secret": null`, `"permissions": []`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("the file lacks %s:\n%s", want, data)
		}
	}
}

func TestTheAccountFileKeepsItsNextIDAndReadsOldRoles(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "accounts.json")
	// An account deleted by hand leaves its id used; a role this version
	// does not know reads as a Viewer's.
	file := `{"version":1,"next_id":7,"accounts":[{"id":3,"username":"old","name":"Old","password":"h","role":"auditor","permissions":["rules:view"],` +
		`"two_factor_secret":null,"two_factor_confirmed_at":null,"two_factor_recovery_codes":null,"two_factor_last_step":null,` +
		`"last_login_at":null,"last_login_ip":null,"created_at":0,"updated_at":0}]}`
	if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewFileAccountStore(path)
	old, _, _ := store.Find(ctx, 3)
	if old.Role != enums.RoleViewer || old.Username != "old" {
		t.Fatalf("got %+v", old)
	}
	if id, err := store.Insert(ctx, Account{Username: "new"}); err != nil || id != 7 {
		t.Fatalf("got %d, %v", id, err)
	}
	// A next_id behind the ids is moved past them.
	if err := os.WriteFile(path, []byte(strings.Replace(file, `"next_id":7`, `"next_id":0`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if id, _ := store.Insert(ctx, Account{Username: "new"}); id != 4 {
		t.Fatalf("got %d", id)
	}
}

func TestAnUnreadableAccountFileIsAnError(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"not json":      "{",
		"unknown field": `{"version":1,"next_id":1,"accounts":[],"extra":1}`,
		"old version":   `{"version":2,"next_id":1,"accounts":[]}`,
	} {
		path := filepath.Join(dir, strings.ReplaceAll(name, " ", "-")+".json")
		_ = os.WriteFile(path, []byte(content), 0o600)
		store := NewFileAccountStore(path)
		if _, _, err := store.Find(ctx, 1); !errors.Is(err, ErrAccountFile) {
			t.Errorf("%s: got %v", name, err)
		}
		if _, err := store.Insert(ctx, Account{Username: "x"}); !errors.Is(err, ErrAccountFile) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	// A directory where the file should be cannot be read.
	if _, err := NewFileAccountStore(dir).All(ctx); err == nil || errors.Is(err, ErrAccountFile) {
		t.Fatalf("got %v", err)
	}
	// Nor written where its directory cannot be made.
	locked := filepath.Join(dir, "locked")
	_ = os.Mkdir(locked, 0o500)
	if _, err := NewFileAccountStore(filepath.Join(locked, "sub", "accounts.json")).Insert(ctx, Account{Username: "x"}); err == nil {
		t.Fatal("wrote in a read-only directory")
	}
	// Nor read under a file.
	blocker := filepath.Join(dir, "file")
	_ = os.WriteFile(blocker, nil, 0o600)
	if _, err := NewFileAccountStore(filepath.Join(blocker, "accounts.json")).Insert(ctx, Account{Username: "x"}); err == nil {
		t.Fatal("wrote under a file")
	}
}

func TestMemorySessionStore(t *testing.T) {
	ctx := context.Background()
	now := seedNow
	store := NewMemorySessionStore(func() time.Time { return now })
	if _, found, err := store.Load(ctx, "a"); found || err != nil {
		t.Fatalf("got %v, %v", found, err)
	}
	_ = store.Save(ctx, "a", Session{CSRFToken: "t"}, time.Minute)
	_ = store.Save(ctx, "b", Session{CSRFToken: "u"}, 2*time.Minute)
	if s, found, _ := store.Load(ctx, "a"); !found || s.CSRFToken != "t" {
		t.Fatalf("got %+v", s)
	}
	now = now.Add(time.Minute)
	if _, found, _ := store.Load(ctx, "a"); found {
		t.Fatal("an expired session loads")
	}
	_ = store.Save(ctx, "a", Session{}, time.Minute)
	now = now.Add(time.Minute)
	// Saving drops the sessions that expired meanwhile.
	_ = store.Save(ctx, "c", Session{}, time.Minute)
	if len(store.sessions) != 1 {
		t.Fatalf("kept %v", store.sessions)
	}
	if err := store.Delete(ctx, "c"); err != nil || len(store.sessions) != 0 {
		t.Fatalf("got %v, %v", err, store.sessions)
	}
	if NewMemorySessionStore(nil).now == nil {
		t.Fatal("no clock")
	}
}

// A flood of guests' sessions (a save for every cookieless request) does
// not cost a sweep of every session on every save: one a minute at most.
func TestMemorySessionStoreSweepsAtMostOnceAMinute(t *testing.T) {
	ctx := context.Background()
	now := seedNow
	store := NewMemorySessionStore(func() time.Time { return now })
	for i := range 1000 {
		_ = store.Save(ctx, fmt.Sprint(i), Session{}, time.Second)
		now = now.Add(time.Millisecond)
	}
	if store.sweeps != 1 || len(store.sessions) != 1000 {
		t.Fatalf("%d sweeps, %d sessions", store.sweeps, len(store.sessions))
	}
	now = seedNow.Add(sweepInterval - time.Nanosecond)
	_ = store.Save(ctx, "late", Session{}, time.Hour)
	if store.sweeps != 1 {
		t.Fatalf("%d sweeps before the minute is up", store.sweeps)
	}
	now = seedNow.Add(sweepInterval)
	_ = store.Save(ctx, "next", Session{}, time.Hour)
	if store.sweeps != 2 || len(store.sessions) != 2 {
		t.Fatalf("%d sweeps, %d sessions", store.sweeps, len(store.sessions))
	}
}

func TestMemoryTwoFactorPolicy(t *testing.T) {
	ctx := context.Background()
	p := NewMemoryTwoFactorPolicy(enums.RoleViewer, enums.RoleAdmin, enums.RoleAdmin, "nobody")
	if roles, _ := p.Roles(ctx); !reflect.DeepEqual(roles, []enums.Role{enums.RoleAdmin, enums.RoleViewer}) {
		t.Fatalf("got %v", roles)
	}
	_ = p.SetRoles(ctx, nil, seedNow)
	if roles, _ := p.Roles(ctx); len(roles) != 0 || roles == nil {
		t.Fatalf("got %#v", roles)
	}
	if _, found, err := (noLogo{}).Logo(ctx); found || err != nil {
		t.Fatal("noLogo has a logo")
	}
}
