package httpx

import (
	"net"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// MaxTrailingHops is the most entries WithTrailingHops may skip.
const MaxTrailingHops = 10

var (
	headerName    = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
	bracketed     = regexp.MustCompile(`^\[([^\]]+)\](?::\d+)?$`)
	ipv4WithPort  = regexp.MustCompile(`^([0-9.]+):\d+$`)
	defaultHeader = "X-Forwarded-For"
)

// Request is the plain description of an HTTP request a Visitor is built
// from: what the middleware (stage 8), or any other adapter, knows of the
// request in flight.
type Request struct {
	// Method is the request method; "" is GET.
	Method string
	// Target is the request target as sent ("/login?next=%2F#top"), or
	// its absolute form ("http://example.com/a/b?c"); http.Request's
	// RequestURI. Only its path is kept, still percent-encoded.
	Target string
	// RemoteAddr is the address the request came from: "203.0.113.10", or
	// with a port as http.Request.RemoteAddr holds it ("203.0.113.10:51234",
	// "[2001:db8::1]:51234").
	RemoteAddr string
	// Header holds the request headers. Names are matched without regard to
	// letter case, and the values of one name are joined with ", ". The
	// cookies travel in the Cookie header, as sent.
	Header http.Header
	// SessionID is the session id, or "" when there is none.
	SessionID string
}

// VisitorFactory builds a Visitor from a request.
//
// The client IP is the remote address unless that address is one of the
// trusted proxies. Only then is the forwarding header read, from right to
// left: trusted proxies are skipped and the first address that is not one
// is the client. A malformed entry stops the walk at the last trusted hop,
// so a forged header can never inject an address. If every hop is trusted,
// the left-most one is the client.
//
// Supported headers: X-Forwarded-For (the default), RFC 7239 Forwarded, and
// any single-address header such as CF-Connecting-IP or X-Real-IP.
//
// ForEdge sets it up for a site behind Cloudflare, CloudFront, Google's
// load balancer or Azure Front Door, with their published ranges.
type VisitorFactory struct {
	trusted      ipnet.IPSet
	appending    ipnet.IPSet
	header       string // lower case
	trailingHops int
}

type factoryOptions struct {
	header       string
	trailingHops int
	appending    []string
}

// VisitorFactoryOption changes a VisitorFactory setting from its default.
type VisitorFactoryOption func(*factoryOptions)

// WithForwardedHeader sets the header the client's address is read from
// (default X-Forwarded-For).
func WithForwardedHeader(name string) VisitorFactoryOption {
	return func(o *factoryOptions) { o.header = name }
}

// WithTrailingHops sets the entries the proxies in appendingProxies append
// to the header after the address they received the request from (Google's
// load balancer appends its own address after the client's): skipped when
// the walk passes such a proxy. appendingProxies are among the trusted
// ones; all of them when none are given.
func WithTrailingHops(hops int, appendingProxies ...string) VisitorFactoryOption {
	return func(o *factoryOptions) {
		o.trailingHops = hops
		o.appending = appendingProxies
	}
}

// NewVisitorFactory returns a factory trusting trustedProxies (addresses
// and CIDR ranges). It returns an error wrapping ErrInvalidArgument when a
// proxy entry, the header name or the trailing hops are invalid; a bad
// proxy entry also wraps ipnet.ErrInvalidRange.
func NewVisitorFactory(trustedProxies []string, opts ...VisitorFactoryOption) (*VisitorFactory, error) {
	o := factoryOptions{header: defaultHeader}
	for _, opt := range opts {
		opt(&o)
	}
	if !headerName.MatchString(o.header) {
		return nil, invalid(`"%s" is not a valid header name.`, o.header)
	}
	if o.trailingHops < 0 || o.trailingHops > MaxTrailingHops {
		return nil, invalid("The trailing hops must be between 0 and %d, %d given.", MaxTrailingHops, o.trailingHops)
	}
	trusted, err := ipnet.NewIPSet(trustedProxies)
	if err != nil {
		return nil, invalidFrom(err)
	}
	appending, err := ipnet.NewIPSet(o.appending)
	if err != nil {
		return nil, invalidFrom(err)
	}
	if appending.IsEmpty() {
		appending = trusted
	}
	return &VisitorFactory{trusted: trusted, appending: appending, header: phpstr.Lower(o.header), trailingHops: o.trailingHops}, nil
}

// ForEdge returns a factory for a site behind edge: its ranges (ranges, or
// LoadEdgeRanges(edge, "") when nil) and proxies (your own load balancer,
// say) are trusted, and the client's address is read from the edge's
// header.
func ForEdge(edge enums.TrustedEdge, ranges *ProxyRanges, proxies []string) (*VisitorFactory, error) {
	if ranges == nil {
		loaded := LoadEdgeRanges(edge, "")
		ranges = &loaded
	}
	trusted := append(slices.Clone(ranges.Ranges), proxies...)
	return NewVisitorFactory(trusted, WithForwardedHeader(edge.Header()), WithTrailingHops(edge.TrailingHops(), ranges.Ranges...))
}

// ClientIPFrom returns the client's address for a request that came from
// remoteAddr with headers (lower-case names), as the Visitor would hold it
// before canonicalization.
func (f *VisitorFactory) ClientIPFrom(remoteAddr string, headers map[string]string) string {
	forwarded, ok := headers[f.header]
	return f.clientIP(phpstr.Trim(remoteAddr), forwarded, ok)
}

// Build returns the Visitor for r. It returns an error wrapping
// inspection.ErrInvalidArgument when the remote address is missing or not
// an IP address.
func (f *VisitorFactory) Build(r Request) (*inspection.Visitor, error) {
	headers := map[string]string{}
	names := make([]string, 0, len(r.Header))
	for name := range r.Header {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		key := phpstr.Lower(name)
		values := r.Header[name]
		if previous, ok := headers[key]; ok {
			values = append([]string{previous}, values...)
		}
		headers[key] = strings.Join(values, ", ")
	}
	method := r.Method
	if method == "" {
		method = "GET"
	}
	path := requestPath(r.Target)
	if path == "" {
		path = "/"
	} else if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return inspection.NewVisitor(inspection.VisitorParams{
		IP:        f.ClientIPFrom(remoteHost(r.RemoteAddr), headers),
		UserAgent: headers["user-agent"],
		Headers:   headers,
		SessionID: r.SessionID,
		Method:    phpstr.Upper(method),
		Path:      path,
	})
}

// FromRequest returns the Visitor for a net/http server request (PHP
// fromServerRequest, for PSR-7). The Host header, which net/http moves
// into r.Host, is put back among the headers.
func (f *VisitorFactory) FromRequest(r *http.Request, sessionID string) (*inspection.Visitor, error) {
	target := r.RequestURI
	if target == "" && r.URL != nil {
		target = r.URL.EscapedPath()
	}
	header := r.Header.Clone()
	if header == nil {
		header = http.Header{}
	}
	if r.Host != "" && header.Get("Host") == "" {
		header.Set("Host", r.Host)
	}
	return f.Build(Request{Method: r.Method, Target: target, RemoteAddr: r.RemoteAddr, Header: header, SessionID: sessionID})
}

func (f *VisitorFactory) clientIP(remoteAddr, forwarded string, present bool) string {
	if !present || !f.trusted.Contains(remoteAddr) {
		return remoteAddr
	}
	client := remoteAddr
	hops := f.hops(forwarded)
	slices.Reverse(hops)
	i := 0
	for {
		// The proxy that sent the request on appended entries of its own
		// after the address it received it from.
		if f.trailingHops > 0 && f.appending.Contains(client) {
			i += f.trailingHops
		}
		if i >= len(hops) || hops[i] == "" {
			return client
		}
		hop := hops[i]
		i++
		client = hop
		if !f.trusted.Contains(hop) {
			return hop
		}
	}
}

// hops returns the addresses in a forwarding header, left to right; ""
// marks an entry that is not a valid address.
func (f *VisitorFactory) hops(value string) []string {
	elements := strings.Split(value, ",")
	hops := make([]string, len(elements))
	for i, element := range elements {
		element = phpstr.Trim(element)
		if f.header == "forwarded" {
			var ok bool
			if element, ok = forwardedFor(element); !ok {
				continue
			}
		}
		hops[i] = address(element)
	}
	return hops
}

// forwardedFor returns the "for" parameter of one RFC 7239 element,
// unquoted.
func forwardedFor(element string) (string, bool) {
	for _, pair := range strings.Split(element, ";") {
		name, value, ok := strings.Cut(pair, "=")
		if ok && phpstr.Lower(phpstr.Trim(name)) == "for" {
			return strings.Trim(phpstr.Trim(value), `"`), true
		}
	}
	return "", false
}

// address returns a bare IP address from "192.0.2.1", "192.0.2.1:8080",
// "2001:db8::1" or "[2001:db8::1]:8080", or "".
func address(value string) string {
	if m := bracketed.FindStringSubmatch(value); m != nil {
		value = m[1]
	} else if m := ipv4WithPort.FindStringSubmatch(value); m != nil {
		value = m[1]
	}
	if _, ok := ipnet.Canonical(value); !ok {
		return ""
	}
	return value
}

// requestPath returns the path of a request target: cut at "#" and "?",
// then, for a target not starting with "/", what PHP's parse_url() gives as
// the path ("/" when it has none or the target is malformed). The path is
// kept byte for byte: no decoding or re-escaping, so probes and the
// honeypot see exactly what was asked for.
func requestPath(target string) string {
	path, _, _ := strings.Cut(target, "#")
	path, _, _ = strings.Cut(path, "?")
	if path == "" || strings.HasPrefix(path, "/") {
		return path
	}
	rest := path
	if i := strings.IndexByte(path, ':'); i > 0 && isScheme(path[:i]) {
		after := path[i+1:]
		if port, tail := leadingDigits(after); port != "" && (tail == "" || tail[0] == '/') {
			// "host:80/path" is a host and a port, not a scheme.
			return orRoot(tail)
		}
		rest = after
	}
	if authority, found := strings.CutPrefix(rest, "//"); found {
		// Absolute-form request target: http://example.com/path
		slash := strings.IndexByte(authority, '/')
		if slash < 0 {
			slash = len(authority)
		}
		if !validAuthority(authority[:slash]) {
			return "/"
		}
		return orRoot(authority[slash:])
	}
	return orRoot(rest)
}

// isScheme reports whether s is a URL scheme: a letter, then letters,
// digits, "+", "-" or ".".
func isScheme(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter := 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
		if !letter && (i == 0 || !('0' <= c && c <= '9' || c == '+' || c == '-' || c == '.')) {
			return false
		}
	}
	return true
}

// leadingDigits splits s after its leading ASCII digits.
func leadingDigits(s string) (string, string) {
	i := 0
	for i < len(s) && '0' <= s[i] && s[i] <= '9' {
		i++
	}
	return s[:i], s[i:]
}

// validAuthority reports whether parse_url() accepts an authority: a
// bracketed IPv6 host must be closed, and a port must be digits up to
// 65535.
func validAuthority(authority string) bool {
	if at := strings.LastIndexByte(authority, '@'); at >= 0 {
		authority = authority[at+1:]
	}
	if strings.HasPrefix(authority, "[") {
		end := strings.IndexByte(authority, ']')
		if end < 0 {
			return false
		}
		authority = authority[end+1:]
		if authority == "" {
			return true
		}
		if authority[0] != ':' {
			return false
		}
	}
	colon := strings.LastIndexByte(authority, ':')
	if colon < 0 {
		return true
	}
	port := authority[colon+1:]
	digits, tail := leadingDigits(port)
	if tail != "" {
		return false
	}
	n, err := strconv.Atoi(digits)
	return digits == "" || err == nil && n <= 65535
}

// orRoot returns path, or "/" when it is empty.
func orRoot(path string) string {
	if path == "" {
		return "/"
	}
	return path
}

// remoteHost drops the port of "host:port" or "[host]:port"; anything else
// is returned as it is.
func remoteHost(remoteAddr string) string {
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return host
	}
	return remoteAddr
}
