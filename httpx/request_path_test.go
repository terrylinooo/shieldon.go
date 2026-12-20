package httpx_test

import (
	"testing"

	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/inspection"
)

func pathVisitor(t *testing.T, path string) *inspection.Visitor {
	t.Helper()
	v, err := inspection.NewVisitor(inspection.VisitorParams{IP: "192.0.2.1", Path: path})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// PHP RequestPathTest: "gives the path the application routes"
func TestRequestPathGivesThePathTheApplicationRoutes(t *testing.T) {
	for name, c := range map[string][2]string{
		"as it is":                       {"/admin/users", "/admin/users"},
		"the root":                       {"/", "/"},
		"empty":                          {"", "/"},
		"percent-encoded":                {"/%61dmin", "/admin"},
		"decoded once only":              {"/%2561dmin", "/%61dmin"},
		"an encoded slash":               {"/admin%2Fusers", "/admin/users"},
		"doubled slashes":                {"//admin///users", "/admin/users"},
		"a dot segment":                  {"/./admin/.", "/admin"},
		"a parent segment":               {"/x/../admin", "/admin"},
		"an encoded parent segment":      {"/x/%2E%2E/admin", "/admin"},
		"never above the root":           {"/../../admin", "/admin"},
		"a trailing slash":               {"/admin/", "/admin"},
		"a query string":                 {"/admin?x=/y", "/admin"},
		"a fragment":                     {"/admin#top", "/admin"},
		"an encoded question mark stays": {"/a%3Fb", "/a?b"},
		"a space":                        {"/my%20page", "/my page"},
		"a lone percent sign":            {"/100%", "/100%"},
	} {
		if got := httpx.NormalizePath(c[0]); got != c[1] {
			t.Errorf("%s: %q", name, got)
		}
		if got := pathVisitor(t, c[0]).NormalizedPath(); got != c[1] {
			t.Errorf("%s: visitor %q", name, got)
		}
	}
}

// PHP RequestPathTest: "gives the path the router matches, with "//", "." and ".." left in"
func TestRequestPathGivesThePathTheRouterMatches(t *testing.T) {
	for name, c := range map[string][2]string{
		"as it is":                                {"/admin/users", "/admin/users"},
		"the root":                                {"/", "/"},
		"empty":                                   {"", "/"},
		"percent-encoded":                         {"/%61dmin", "/admin"},
		"decoded once only":                       {"/%2561dmin", "/%61dmin"},
		"the trailing slash trimmed":              {"/admin/", "/admin"},
		"every trailing slash trimmed":            {"/admin//", "/admin"},
		"a leading doubled slash kept":            {"//admin", "//admin"},
		"an encoded trailing slash kept":          {"/admin%2F", "/admin/"},
		"an encoded leading slash kept":           {"/%2Fadmin", "//admin"},
		"inner doubled slashes kept":              {"/admin//users", "/admin//users"},
		"a dot segment kept":                      {"/webhooks/./x", "/webhooks/./x"},
		"a parent segment kept":                   {"/x/../admin", "/x/../admin"},
		"an encoded parent segment decoded, kept": {"/x/%2E%2E/admin", "/x/../admin"},
		"a query string":                          {"/admin/?x=/y", "/admin"},
	} {
		if got := httpx.RoutedPath(c[0]); got != c[1] {
			t.Errorf("%s: %q", name, got)
		}
		if got := pathVisitor(t, c[0]).RouterPath(); got != c[1] {
			t.Errorf("%s: visitor %q", name, got)
		}
	}
}

// PHP RequestPathTest: "keeps the path as requested next to both readings"
func TestRequestPathKeepsThePathAsRequestedNextToBothReadings(t *testing.T) {
	v := pathVisitor(t, "/x/../%61dmin/")
	if v.Path() != "/x/../%61dmin/" || v.RouterPath() != "/x/../admin" || v.NormalizedPath() != "/admin" {
		t.Fatalf("%q %q %q", v.Path(), v.RouterPath(), v.NormalizedPath())
	}
}
