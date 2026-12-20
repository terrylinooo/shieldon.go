package honeypot_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/honeypot"
	"github.com/terrylinooo/shieldon.go/inspection"
)

var generatedAt = time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)

func trapSet(t *testing.T, paths ...string) *honeypot.TrapSet {
	t.Helper()
	set, err := newTrapSet(paths...)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func newTrapSet(paths ...string) (*honeypot.TrapSet, error) {
	traps := make([]honeypot.Trap, len(paths))
	for i, path := range paths {
		traps[i] = honeypot.Trap{Path: path, Family: "paypal", Name: "paypalCapture"}
	}
	return honeypot.NewTrapSet(traps, generatedAt)
}

func trapRequest(t *testing.T, path, method string) *inspection.Visitor {
	t.Helper()
	v, err := inspection.NewVisitor(inspection.VisitorParams{IP: "203.0.113.7", Method: method, Path: path})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// PHP TrapSetTest: "matches a request for a trap whatever the method"
func TestTrapSetMatchesARequestForATrapWhateverTheMethod(t *testing.T) {
	traps := trapSet(t, "/checkout/paypal/capture/7f3a9c2e")
	for _, method := range []string{"GET", "HEAD", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"} {
		if trap, ok := traps.Match(trapRequest(t, "/checkout/paypal/capture/7f3a9c2e", method)); !ok || trap.Path != "/checkout/paypal/capture/7f3a9c2e" {
			t.Errorf("%s", method)
		}
	}
}

// PHP TrapSetTest: "matches the spellings a router or a server reads as the trap"
func TestTrapSetMatchesTheSpellingsARouterOrAServerReadsAsTheTrap(t *testing.T) {
	traps := trapSet(t, "/checkout/paypal/capture/7f3a9c2e")
	for name, path := range map[string]string{
		"a trailing slash":        "/checkout/paypal/capture/7f3a9c2e/",
		"letter case":             "/Checkout/PayPal/CAPTURE/7F3A9C2E",
		"a query string":          "/checkout/paypal/capture/7f3a9c2e?token=1",
		"a fragment":              "/checkout/paypal/capture/7f3a9c2e#x",
		"percent-encoded letters": "/checkout/%70aypal/capture/7f3a9c2e",
		"an encoded slash":        "/checkout/paypal%2Fcapture/7f3a9c2e",
		"a doubled slash":         "//checkout//paypal/capture/7f3a9c2e",
		"dot segments":            "/checkout/x/../paypal/./capture/7f3a9c2e",
	} {
		if _, ok := traps.Match(trapRequest(t, path, "GET")); !ok {
			t.Errorf("%s", name)
		}
	}
}

// PHP TrapSetTest: "does not match other paths"
func TestTrapSetDoesNotMatchOtherPaths(t *testing.T) {
	traps := trapSet(t, "/checkout/paypal/capture/7f3a9c2e")
	for name, path := range map[string]string{
		"the root":      "/",
		"a prefix":      "/checkout/paypal/capture",
		"a longer path": "/checkout/paypal/capture/7f3a9c2e/x",
		"another token": "/checkout/paypal/capture/7f3a9c2f",
		"encoded twice": "/checkout/%2570aypal/capture/7f3a9c2e",
	} {
		if _, ok := traps.Match(trapRequest(t, path, "GET")); ok {
			t.Errorf("%s", name)
		}
	}
}

// PHP TrapSetTest: "reads and writes the trap file format"
func TestTrapSetReadsAndWritesTheTrapFileFormat(t *testing.T) {
	data := trapSet(t, "/checkout/paypal/capture/7f3a9c2e", "/api/v2/orders/482107/refund").ToJSON()
	read, err := honeypot.TrapSetFromJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"version":      1.0,
		"generated_at": "2026-12-13T08:00:00+00:00",
		"traps": []any{
			map[string]any{"path": "/checkout/paypal/capture/7f3a9c2e", "family": "paypal", "name": "paypalCapture"},
			map[string]any{"path": "/api/v2/orders/482107/refund", "family": "paypal", "name": "paypalCapture"},
		},
	}
	if !reflect.DeepEqual(decoded, want) || !strings.Contains(string(data), `"/checkout/paypal/capture/7f3a9c2e"`) {
		t.Fatalf("%s", data)
	}
	if !reflect.DeepEqual(read.Traps(), trapSet(t, "/checkout/paypal/capture/7f3a9c2e", "/api/v2/orders/482107/refund").Traps()) {
		t.Fatal(read.Traps())
	}
	if read.GeneratedAt().Format(time.RFC3339) != "2026-12-13T08:00:00Z" || !read.Has("/API/V2/ORDERS/482107/REFUND") || read.Has("/api/v2/orders") {
		t.Fatal("read back")
	}
	// Go: the exact bytes PHP's json_encode() pretty-prints, with a newline.
	wantText := "{\n    \"version\": 1,\n    \"generated_at\": \"2026-12-13T08:00:00+00:00\",\n    \"traps\": [\n        {\n            \"path\": \"/checkout/paypal/capture/7f3a9c2e\",\n            \"family\": \"paypal\",\n            \"name\": \"paypalCapture\"\n        },\n        {\n            \"path\": \"/api/v2/orders/482107/refund\",\n            \"family\": \"paypal\",\n            \"name\": \"paypalCapture\"\n        }\n    ]\n}\n"
	if string(data) != wantText {
		t.Fatalf("%s", data)
	}
	if read.Load() != read {
		t.Fatal("Load")
	}
}

// PHP TrapSetTest: "refuses a file that is not a trap file"
func TestTrapSetRefusesAFileThatIsNotATrapFile(t *testing.T) {
	for name, c := range map[string][2]string{
		"not JSON":                {`{`, "not valid JSON"},
		"trailing data":           {`{"version": 1} x`, "not valid JSON: Syntax error"},
		"a list":                  {`[]`, `"version": 1`},
		"another version":         {`{"version": 2}`, `"version": 1`},
		"a version as a string":   {`{"version": "1"}`, `"version": 1`},
		"no time":                 {`{"version": 1, "traps": []}`, "generated_at"},
		"a bad time":              {`{"version": 1, "generated_at": "yesterday-ish", "traps": []}`, "generated_at"},
		"an impossible time":      {`{"version": 1, "generated_at": "2026-13-13T08:00:00Z", "traps": []}`, "generated_at"},
		"no traps":                {`{"version": 1, "generated_at": "2026-12-13T08:00:00Z"}`, `"traps", a list`},
		"traps as an object":      {`{"version": 1, "generated_at": "2026-12-13T08:00:00Z", "traps": {"a": 1}}`, `"traps", a list`},
		"an empty list":           {`{"version": 1, "generated_at": "2026-12-13T08:00:00Z", "traps": []}`, "from 1 to 500 traps, 0 given"},
		"an empty object":         {`{"version": 1, "generated_at": "2026-12-13T08:00:00Z", "traps": {}}`, "from 1 to 500 traps, 0 given"},
		"a trap without a name":   {`{"version": 1, "generated_at": "2026-12-13T08:00:00Z", "traps": [{"path": "/a/b", "family": "x"}]}`, "Trap 1 needs"},
		"a trap that is a string": {`{"version": 1, "generated_at": "2026-12-13T08:00:00Z", "traps": ["/a/b"]}`, "Trap 1 needs"},
		"a bad trap":              {`{"version": 1, "generated_at": "2026-12-13T08:00:00Z", "traps": [{"path": "/", "family": "x", "name": "x"}]}`, "is not a trap path"},
		"a path listed twice":     {`{"version": 1, "generated_at": "2026-12-13T08:00:00Z", "traps": [{"path": "/a/b", "family": "x", "name": "a"}, {"path": "/A/B", "family": "x", "name": "b"}]}`, "listed twice"},
		"too deep":                {`{"version": 1, "generated_at": "2026-12-13T08:00:00Z", "traps": [{"path": [[[[[[[1]]]]]]]}]}`, "not valid JSON: Maximum stack depth exceeded"},
		"one level too deep":      {`{"version": 1, "generated_at": "2026-12-13T08:00:00Z", "traps": [{"note": [[[[[[1]]]]]]}]}`, "Maximum stack depth exceeded"},
		// Words strtotime() reads, which the Vite plugin does not.
		"a relative time":           {`{"version": 1, "generated_at": "now", "traps": []}`, "generated_at"},
		"a date alone":              {`{"version": 1, "generated_at": "2026-12-13", "traps": []}`, "generated_at"},
		"a time without its offset": {`{"version": 1, "generated_at": "2026-12-13T08:00:00", "traps": []}`, "generated_at"},
	} {
		_, err := honeypot.TrapSetFromJSON([]byte(c[0]))
		var invalid *honeypot.InvalidTrapFileError
		if !errors.As(err, &invalid) || !errors.Is(err, honeypot.ErrInvalidTrapFile) || !strings.Contains(err.Error(), c[1]) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// PHP TrapSetTest: "reads what the Vite plugin reads: version 1.0, a time in UTC or with an offset, nesting up to the limit"
func TestTrapSetReadsWhatTheVitePluginReads(t *testing.T) {
	for name, data := range map[string]string{
		"version 1.0":           `{"version": 1.0, "generated_at": "2026-12-13T08:00:00Z", "traps": [{"path": "/a/b", "family": "x", "name": "ab"}]}`,
		"fractions of a second": `{"version": 1, "generated_at": "2026-12-13T08:00:00.5+08:00", "traps": [{"path": "/a/b", "family": "x", "name": "ab"}]}`,
		// An unknown key nested to MaxDepth, as test/honeypot-plugin.test.ts reads it too.
		"nested to the limit": `{"version": 1, "generated_at": "2026-12-13T08:00:00Z", "traps": [{"path": "/a/b", "family": "x", "name": "ab", "note": [[[[1]]]]}]}`,
		"nested to MaxDepth":  `{"version": 1, "generated_at": "2026-12-13T08:00:00Z", "traps": [{"path": "/a/b", "family": "x", "name": "ab", "note": [[[[["]]]]]\"\\"]]]]]}]}`,
	} {
		set, err := honeypot.TrapSetFromJSON([]byte(data))
		if err != nil || len(set.Traps()) != 1 {
			t.Errorf("%s: %v", name, err)
		}
	}
	set, _ := honeypot.TrapSetFromJSON([]byte(`{"version": 1, "generated_at": "2026-12-13T08:00:00.5+08:00", "traps": [{"path": "/a/b", "family": "x", "name": "ab"}]}`))
	if got := string(set.ToJSON()); !strings.Contains(got, `"generated_at": "2026-12-13T08:00:00+08:00"`) {
		t.Fatal(got)
	}
}

// PHP TrapSetTest: "refuses more traps than a file may hold"
func TestTrapSetRefusesMoreTrapsThanAFileMayHold(t *testing.T) {
	paths := make([]string, honeypot.MaxTraps+1)
	for i := range paths {
		paths[i] = fmt.Sprintf("/api/orders/%d", i+1)
	}
	if _, err := newTrapSet(paths...); !errors.Is(err, honeypot.ErrInvalidTrapFile) || !strings.Contains(err.Error(), "from 1 to 500 traps, 501 given") {
		t.Fatal(err)
	}
	if _, err := newTrapSet(paths[:honeypot.MaxTraps]...); err != nil {
		t.Fatal(err)
	}
}

// PHP TrapSetTest: "refuses a path that could match more than itself or read two ways"
func TestTrapSetRefusesAPathThatCouldMatchMoreThanItselfOrReadTwoWays(t *testing.T) {
	for name, path := range map[string]string{
		"the root":          "/",
		"one segment":       "/login",
		"no leading slash":  "checkout/paypal",
		"a trailing slash":  "/checkout/paypal/",
		"a doubled slash":   "/checkout//paypal",
		"a dot segment":     "/checkout/./paypal",
		"a dot-dot segment": "/checkout/../paypal",
		"a query":           "/checkout/paypal?x=1",
		"a percent sign":    "/checkout/%70aypal",
		"a space":           "/checkout/pay pal",
		"a wildcard":        "/checkout/*",
		"non-ASCII":         "/checkout/päypal",
		"thirteen segments": strings.Repeat("/a", 13),
		"too long":          "/checkout/" + strings.Repeat("a", 200),
	} {
		if _, err := honeypot.NewTrap(path, "paypal", "paypalCapture"); !errors.Is(err, honeypot.ErrInvalidTrapFile) || !strings.Contains(err.Error(), "is not a trap path") {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := newTrapSet(path); !errors.Is(err, honeypot.ErrInvalidTrapFile) {
			t.Errorf("%s: set %v", name, err)
		}
	}
}

// PHP TrapSetTest: "refuses a family or a name that does not fit"
func TestTrapSetRefusesAFamilyOrANameThatDoesNotFit(t *testing.T) {
	for name, c := range map[string][3]string{
		"an upper case family":         {"PayPal", "paypal", "has the family"},
		"a blank family":               {"", "paypal", "has the family"},
		"a name with a dash":           {"paypal", "pay-pal", "not a JavaScript identifier"},
		"a name starting with a digit": {"paypal", "1paypal", "not a JavaScript identifier"},
	} {
		if _, err := honeypot.NewTrap("/checkout/paypal", c[0], c[1]); !errors.Is(err, honeypot.ErrInvalidTrapFile) || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// PHP TrapSetTest: "takes the longest path and the most segments it allows"
func TestTrapSetTakesTheLongestPathAndTheMostSegmentsItAllows(t *testing.T) {
	longest := "/" + strings.Repeat("a", honeypot.MaxTrapPath-3) + "/b"
	if trap, err := honeypot.NewTrap(longest, "x", "$x_1"); err != nil || trap.Path != longest {
		t.Fatal(err)
	}
	if trap, err := honeypot.NewTrap(strings.Repeat("/a", 12), "x", "x"); err != nil || trap.Key() != strings.Repeat("/a", 12) {
		t.Fatal(err)
	}
}

// PHP CoverageEdgesTest: "TrapSet::fromJson rejects syntactically ISO-like but impossible calendar dates"
func TestTrapSetFromJSONRejectsSyntacticallyISOLikeButImpossibleCalendarDates(t *testing.T) {
	_, err := honeypot.TrapSetFromJSON([]byte(`{"version": 1, "generated_at": "2026-99-99T00:00:00+00:00", "traps": []}`))
	var invalid *honeypot.InvalidTrapFileError
	if !errors.As(err, &invalid) || !strings.Contains(err.Error(), "generated_at") {
		t.Errorf("err = %v", err)
	}
}
