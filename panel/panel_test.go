package panel

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/terrylinooo/shieldon.go/branding"
	"github.com/terrylinooo/shieldon.go/enums"
)

func TestNewRefusesOptionsItCannotServe(t *testing.T) {
	for name, opts := range map[string]Options{
		"root path":    {Path: "/", SecretKey: testSecret, Accounts: NewMemoryAccountStore()},
		"blank path":   {Path: " // ", SecretKey: testSecret, Accounts: NewMemoryAccountStore()},
		"short secret": {SecretKey: testSecret[:31], Accounts: NewMemoryAccountStore()},
		"no accounts":  {SecretKey: testSecret},
	} {
		if _, err := New(opts); !errors.Is(err, ErrInvalidOptions) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	saved := distFS
	distFS = fstest.MapFS{}
	t.Cleanup(func() { distFS = saved })
	if _, err := New(Options{SecretKey: testSecret, Accounts: NewMemoryAccountStore()}); !errors.Is(err, ErrAssets) {
		t.Fatalf("got %v", err)
	}
}

func TestNewFillsTheDefaults(t *testing.T) {
	p, err := New(Options{SecretKey: testSecret, Accounts: NewMemoryAccountStore()})
	if err != nil {
		t.Fatal(err)
	}
	if p.Path() != DefaultPath || p.locale != "en" || p.appName != "Shieldon" || p.sessions.cookie != DefaultCookieName ||
		p.sessions.lifetime != DefaultSessionLifetime || p.sessions.path != DefaultPath || p.logger == nil || p.clock == nil {
		t.Fatalf("got %+v", p)
	}
	custom, err := New(Options{Path: " admin/panel/ ", SecretKey: testSecret, Accounts: NewMemoryAccountStore(), Locale: "zh_TW", AppName: " Shop ", CookieName: "c", SessionLifetime: time.Minute, CookieSecure: true})
	if err != nil {
		t.Fatal(err)
	}
	if custom.Path() != "/admin/panel" || custom.locale != "zh_TW" || custom.appName != "Shop" || custom.sessions.cookie != "c" || custom.sessions.lifetime != time.Minute || !custom.sessions.secure {
		t.Fatalf("got %+v", custom)
	}
}

var configPattern = regexp.MustCompile(`<script type="application/json" id="shieldon-panel-config">(.*?)</script>`)

func bootstrapOf(t *testing.T, body string) bootstrap {
	t.Helper()
	m := configPattern.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no bootstrap in %s", body)
	}
	var b bootstrap
	if err := json.Unmarshal([]byte(m[1]), &b); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTheLoginPageIsTheShellForAll(t *testing.T) {
	f := newFixture(t)
	w := f.do("GET", "/shieldon/login", nil)
	body := w.Body.String()
	h := w.Header()
	if w.Code != 200 || h.Get("Content-Type") != "text/html; charset=utf-8" || h.Get("Cache-Control") != "no-store, private" ||
		h.Get("X-Robots-Tag") != "noindex, nofollow" || h.Get("X-Frame-Options") != "DENY" || h.Get("Content-Security-Policy") != "frame-ancestors 'none'" {
		t.Fatalf("got %d %v", w.Code, h)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != DefaultCookieName || !cookies[0].HttpOnly || cookies[0].Path != "/shieldon" || cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].Secure {
		t.Fatalf("cookies %v", cookies)
	}
	b := bootstrapOf(t, body)
	if b.BasePath != "/shieldon" || b.APIPath != "/shieldon/api" || b.CSRFToken == nil || len(*b.CSRFToken) != 43 ||
		b.Locale != "en" || b.AppName != "Shieldon" || b.Logo != defaultLogo() || b.Auth != "shieldon" {
		t.Fatalf("bootstrap %+v", b)
	}
	for _, want := range []string{
		`<html lang="en" dir="ltr">`,
		`<meta name="robots" content="noindex, nofollow">`,
		`<meta name="color-scheme" content="light">`,
		`<link rel="icon" type="image/png" sizes="32x32" href="/shieldon/static/favicon-32.png">`,
		`<link rel="icon" type="image/svg+xml" sizes="any" href="/shieldon/static/favicon.svg">`,
		`<link rel="apple-touch-icon" href="/shieldon/static/apple-touch-icon.png">`,
		`<link rel="stylesheet" href="/shieldon/static/` + f.panel.assets.styles[0] + `">`,
		`<script type="module" src="/shieldon/static/` + f.panel.assets.script + `"></script>`,
		`<div id="shieldon-panel">`,
		`Loading the Shieldon panel…`,
		`<noscript><p class="shieldon-shell-note">The Shieldon panel needs JavaScript.`,
		`<style>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the shell lacks %s", want)
		}
	}

	// The same session comes back with the same token; a signed-in
	// visitor gets the login page too.
	again := f.do("GET", "/shieldon/login/", nil, cookies[0])
	if b2 := bootstrapOf(t, again.Body.String()); *b2.CSRFToken != *b.CSRFToken || len(again.Result().Cookies()) != 0 {
		t.Fatalf("a new session: %v", again.Result().Cookies())
	}
	if w := f.do("HEAD", "/shieldon/login", nil); w.Code != 200 {
		t.Fatalf("HEAD: %d", w.Code)
	}
}

func TestTheShellSpeaksTheLocaleAndCarriesTheNonce(t *testing.T) {
	f := newFixture(t, func(o *Options) {
		o.Locale = "ar"
		o.AppName = "Example Shop"
		o.CookieSecure = true
		o.Nonce = func(*http.Request) string { return "n0nce" }
	})
	w := f.do("GET", "/shieldon/login", nil)
	body := w.Body.String()
	for _, want := range []string{`<html lang="ar" dir="rtl">`, `<style nonce="n0nce">`, `nonce="n0nce"></script>`, `.css" nonce="n0nce">`, "جارٍ تحميل"} {
		if !strings.Contains(body, want) {
			t.Errorf("the shell lacks %s", want)
		}
	}
	if b := bootstrapOf(t, body); b.Locale != "ar" || b.AppName != "Example Shop" {
		t.Fatalf("bootstrap %+v", b)
	}
	if !w.Result().Cookies()[0].Secure {
		t.Fatal("the cookie is not Secure")
	}
	zh := newFixture(t, func(o *Options) { o.Locale = "zh_TW" }).do("GET", "/shieldon/login", nil).Body.String()
	if !strings.Contains(zh, `<html lang="zh-TW" dir="ltr">`) || !strings.Contains(zh, "正在載入") {
		t.Fatal("zh_TW is not spoken")
	}
	other := newFixture(t, func(o *Options) { o.Locale = "fa_IR" }).do("GET", "/shieldon/login", nil).Body.String()
	if !strings.Contains(other, `<html lang="fa-IR" dir="rtl">`) || !strings.Contains(other, "Loading the Shieldon panel") {
		t.Fatal("an unknown locale does not fall back to English")
	}
}

func TestTheBootstrapCannotCloseItsScript(t *testing.T) {
	f := newFixture(t, func(o *Options) { o.AppName = "</script><script>alert(1)</script>" })
	body := f.do("GET", "/shieldon/login", nil).Body.String()
	if strings.Contains(body, "<script>alert") || bootstrapOf(t, body).AppName != "</script><script>alert(1)</script>" {
		t.Fatalf("got %s", body)
	}
}

func TestAGuestIsSentToTheLoginPage(t *testing.T) {
	f := newFixture(t)
	for _, target := range []string{"/shieldon", "/shieldon/", "/shieldon/rules", "/shieldon/edge/blocklist/cloudflare", "/shieldon/logo"} {
		w := f.do("GET", target, nil)
		if w.Code != http.StatusFound || w.Header().Get("Location") != "/shieldon/login" || w.Header().Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s: %d %v", target, w.Code, w.Header())
		}
		w = f.do("GET", target, map[string]string{"Accept": "application/json"})
		var body map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != http.StatusUnauthorized || w.Header().Get("Content-Type") != "application/json" || body["reason"] != "unauthenticated" || body["message"] != "Unauthenticated." {
			t.Errorf("%s as JSON: %d %v", target, w.Code, body)
		}
	}
}

func TestASignedInAccountGetsEveryPage(t *testing.T) {
	f := newFixture(t)
	vera := f.account(t, "vera", enums.RoleViewer, false)
	cookie := f.signIn(t, vera)
	for _, page := range []string{"", "/", "/rules", "/rules/", "/components/about", "/edge/aws", "/edge/blocklist/cloudflare", "/edge/ranges/google", "/api-docs/mcp", "/account"} {
		w := f.do("GET", "/shieldon"+page, nil, cookie)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `id="shieldon-panel-config"`) || len(w.Result().Cookies()) != 0 {
			t.Errorf("%q: %d", page, w.Code)
		}
	}
	for _, page := range []string{"/edge/blocklist/a/b", "/edge/Blocklist", "/rules/1", "/dashboard", "/static", "/apix", "/x/../rules"} {
		if w := f.do("GET", "/shieldon"+page, nil, cookie); w.Code != 404 || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
			t.Errorf("%q: %d", page, w.Code)
		}
	}
	// The session's last request moved.
	s, _, _ := f.sessions.Load(context.Background(), f.panel.sessions.key(cookie.Value))
	if !s.SeenAt.Equal(seedNow) {
		t.Fatalf("seen at %v", s.SeenAt)
	}
}

func TestOutsideThePanelIsNotFound(t *testing.T) {
	f := newFixture(t)
	for _, target := range []string{"/", "/shieldonx", "/other/shieldon"} {
		if w := f.do("GET", target, nil); w.Code != 404 {
			t.Errorf("%s: %d", target, w.Code)
		}
	}
	w := f.do("GET", "/shieldon/api/auth/session", asJSON)
	if w.Code != 404 || strings.TrimSpace(w.Body.String()) != `{"message":""}` {
		t.Fatalf("api: %d %s", w.Code, w.Body)
	}
	if w := f.do("POST", "/shieldon/api", asJSON); w.Code != 404 {
		t.Fatalf("api: %d", w.Code)
	}
}

func TestOnlyGETAndHEADReachThePages(t *testing.T) {
	f := newFixture(t)
	for _, target := range []string{"/shieldon/login", "/shieldon/", "/shieldon/rules", "/shieldon/logo", "/shieldon/static/favicon.svg"} {
		w := f.do("POST", target, nil)
		if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET, HEAD" || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
			t.Errorf("%s: %d %v", target, w.Code, w.Header())
		}
		w = f.do("DELETE", target, asJSON)
		if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Content-Type") != "application/json" || !strings.Contains(w.Body.String(), "DELETE") {
			t.Errorf("%s as JSON: %d %s", target, w.Code, w.Body)
		}
	}
}

func TestASignInEndsWithItsLifetimeItsAccountAndItsPassword(t *testing.T) {
	f := newFixture(t)
	vera := f.account(t, "vera", enums.RoleViewer, false)

	stale := f.signIn(t, vera)
	f.clock.Advance(DefaultSessionLifetime + time.Second)
	// The store keeps it an hour; the sign-in lasts the lifetime.
	if w := f.do("GET", "/shieldon/rules", nil, stale); w.Code != http.StatusFound {
		t.Fatalf("an idle sign-in: %d", w.Code)
	}
	s, found, _ := f.sessions.Load(context.Background(), f.panel.sessions.key(stale.Value))
	if !found || s.UserID != 0 || s.Fingerprint != "" || s.CSRFToken == "" {
		t.Fatalf("the session after: %+v", s)
	}

	changed := f.signIn(t, vera)
	if err := f.panel.accounts.SetPassword(context.Background(), vera, "another long password"); err != nil {
		t.Fatal(err)
	}
	if w := f.do("GET", "/shieldon/rules", nil, changed); w.Code != http.StatusFound {
		t.Fatalf("a changed password: %d", w.Code)
	}

	gone := newFixture(t, func(o *Options) { o.Accounts = forgetful{NewMemoryAccountStore()} })
	if w := gone.do("GET", "/shieldon/rules", nil, gone.signIn(t, vera)); w.Code != http.StatusFound {
		t.Fatalf("an account gone: %d", w.Code)
	}
}

func TestTwoFactorSetupComesFirstForJSON(t *testing.T) {
	f := newFixture(t, func(o *Options) { o.TwoFactorPolicy = NewMemoryTwoFactorPolicy(enums.RoleAdmin) })
	alan := f.signIn(t, f.account(t, "alan", enums.RoleAdmin, false))
	otto := f.signIn(t, f.account(t, "otto", enums.RoleOperator, false))
	ada := f.signIn(t, f.account(t, "ada", enums.RoleAdmin, true))
	if w := f.do("GET", "/shieldon/rules", nil, alan); w.Code != 200 {
		t.Fatalf("the page: %d", w.Code)
	}
	w := f.do("GET", "/shieldon/logo", map[string]string{"Accept": "application/json"}, alan)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), `"reason":"two_factor_setup"`) {
		t.Fatalf("the logo as JSON: %d %s", w.Code, w.Body)
	}
	for _, c := range []*http.Cookie{otto, ada} {
		if w := f.do("GET", "/shieldon/logo", map[string]string{"Accept": "application/json"}, c); w.Code != 404 {
			t.Fatalf("not required: %d", w.Code)
		}
	}
}

func TestTheLogo(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"></svg>`)
	logo, err := branding.ParseLogo(svg)
	if err != nil {
		t.Fatal(err)
	}
	f := newFixture(t, func(o *Options) { o.Logo = logoStore{logo: logo, found: true} })
	cookie := f.signIn(t, f.account(t, "vera", enums.RoleViewer, false))

	b := bootstrapOf(t, f.do("GET", "/shieldon/", nil, cookie).Body.String())
	if b.Logo.URL == nil || *b.Logo.URL != "/shieldon/logo?v="+logo.Version() || !b.Logo.Custom || b.Logo.MaxBytes != branding.MaxLogoBytes {
		t.Fatalf("logo %+v", b.Logo)
	}
	// The login page: the custom logo for someone signed in, Shieldon's
	// own for a guest (PHP's ShellController).
	if login := bootstrapOf(t, f.do("GET", "/shieldon/login", nil, cookie).Body.String()); login.Logo.URL == nil || *login.Logo.URL != *b.Logo.URL || !login.Logo.Custom {
		t.Fatalf("the login page's logo when signed in %+v", login.Logo)
	}
	if guest := bootstrapOf(t, f.do("GET", "/shieldon/login", nil).Body.String()); guest.Logo != defaultLogo() {
		t.Fatalf("the login page's logo for a guest %+v", guest.Logo)
	}

	w := f.do("GET", "/shieldon/logo?v="+logo.Version(), nil, cookie)
	h := w.Header()
	if w.Code != 200 || w.Body.String() != string(svg) || h.Get("Content-Type") != "image/svg+xml" || h.Get("Content-Disposition") != `inline; filename="logo.svg"` ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "private, max-age=31536000, immutable" ||
		strings.Join(h.Values("Content-Security-Policy"), ", ") != "frame-ancestors 'none', "+logoPolicy {
		t.Fatalf("got %d %v", w.Code, h)
	}
	if w := f.do("GET", "/shieldon/logo?v=old", nil, cookie); w.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("an old version: %v", w.Header())
	}

	none := newFixture(t)
	if w := none.do("GET", "/shieldon/logo", nil, none.signIn(t, none.account(t, "vera", enums.RoleViewer, false))); w.Code != 404 || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("no logo: %d", w.Code)
	}
}

func TestAStoreThatFailsIsAServerError(t *testing.T) {
	t.Run("logo", func(t *testing.T) {
		f := newFixture(t, func(o *Options) { o.Logo = logoStore{broken: true} })
		cookie := f.signIn(t, f.account(t, "vera", enums.RoleViewer, false))
		if w := f.do("GET", "/shieldon/logo", nil, cookie); w.Code != 500 || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
			t.Fatalf("got %d", w.Code)
		}
		// The page shows Shieldon's own logo instead.
		if b := bootstrapOf(t, f.do("GET", "/shieldon/", nil, cookie).Body.String()); b.Logo != defaultLogo() {
			t.Fatalf("logo %+v", b.Logo)
		}
		if !strings.Contains(f.logs.String(), "the logo store failed") || !strings.Contains(f.logs.String(), "broken store") {
			t.Fatalf("logged %s", f.logs)
		}
	})
	t.Run("sessions", func(t *testing.T) {
		for name, store := range map[string]brokenSessions{"load": {load: true}, "save": {save: true}} {
			f := newFixture(t)
			store.SessionStore = f.sessions
			f = newFixture(t, func(o *Options) { o.Sessions = store })
			cookie := &http.Cookie{Name: DefaultCookieName, Value: "x"}
			for _, target := range []string{"/shieldon/login", "/shieldon/rules"} {
				if w := f.do("GET", target, nil, cookie); w.Code != 500 {
					t.Errorf("%s %s: %d", name, target, w.Code)
				}
				if w := f.do("GET", target, asJSON, cookie); w.Code != 500 || strings.TrimSpace(w.Body.String()) != `{"message":"Server Error"}` {
					t.Errorf("%s %s as JSON: %d", name, target, w.Code)
				}
			}
		}
	})
	t.Run("accounts", func(t *testing.T) {
		f := newFixture(t)
		vera := f.account(t, "vera", enums.RoleViewer, false)
		broken := newFixture(t, func(o *Options) { o.Accounts = brokenAccounts{AccountStore: f.accounts, find: true} })
		for _, target := range []string{"/shieldon/rules", "/shieldon/login"} {
			if w := broken.do("GET", target, nil, broken.signIn(t, vera)); w.Code != 500 {
				t.Fatalf("%s: got %d", target, w.Code)
			}
		}
	})
	t.Run("policy", func(t *testing.T) {
		f := newFixture(t, func(o *Options) { o.TwoFactorPolicy = brokenPolicy{} })
		if w := f.do("GET", "/shieldon/rules", nil, f.signIn(t, f.account(t, "vera", enums.RoleViewer, false))); w.Code != 500 {
			t.Fatalf("got %d", w.Code)
		}
	})
}
