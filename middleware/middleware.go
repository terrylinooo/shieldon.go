// Package middleware runs the firewall in front of any net/http handler:
// New returns a func(http.Handler) http.Handler, so it plugs into
// net/http's own mux and, through their standard adapters, into Gin
// (a few lines, see docs/guide/frameworks.md), Echo (echo.WrapMiddleware), Chi
// (r.Use) and the rest. It depends on none of them.
//
// For every request it builds the visitor (httpx.VisitorFactory),
// inspects it (shieldon.Firewall) and acts on the verdict, as the plain
// PHP front controller of Shieldon's docs does:
//
//   - allowed: the wrapped handler serves the request;
//   - challenge: a page with the CAPTCHA's form (403); a posted answer
//     goes to Options.Challenges (actions.ResolveChallenge), and once solved the visitor is
//     sent back to the same URL (303) with the ban lifted and the counts
//     started over;
//   - deny: the block page (403);
//   - queue: the block page with 503.
//
// A block or queue page carries Retry-After when the verdict's visible
// context has inspection.ContextRetryAfter (any integer type): a timed
// ban gives it. The built-in online limit queues with the position only,
// so its 503 has no Retry-After; a queueing stage of your own can add it.
//
// Ban alerts deferred with alerts.DeferredAlerts are sent once the wrapped
// handler has returned, after the response is flushed to the client, so
// the visitor whose request caused the ban does not wait for the channels
// (PHP calls fastcgi_finish_request() first). The middleware starts no
// goroutines.
package middleware

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/alerts"
	"github.com/terrylinooo/shieldon.go/captcha"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/inspection"
)

// ChallengeField is the hidden form field that marks a posted answer to
// the challenge (PHP's front controller: "shieldon_challenge").
const ChallengeField = "shieldon_challenge"

// DefaultMaxFormBytes is the largest challenge form body read, by default.
const DefaultMaxFormBytes = 64 << 10

// ErrInvalidOptions is wrapped by the errors New returns.
var ErrInvalidOptions = errors.New("middleware: invalid options")

// ChallengeResolver checks a posted answer to the challenge and, once it
// is right, lifts the visitor's ban (PHP ResolveChallenge).
// *actions.ResolveChallenge is one; wrap it to add metrics, or to mark
// the visitor's session as solved.
type ChallengeResolver interface {
	Resolve(ctx context.Context, visitor *inspection.Visitor, c captcha.Captcha, answer url.Values) (enums.ChallengeOutcome, error)
}

// Options configure the middleware. Only the firewall passed to New is
// required.
type Options struct {
	// Visitors builds the visitor from the request: list your load
	// balancers or CDN there (httpx.NewVisitorFactory, httpx.ForEdge), or
	// the client is r.RemoteAddr. nil: no trusted proxy.
	Visitors *httpx.VisitorFactory
	// SessionID returns the request's session id, for the session filters
	// ("" when there is none). nil: no session.
	SessionID func(r *http.Request) string
	// Captcha is the CAPTCHA a challenged visitor solves. nil: a
	// challenged visitor gets the block page.
	Captcha captcha.Captcha
	// Challenges resolves the answers. Required with Captcha: usually
	// actions.NewResolveChallenge with the firewall's rule store and
	// pipeline.
	Challenges ChallengeResolver
	// FormOptions returns the CAPTCHA's options for a request: the
	// visitor's language, the page's CSP nonce, translated texts. nil:
	// English, no nonce. Retry is set by the middleware.
	FormOptions func(r *http.Request) captcha.FormOptions
	// Render writes the block and challenge pages. nil: DefaultRender.
	Render RenderFunc
	// Alerts, when set, holds the ban alerts of each request (its
	// Listeners must be on the firewall's dispatcher) and sends them once
	// the wrapped handler has returned. When there is one to send, the
	// response is flushed first, so the client has it before the channels
	// are called (a ResponseWriter that cannot flush leaves the client
	// waiting).
	Alerts *alerts.DeferredAlerts
	// Skip, when it returns true, lets a request through uninspected (a
	// health check, your own admin pages).
	Skip func(r *http.Request) bool
	// FailOpen lets a request through when it cannot be inspected (a store
	// that is down). By default such a request gets 503, as PHP lets the
	// error stop the request. The error is logged either way. It does not
	// cover a challenge: a CAPTCHA form that cannot be drawn, or a rule
	// store that fails while an answer is checked, always gets 503, so a
	// challenged visitor is never let through by a failure.
	FailOpen bool
	// MaxFormBytes caps the body read from a posted answer.
	// 0: DefaultMaxFormBytes.
	MaxFormBytes int64
	// Logger gets what goes wrong (a store, a CAPTCHA, a page). nil:
	// slog.Default().
	Logger *slog.Logger
}

type middleware struct {
	firewall *shieldon.Firewall
	opts     Options
	next     http.Handler
}

// New returns the middleware. It returns an error wrapping
// ErrInvalidOptions when firewall is nil, or Captcha is set without
// Challenges.
func New(firewall *shieldon.Firewall, opts Options) (func(http.Handler) http.Handler, error) {
	if firewall == nil {
		return nil, errors.Join(ErrInvalidOptions, errors.New("the middleware needs a firewall"))
	}
	if opts.Captcha != nil && opts.Challenges == nil {
		return nil, errors.Join(ErrInvalidOptions, errors.New("a CAPTCHA needs Challenges (actions.ResolveChallenge) to check the answers"))
	}
	if opts.Visitors == nil {
		// No trusted proxy: nothing to parse, so it cannot fail.
		opts.Visitors, _ = httpx.NewVisitorFactory(nil)
	}
	if opts.Render == nil {
		opts.Render = DefaultRender
	}
	if opts.MaxFormBytes <= 0 {
		opts.MaxFormBytes = DefaultMaxFormBytes
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return &middleware{firewall: firewall, opts: opts, next: next}
	}, nil
}

func (m *middleware) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if m.opts.Skip != nil && m.opts.Skip(r) {
		m.next.ServeHTTP(w, r)
		return
	}
	ctx := r.Context()
	if m.opts.Alerts != nil {
		ctx = m.opts.Alerts.Begin(ctx)
		r = r.WithContext(ctx)
		defer m.sendAlerts(ctx, w)
	}

	sessionID := ""
	if m.opts.SessionID != nil {
		sessionID = m.opts.SessionID(r)
	}
	visitor, err := m.opts.Visitors.FromRequest(r, sessionID)
	var verdict *inspection.Verdict
	if err == nil {
		verdict, err = m.firewall.Inspect(ctx, visitor)
	}
	if err != nil {
		m.opts.Logger.ErrorContext(ctx, "Shieldon could not inspect the request", "error", err.Error())
		if m.opts.FailOpen {
			m.next.ServeHTTP(w, r)
			return
		}
		unavailable(w)
		return
	}

	switch {
	case verdict.IsAllowed(): // an undecided verdict is an allow too
		m.next.ServeHTTP(w, r)
	case verdict.Action() == enums.ActionChallenge && m.opts.Captcha != nil:
		m.challenge(ctx, w, r, visitor, verdict)
	default:
		m.block(ctx, w, r, visitor, verdict)
	}
}

// challenge checks a posted answer, or shows the form.
func (m *middleware) challenge(ctx context.Context, w http.ResponseWriter, r *http.Request, visitor *inspection.Visitor, verdict *inspection.Verdict) {
	retry := false
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, m.opts.MaxFormBytes)
		// A body that cannot be parsed (too large, malformed) leaves the
		// fields it could read, and the answer then fails.
		_ = r.ParseForm()
		if _, retry = r.PostForm[ChallengeField]; retry {
			outcome, err := m.opts.Challenges.Resolve(ctx, visitor, m.opts.Captcha, r.PostForm)
			if err != nil {
				m.opts.Logger.ErrorContext(ctx, "Shieldon could not resolve the challenge", "error", err.Error())
				unavailable(w)
				return
			}
			// Failed or denied (banned for good meanwhile): the form again,
			// as PHP's front controller does; a permanent ban is refused
			// from the next request on.
			if outcome == enums.ChallengeOutcomePassed {
				http.Redirect(w, r, backTo(r), http.StatusSeeOther)
				return
			}
		}
	}
	options := captcha.FormOptions{}
	if m.opts.FormOptions != nil {
		options = m.opts.FormOptions(r)
	}
	options.Retry = retry
	form, err := m.opts.Captcha.Form(ctx, visitor, options)
	if err != nil {
		m.opts.Logger.ErrorContext(ctx, "Shieldon could not render the challenge", "error", err.Error())
		unavailable(w)
		return
	}
	page := Page{
		Challenge: true,
		Status:    http.StatusForbidden,
		Verdict:   verdict,
		Visitor:   visitor,
		Form:      form,
		Retry:     retry,
		Lang:      options.Language(),
		Nonce:     options.Nonce,
	}
	if styled, ok := m.opts.Captcha.(captcha.HasStyles); ok {
		page.Styles = styled.Styles()
	}
	m.write(ctx, w, page)
}

// block shows the block page.
func (m *middleware) block(ctx context.Context, w http.ResponseWriter, r *http.Request, visitor *inspection.Visitor, verdict *inspection.Verdict) {
	page := Page{Status: http.StatusForbidden, Verdict: verdict, Visitor: visitor, Lang: "en"}
	if m.opts.FormOptions != nil {
		options := m.opts.FormOptions(r)
		page.Lang, page.Nonce = options.Language(), options.Nonce
	}
	if verdict.Action() == enums.ActionQueue {
		page.Status = http.StatusServiceUnavailable
	}
	if seconds, ok := retryAfter(verdict.VisibleContext()[inspection.ContextRetryAfter]); ok {
		page.RetryAfter = seconds
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
	}
	m.write(ctx, w, page)
}

// retryAfter reads a Retry-After in seconds from a verdict's context. A
// stage may store it as any integer type (int, int64, uint, a named
// integer type); a negative value is dropped, and one past MaxInt32 (68
// years) is capped there, so it fits an int on every platform.
func retryAfter(value any) (int, bool) {
	v := reflect.ValueOf(value)
	var seconds int64
	switch {
	case v.CanInt():
		seconds = v.Int()
	case v.CanUint():
		seconds = int64(min(v.Uint(), math.MaxInt32))
	default:
		return 0, false
	}
	if seconds < 0 {
		return 0, false
	}
	return int(min(seconds, math.MaxInt32)), true
}

// sendAlerts sends the request's deferred ban alerts. When there are some,
// the response goes to the client first: net/http would otherwise hold a
// small page in its buffer until ServeHTTP returns, after the channels.
func (m *middleware) sendAlerts(ctx context.Context, w http.ResponseWriter) {
	if m.opts.Alerts.Pending(ctx) > 0 {
		// http.ErrNotSupported: the client waits, the alerts still go.
		_ = http.NewResponseController(w).Flush()
	}
	m.opts.Alerts.Send(ctx)
}

// write renders the page, then sends it; a page that fails to render is
// logged and replaced by a plain one.
func (m *middleware) write(ctx context.Context, w http.ResponseWriter, page Page) {
	var body bytes.Buffer
	if err := m.opts.Render(&body, page); err != nil {
		m.opts.Logger.ErrorContext(ctx, "Shieldon could not render its page", "error", err.Error())
		body.Reset()
		body.WriteString(http.StatusText(page.Status))
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	} else {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(page.Status)
	_, _ = w.Write(body.Bytes())
}

// backTo is the page the visitor asked for, on this site: a target that a
// browser would read as another host ("//evil.example/") sends the visitor
// to the site's root instead. RequestURI escapes a backslash ("%5C"), so
// "/\evil.example/" stays a path.
func backTo(r *http.Request) string {
	target := r.URL.RequestURI()
	if !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") {
		return "/"
	}
	return target
}

func unavailable(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
}
