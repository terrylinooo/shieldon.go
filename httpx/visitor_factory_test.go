package httpx_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// request returns PHP's server(): a POST to /login from 203.0.113.10,
// with extra headers (or a changed remote address or target).
func request(edit func(*httpx.Request)) httpx.Request {
	r := httpx.Request{
		RemoteAddr: "203.0.113.10",
		Method:     "post",
		Target:     "/login?next=%2F#top",
		Header:     http.Header{"User-Agent": {"Mozilla/5.0"}, "Accept-Language": {"en"}, "Content-Type": {"text/plain"}},
	}
	if edit != nil {
		edit(&r)
	}
	return r
}

func factory(t *testing.T, proxies []string, opts ...httpx.VisitorFactoryOption) *httpx.VisitorFactory {
	t.Helper()
	f, err := httpx.NewVisitorFactory(proxies, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func build(t *testing.T, f *httpx.VisitorFactory, r httpx.Request) *inspection.Visitor {
	t.Helper()
	v, err := f.Build(r)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func forwarded(remote string, headers map[string]string) func(*httpx.Request) {
	return func(r *httpx.Request) {
		r.RemoteAddr = remote
		for name, value := range headers {
			r.Header.Set(name, value)
		}
	}
}

// PHP VisitorFactoryTest: "builds a visitor from server params"
func TestVisitorFactoryBuildsAVisitorFromServerParams(t *testing.T) {
	r := request(nil)
	r.SessionID = "sess-1"
	v := build(t, factory(t, nil), r)
	language, _ := v.Header("Accept-Language")
	contentType, _ := v.Header("content-type")
	if v.IP() != "203.0.113.10" || v.UserAgent() != "Mozilla/5.0" || v.Method() != "POST" || v.Path() != "/login" || v.SessionID() != "sess-1" || language != "en" || contentType != "text/plain" {
		t.Fatalf("%+v", v)
	}
	if _, ok := v.Header("php-self"); ok {
		t.Fatal("php-self")
	}
}

// PHP VisitorFactoryTest: "builds a visitor from the globals": Go has no
// globals; FromRequest builds one from the request net/http serves.
func TestVisitorFactoryBuildsAVisitorFromANetHTTPRequest(t *testing.T) {
	r := httptest.NewRequest("GET", "/from-globals", nil)
	r.RemoteAddr = "203.0.113.10:51234"
	v, err := factory(t, nil).FromRequest(r, "")
	if err != nil {
		t.Fatal(err)
	}
	host, _ := v.Header("host")
	if v.Path() != "/from-globals" || v.SessionID() != "" || v.IP() != "203.0.113.10" || host != "example.com" {
		t.Fatalf("%+v", v)
	}
	// A request made by hand: no RequestURI, no header.
	bare := &http.Request{Method: "GET", URL: r.URL, RemoteAddr: "[2001:db8::1]:443"}
	v, err = factory(t, nil).FromRequest(bare, "s")
	if err != nil || v.Path() != "/from-globals" || v.IP() != "2001:db8::1" || v.SessionID() != "s" {
		t.Fatalf("%+v %v", v, err)
	}
	if v, err := factory(t, nil).FromRequest(&http.Request{RemoteAddr: "192.0.2.1"}, ""); err != nil || v.Path() != "/" {
		t.Fatalf("%+v %v", v, err)
	}
}

// PHP VisitorFactoryTest: "defaults the method and path and handles absolute-form targets"
func TestVisitorFactoryDefaultsTheMethodAndPathAndHandlesAbsoluteFormTargets(t *testing.T) {
	f := factory(t, nil)
	plain := build(t, f, httpx.Request{RemoteAddr: "192.0.2.1"})
	if plain.Path() != "/" || plain.Method() != "GET" {
		t.Fatal(plain.Path(), plain.Method())
	}
	for target, path := range map[string]string{
		"http://example.com/a/b?c": "/a/b",
		"http://example.com":       "/",
		"?x=1":                     "/",
		"a/b":                      "/a/b",
		"http://[::1/a":            "/a", // PHP reads host "[:" and port 1
		"*":                        "/*",
		"http://h/.env%zz":         "/.env%zz",
		"http://h/a%2Fb/../c":      "/a%2Fb/../c",
		"http://u@[::1]:8080/x":    "/x",
		"http://[::1]/x":           "/x",
		"http://[::1]":             "/",
		"http://[::1]x/y":          "/y",
		"http://h:99999/x":         "/",
		"http://h:8x/x":            "/x", // strtol() reads port 8
		"http://h:/x":              "/x",
		"http://h:123456789012345678901234567890/x": "/",
		"//h/x":      "//h/x",
		"mailto:x/y": "/x/y",
		"h:80/x":     "/x",
		"h:80":       "/",
		"1h:x":       "/x", // PHP lets a scheme start with a digit
		"x:":         "/",
	} {
		if got := build(t, f, httpx.Request{RemoteAddr: "192.0.2.1", Target: target}).Path(); got != path {
			t.Errorf("%s: %q", target, got)
		}
	}
}

// Go only: a target not starting with "/" is read as PHP's parse_url()
// reads it (php_url_parse_ex2), malformed ones included. Every expected
// path below is what VisitorFactory::fromServerParams() gives on PHP 8.2
// and 8.4: an empty authority fails ("/"), a scheme may start with a
// digit, strtol() reads a port ("8x" is 8, " 80" and "+80" are 80), and
// control characters in a parsed path become "_".
func TestVisitorFactoryReadsTargetsAsParseURLDoes(t *testing.T) {
	f := factory(t, nil)
	for target, path := range map[string]string{
		"http:///p":           "/",
		"x:///p":              "/",
		"http://":             "/",
		"http://@/p":          "/",
		"http://u@/p":         "/",
		"http://:80/p":        "/",
		"http://:/p":          "/",
		"http://u:p@h:80/x":   "/x",
		"//":                  "//",
		"http:":               "/",
		"http:/p":             "/p",
		"http:p":              "/p",
		"file:///x":           "/x",
		"FILE:///c:/x":        "/c:/x",
		"file:///c":           "/c",
		"file://h/x":          "/x",
		"file:/x":             "/x",
		":80/x":               "/",
		":":                   "/",
		":x":                  "/:x",
		"a b:80/x":            "/x",
		"a b:x":               "/a b:x",
		"a b:":                "/a b:",
		"a b:123456/x":        "/a b:123456/x",
		"a b:99999/x":         "/",
		"h:65535/x":           "/x",
		"h:65536/x":           "/",
		"h:0/x":               "/x",
		"http://h: 80/x":      "/x",
		"http://h:+80/x":      "/x",
		"http://h:-0/x":       "/x",
		"http://h:-1/x":       "/",
		"http://h:+/x":        "/",
		"http://h:123456/x":   "/",
		"http://h\x01/p":      "/p",
		"http://h/a\x01b\x7f": "/a_b_",
		"a\x01b":              "/a_b",
		"mailto:\x01":         "/_",
		"http://[::1]:8x/p":   "/p",
		"http://[::1]:/p":     "/p",
		"http://[a]b:1/p":     "/p",
		"/a\x01b":             "/a\x01b", // a path PHP does not parse is kept as it is
	} {
		if got := build(t, f, httpx.Request{RemoteAddr: "192.0.2.1", Target: target}).Path(); got != path {
			t.Errorf("%q: %q, want %q", target, got, path)
		}
	}
}

// PHP VisitorFactoryTest: "fails when there is no usable client address"
func TestVisitorFactoryFailsWhenThereIsNoUsableClientAddress(t *testing.T) {
	// PHP's "not a string" cannot be written in Go.
	for name, remote := range map[string]string{"missing": "", "garbage": "localhost"} {
		if _, err := factory(t, nil).Build(httpx.Request{RemoteAddr: remote}); !errors.Is(err, inspection.ErrInvalidArgument) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// PHP VisitorFactoryTest: "ignores forwarding headers from untrusted clients"
func TestVisitorFactoryIgnoresForwardingHeadersFromUntrustedClients(t *testing.T) {
	v := build(t, factory(t, []string{"10.0.0.0/8"}), request(forwarded("203.0.113.10", map[string]string{"X-Forwarded-For": "1.1.1.1"})))
	if v.IP() != "203.0.113.10" {
		t.Fatal(v.IP())
	}
}

// PHP VisitorFactoryTest: "ignores forwarding headers when no proxy is trusted"
func TestVisitorFactoryIgnoresForwardingHeadersWhenNoProxyIsTrusted(t *testing.T) {
	v := build(t, factory(t, nil), request(forwarded("10.0.0.1", map[string]string{"X-Forwarded-For": "1.1.1.1"})))
	if v.IP() != "10.0.0.1" {
		t.Fatal(v.IP())
	}
}

// PHP VisitorFactoryTest: "takes the client from a trusted proxy"
func TestVisitorFactoryTakesTheClientFromATrustedProxy(t *testing.T) {
	v := build(t, factory(t, []string{"10.0.0.0/8"}), request(forwarded("10.0.0.1", map[string]string{"X-Forwarded-For": "198.51.100.7"})))
	if v.IP() != "198.51.100.7" {
		t.Fatal(v.IP())
	}
}

// PHP VisitorFactoryTest: "walks a proxy chain right to left and ignores what the client prepended"
func TestVisitorFactoryWalksAProxyChainRightToLeft(t *testing.T) {
	// The client sent "X-Forwarded-For: 1.1.1.1"; the CDN and the load balancer appended.
	v := build(t, factory(t, []string{"10.0.0.0/8", "192.0.2.0/24"}), request(forwarded("10.0.0.1", map[string]string{"X-Forwarded-For": "1.1.1.1, 198.51.100.7, 192.0.2.50"})))
	if v.IP() != "198.51.100.7" {
		t.Fatal(v.IP())
	}
}

// PHP VisitorFactoryTest: "stops at the last trusted hop when an entry is malformed"
func TestVisitorFactoryStopsAtTheLastTrustedHopWhenAnEntryIsMalformed(t *testing.T) {
	v := build(t, factory(t, []string{"10.0.0.0/8", "192.0.2.0/24"}), request(forwarded("10.0.0.1", map[string]string{"X-Forwarded-For": "1.1.1.1, <script>, 192.0.2.50"})))
	if v.IP() != "192.0.2.50" {
		t.Fatal(v.IP())
	}
}

// PHP VisitorFactoryTest: "uses the left-most hop when every hop is trusted"
func TestVisitorFactoryUsesTheLeftMostHopWhenEveryHopIsTrusted(t *testing.T) {
	v := build(t, factory(t, []string{"10.0.0.0/8"}), request(forwarded("10.0.0.1", map[string]string{"X-Forwarded-For": "10.1.1.1, 10.2.2.2"})))
	if v.IP() != "10.1.1.1" {
		t.Fatal(v.IP())
	}
}

// PHP VisitorFactoryTest: "treats an empty forwarding header as absent"
func TestVisitorFactoryTreatsAnEmptyForwardingHeaderAsAbsent(t *testing.T) {
	v := build(t, factory(t, []string{"10.0.0.0/8"}), request(forwarded("10.0.0.1", map[string]string{"X-Forwarded-For": ""})))
	if v.IP() != "10.0.0.1" {
		t.Fatal(v.IP())
	}
}

// PHP VisitorFactoryTest: "strips ports and brackets and handles IPv6 proxies"
func TestVisitorFactoryStripsPortsAndBracketsAndHandlesIPv6Proxies(t *testing.T) {
	f := factory(t, []string{"2001:db8:ffff::/48"})
	if v := build(t, f, request(forwarded("2001:db8:ffff::1", map[string]string{"X-Forwarded-For": "[2001:db8::7]:4711, 198.51.100.7:8080"}))); v.IP() != "198.51.100.7" {
		t.Fatal(v.IP())
	}
	if v := build(t, f, request(forwarded("2001:db8:ffff::1", map[string]string{"X-Forwarded-For": "[2001:db8::7]:4711"}))); v.IP() != "2001:db8::7" {
		t.Fatal(v.IP())
	}
}

// PHP VisitorFactoryTest: "reads RFC 7239 Forwarded headers"
func TestVisitorFactoryReadsRFC7239ForwardedHeaders(t *testing.T) {
	f := factory(t, []string{"10.0.0.0/8"}, httpx.WithForwardedHeader("Forwarded"))
	v := build(t, f, request(forwarded("10.0.0.1", map[string]string{
		"Forwarded":       `for=1.1.1.1, For="[2001:db8:cafe::17]:4711";proto=https, for=10.0.0.2;by=10.0.0.1`,
		"X-Forwarded-For": "9.9.9.9",
	})))
	if v.IP() != "2001:db8:cafe::17" {
		t.Fatal(v.IP())
	}
}

// PHP VisitorFactoryTest: "treats a Forwarded element without "for" as malformed"
func TestVisitorFactoryTreatsAForwardedElementWithoutForAsMalformed(t *testing.T) {
	f := factory(t, []string{"10.0.0.0/8"}, httpx.WithForwardedHeader("Forwarded"))
	if v := build(t, f, request(forwarded("10.0.0.1", map[string]string{"Forwarded": "for=1.1.1.1, proto=https"}))); v.IP() != "10.0.0.1" {
		t.Fatal(v.IP())
	}
}

// PHP VisitorFactoryTest: "reads single-address headers such as CF-Connecting-IP"
func TestVisitorFactoryReadsSingleAddressHeaders(t *testing.T) {
	f := factory(t, []string{"173.245.48.0/20"}, httpx.WithForwardedHeader("CF-Connecting-IP"))
	if v := build(t, f, request(forwarded("173.245.48.5", map[string]string{"CF-Connecting-IP": "2001:db8::99"}))); v.IP() != "2001:db8::99" {
		t.Fatal(v.IP())
	}
}

// PHP VisitorFactoryTest: "rejects invalid configuration"
func TestVisitorFactoryRejectsInvalidConfiguration(t *testing.T) {
	for name, c := range map[string]struct {
		proxies []string
		opts    []httpx.VisitorFactoryOption
	}{
		"bad proxy":                      {[]string{"10.0.0.0/33"}, nil},
		"bad header":                     {nil, []httpx.VisitorFactoryOption{httpx.WithForwardedHeader("X-Forwarded-For\r\n")}},
		"header with a trailing newline": {nil, []httpx.VisitorFactoryOption{httpx.WithForwardedHeader("X-Forwarded-For\n")}},
		"bad appending proxy":            {nil, []httpx.VisitorFactoryOption{httpx.WithTrailingHops(1, "x")}},
	} {
		if _, err := httpx.NewVisitorFactory(c.proxies, c.opts...); !errors.Is(err, httpx.ErrInvalidArgument) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := httpx.NewVisitorFactory([]string{"10.0.0.0/33"}); !errors.Is(err, ipnet.ErrInvalidRange) {
		t.Fatal(err)
	}
}

// PHP VisitorFactoryTest: "builds a visitor from a PSR-7 request"
func TestVisitorFactoryBuildsAVisitorFromAServerRequest(t *testing.T) {
	r := httptest.NewRequest("delete", "https://example.com/api/items/7?x=1", nil)
	r.RemoteAddr = "10.0.0.1"
	r.Header["User-Agent"] = []string{"curl/8"}
	r.Header["X-Forwarded-For"] = []string{"1.1.1.1", "198.51.100.7"}
	r.Header["Cookie"] = []string{"ssjd=1"}
	v, err := factory(t, []string{"10.0.0.0/8"}).FromRequest(r, "sess-2")
	if err != nil {
		t.Fatal(err)
	}
	cookie, _ := v.Cookie("ssjd")
	if v.IP() != "198.51.100.7" || v.Method() != "DELETE" || v.Path() != "/api/items/7" || v.UserAgent() != "curl/8" || cookie != "1" || v.SessionID() != "sess-2" {
		t.Fatalf("%+v", v)
	}
}

// PHP VisitorFactoryTest: "ignores spoofed headers on a PSR-7 request from an untrusted client"
func TestVisitorFactoryIgnoresSpoofedHeadersOnAServerRequestFromAnUntrustedClient(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "203.0.113.10"
	r.Header.Set("X-Forwarded-For", "1.1.1.1")
	v, err := factory(t, []string{"10.0.0.0/8"}).FromRequest(r, "")
	if err != nil || v.IP() != "203.0.113.10" {
		t.Fatal(v, err)
	}
}

// Go: a header name given twice in other letter cases is one header, its
// values joined in order.
func TestVisitorFactoryJoinsTheValuesOfAHeaderNamedTwice(t *testing.T) {
	v := build(t, factory(t, nil), httpx.Request{RemoteAddr: "192.0.2.1", Header: http.Header{"X-A": {"1", "2"}, "x-a": {"3"}}})
	if got, _ := v.Header("x-a"); got != "1, 2, 3" {
		t.Fatal(got)
	}
}

// The method is upper-cased as PHP's strtoupper() does: ASCII letters only,
// other bytes (even invalid UTF-8) kept as they are.
func TestVisitorFactoryUpperCasesTheMethodASCIIOnly(t *testing.T) {
	for method, want := range map[string]string{"get": "GET", "ıd": "ıD", "p\xffst": "P\xffST"} {
		if got := build(t, factory(t, nil), httpx.Request{RemoteAddr: "192.0.2.1", Method: method}).Method(); got != want {
			t.Errorf("%q: %q", method, got)
		}
	}
}
