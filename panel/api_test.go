package panel

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/access"
	"github.com/terrylinooo/shieldon.go/auth"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/storage"
	"github.com/terrylinooo/shieldon.go/storage/filecache"
)

// errNotNow makes faultyAccounts answer false without an error: a TOTP
// step used already, recovery codes changed in between.
var errNotNow = errors.New("refused")

// faultyAccounts fails the calls fail names (nil: none).
type faultyAccounts struct {
	AccountStore
	fail func(method string) error
}

func (f *faultyAccounts) err(method string) error {
	if f.fail == nil {
		return nil
	}
	return f.fail(method)
}

func (f *faultyAccounts) Find(ctx context.Context, id int64) (Account, bool, error) {
	if err := f.err("Find"); err != nil {
		return Account{}, false, err
	}
	return f.AccountStore.Find(ctx, id)
}

func (f *faultyAccounts) FindByUsername(ctx context.Context, username string) (Account, bool, error) {
	if err := f.err("FindByUsername"); err != nil {
		return Account{}, false, err
	}
	return f.AccountStore.FindByUsername(ctx, username)
}

func (f *faultyAccounts) SetPassword(ctx context.Context, id int64, hash string, at time.Time) error {
	if err := f.err("SetPassword"); err != nil {
		return err
	}
	return f.AccountStore.SetPassword(ctx, id, hash, at)
}

func (f *faultyAccounts) SetTwoFactor(ctx context.Context, id int64, tf TwoFactor, at time.Time) error {
	if err := f.err("SetTwoFactor"); err != nil {
		return err
	}
	return f.AccountStore.SetTwoFactor(ctx, id, tf, at)
}

func (f *faultyAccounts) RecordLogin(ctx context.Context, id int64, at time.Time, ip string) error {
	if err := f.err("RecordLogin"); err != nil {
		return err
	}
	return f.AccountStore.RecordLogin(ctx, id, at, ip)
}

func (f *faultyAccounts) UseTOTPStep(ctx context.Context, id int64, step int64) (bool, error) {
	if err := f.err("UseTOTPStep"); err != nil {
		return false, nilIfRefused(err)
	}
	return f.AccountStore.UseTOTPStep(ctx, id, step)
}

func (f *faultyAccounts) SwapRecoveryCodes(ctx context.Context, id int64, current, next []string) (bool, error) {
	if err := f.err("SwapRecoveryCodes"); err != nil {
		return false, nilIfRefused(err)
	}
	return f.AccountStore.SwapRecoveryCodes(ctx, id, current, next)
}

func nilIfRefused(err error) error {
	if errors.Is(err, errNotNow) {
		return nil
	}
	return err
}

// failOn fails method with err after skip calls that pass.
func failOn(method string, skip int, err error) func(string) error {
	var mu sync.Mutex
	calls := 0
	return func(m string) error {
		mu.Lock()
		defer mu.Unlock()
		if m != method {
			return nil
		}
		if calls++; calls > skip {
			return err
		}
		return nil
	}
}

// faultyCounters fails the calls fail names, by method and key.
type faultyCounters struct {
	contracts.CounterStore
	fail func(method, key string) bool
}

func (f *faultyCounters) broken(method, key string) bool { return f.fail != nil && f.fail(method, key) }

func (f *faultyCounters) Increment(ctx context.Context, key string, ttl int) (int, error) {
	if f.broken("Increment", key) {
		return 0, errBroken
	}
	return f.CounterStore.Increment(ctx, key, ttl)
}

func (f *faultyCounters) Get(ctx context.Context, key string) (int, error) {
	if f.broken("Get", key) {
		return 0, errBroken
	}
	return f.CounterStore.Get(ctx, key)
}

func (f *faultyCounters) Forget(ctx context.Context, key string) error {
	if f.broken("Forget", key) {
		return errBroken
	}
	return f.CounterStore.Forget(ctx, key)
}

// failCounter fails method on the keys that start with prefix.
func failCounter(method, prefix string) func(string, string) bool {
	return func(m, key string) bool { return m == method && strings.HasPrefix(key, prefix) }
}

// faultyPolicy fails while broken.
type faultyPolicy struct {
	TwoFactorPolicy
	broken bool
}

func (f *faultyPolicy) Roles(ctx context.Context) ([]enums.Role, error) {
	if f.broken {
		return nil, errBroken
	}
	return f.TwoFactorPolicy.Roles(ctx)
}

// faults are a client's stores, to break.
type faults struct {
	accounts *faultyAccounts
	counters *faultyCounters
	policy   *faultyPolicy
	audit    *auditRecorder
}

// client returns a client of a panel on the seed whose stores can be
// broken, with opts changed by changes.
func client(t *testing.T, changes ...func(*Options)) (*replay, *faults) {
	t.Helper()
	seed := readSeed(t)
	fs := &faults{accounts: &faultyAccounts{}, counters: &faultyCounters{}, policy: &faultyPolicy{}, audit: &auditRecorder{}}
	wrap := func(o *Options) {
		fs.accounts.AccountStore, o.Accounts = o.Accounts, fs.accounts
		fs.counters.CounterStore, o.Counters = storage.NewInMemoryCounterStore(o.Clock), fs.counters
		fs.policy.TwoFactorPolicy, o.TwoFactorPolicy = o.TwoFactorPolicy, fs.policy
		o.Audit = fs.audit
	}
	f := seeded(t, seed, append([]func(*Options){wrap}, changes...)...)
	return &replay{t: t, f: f, seed: seed, cookies: map[string]*http.Cookie{}, captures: map[string]any{}}, fs
}

// as signs the client in as user (sudo mode on).
func (rp *replay) as(user string) *replay {
	var c contractCase
	c.Actor.User = &user
	rp.signIn(c)
	return rp
}

// guest starts the client's session.
func (rp *replay) guest() *replay {
	rp.signIn(contractCase{})
	return rp
}

func (rp *replay) expect(w *httptest.ResponseRecorder, status int) {
	rp.t.Helper()
	if w.Code != status {
		rp.t.Fatalf("%d, want %d: %s", w.Code, status, w.Body)
	}
}

func (rp *replay) code(user string) string {
	for _, u := range rp.seed.Users {
		if u.Username == user {
			code, _ := auth.TOTPCode(u.TwoFactor.Secret, rp.f.clock.Now().Unix())
			return code
		}
	}
	return ""
}

var (
	adaPassword  = map[string]string{"username": "ada", "password": "ada sample passphrase (fake)"}
	veraPassword = map[string]string{"username": "vera", "password": "vera sample passphrase (fake)"}
	newPassword  = map[string]string{"current_password": "ada sample passphrase (fake)", "password": "a new sample passphrase", "password_confirmation": "a new sample passphrase"}
)

func TestWhatFailsIsAServerError(t *testing.T) {
	for _, c := range []struct {
		name  string
		user  string
		setup func(rp *replay, fs *faults)
		do    func(rp *replay) *httptest.ResponseRecorder
	}{
		{"the session's account", "ada", func(_ *replay, fs *faults) { fs.accounts.fail = failOn("Find", 0, errBroken) },
			func(rp *replay) *httptest.ResponseRecorder { return rp.call("GET", "/api/auth/session", nil) }},
		{"the challenge's account", "", func(rp *replay, fs *faults) {
			rp.call("POST", "/api/auth/login", adaPassword)
			fs.accounts.fail = failOn("Find", 0, errBroken)
		}, func(rp *replay) *httptest.ResponseRecorder { return rp.call("GET", "/api/auth/session", nil) }},
		{"the challenge's account at the code", "", func(rp *replay, fs *faults) {
			rp.call("POST", "/api/auth/login", adaPassword)
			fs.accounts.fail = failOn("Find", 0, errBroken)
		}, func(rp *replay) *httptest.ResponseRecorder {
			return rp.call("POST", "/api/auth/two-factor", map[string]string{"code": "123456"})
		}},
		{"the sign-out's account", "ada", func(_ *replay, fs *faults) { fs.accounts.fail = failOn("Find", 0, errBroken) },
			func(rp *replay) *httptest.ResponseRecorder { return rp.call("POST", "/api/auth/logout", nil) }},
		{"the username's lookup", "", func(_ *replay, fs *faults) { fs.accounts.fail = failOn("FindByUsername", 0, errBroken) },
			func(rp *replay) *httptest.ResponseRecorder { return rp.call("POST", "/api/auth/login", veraPassword) }},
		{"the throttle's read", "", func(_ *replay, fs *faults) { fs.counters.fail = failCounter("Get", "") },
			func(rp *replay) *httptest.ResponseRecorder { return rp.call("POST", "/api/auth/login", veraPassword) }},
		{"the count of a wrong password", "", func(_ *replay, fs *faults) { fs.counters.fail = failCounter("Increment", "") },
			func(rp *replay) *httptest.ResponseRecorder {
				return rp.call("POST", "/api/auth/login", map[string]string{"username": "vera", "password": "not the password at all"})
			}},
		{"the count's reset after a right password", "", func(_ *replay, fs *faults) { fs.counters.fail = failCounter("Forget", "") },
			func(rp *replay) *httptest.ResponseRecorder { return rp.call("POST", "/api/auth/login", veraPassword) }},
		{"the sign-in's record", "", func(_ *replay, fs *faults) { fs.accounts.fail = failOn("RecordLogin", 0, errBroken) },
			func(rp *replay) *httptest.ResponseRecorder { return rp.call("POST", "/api/auth/login", veraPassword) }},
		{"the sign-in's record after the code", "", func(rp *replay, fs *faults) {
			rp.call("POST", "/api/auth/login", adaPassword)
			fs.accounts.fail = failOn("RecordLogin", 0, errBroken)
		}, func(rp *replay) *httptest.ResponseRecorder {
			return rp.call("POST", "/api/auth/two-factor", map[string]string{"code": rp.code("ada")})
		}},
		{"the code's step", "", func(rp *replay, fs *faults) {
			rp.call("POST", "/api/auth/login", adaPassword)
			fs.accounts.fail = failOn("UseTOTPStep", 0, errBroken)
		}, func(rp *replay) *httptest.ResponseRecorder {
			return rp.call("POST", "/api/auth/two-factor", map[string]string{"code": rp.code("ada")})
		}},
		{"the confirmation's reset", "ada", func(_ *replay, fs *faults) {
			fs.counters.fail = failCounter("Forget", "shieldon-panel-login-account:")
		}, func(rp *replay) *httptest.ResponseRecorder {
			return rp.call("POST", "/api/auth/confirm", map[string]string{"password": adaPassword["password"]})
		}},
		{"the count of a wrong current password", "ada", func(_ *replay, fs *faults) {
			fs.counters.fail = failCounter("Increment", "shieldon-panel-login-account:")
		}, func(rp *replay) *httptest.ResponseRecorder {
			return rp.call("POST", "/api/auth/confirm", map[string]string{"password": "not the password at all"})
		}},
		{"the route's count", "ada", func(_ *replay, fs *faults) { fs.counters.fail = failCounter("Increment", "shieldon-panel-route:") },
			func(rp *replay) *httptest.ResponseRecorder {
				return rp.call("POST", "/api/auth/confirm", map[string]string{"password": adaPassword["password"]})
			}},
		{"the policy, for the account", "ada", func(_ *replay, fs *faults) { fs.policy.broken = true },
			func(rp *replay) *httptest.ResponseRecorder { return rp.call("GET", "/api/account", nil) }},
		{"the policy, to turn two-factor off", "ada", func(_ *replay, fs *faults) { fs.policy.broken = true },
			func(rp *replay) *httptest.ResponseRecorder { return rp.call("DELETE", "/api/account/two-factor", nil) }},
		{"turning two-factor off", "ada", func(_ *replay, fs *faults) { fs.accounts.fail = failOn("SetTwoFactor", 0, errBroken) },
			func(rp *replay) *httptest.ResponseRecorder { return rp.call("DELETE", "/api/account/two-factor", nil) }},
		{"the new password", "ada", func(_ *replay, fs *faults) { fs.accounts.fail = failOn("SetPassword", 0, errBroken) },
			func(rp *replay) *httptest.ResponseRecorder {
				return rp.call("PUT", "/api/account/password", newPassword)
			}},
		{"the account after its new password", "ada", func(_ *replay, fs *faults) { fs.accounts.fail = failOn("Find", 1, errBroken) },
			func(rp *replay) *httptest.ResponseRecorder {
				return rp.call("PUT", "/api/account/password", newPassword)
			}},
		{"a new secret", "vera", func(_ *replay, fs *faults) { fs.accounts.fail = failOn("SetTwoFactor", 0, errBroken) },
			func(rp *replay) *httptest.ResponseRecorder { return rp.call("POST", "/api/account/two-factor", nil) }},
		{"the count of a wrong setup code", "otto", func(_ *replay, fs *faults) {
			fs.counters.fail = failCounter("Increment", "shieldon-panel-login-account:")
		}, func(rp *replay) *httptest.ResponseRecorder {
			return rp.call("POST", "/api/account/two-factor/confirm", map[string]string{"code": "000000"})
		}},
		{"the confirmed setup", "vera", func(rp *replay, fs *faults) {
			rp.capture(rp.call("POST", "/api/account/two-factor", nil).Body.Bytes(), map[string]string{"secret": "secret"})
			fs.accounts.fail = failOn("SetTwoFactor", 0, errBroken)
		}, func(rp *replay) *httptest.ResponseRecorder {
			return rp.call("POST", "/api/account/two-factor/confirm", map[string]any{"code": rp.fill("<totp:secret>")})
		}},
		{"the new recovery codes", "ada", func(_ *replay, fs *faults) { fs.accounts.fail = failOn("SwapRecoveryCodes", 0, errBroken) },
			func(rp *replay) *httptest.ResponseRecorder {
				return rp.call("POST", "/api/account/two-factor/recovery-codes", nil)
			}},
		{"the recovery codes, read again", "ada", func(_ *replay, fs *faults) {
			fs.accounts.fail = chain(failOn("SwapRecoveryCodes", 0, errNotNow), failOn("Find", 1, errBroken))
		}, func(rp *replay) *httptest.ResponseRecorder {
			return rp.call("POST", "/api/account/two-factor/recovery-codes", nil)
		}},
		{"recovery codes that keep changing", "ada", func(_ *replay, fs *faults) { fs.accounts.fail = failOn("SwapRecoveryCodes", 0, errNotNow) },
			func(rp *replay) *httptest.ResponseRecorder {
				return rp.call("POST", "/api/account/two-factor/recovery-codes", nil)
			}},
		{"the rehash", "", func(_ *replay, fs *faults) { fs.accounts.fail = failOn("SetPassword", 0, errBroken) },
			func(rp *replay) *httptest.ResponseRecorder {
				rp.f.panel.accounts.hasher = auth.PasswordHasher{Iterations: 2000}
				return rp.call("POST", "/api/auth/login", veraPassword)
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			rp, fs := client(t)
			if c.user == "" {
				rp.guest()
			} else {
				rp.as(c.user)
			}
			c.setup(rp, fs)
			rp.expect(c.do(rp), http.StatusInternalServerError)
			if !strings.Contains(rp.f.logs.String(), "shieldon panel:") {
				t.Errorf("not logged: %s", rp.f.logs)
			}
		})
	}
}

// chain asks each of fails in turn; the first error wins.
func chain(fails ...func(string) error) func(string) error {
	return func(m string) error {
		for _, fail := range fails {
			if err := fail(m); err != nil {
				return err
			}
		}
		return nil
	}
}

func TestTheRecoveryCodesAreReadAgainWhenTheyChange(t *testing.T) {
	rp, fs := client(t)
	rp.as("ada")
	refused := false
	fs.accounts.fail = func(m string) error {
		if m == "SwapRecoveryCodes" && !refused {
			refused = true
			return errNotNow
		}
		return nil
	}
	w := rp.call("POST", "/api/account/two-factor/recovery-codes", nil)
	rp.expect(w, http.StatusOK)
	a, _, _ := rp.f.accounts.Find(context.Background(), 1)
	var body struct {
		Codes []string `json:"recovery_codes"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if len(body.Codes) != 10 || a.TwoFactor.RecoveryCodes[0] != auth.HashRecoveryCode(body.Codes[0]) {
		t.Fatalf("%v %v", body.Codes, a.TwoFactor.RecoveryCodes)
	}
}

func TestARecoveryCodeSignsInOnce(t *testing.T) {
	rp, fs := client(t)
	rp.guest()
	rp.call("POST", "/api/auth/login", adaPassword)
	rp.expect(rp.call("POST", "/api/auth/two-factor", map[string]string{"code": "AAAAA-BBBB2"}), http.StatusOK)
	last := fs.audit.entries[len(fs.audit.entries)-1]
	if last.Event != EventLogin || last.After["with"] != "recovery_code" || last.After["codes_left"] != 9 || last.After["two_factor"] != true || last.ActorID != "1" || last.IP != "127.0.0.1" {
		t.Fatalf("%+v", last)
	}
	rp.call("POST", "/api/auth/logout", nil)
	rp.call("POST", "/api/auth/login", adaPassword)
	rp.expect(rp.call("POST", "/api/auth/two-factor", map[string]string{"code": "aaaaa-bbbb2"}), http.StatusUnprocessableEntity)

	// Another request used the codes up in between: refused.
	fs.accounts.fail = failOn("SwapRecoveryCodes", 0, errNotNow)
	rp.expect(rp.call("POST", "/api/auth/two-factor", map[string]string{"code": "ccccc-dddd3"}), http.StatusUnprocessableEntity)
}

func TestATOTPCodeSignsInOnce(t *testing.T) {
	rp, fs := client(t)
	rp.guest()
	rp.call("POST", "/api/auth/login", adaPassword)
	// Another request used the step in between.
	fs.accounts.fail = failOn("UseTOTPStep", 0, errNotNow)
	rp.expect(rp.call("POST", "/api/auth/two-factor", map[string]string{"code": rp.code("ada")}), http.StatusUnprocessableEntity)
	fs.accounts.fail = nil
	rp.expect(rp.call("POST", "/api/auth/two-factor", map[string]string{"code": rp.code("ada")}), http.StatusOK)
	rp.call("POST", "/api/auth/logout", nil)
	rp.call("POST", "/api/auth/login", adaPassword)
	rp.expect(rp.call("POST", "/api/auth/two-factor", map[string]string{"code": rp.code("ada")}), http.StatusUnprocessableEntity)
}

func TestACodeConfirmsOnlyASecondFactorInForce(t *testing.T) {
	rp, _ := client(t)
	rp.as("vera")
	w := rp.call("POST", "/api/auth/confirm", map[string]string{"code": "123456"})
	rp.expect(w, http.StatusUnprocessableEntity)
	if !strings.Contains(w.Body.String(), `"code"`) {
		t.Fatal(w.Body)
	}
	// A secret sealed under another key: neither a code nor a recovery code.
	rp, _ = client(t)
	rp.as("ada")
	_ = rp.f.accounts.SetTwoFactor(context.Background(), 1, TwoFactor{Secret: "sealed elsewhere", ConfirmedAt: seedNow, RecoveryCodes: auth.HashRecoveryCodes([]string{"aaaaa-bbbb2"})}, seedNow)
	rp.expect(rp.call("POST", "/api/auth/confirm", map[string]string{"code": "aaaaa-bbbb2"}), http.StatusUnprocessableEntity)
}

func TestTwoFactorCannotBeTurnedOffWhileTheRoleRequiresIt(t *testing.T) {
	rp, _ := client(t, func(o *Options) { o.TwoFactorPolicy = NewMemoryTwoFactorPolicy(enums.RoleOwner) })
	rp.as("ada")
	w := rp.call("DELETE", "/api/account/two-factor", nil)
	rp.expect(w, http.StatusUnprocessableEntity)
	if !strings.Contains(w.Body.String(), `"two_factor"`) {
		t.Fatal(w.Body)
	}
}

func TestTheNewPasswordKeepsTheRules(t *testing.T) {
	rp, _ := client(t)
	rp.as("ada")
	w := rp.call("PUT", "/api/account/password", map[string]string{"current_password": adaPassword["password"], "password": "short", "password_confirmation": "short"})
	rp.expect(w, http.StatusUnprocessableEntity)
	if !strings.Contains(w.Body.String(), "at least 12") {
		t.Fatal(w.Body)
	}
}

func TestAnOlderHashIsReplacedAtSignIn(t *testing.T) {
	rp, _ := client(t, func(o *Options) { o.Hasher = auth.PasswordHasher{Iterations: 2000} })
	rp.guest()
	rp.expect(rp.call("POST", "/api/auth/login", veraPassword), http.StatusOK)
	a, _, _ := rp.f.accounts.Find(context.Background(), 4)
	if !strings.HasPrefix(a.PasswordHash, "$pbkdf2-sha256$i=2000$") {
		t.Fatal(a.PasswordHash)
	}
	// The session keeps the new hash's fingerprint: still signed in.
	rp.expect(rp.call("GET", "/api/account", nil), http.StatusOK)
}

func TestTheClientBehindATrustedProxy(t *testing.T) {
	visitors, err := httpx.NewVisitorFactory([]string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	rp, _ := client(t, func(o *Options) { o.Visitors = visitors })
	rp.guest()
	data, _ := json.Marshal(veraPassword)
	rp.expect(rp.send("POST", "/api/auth/login", nil, map[string]string{"X-Forwarded-For": "203.0.113.9"}, data, true), http.StatusOK)
	a, _, _ := rp.f.accounts.Find(context.Background(), 4)
	if a.LastLoginIP != "203.0.113.9" {
		t.Fatal(a.LastLoginIP)
	}
}

func TestAnAuditLogThatFailsIsLogged(t *testing.T) {
	rp, _ := client(t, func(o *Options) { o.Audit = failingAudit{} })
	rp.guest()
	rp.expect(rp.call("POST", "/api/auth/login", veraPassword), http.StatusOK)
	if !strings.Contains(rp.f.logs.String(), "the audit log failed") || !strings.Contains(rp.f.logs.String(), "session.login") {
		t.Fatal(rp.f.logs)
	}
}

type failingAudit struct{}

func (failingAudit) Record(context.Context, AuditEntry) error { return errBroken }

func TestTheRouteLimit(t *testing.T) {
	rp, _ := client(t)
	rp.as("ada")
	for range 20 {
		rp.expect(rp.call("POST", "/api/auth/confirm", map[string]string{}), http.StatusUnprocessableEntity)
	}
	rp.f.clock.Advance(15 * time.Second)
	w := rp.call("POST", "/api/auth/confirm", map[string]string{})
	rp.expect(w, http.StatusTooManyRequests)
	h := w.Header()
	if h.Get("Retry-After") != "45" || h.Get("X-RateLimit-Limit") != "20" || h.Get("X-RateLimit-Remaining") != "0" ||
		h.Get("X-RateLimit-Reset") != "1796126460" || strings.TrimSpace(w.Body.String()) != `{"message":"Too Many Attempts."}` {
		t.Fatalf("%v %s", h, w.Body)
	}
	rp.f.clock.Advance(45 * time.Second)
	rp.expect(rp.call("POST", "/api/auth/confirm", map[string]string{}), http.StatusUnprocessableEntity)
}

func TestACSRFMismatchOnAPage(t *testing.T) {
	rp, _ := client(t)
	rp.guest()
	w := rp.send("POST", "/api/auth/logout", nil, map[string]string{"Accept": "text/html", "X-Requested-With": ""}, nil, false)
	rp.expect(w, statusPageExpired)
	if !strings.Contains(w.Body.String(), "419 Page Expired") {
		t.Fatal(w.Body)
	}
}

func TestAPermissionMissingIsForbidden(t *testing.T) {
	f := seeded(t, readSeed(t))
	p := f.panel
	a, _, _ := f.accounts.Find(context.Background(), 5) // nora: no permission
	op := &operation{ID: "x", Method: "GET", Path: "/api/x", Auth: enums.PanelAuthSignedIn, Permission: []string{"rules:view"}, handle: (*Panel).getSession}
	r := httptest.NewRequest("GET", "http://localhost/shieldon/api/x", nil)
	r.Header.Set("Accept", "application/json")
	c := &call{p: p, r: r, v: &visit{data: Session{UserID: a.ID, Fingerprint: Fingerprint(a), SeenAt: seedNow}}, op: op, header: http.Header{}}
	w := httptest.NewRecorder()
	p.run(c)(w)
	if w.Code != http.StatusForbidden || strings.TrimSpace(w.Body.String()) != `{"message":"You do not have permission to do this.","permission":"rules:view","reason":"forbidden"}` {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	a, _, _ = f.accounts.Find(context.Background(), 1) // ada: every permission
	c = &call{p: p, r: r, v: &visit{data: Session{UserID: a.ID, Fingerprint: Fingerprint(a), SeenAt: seedNow}}, op: op, header: http.Header{}}
	w = httptest.NewRecorder()
	p.run(c)(w)
	if w.Code != http.StatusOK || !access.All().Equal(access.Lenient(a.Permissions...)) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestReadsTheInputAsLaravelDoes(t *testing.T) {
	request := func(target, contentType, body string) *http.Request {
		r := httptest.NewRequest("POST", target, strings.NewReader(body))
		r.Header.Set("Content-Type", contentType)
		return r
	}
	in := readInput(request("/x?username=q&code=1", "application/x-www-form-urlencoded", "username=+form+&password=+p+&x="))
	if in["username"] != "form" || in["password"] != " p " || in["code"] != "1" || in["x"] != nil {
		t.Fatalf("%v", in)
	}
	in = readInput(request("/x", "application/json; charset=utf-8", `{"username":5,"code":"  ","password":""}`))
	if in["username"] != json.Number("5") && in["username"] != float64(5) || in["code"] != nil || in["password"] != nil {
		t.Fatalf("%v", in)
	}
	in = readInput(request("/x", "application/json", `[1]`))
	if len(in) != 0 {
		t.Fatalf("%v", in)
	}
	errs := validate(map[string]any{"a": 5.0, "b": strings.Repeat("é", 4), "c": "x", "c_confirmation": "y"},
		field{name: "a", required: true}, field{name: "b", maxLength: 3}, field{name: "c", confirmed: true}, field{name: "d", requiredWithout: "a"})
	if strings.Join(errs.names, ",") != "a,b,c" || errs.messages["a"][0] != "The a field must be a string." ||
		errs.messages["b"][0] != "The b field must not be greater than 3 characters." || errs.messages["c"][0] != "The c field confirmation does not match." {
		t.Fatalf("%v", errs.messages)
	}
	w := httptest.NewRecorder()
	invalid(errs)(w)
	if !strings.Contains(w.Body.String(), `"message":"The a field must be a string. (and 2 more errors)"`) {
		t.Fatal(w.Body)
	}
}

func TestTheSealedSecrets(t *testing.T) {
	box := newSealer(derive(testSecret, "two-factor secrets"))
	other := newSealer(derive(testSecret, "something else"))
	secret := auth.TOTPSecret()
	sealed := box.seal(secret)
	if got, ok := box.open(sealed); !ok || got != secret || strings.Contains(sealed, secret) || box.seal(secret) == sealed {
		t.Fatal(sealed)
	}
	for _, bad := range []string{"", secret, sealedPrefix + "!!", sealedPrefix + "AAAA", other.seal(secret), box.seal("not base32 1")} {
		if _, ok := box.open(bad); ok {
			t.Errorf("%q opened", bad)
		}
	}
}

func TestTheCacheSessionStore(t *testing.T) {
	cache, err := filecache.New(t.TempDir(), clock.NewFrozen(seedNow))
	if err != nil {
		t.Fatal(err)
	}
	store := NewCacheSessionStore(cache)
	ctx := context.Background()
	if _, found, err := store.Load(ctx, "k"); found || err != nil {
		t.Fatal(found, err)
	}
	saved := Session{CSRFToken: "t", UserID: 3, Fingerprint: "f", SeenAt: seedNow, ConfirmedAt: seedNow, ChallengeID: 2, ChallengeAt: seedNow}
	if err := store.Save(ctx, "k", saved, time.Minute); err != nil {
		t.Fatal(err)
	}
	loaded, found, err := store.Load(ctx, "k")
	if !found || err != nil || loaded.CSRFToken != "t" || loaded.UserID != 3 || !loaded.SeenAt.Equal(seedNow) || loaded.ChallengeID != 2 {
		t.Fatalf("%+v %v %v", loaded, found, err)
	}
	if err := store.Delete(ctx, "k"); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := store.Load(ctx, "k"); found {
		t.Fatal("deleted, and found")
	}
	_ = cache.Set(ctx, sessionCachePrefix+"bad", []byte("{"), time.Minute)
	if _, found, err := store.Load(ctx, "bad"); found || err != nil {
		t.Fatal(found, err)
	}
	if _, _, err := NewCacheSessionStore(brokenCache{}).Load(ctx, "k"); !errors.Is(err, errBroken) {
		t.Fatal(err)
	}

	// A panel whose sessions are in the cache.
	rp, _ := client(t, func(o *Options) { o.Sessions = store })
	rp.as("ada")
	rp.expect(rp.call("GET", "/api/account", nil), http.StatusOK)
}

type brokenCache struct{ contracts.Cache }

func (brokenCache) Get(context.Context, string) ([]byte, bool, error) { return nil, false, errBroken }

func TestTheFileStoreUsesAStepAndSwapsTheCodesOnce(t *testing.T) {
	for name, store := range map[string]AccountStore{
		"memory": NewMemoryAccountStore(),
		"file":   NewFileAccountStore(t.TempDir() + "/accounts.json"),
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			id, _ := store.Insert(ctx, Account{Username: "ada", TwoFactor: TwoFactor{RecoveryCodes: []string{"a", "b"}}})
			for _, c := range []struct {
				step int64
				used bool
			}{{10, true}, {10, false}, {9, false}, {11, true}} {
				if used, err := store.UseTOTPStep(ctx, id, c.step); used != c.used || err != nil {
					t.Errorf("step %d: %v %v", c.step, used, err)
				}
			}
			if swapped, err := store.SwapRecoveryCodes(ctx, id, []string{"a"}, []string{"c"}); swapped || err != nil {
				t.Errorf("a stale swap: %v %v", swapped, err)
			}
			if swapped, err := store.SwapRecoveryCodes(ctx, id, []string{"a", "b"}, []string{"b"}); !swapped || err != nil {
				t.Errorf("swap: %v %v", swapped, err)
			}
			a, _, _ := store.Find(ctx, id)
			if *a.TwoFactor.LastStep != 11 || len(a.TwoFactor.RecoveryCodes) != 1 || a.TwoFactor.RecoveryCodes[0] != "b" {
				t.Errorf("%+v", a.TwoFactor)
			}
			if _, err := store.UseTOTPStep(ctx, 99, 1); !errors.Is(err, ErrNoAccount) {
				t.Error(err)
			}
			if _, err := store.SwapRecoveryCodes(ctx, 99, nil, nil); !errors.Is(err, ErrNoAccount) {
				t.Error(err)
			}
		})
	}
}

func (f *faultyAccounts) All(ctx context.Context) ([]Account, error) {
	if err := f.err("All"); err != nil {
		return nil, err
	}
	return f.AccountStore.All(ctx)
}

// The route limit is checked after the sign-in, the permissions and sudo
// mode, as PHP's routes declare their middleware: a guest is answered 401
// every time, counts toward nothing and gets no X-RateLimit-* headers,
// and a signed-in user of the same address still has the whole bucket.
func TestTheRouteLimitComesAfterTheSignIn(t *testing.T) {
	rp, _ := client(t)
	rp.guest()
	for range 25 {
		w := rp.call("POST", "/api/auth/confirm", map[string]string{"password": "whatever it is"})
		rp.expect(w, http.StatusUnauthorized)
		if h := w.Header(); h.Get("X-RateLimit-Limit") != "" || h.Get("X-RateLimit-Remaining") != "" {
			t.Fatalf("a guest's answer carries %v", h)
		}
	}
	rp.as("ada")
	for i := range 20 {
		w := rp.call("POST", "/api/auth/confirm", map[string]string{})
		rp.expect(w, http.StatusUnprocessableEntity)
		if got := w.Header().Get("X-RateLimit-Remaining"); got != strconv.Itoa(19-i) {
			t.Fatalf("request %d: %s remaining", i+1, got)
		}
	}
	rp.expect(rp.call("POST", "/api/auth/confirm", map[string]string{}), http.StatusTooManyRequests)
}

// Sudo mode is checked before the route limit too: a 423 is not counted.
func TestALockedAnswerIsNotCounted(t *testing.T) {
	f := seeded(t, readSeed(t))
	p := f.panel
	a, _, _ := f.accounts.Find(context.Background(), 1)
	op := &operation{ID: "x", Method: "POST", Path: "/api/x", Auth: enums.PanelAuthSignedIn, Sudo: true,
		Throttle: &routeLimit{Limit: 1, Minutes: 1, Bucket: "x"}, handle: (*Panel).getSession}
	for range 3 {
		r := httptest.NewRequest("POST", "http://localhost/shieldon/api/x", nil)
		r.Header.Set("Accept", "application/json")
		r.Header.Set("X-CSRF-TOKEN", "t")
		c := &call{p: p, r: r, v: &visit{data: Session{UserID: a.ID, Fingerprint: Fingerprint(a), SeenAt: seedNow, CSRFToken: "t"}}, op: op, header: http.Header{}}
		w := httptest.NewRecorder()
		p.run(c)(w)
		if w.Code != http.StatusLocked || len(c.header) != 0 {
			t.Fatalf("%d %v", w.Code, c.header)
		}
	}
}

// A store that cannot say whether an Owner exists gives the login page
// the same advice as no Owner, as PHP's hasOwner; the error is logged.
func TestAnOwnerUnknownAsksForTheSetup(t *testing.T) {
	rp, fs := client(t)
	rp.guest()
	fs.accounts.fail = failOn("All", 0, errBroken)
	w := rp.call("GET", "/api/auth/session", nil)
	rp.expect(w, http.StatusOK)
	var body struct {
		SetupRequired bool `json:"setup_required"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || !body.SetupRequired {
		t.Fatalf("%v %s", err, w.Body)
	}
	if !strings.Contains(rp.f.logs.String(), "the account store failed") {
		t.Fatal(rp.f.logs)
	}
}

// No cache keeps an API answer: they hold CSRF tokens, TOTP secrets and
// recovery codes.
func TestAPIAnswersAreNotCached(t *testing.T) {
	rp, _ := client(t)
	rp.as("vera")
	for _, w := range []*httptest.ResponseRecorder{
		rp.call("GET", "/api/auth/session", nil),
		rp.call("POST", "/api/account/two-factor", nil),
		rp.call("GET", "/api/nothing", nil),
	} {
		if got := w.Header().Get("Cache-Control"); got != "no-store, private" {
			t.Fatalf("%d: Cache-Control %q", w.Code, got)
		}
	}
}

// A path's parameters take one segment, or what Where gives them, and
// reach the handler.
func TestThePathsParameters(t *testing.T) {
	op := operation{ID: "x", Path: "/api/rules/{ip}/{id}", Where: map[string]string{"id": "[0-9]+"}}
	op.pattern = compilePath(op.Path, op.Where)
	if params, ok := op.matches("/api/rules/192.0.2.1/42"); !ok || params["ip"] != "192.0.2.1" || params["id"] != "42" {
		t.Fatal(params, ok)
	}
	for _, route := range []string{"/api/rules/192.0.2.1/x", "/api/rules//42", "/api/rules/a/b/42", "/api/rules"} {
		if _, ok := op.matches(route); ok {
			t.Errorf("%s matches", route)
		}
	}
	page := operation{Path: "/{page}", Where: map[string]string{"page": pages}}
	page.pattern = compilePath(page.Path, page.Where)
	if params, ok := page.matches("/edge/ranges/cloudflare"); !ok || params["page"] != "edge/ranges/cloudflare" {
		t.Fatal(params, ok)
	}
	if _, ok := page.matches("/edge/nope/x"); ok {
		t.Fatal("not a page")
	}
	c := &call{params: map[string]string{"ip": "192.0.2.1"}}
	if c.param("ip") != "192.0.2.1" || c.param("id") != "" {
		t.Fatal(c.params)
	}
}

// A handler of a guest operation cannot read an account nobody signed
// in with: it panics with what went wrong.
func TestTheAccountOfAGuestOperationPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "getSession asks for the account") {
			t.Fatal(r)
		}
	}()
	(&call{op: &operation{ID: "getSession", Auth: enums.PanelAuthGuest}}).account()
}

// recordingHasher records the hashes Verify checks against and counts
// Hash.
type recordingHasher struct {
	PasswordHasher
	mu       sync.Mutex
	verified []string
	hashed   int
}

func (h *recordingHasher) Hash(password string) (string, error) {
	h.mu.Lock()
	h.hashed++
	h.mu.Unlock()
	return h.PasswordHasher.Hash(password)
}

func (h *recordingHasher) Verify(password, encoded string) bool {
	h.mu.Lock()
	h.verified = append(h.verified, encoded)
	h.mu.Unlock()
	return h.PasswordHasher.Verify(password, encoded)
}

// An unknown username is checked against a hash of the hasher's own at
// its current count, made once: never a stored account's, which may be
// at an older, faster count.
func TestAnUnknownUsernameCostsTheCurrentCount(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryAccountStore()
	old, _ := auth.PasswordHasher{Iterations: 10}.Hash("an old long password")
	if _, err := store.Insert(ctx, Account{Username: "ada", Role: enums.RoleOwner, PasswordHash: old}); err != nil {
		t.Fatal(err)
	}
	h := &recordingHasher{PasswordHasher: testHasher}
	accounts := NewAccounts(store, h, clock.NewFrozen(seedNow))
	for range 2 {
		if _, ok, err := accounts.Attempt(ctx, "nobody", "a password"); ok || err != nil {
			t.Fatal(ok, err)
		}
	}
	if h.hashed != 1 || len(h.verified) != 2 || h.verified[0] != h.verified[1] || h.verified[0] == old ||
		!strings.HasPrefix(h.verified[0], "$pbkdf2-sha256$i=1000$") {
		t.Fatal(h.hashed, h.verified)
	}
}
