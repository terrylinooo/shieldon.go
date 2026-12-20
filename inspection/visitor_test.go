package inspection_test

import (
	"errors"
	"testing"

	"github.com/terrylinooo/shieldon.go/inspection"
)

func newVisitor(t *testing.T, p inspection.VisitorParams) *inspection.Visitor {
	t.Helper()
	v, err := inspection.NewVisitor(p)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// PHP VisitorTest: "normalizes header names to lower case"
func TestVisitorNormalizesHeaderNamesToLowerCase(t *testing.T) {
	v := newVisitor(t, inspection.VisitorParams{IP: "203.0.113.7", Headers: map[string]string{"User-Agent": "curl/8", "X-Custom": "yes"}})
	if got, _ := v.Header("user-agent"); got != "curl/8" {
		t.Fatalf("user-agent %q", got)
	}
	if got, _ := v.Header("X-CUSTOM"); got != "yes" {
		t.Fatalf("x-custom %q", got)
	}
	if _, ok := v.Header("missing"); ok {
		t.Fatal("missing header found")
	}
	headers := v.Headers()
	headers["x-custom"] = "changed"
	if got, _ := v.Header("x-custom"); got != "yes" || len(headers) != 2 {
		t.Fatal("Headers is not a copy")
	}
}

// PHP VisitorTest: "accepts IPv6 addresses"
func TestVisitorAcceptsIPv6Addresses(t *testing.T) {
	if got := newVisitor(t, inspection.VisitorParams{IP: "2001:db8::1"}).IP(); got != "2001:db8::1" {
		t.Fatal(got)
	}
}

// PHP VisitorTest: "keeps the IP in canonical form, so every spelling is one visitor"
func TestVisitorKeepsTheIPInCanonicalForm(t *testing.T) {
	if got := newVisitor(t, inspection.VisitorParams{IP: "2001:DB8:0:0:0:0:0:1"}).IP(); got != "2001:db8::1" {
		t.Fatal(got)
	}
	if got := newVisitor(t, inspection.VisitorParams{IP: "::ffff:203.0.113.7"}).IP(); got != "203.0.113.7" {
		t.Fatal(got)
	}
}

// PHP VisitorTest: "rejects an invalid IP address"
func TestVisitorRejectsAnInvalidIPAddress(t *testing.T) {
	_, err := inspection.NewVisitor(inspection.VisitorParams{IP: "not-an-ip"})
	if !errors.Is(err, inspection.ErrInvalidArgument) || err.Error() != `"not-an-ip" is not a valid IP address.` {
		t.Fatalf("got %v", err)
	}
}

// PHP VisitorTest: "reads cookies from the raw Cookie header"
func TestVisitorReadsCookiesFromTheRawCookieHeader(t *testing.T) {
	v := newVisitor(t, inspection.VisitorParams{IP: "203.0.113.7", Headers: map[string]string{"Cookie": "a=1; ssjd = 2 ;b=x=y; ssjd=3; flag"}})
	for name, want := range map[string]string{"ssjd": "2", "b": "x=y"} {
		if got, ok := v.Cookie(name); !ok || got != want {
			t.Fatalf("%s: %q %v", name, got, ok)
		}
	}
	for _, name := range []string{"flag", "missing", ""} {
		if _, ok := v.Cookie(name); ok {
			t.Fatalf("%q found", name)
		}
	}
	if _, ok := newVisitor(t, inspection.VisitorParams{IP: "203.0.113.7"}).Cookie("a"); ok {
		t.Fatal("cookie without a header")
	}
}

// Go: the defaults and the request fields a visitor keeps.
func TestVisitorKeepsTheRequestFields(t *testing.T) {
	v := newVisitor(t, inspection.VisitorParams{IP: "203.0.113.7"})
	if v.Method() != "GET" || v.Path() != "/" || v.RouterPath() != "/" || v.NormalizedPath() != "/" || v.Host() != "" || v.Scheme() != "" || v.SessionID() != "" || v.UserAgent() != "" {
		t.Fatalf("defaults %+v", v)
	}
	v = newVisitor(t, inspection.VisitorParams{
		IP: "203.0.113.7", UserAgent: "ua", SessionID: "s", Method: "POST",
		Path: "/x/../%61dmin/", Host: "example.com", Scheme: "https",
	})
	if v.Method() != "POST" || v.Path() != "/x/../%61dmin/" || v.RouterPath() != "/x/../admin" || v.NormalizedPath() != "/admin" ||
		v.Host() != "example.com" || v.Scheme() != "https" || v.SessionID() != "s" || v.UserAgent() != "ua" {
		t.Fatalf("fields %+v", v)
	}
}
