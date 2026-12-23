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
	"regexp"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/access"
	"github.com/terrylinooo/shieldon.go/branding"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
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
	// ids, as the session store sees them (and, with sign-in, the sealing
	// of the TOTP secrets). At least MinSecretKey random bytes; keep it
	// as you keep a password, and the same across restarts and servers.
	SecretKey []byte
	// SessionLifetime is how long a session lasts without a request
	// (the contract's session_minutes). 0: DefaultSessionLifetime.
	SessionLifetime time.Duration
	// CookieName is the session cookie's. "": DefaultCookieName.
	CookieName string
	// CookieSecure sends the session cookie over HTTPS only: set it
	// whenever the panel is served over HTTPS (it should be).
	CookieSecure bool
	// AppName is your site's name, the alt text of a custom logo.
	// "": "Shieldon".
	AppName string
	// Locale is the panel's language until the frontend sets its own:
	// en, zh_TW, ja... "": DefaultLocale.
	Locale string
	// Accounts keeps the panel's accounts: a FileAccountStore shared
	// with the admin command, or a store of your own.
	Accounts AccountStore
	// Sessions keeps the sessions. nil: a MemorySessionStore (a restart
	// signs everyone out).
	Sessions SessionStore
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
	accounts *Accounts
	policy   TwoFactorPolicy
	logo     LogoStore
	sessions *sessions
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
		path:    path,
		locale:  or(phpstr.Trim(opts.Locale), DefaultLocale),
		appName: or(phpstr.Trim(opts.AppName), "Shieldon"),
		policy:  opts.TwoFactorPolicy,
		logo:    opts.Logo,
		assets:  built,
		nonce:   opts.Nonce,
		clock:   opts.Clock,
		logger:  opts.Logger,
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
		secret:   append([]byte(nil), opts.SecretKey...),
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

// pagePattern is getShellPage's: the pages of the frontend but the
// dashboard.
var pagePattern = regexp.MustCompile(`^(rules|logs|components|components/about|edge|edge/[a-z]+|edge/blocklist/[a-z]+|edge/ranges/[a-z]+|settings|system|users|api-keys|api-docs|api-docs/mcp|approvals|audit|account)$`)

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
		if p.allow(w, r) {
			p.assets.serve(w, r, name)
		}
		return
	}
	// As Laravel matches routes: trailing slashes do not count.
	route := strings.TrimRight(rest, "/")
	switch {
	case route == "/api" || strings.HasPrefix(route, "/api/"):
		// The JSON API comes with sign-in (contracts/panel, stage P1b).
		notFound(w, r)
	case route == "/login":
		if p.allow(w, r) {
			p.withSession(w, r, p.loginPage)
		}
	case route == "/logo":
		if p.allow(w, r) {
			p.withSession(w, r, p.signedIn(p.showLogo))
		}
	case route == "" || pagePattern.MatchString(route[1:]):
		if p.allow(w, r) {
			p.withSession(w, r, p.signedIn(p.shellPage))
		}
	default:
		notFound(w, r)
	}
}

// allow answers 405 to a method other than GET and HEAD.
func (p *Panel) allow(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	w.Header().Set("Allow", "GET, HEAD")
	if expectsJSON(r) {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "The " + r.Method + " method is not supported for this route. Supported methods: GET, HEAD."})
		return false
	}
	writeHTMLError(w, http.StatusMethodNotAllowed)
	return false
}

// handler is a route that reads the request's session; it saves it
// (p.commit) before it writes its answer.
type handler func(w http.ResponseWriter, r *http.Request, v *visit)

func (p *Panel) withSession(w http.ResponseWriter, r *http.Request, next handler) {
	v, err := p.sessions.start(r)
	if err != nil {
		p.fail(w, r, "the session store failed", err)
		return
	}
	next(w, r, v)
}

// commit saves the session and sends its cookie; false, with a 500
// answered, when the store fails.
func (p *Panel) commit(w http.ResponseWriter, r *http.Request, v *visit) bool {
	if err := p.sessions.save(w, r, v); err != nil {
		p.fail(w, r, "the session store failed", err)
		return false
	}
	return true
}

// fail logs err (never a secret: the stores' errors name no password or
// token) and answers 500.
func (p *Panel) fail(w http.ResponseWriter, r *http.Request, what string, err error) {
	p.logger.ErrorContext(r.Context(), "shieldon panel: "+what, "error", err)
	if expectsJSON(r) {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"message": "Server Error"})
		return
	}
	writeHTMLError(w, http.StatusInternalServerError)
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

// signedIn lets only someone signed in through (PHP AuthorizePanel): a
// guest gets 401 JSON when it asks for JSON and the login page otherwise.
// An account that must set up two-factor authentication first gets the
// pages (the frontend shows the setup), and 403 from what answers JSON.
func (p *Panel) signedIn(next func(http.ResponseWriter, *http.Request, *visit, *actor)) handler {
	return func(w http.ResponseWriter, r *http.Request, v *visit) {
		who, err := p.actor(r.Context(), v)
		if err != nil {
			p.fail(w, r, "the account store failed", err)
			return
		}
		if !p.commit(w, r, v) {
			return
		}
		switch {
		case who == nil && expectsJSON(r):
			writeJSON(w, http.StatusUnauthorized, map[string]string{"message": "Unauthenticated.", "reason": "unauthenticated"})
		case who == nil:
			http.Redirect(w, r, p.path+"/login", http.StatusFound)
		case who.mustSetUpTwoFactor && expectsJSON(r):
			writeJSON(w, http.StatusForbidden, map[string]string{"message": "Set up two-factor authentication first.", "reason": "two_factor_setup"})
		default:
			next(w, r, v, who)
		}
	}
}

// loginPage answers GET /login (getLoginPage): the shell, open to all.
// As PHP's ShellController, a guest gets Shieldon's own logo and someone
// signed in the custom one.
func (p *Panel) loginPage(w http.ResponseWriter, r *http.Request, v *visit) {
	who, err := p.actor(r.Context(), v)
	if err != nil {
		p.fail(w, r, "the account store failed", err)
		return
	}
	if !p.commit(w, r, v) {
		return
	}
	logo := defaultLogo()
	if who != nil {
		logo = p.logoState(r.Context())
	}
	p.writeShell(w, r, p.bootstrap(v, logo))
}

// shellPage answers GET / and GET /{page} (getShellHome, getShellPage).
func (p *Panel) shellPage(w http.ResponseWriter, r *http.Request, v *visit, _ *actor) {
	p.writeShell(w, r, p.bootstrap(v, p.logoState(r.Context())))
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
func (p *Panel) showLogo(w http.ResponseWriter, r *http.Request, _ *visit, _ *actor) {
	logo, found, err := p.logo.Logo(r.Context())
	if err != nil {
		p.fail(w, r, "the logo store failed", err)
		return
	}
	if !found {
		notFound(w, r)
		return
	}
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
