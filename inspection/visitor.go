package inspection

import (
	"sort"
	"strings"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/internal/requestpath"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// VisitorParams describes a request for NewVisitor. Empty strings stand for
// PHP's null (SessionID, Host, Scheme) and defaults (Method "GET", Path "/").
type VisitorParams struct {
	// IP is the client address, in any spelling.
	IP string
	// UserAgent is the User-Agent header.
	UserAgent string
	// Headers are header values by name, in any letter case.
	Headers map[string]string
	// SessionID is the session id, or "" when there is none.
	SessionID string
	// Method is the request method; "" is GET.
	Method string
	// Path is the path as requested, still percent-encoded, without the
	// query string; "" is "/".
	Path string
	// Host is the host the app takes the request for (a trusted proxy's
	// forwarded host, say), without the port; "" when the adapter does not
	// say.
	Host string
	// Scheme is "http" or "https", as the app sees it; "" when the adapter
	// does not say.
	Scheme string
}

// Visitor is an immutable snapshot of the request the firewall inspects.
//
// Platform adapters build it (httpx.VisitorFactory from a net/http request,
// the middleware); the core never reads anything global.
type Visitor struct {
	ip             string
	userAgent      string
	headers        map[string]string
	sessionID      string
	method         string
	path           string
	routerPath     string
	normalizedPath string
	host           string
	scheme         string
}

type invalidIPError struct{ ip string }

func (e *invalidIPError) Error() string { return `"` + e.ip + `" is not a valid IP address.` }
func (e *invalidIPError) Unwrap() error { return ErrInvalidArgument }

// NewVisitor builds a Visitor. It returns an error wrapping
// ErrInvalidArgument when the IP is not a valid address.
//
// Header names are lower-cased (ASCII only, as PHP does). When two names
// differ only in letter case, the one that sorts last wins.
func NewVisitor(p VisitorParams) (*Visitor, error) {
	ip, ok := ipnet.Canonical(p.IP)
	if !ok {
		return nil, &invalidIPError{ip: p.IP}
	}
	names := make([]string, 0, len(p.Headers))
	for name := range p.Headers {
		names = append(names, name)
	}
	sort.Strings(names)
	headers := make(map[string]string, len(p.Headers))
	for _, name := range names {
		headers[phpstr.Lower(name)] = p.Headers[name]
	}
	method := p.Method
	if method == "" {
		method = "GET"
	}
	path := p.Path
	if path == "" {
		path = "/"
	}
	return &Visitor{
		ip:             ip,
		userAgent:      p.UserAgent,
		headers:        headers,
		sessionID:      p.SessionID,
		method:         method,
		path:           path,
		routerPath:     requestpath.Routed(path),
		normalizedPath: requestpath.Normalize(path),
		host:           p.Host,
		scheme:         p.Scheme,
	}, nil
}

// IP returns the client IP in canonical form (ipnet.Canonical): IPv6 lower
// case and compressed, IPv4-mapped IPv6 as plain IPv4. Every spelling of
// one address therefore counts, matches and logs as the same visitor.
func (v *Visitor) IP() string { return v.ip }

// UserAgent returns the User-Agent the visitor sent.
func (v *Visitor) UserAgent() string { return v.userAgent }

// Headers returns a copy of the headers, keyed by lower-cased name.
func (v *Visitor) Headers() map[string]string {
	headers := make(map[string]string, len(v.headers))
	for name, value := range v.headers {
		headers[name] = value
	}
	return headers
}

// SessionID returns the session id, or "" when there is none.
func (v *Visitor) SessionID() string { return v.sessionID }

// Method returns the request method.
func (v *Visitor) Method() string { return v.method }

// Path returns the path as requested, still percent-encoded.
func (v *Visitor) Path() string { return v.path }

// RouterPath returns the path as Laravel's router matches it
// (httpx.RoutedPath): its trailing "/" trimmed, then decoded once; a
// leading "//", "." and ".." segments and encoded "/" left as they are.
func (v *Visitor) RouterPath() string { return v.routerPath }

// NormalizedPath returns the path resolved (httpx.NormalizePath): decoded
// once, without "//", "." and ".." segments or a trailing "/", so
// "/x/../admin" is "/admin".
func (v *Visitor) NormalizedPath() string { return v.normalizedPath }

// Host returns the host the app takes the request for, or "".
func (v *Visitor) Host() string { return v.host }

// Scheme returns "http" or "https", or "" when the adapter did not say.
func (v *Visitor) Scheme() string { return v.scheme }

// Header returns the value of a header, any letter case, and whether it
// was sent.
func (v *Visitor) Header(name string) (string, bool) {
	value, ok := v.headers[phpstr.Lower(name)]
	return value, ok
}

// Cookie reads a cookie from the raw Cookie header.
//
// The raw header is used on purpose: framework cookie handling must not
// hide cookies set by scripts. The first occurrence wins; values are
// returned as sent, not decoded.
func (v *Visitor) Cookie(name string) (string, bool) {
	header, ok := v.Header("cookie")
	if !ok || name == "" {
		return "", false
	}
	for _, pair := range strings.Split(header, ";") {
		key, value, found := strings.Cut(pair, "=")
		if found && phpstr.Trim(key) == name {
			return phpstr.Trim(value), true
		}
	}
	return "", false
}
