package panel

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/auth"
	"github.com/terrylinooo/shieldon.go/branding"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
)

// testHasher keeps the tests fast: the shared vector is auth's to check.
var testHasher = auth.PasswordHasher{Iterations: 1000}

var testSecret = bytes.Repeat([]byte("k"), MinSecretKey)

var errBroken = errors.New("broken store")

// seedNow is the contract's frozen instant.
var seedNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

type fixture struct {
	panel    *Panel
	accounts AccountStore
	sessions SessionStore
	clock    *clock.Frozen
	logs     *bytes.Buffer
}

// stores are a fixture's stores: the accounts, the sessions, the audit
// log and the firewall's (nil for the panel's defaults, in memory).
type stores struct {
	accounts AccountStore
	sessions SessionStore
	audit    AuditStore
	firewall Firewall
}

// storesFunc returns the stores of a fixture whose clock is c.
type storesFunc func(t testing.TB, c *clock.Frozen) stores

func memoryStores(_ testing.TB, c *clock.Frozen) stores {
	return stores{accounts: NewMemoryAccountStore(), sessions: NewMemorySessionStore(c.Now)}
}

// newFixture returns a panel over memory stores at seedNow, with opts
// changed by each change.
func newFixture(t testing.TB, changes ...func(*Options)) *fixture {
	t.Helper()
	return newFixtureOn(t, memoryStores, changes...)
}

// newFixtureOn is newFixture over the stores stores gives.
func newFixtureOn(t testing.TB, stores storesFunc, changes ...func(*Options)) *fixture {
	t.Helper()
	f := &fixture{clock: clock.NewFrozen(seedNow), logs: &bytes.Buffer{}}
	given := stores(t, f.clock)
	f.accounts, f.sessions = given.accounts, given.sessions
	opts := Options{
		SecretKey: testSecret,
		Accounts:  f.accounts,
		Sessions:  f.sessions,
		Audit:     given.audit,
		Firewall:  given.firewall,
		Hasher:    testHasher,
		Clock:     f.clock,
		Logger:    slog.New(slog.NewTextHandler(f.logs, nil)),
	}
	for _, change := range changes {
		change(&opts)
	}
	p, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	f.panel = p
	return f
}

// account stores an account of role, two-factor on or not.
func (f *fixture) account(t *testing.T, username string, role enums.Role, twoFactor bool) Account {
	t.Helper()
	a, err := NewAccounts(f.accounts, testHasher, f.clock).Create(context.Background(), username, "", "a long sample password", role)
	if err != nil {
		t.Fatal(err)
	}
	if twoFactor {
		if err := f.accounts.SetTwoFactor(context.Background(), a.ID, TwoFactor{Secret: "sealed", ConfirmedAt: seedNow}, seedNow); err != nil {
			t.Fatal(err)
		}
	}
	a, _, _ = f.accounts.Find(context.Background(), a.ID)
	return a
}

// signIn saves a session signed in as a and returns its cookie, as the
// sign-in API (a later stage) leaves one.
func (f *fixture) signIn(t *testing.T, a Account) *http.Cookie {
	t.Helper()
	id := randomToken()
	s := Session{CSRFToken: "token-" + id[:8], UserID: a.ID, Fingerprint: Fingerprint(a), SeenAt: f.clock.Now(), ConfirmedAt: f.clock.Now()}
	if err := f.sessions.Save(context.Background(), f.panel.sessions.key(id), s, time.Hour); err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: DefaultCookieName, Value: id}
}

// do sends a request to the panel with the given headers and cookies.
func (f *fixture) do(method, target string, headers map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://localhost"+target, nil)
	for name, value := range headers {
		r.Header.Set(name, value)
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	f.panel.ServeHTTP(w, r)
	return w
}

var asJSON = map[string]string{"Accept": "application/json", "X-Requested-With": "XMLHttpRequest"}

// brokenSessions fails as its fields say.
type brokenSessions struct {
	SessionStore
	load, save, delete bool
}

func (b brokenSessions) Load(ctx context.Context, key string) (Session, bool, error) {
	if b.load {
		return Session{}, false, errBroken
	}
	return b.SessionStore.Load(ctx, key)
}

func (b brokenSessions) Save(ctx context.Context, key string, s Session, ttl time.Duration) error {
	if b.save {
		return errBroken
	}
	return b.SessionStore.Save(ctx, key, s, ttl)
}

func (b brokenSessions) Delete(ctx context.Context, key string) error {
	if b.delete {
		return errBroken
	}
	return b.SessionStore.Delete(ctx, key)
}

// brokenAccounts fails every call but the ones its fields let through.
type brokenAccounts struct {
	AccountStore
	find, byUsername, all, insert, setter bool
}

func (b brokenAccounts) Insert(ctx context.Context, a Account) (int64, error) {
	if b.insert {
		return 0, errBroken
	}
	return b.AccountStore.Insert(ctx, a)
}

func (b brokenAccounts) Find(ctx context.Context, id int64) (Account, bool, error) {
	if b.find {
		return Account{}, false, errBroken
	}
	return b.AccountStore.Find(ctx, id)
}

func (b brokenAccounts) FindByUsername(ctx context.Context, username string) (Account, bool, error) {
	if b.byUsername {
		return Account{}, false, errBroken
	}
	return b.AccountStore.FindByUsername(ctx, username)
}

func (b brokenAccounts) All(ctx context.Context) ([]Account, error) {
	if b.all {
		return nil, errBroken
	}
	return b.AccountStore.All(ctx)
}

func (b brokenAccounts) SetPassword(ctx context.Context, id int64, hash string, at time.Time) error {
	if b.setter {
		return errBroken
	}
	return b.AccountStore.SetPassword(ctx, id, hash, at)
}

func (b brokenAccounts) SetTwoFactor(ctx context.Context, id int64, tf TwoFactor, at time.Time) error {
	if b.setter {
		return errBroken
	}
	return b.AccountStore.SetTwoFactor(ctx, id, tf, at)
}

// forgetful stores accounts it cannot find again.
type forgetful struct{ AccountStore }

func (forgetful) Find(context.Context, int64) (Account, bool, error) { return Account{}, false, nil }

// brokenPolicy fails.
type brokenPolicy struct{ TwoFactorPolicy }

func (brokenPolicy) Roles(context.Context) ([]enums.Role, error) { return nil, errBroken }

// logoStore holds one logo, or fails.
type logoStore struct {
	logo   branding.Logo
	found  bool
	broken bool
}

func (s logoStore) Logo(context.Context) (branding.Logo, bool, error) {
	if s.broken {
		return branding.Logo{}, false, errBroken
	}
	return s.logo, s.found, nil
}
