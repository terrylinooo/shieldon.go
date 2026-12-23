// Package panel is Shieldon's admin panel for Go: the React frontend of
// the PHP package (copied into panel/frontend, built into panel/dist and
// compiled in with go:embed) and the server behind it, as
// contracts/panel describes it. *Panel is an http.Handler to mount under
// the panel's path ("/shieldon" by default).
//
// The panel signs in with accounts of its own, kept in an AccountStore;
// the first Owner is created with the admin command (cmd/shieldon, or
// AdminCommand in a program of your own), never from the web.
package panel

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/access"
	"github.com/terrylinooo/shieldon.go/branding"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/storage"
)

// Defaults of Options.
const (
	DefaultPath            = "/shieldon"
	DefaultSessionLifetime = 30 * time.Minute
	DefaultCookieName      = "shieldon_session"
	DefaultLocale          = "en"
	// MinSecretKey is the shortest Options.SecretKey, in bytes.
	MinSecretKey = 32
)

// ErrInvalidOptions is wrapped by New's error for options it refuses.
var ErrInvalidOptions = errors.New("panel: invalid options")

// Options configure the panel. SecretKey and Accounts are required.
type Options struct {
	// Path is where the panel is mounted, such as "/shieldon" (the
	// default); its pages, its API (Path + "/api") and its built files
	// (Path + "/static/") are under it. It must not be "/".
	Path string
	// SecretKey keys what the panel derives from secrets: the session
	// ids, as the session store sees them, and the sealing of the TOTP
	// secrets in the account store (AES-256-GCM). At least MinSecretKey
	// random bytes; keep it as you keep a password, and the same across
	// restarts and servers: another key signs every account out and
	// leaves the stored TOTP secrets unreadable (an account with one then
	// needs "shieldon admin reset-2fa").
	SecretKey []byte
	// SessionLifetime is how long a session lasts without a request
	// (the contract's session_minutes). 0: DefaultSessionLifetime.
	SessionLifetime time.Duration
	// CookieName is the session cookie's. "": DefaultCookieName.
	CookieName string
	// CookieSecure sends the session cookie over HTTPS only: set it
	// whenever the panel is served over HTTPS (it should be).
	CookieSecure bool
	// AppName is your site's name, the alt text of a custom logo; an
	// authenticator app shows "Shieldon (AppName)" for the panel's
	// accounts. "": "Shieldon".
	AppName string
	// Locale is the panel's language until the frontend sets its own:
	// en, zh_TW, ja... "": DefaultLocale.
	Locale string
	// Accounts keeps the panel's accounts: a FileAccountStore shared
	// with the admin command, or a store of your own.
	Accounts AccountStore
	// Sessions keeps the sessions. nil: a MemorySessionStore (a restart
	// signs everyone out); NewCacheSessionStore keeps them in any
	// contracts.Cache (storage/filecache, or your Redis), shared by
	// several servers.
	Sessions SessionStore
	// Counters keeps the sign-in throttle's and the route limits'
	// counters. nil: a storage.InMemoryCounterStore (per process); give
	// several servers a shared one (storage/cachestore,
	// storage/sqlstore), such as the firewall's.
	Counters contracts.CounterStore
	// Visitors reads the client's address from a request: the trusted
	// proxies, as the middleware's Options.Visitors (give the panel the
	// same factory). The sign-in throttle and the route limits count by
	// it, and the account's last sign-in records it. nil: the remote
	// address, no proxy trusted. A factory of httpx.ForEdge also gives
	// Firewall.TrustedEdge and, when Firewall.EdgeRanges is nil, the
	// ranges the Edge firewalls page lists for its edge, so the page
	// shows what the factory trusts (setup.Shieldon.Visitors builds it
	// from trusted_proxies, for the middleware and the panel alike).
	Visitors *httpx.VisitorFactory
	// Audit keeps the audit log: the sign-ins, sign-outs and account
	// changes the panel records, which the Audit log page reads. nil: a
	// MemoryAuditStore (its newest DefaultMemoryAuditEntries, lost at a
	// restart); SQLAuditStore keeps it in the app's database, until its
	// Prune.
	Audit AuditStore
	// TwoFactorPolicy is the roles two-factor authentication is required
	// of. nil: none.
	TwoFactorPolicy TwoFactorPolicy
	// Logo is the uploaded logo. nil: Shieldon's own.
	Logo LogoStore
	// Hasher hashes the passwords; give the admin command the same one.
	// nil: auth.PasswordHasher, PBKDF2-SHA256 at auth.PasswordIterations.
	Hasher PasswordHasher
	// Nonce returns the request's Content-Security-Policy nonce, which
	// the shell puts on its scripts and styles. nil: none.
	Nonce func(r *http.Request) string
	// Firewall is what the pages after the sign-in show of the firewall:
	// its stores and how it is set up. Its zero value is an empty
	// firewall in memory.
	Firewall Firewall
	// Clock is the time. nil: clock.System.
	Clock contracts.Clock
	// Logger gets what goes wrong (a store that fails). nil:
	// slog.Default().
	Logger *slog.Logger
}

// Panel is the admin panel, an http.Handler for everything under its
// path. Build it with New.
type Panel struct {
	path     string
	locale   string
	appName  string
	issuer   string
	accounts *Accounts
	policy   TwoFactorPolicy
	logo     LogoStore
	sessions *sessions
	limiter  *limiter
	box      sealer
	visitors *httpx.VisitorFactory
	audit    AuditStore
	firewall firewall
	assets   *assets
	nonce    func(*http.Request) string
	clock    contracts.Clock
	logger   *slog.Logger
}

var _ http.Handler = (*Panel)(nil)

// New returns the panel. It returns an error wrapping ErrInvalidOptions
// for a path of "/", a short SecretKey or no Accounts, and one wrapping
// ErrAssets when the built frontend is unreadable.
func New(opts Options) (*Panel, error) {
	path := "/" + strings.Trim(phpstr.Trim(opts.Path), "/")
	if opts.Path == "" {
		path = DefaultPath
	}
	switch {
	case path == "/":
		return nil, errors.Join(ErrInvalidOptions, errors.New("the panel's path must not be empty or \"/\": it would take the site's home page and /api"))
	case len(opts.SecretKey) < MinSecretKey:
		return nil, errors.Join(ErrInvalidOptions, errors.New("the panel needs a SecretKey of at least 32 random bytes"))
	case opts.Accounts == nil:
		return nil, errors.Join(ErrInvalidOptions, errors.New("the panel needs an AccountStore (Options.Accounts)"))
	}
	built, err := loadAssets(distFS)
	if err != nil {
		return nil, err
	}
	p := &Panel{
		path:     path,
		locale:   or(phpstr.Trim(opts.Locale), DefaultLocale),
		appName:  or(phpstr.Trim(opts.AppName), "Shieldon"),
		policy:   opts.TwoFactorPolicy,
		logo:     opts.Logo,
		assets:   built,
		issuer:   "Shieldon",
		visitors: opts.Visitors,
		audit:    opts.Audit,
		box:      newSealer(derive(opts.SecretKey, "two-factor secrets")),
		nonce:    opts.Nonce,
		clock:    opts.Clock,
		logger:   opts.Logger,
	}
	if name := phpstr.Trim(opts.AppName); name != "" {
		p.issuer = "Shieldon (" + name + ")"
	}
	if p.policy == nil {
		p.policy = NewMemoryTwoFactorPolicy()
	}
	if p.logo == nil {
		p.logo = noLogo{}
	}
	if p.clock == nil {
		p.clock = clock.System{}
	}
	if p.logger == nil {
		p.logger = slog.Default()
	}
	if p.audit == nil {
		p.audit = NewMemoryAuditStore()
	}
	given, err := behindEdge(opts.Firewall, opts.Visitors)
	if err != nil {
		return nil, err
	}
	firewall, err := newFirewall(given, opts.SecretKey, p.clock)
	if err != nil {
		return nil, err
	}
	firewall.visitors = opts.Visitors
	p.firewall = firewall
	counters := opts.Counters
	if counters == nil {
		counters = storage.NewInMemoryCounterStore(p.clock)
	}
	p.limiter = &limiter{counters: counters, clock: p.clock}
	p.accounts = NewAccounts(opts.Accounts, opts.Hasher, p.clock)
	store := opts.Sessions
	if store == nil {
		store = NewMemorySessionStore(p.clock.Now)
	}
	lifetime := opts.SessionLifetime
	if lifetime <= 0 {
		lifetime = DefaultSessionLifetime
	}
	p.sessions = &sessions{
		store:    store,
		secret:   derive(opts.SecretKey, "sessions"),
		lifetime: lifetime,
		cookie:   or(opts.CookieName, DefaultCookieName),
		path:     path,
		secure:   opts.CookieSecure,
	}
	return p, nil
}

func or(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// Path returns the panel's path, such as "/shieldon".
func (p *Panel) Path() string { return p.path }

// frameAncestors is added next to any policy the app sends: a browser
// enforces every policy it receives.
const frameAncestors = "frame-ancestors 'none'"

// ServeHTTP answers every request under the panel's path; anything else
// is 404. Every answer carries X-Frame-Options DENY and a
// Content-Security-Policy that forbids framing: the panel's actions take
// clicks at fixed places, which an invisible frame could trick a
// signed-in administrator into.
func (p *Panel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Frame-Options", "DENY")
	h.Add("Content-Security-Policy", frameAncestors)

	rest, within := strings.CutPrefix(r.URL.Path, p.path)
	if !within || (rest != "" && rest[0] != '/') {
		notFound(w, r)
		return
	}
	if name, static := strings.CutPrefix(rest, staticPrefix); static {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			methodNotAllowed(w, r, []string{http.MethodGet, http.MethodHead})
			return
		}
		p.assets.serve(w, r, name)
		return
	}
	// As Laravel matches routes: trailing slashes do not count.
	op, params, methods := find(r.Method, strings.TrimRight(rest, "/"))
	switch {
	case op != nil:
		p.dispatch(w, r, op, params)
	case methods != nil:
		methodNotAllowed(w, r, methods)
	default:
		notFound(w, r)
	}
}

// failure logs err (never a secret: the stores' errors name no password
// or token) and answers 500.
func (p *Panel) failure(r *http.Request, what string, err error) reply {
	p.logger.ErrorContext(r.Context(), "shieldon panel: "+what, "error", err)
	if expectsJSON(r) {
		return jsonReply(http.StatusInternalServerError, map[string]string{"message": "Server Error"})
	}
	return func(w http.ResponseWriter) { writeHTMLError(w, http.StatusInternalServerError) }
}

// actor is who is signed in on a request.
type actor struct {
	account     Account
	permissions access.Permissions
	// mustSetUpTwoFactor: signed in with a password only, by a role the
	// policy requires a second factor of.
	mustSetUpTwoFactor bool
}

// actor returns who v is signed in as, nil for a guest. A sign-in that
// waited longer than the session's lifetime, or whose account is gone or
// has a new password, ends here.
func (p *Panel) actor(ctx context.Context, v *visit) (*actor, error) {
	s := &v.data
	if s.UserID == 0 {
		return nil, nil
	}
	now := p.clock.Now()
	var account Account
	found := false
	if now.Sub(s.SeenAt) <= p.sessions.lifetime {
		var err error
		if account, found, err = p.accounts.Find(ctx, s.UserID); err != nil {
			return nil, err
		}
	}
	if !found || !equal(Fingerprint(account), s.Fingerprint) {
		s.UserID, s.Fingerprint, s.SeenAt, s.ConfirmedAt = 0, "", time.Time{}, time.Time{}
		return nil, nil
	}
	s.SeenAt = now
	must := false
	if !account.TwoFactor.Enabled() {
		roles, err := p.policy.Roles(ctx)
		if err != nil {
			return nil, err
		}
		for _, role := range roles {
			must = must || role == account.Role
		}
	}
	return &actor{account: account, permissions: account.Granted(), mustSetUpTwoFactor: must}, nil
}

// loginPage answers GET /login (getLoginPage): the shell, open to all.
// As PHP's ShellController, a guest gets Shieldon's own logo and someone
// signed in the custom one.
func (p *Panel) loginPage(c *call) reply {
	who, err := c.actor()
	if err != nil {
		return p.failure(c.r, "the account store failed", err)
	}
	logo := defaultLogo()
	if who != nil {
		logo = p.logoState(c.ctx())
	}
	return p.shell(c.r, p.bootstrap(c.v, logo))
}

// shellPage answers GET / and GET /{page} (getShellHome, getShellPage).
func (p *Panel) shellPage(c *call) reply {
	return p.shell(c.r, p.bootstrap(c.v, p.logoState(c.ctx())))
}

func (p *Panel) bootstrap(v *visit, logo logoState) bootstrap {
	token := v.data.CSRFToken
	return bootstrap{
		BasePath:  p.path,
		APIPath:   p.path + "/api",
		CSRFToken: &token,
		Locale:    p.locale,
		AppName:   p.appName,
		Logo:      logo,
		Auth:      "shieldon",
	}
}

// logoState is the logo the frontend shows. A store that fails is logged
// and Shieldon's own logo shown, rather than failing the page (as PHP's
// PanelLogo does).
func (p *Panel) logoState(ctx context.Context) logoState {
	logo, found, err := p.logo.Logo(ctx)
	if err != nil {
		p.logger.ErrorContext(ctx, "shieldon panel: the logo store failed", "error", err)
	}
	if err != nil || !found {
		return defaultLogo()
	}
	url := p.path + "/logo?v=" + logo.Version()
	return logoState{URL: &url, Custom: true, MaxBytes: branding.MaxLogoBytes}
}

// logoPolicy keeps an SVG logo opened on its own from running anything.
const logoPolicy = "default-src 'none'; style-src 'unsafe-inline'; sandbox"

// showLogo answers GET /logo (getLogo): the uploaded logo, cached for
// good when v names its version, 404 when there is none.
func (p *Panel) showLogo(c *call) reply {
	r := c.r
	logo, found, err := p.logo.Logo(r.Context())
	if err != nil {
		return p.failure(r, "the logo store failed", err)
	}
	if !found {
		return func(w http.ResponseWriter) { notFound(w, r) }
	}
	return func(w http.ResponseWriter) { writeLogo(w, r, logo) }
}

func writeLogo(w http.ResponseWriter, r *http.Request, logo branding.Logo) {
	h := w.Header()
	h.Set("Content-Type", logo.MIMEType())
	h.Set("Content-Disposition", `inline; filename="logo.`+string(logo.Format())+`"`)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Add("Content-Security-Policy", logoPolicy)
	if r.URL.Query().Get("v") == logo.Version() {
		h.Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "private, no-cache")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(logo.Bytes())
}
