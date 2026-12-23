package filters

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

var cookieToken = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// CookieConfig sets a CookieFilter.
type CookieConfig struct {
	// Name and Value are the cookie the script sets: plain tokens of
	// letters, digits, "_" and "-", 64 at most.
	Name  string
	Value string
	// Limit is how many requests without the cookie pass within Window
	// seconds.
	Limit      int
	Window     int
	IPv6Prefix int
}

// DefaultCookieConfig returns PHP's defaults: ssjd=1, 5 requests an hour,
// IPv6 clients by /64.
func DefaultCookieConfig() CookieConfig {
	return CookieConfig{Name: "ssjd", Value: "1", Limit: 5, Window: 3600, IPv6Prefix: ipnet.DefaultIPv6Prefix}
}

// CookieFilter challenges clients that do not run JavaScript.
//
//  1. Every HTML page prints Script. A browser runs it and stores the
//     cookie Name=Value for 30 days. The server never sets this cookie
//     itself.
//  2. Every later request from that browser to the same host carries the
//     cookie and passes this filter.
//  3. A request without it is counted per client. Up to Limit of them
//     within Window seconds pass: a first visit has no cookie yet. The next
//     one is challenged.
//
// So a client that never loads a page with the script (curl, a mobile app,
// a webhook) is challenged after Limit requests. Keep such routes out of
// the middleware, or leave this filter off.
type CookieFilter struct {
	name       string
	value      string
	limit      int
	window     *Window
	ipv6Prefix int
}

var (
	_ inspection.DescribedStage = (*CookieFilter)(nil)
	_ inspection.Resettable     = (*CookieFilter)(nil)
)

// NewCookieFilter returns the filter. It returns an error wrapping
// ErrInvalidArgument when the name or value is not a plain token or a
// number is out of range.
func NewCookieFilter(counters contracts.CounterStore, clock contracts.Clock, cfg CookieConfig) (*CookieFilter, error) {
	if err := ipnet.ValidateIPv6Prefix(cfg.IPv6Prefix); err != nil {
		return nil, invalidFrom(err)
	}
	if !cookieToken.MatchString(cfg.Name) || !cookieToken.MatchString(cfg.Value) {
		return nil, invalid(`The cookie name and value may only contain letters, digits, "_" and "-" (at most 64).`)
	}
	if cfg.Limit < 1 {
		return nil, invalid("The cookie limit must be at least 1, %d given.", cfg.Limit)
	}
	window, err := NewWindow(counters, clock, cfg.Window)
	if err != nil {
		return nil, err
	}
	return &CookieFilter{name: cfg.Name, value: cfg.Value, limit: cfg.Limit, window: window, ipv6Prefix: cfg.IPv6Prefix}, nil
}

// Describe says what the filter is.
func (*CookieFilter) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID:          "cookie",
		Name:        "JavaScript cookie",
		Description: "Challenges clients that keep requesting pages without the cookie a script sets in the browser: clients that run no JavaScript. Needs the script of CookieFilter.Script printed in every page it protects, or every visitor is challenged after a few requests; keep routes for scripts and apps out of the middleware. One counter write per request without the cookie.",
		Kind:        enums.StageKindFilter,
		Verdicts:    []enums.Action{enums.ActionChallenge},
		Cost:        enums.StageCostCounters,
		Settings:    []string{"filters.cookie."},
	}
}

// Inspect passes a visitor with the cookie and counts one without.
func (f *CookieFilter) Inspect(ctx context.Context, visitor *inspection.Visitor) (*inspection.Verdict, error) {
	if value, ok := visitor.Cookie(f.name); ok && value == f.value {
		return nil, nil
	}
	hits, retryAfter, err := f.window.Hit(ctx, "cookie", ipnet.ClientKey(visitor.IP(), f.ipv6Prefix))
	if err != nil || hits <= f.limit {
		return nil, err
	}
	return inspection.Challenge(enums.ReasonMissingJSCookie, "", map[string]any{
		inspection.ContextLimit:      f.limit,
		inspection.ContextPeriod:     f.window.Seconds(),
		inspection.ContextRetryAfter: retryAfter,
	}), nil
}

// Reset starts the count of the client over.
func (f *CookieFilter) Reset(ctx context.Context, visitor *inspection.Visitor) error {
	return f.window.Forget(ctx, "cookie", ipnet.ClientKey(visitor.IP(), f.ipv6Prefix))
}

// Script returns the <script> element that sets the cookie for 30 days.
// Print it on every page the filter protects, before the page's own
// scripts. nonce is a Content-Security-Policy nonce, or "". A front-end not
// rendered by Go sets the same cookie itself:
// document.cookie = "<name>=<value>; path=/; max-age=2592000; SameSite=Lax".
func (f *CookieFilter) Script(nonce string) string {
	attribute := ""
	if nonce != "" {
		attribute = ` nonce="` + escapeAttribute(nonce) + `"`
	}
	// The name and value are validated tokens, safe inside a JS string.
	return fmt.Sprintf(`<script%s>document.cookie="%s=%s; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>`, attribute, f.name, f.value)
}

// attributeEscaper is PHP's htmlspecialchars() with ENT_QUOTES.
var attributeEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#039;")

// escapeAttribute escapes s as PHP's htmlspecialchars() with ENT_QUOTES |
// ENT_SUBSTITUTE does: invalid UTF-8 becomes U+FFFD.
func escapeAttribute(s string) string {
	return attributeEscaper.Replace(strings.ToValidUTF8(s, "\uFFFD"))
}
