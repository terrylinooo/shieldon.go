package panel

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/access"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
)

func newAccounts(store AccountStore) *Accounts {
	return NewAccounts(store, testHasher, clock.NewFrozen(seedNow))
}

func refusal(t *testing.T, err error, field string) {
	t.Helper()
	var e *AccountError
	if !errors.As(err, &e) || e.Field != field || e.Error() != e.Message || e.Message == "" {
		t.Fatalf("got %v, want a refusal of %s", err, field)
	}
}

func TestCreatesAnAccountWithItsRolesPreset(t *testing.T) {
	ctx := context.Background()
	accounts := newAccounts(NewMemoryAccountStore())
	a, err := accounts.Create(ctx, "  Ada.Lovelace@example ", "  Ada  ", "a long sample password", enums.RoleOperator)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != 1 || a.Username != "ada.lovelace@example" || a.Name != "Ada" || a.Role != enums.RoleOperator ||
		!a.Granted().Equal(access.Preset(enums.RoleOperator)) || a.IsCustom() || !a.CreatedAt.Equal(seedNow) ||
		!testHasher.Verify("a long sample password", a.PasswordHash) {
		t.Fatalf("got %+v", a)
	}
	b, _ := accounts.Create(ctx, "bob", "", "a long sample password", enums.RoleViewer)
	if b.Name != "bob" {
		t.Fatalf("a blank name is not the username: %q", b.Name)
	}
	if found, _, _ := accounts.FindByUsername(ctx, " ADA.lovelace@EXAMPLE "); found.ID != 1 {
		t.Fatalf("got %+v", found)
	}
	if got, _, _ := accounts.Find(ctx, 2); got.Username != "bob" {
		t.Fatalf("got %+v", got)
	}
	if all, _ := accounts.All(ctx); len(all) != 2 {
		t.Fatalf("got %v", all)
	}
}

func TestRefusesWhatTheRulesDoNotAllow(t *testing.T) {
	ctx := context.Background()
	accounts := newAccounts(NewMemoryAccountStore())
	_, _ = accounts.Create(ctx, "ada", "", "a long sample password", enums.RoleOwner)
	for _, username := range []string{"", "a", ".ada", "ada lovelace", "ådå", strings.Repeat("a", 65)} {
		_, err := accounts.Create(ctx, username, "", "a long sample password", enums.RoleOwner)
		refusal(t, err, "username")
	}
	_, err := accounts.Create(ctx, "ADA", "", "a long sample password", enums.RoleOwner)
	refusal(t, err, "username")
	_, err = accounts.Create(ctx, "bob", strings.Repeat("é", MaxName+1), "a long sample password", enums.RoleOwner)
	refusal(t, err, "name")
	if _, err := accounts.Create(ctx, "bob", strings.Repeat("é", MaxName), "a long sample password", enums.RoleOwner); err != nil {
		t.Fatalf("a name of %d characters: %v", MaxName, err)
	}
	for _, password := range []string{"", "elevenchars", strings.Repeat("ü", MaxPassword+1)} {
		_, err := accounts.Create(ctx, "carol", "", password, enums.RoleOwner)
		refusal(t, err, "password")
	}
	if err := CheckPassword(strings.Repeat("ü", MinPassword)); err != nil {
		t.Fatalf("twelve characters: %v", err)
	}
	if err := CheckPassword(strings.Repeat("ü", MaxPassword)); err != nil {
		t.Fatalf("%d characters: %v", MaxPassword, err)
	}
}

func TestCreateReportsTheStore(t *testing.T) {
	ctx := context.Background()
	memory := NewMemoryAccountStore()
	for name, store := range map[string]AccountStore{
		"lookup": brokenAccounts{AccountStore: memory, byUsername: true},
		"insert": brokenAccounts{AccountStore: memory, insert: true},
	} {
		if _, err := newAccounts(store).Create(ctx, "ada", "", "a long sample password", enums.RoleOwner); !errors.Is(err, errBroken) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	// Two at once: the store refuses the second.
	if _, err := newAccounts(raced{memory}).Create(ctx, "ada", "", "a long sample password", enums.RoleOwner); err != nil {
		t.Fatal(err)
	}
	_, err := newAccounts(raced{memory}).Create(ctx, "ada", "", "a long sample password", enums.RoleOwner)
	refusal(t, err, "username")
	_, err = newAccounts(forgetful{NewMemoryAccountStore()}).Create(ctx, "ada", "", "a long sample password", enums.RoleOwner)
	refusal(t, err, "username")
	failing := NewAccounts(memory, failingHasher{}, clock.NewFrozen(seedNow))
	if _, err := failing.Create(ctx, "zed", "", "a long sample password", enums.RoleOwner); !errors.Is(err, errBroken) {
		t.Fatalf("got %v", err)
	}
	ada, _, _ := memory.FindByUsername(ctx, "ada")
	if err := failing.SetPassword(ctx, ada, "a long sample password"); !errors.Is(err, errBroken) {
		t.Fatalf("got %v", err)
	}
	if NewAccounts(memory, nil, clock.NewFrozen(seedNow)).hasher == nil {
		t.Fatal("no default hasher")
	}
}

// failingHasher cannot hash.
type failingHasher struct{ PasswordHasher }

func (failingHasher) Hash(string) (string, error) { return "", errBroken }

// raced finds no account, as when another request inserts the same
// username between the lookup and the insert.
type raced struct{ AccountStore }

func (raced) FindByUsername(context.Context, string) (Account, bool, error) {
	return Account{}, false, nil
}

func TestSetsThePasswordAndResetsTheSecondFactor(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryAccountStore()
	accounts := newAccounts(store)
	a, _ := accounts.Create(ctx, "ada", "", "a long sample password", enums.RoleOwner)
	before := Fingerprint(a)
	refusal(t, accounts.SetPassword(ctx, a, "short"), "password")
	if err := accounts.SetPassword(ctx, a, "another long password"); err != nil {
		t.Fatal(err)
	}
	a, _, _ = store.Find(ctx, a.ID)
	if !testHasher.Verify("another long password", a.PasswordHash) || Fingerprint(a) == before || len(before) != 64 {
		t.Fatal("the password did not change")
	}
	_ = store.SetTwoFactor(ctx, a.ID, TwoFactor{Secret: "s", ConfirmedAt: seedNow}, seedNow)
	if err := accounts.ResetTwoFactor(ctx, a); err != nil {
		t.Fatal(err)
	}
	if a, _, _ = store.Find(ctx, a.ID); a.TwoFactor.Enabled() || a.TwoFactor.Secret != "" {
		t.Fatalf("got %+v", a.TwoFactor)
	}
	if err := newAccounts(brokenAccounts{AccountStore: store, setter: true}).SetPassword(ctx, a, "another long password"); !errors.Is(err, errBroken) {
		t.Fatalf("got %v", err)
	}
}

func TestHasOwner(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryAccountStore()
	accounts := newAccounts(store)
	_, _ = accounts.Create(ctx, "vera", "", "a long sample password", enums.RoleViewer)
	if has, err := accounts.HasOwner(ctx); has || err != nil {
		t.Fatalf("got %v, %v", has, err)
	}
	_, _ = accounts.Create(ctx, "ada", "", "a long sample password", enums.RoleOwner)
	if has, err := accounts.HasOwner(ctx); !has || err != nil {
		t.Fatalf("got %v, %v", has, err)
	}
	if _, err := newAccounts(brokenAccounts{AccountStore: store, all: true}).HasOwner(ctx); !errors.Is(err, errBroken) {
		t.Fatalf("got %v", err)
	}
}

func TestGrantedReadsTheStoredPermissions(t *testing.T) {
	viewer := Account{Role: enums.RoleViewer, Permissions: []string{"rules:view", "users:view", "nonsense"}}
	if got := viewer.Granted().List(); len(got) != 1 || got[0] != "rules:view" || !viewer.IsCustom() {
		t.Fatalf("got %v", got)
	}
	owner := Account{Role: enums.RoleOwner}
	if !owner.Granted().Equal(access.All()) || owner.IsCustom() {
		t.Fatal("an Owner holds less than everything")
	}
}
