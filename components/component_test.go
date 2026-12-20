package components_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/glob"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// definition returns PHP's definition() with overrides; a nil override
// removes the key.
func definition(overrides map[string]any) map[string]any {
	d := map[string]any{
		"name":        "Block the admin area",
		"description": "Nobody outside the office opens /admin.",
		"match":       "all",
		"action":      "deny",
		"conditions": []any{
			map[string]any{"field": "path", "operator": "prefix", "value": "/admin"},
			map[string]any{"field": "ip", "operator": "in_range", "value": "192.0.2.0/24", "negate": true},
		},
	}
	for k, v := range overrides {
		d[k] = v
	}
	return d
}

func condition(t *testing.T, field enums.ConditionField, operator enums.ConditionOperator, value, header string, negate bool) *components.Condition {
	t.Helper()
	c, err := components.NewCondition(field, operator, value, header, negate)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func visitor(t *testing.T, p inspection.VisitorParams) *inspection.Visitor {
	t.Helper()
	if p.IP == "" {
		p.IP = "192.0.2.1"
	}
	v, err := inspection.NewVisitor(p)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func stored(t *testing.T, data map[string]any, id int64) *components.Component {
	t.Helper()
	c, err := components.FromValues(data)
	if err != nil {
		t.Fatal(err)
	}
	if c, err = c.WithID(id); err != nil {
		t.Fatal(err)
	}
	return c
}

// PHP ComponentTest: "reads a definition and writes it back as stored"
func TestReadsADefinitionAndWritesItBackAsStored(t *testing.T) {
	component := stored(t, definition(map[string]any{"name": "  Block the admin area "}), 4)
	if id, _ := component.StageID(); component.ID() != 4 || id != "component:4" {
		t.Fatal(component.ID(), id)
	}
	encoded, err := json.Marshal(component.Definition())
	if err != nil {
		t.Fatal(err)
	}
	// The keys, their order and the values of PHP's toArray(). This is the
	// bytes of PHP's json_encode(..., JSON_UNESCAPED_SLASHES |
	// JSON_UNESCAPED_UNICODE) here only because no value holds "<", ">" or
	// "&", which json.Marshal escapes and PHP does not.
	want := `{"name":"Block the admin area","description":"Nobody outside the office opens /admin.","match":"all","action":"deny","conditions":[` +
		`{"field":"path","operator":"prefix","value":"/admin","header":null,"negate":false},` +
		`{"field":"ip","operator":"in_range","value":"192.0.2.0/24","header":null,"negate":true}]}`
	if string(encoded) != want {
		t.Fatalf("%s", encoded)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if again := stored(t, decoded, 4); !reflect.DeepEqual(again, component) {
		t.Fatal("not equal after a round trip")
	}
	if component.Name() != "Block the admin area" || component.Description() != "Nobody outside the office opens /admin." ||
		component.Match() != enums.ComponentMatchAll || component.Action() != enums.ComponentActionDeny || len(component.Conditions()) != 2 {
		t.Fatal("accessors")
	}
	ip := component.Conditions()[1]
	if ip.Field() != enums.ConditionFieldIP || ip.Operator() != enums.ConditionOperatorInRange || ip.Value() != "192.0.2.0/24" || ip.Header() != "" || !ip.Negate() {
		t.Fatal("condition accessors")
	}
}

// Go: a header condition is stored with its header name.
func TestStoresTheHeaderName(t *testing.T) {
	c := condition(t, enums.ConditionFieldHeader, enums.ConditionOperatorPresent, "", "X-Key", false)
	if d := c.Data(); d.Header == nil || *d.Header != "X-Key" {
		t.Fatal(d)
	}
}

// Go only: the stored conditions are PHP's json_encode(...,
// JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE) bytes only through an
// encoder that leaves "<", ">" and "&" alone; json.Marshal escapes them.
func TestStoredJSONMatchesPHPOnlyWithoutHTMLEscaping(t *testing.T) {
	c := condition(t, enums.ConditionFieldUserAgent, enums.ConditionOperatorContains, "<script>&/é", "", false)
	php := `{"field":"user_agent","operator":"contains","value":"<script>&/é","header":null,"negate":false}`

	marshalled, err := json.Marshal(c.Data())
	if err != nil {
		t.Fatal(err)
	}
	if string(marshalled) == php {
		t.Fatal("json.Marshal no longer escapes HTML")
	}
	var buf strings.Builder
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(c.Data()); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSuffix(buf.String(), "\n"); got != php {
		t.Fatalf("%s", got)
	}
}

// PHP ComponentTest: "describes itself as a custom stage checked in memory"
func TestDescribesItselfAsACustomStageCheckedInMemory(t *testing.T) {
	stage, err := stored(t, definition(map[string]any{"action": "challenge"}), 2).Describe()
	if err != nil {
		t.Fatal(err)
	}
	if stage.ID != "component:2" || stage.Name != "Block the admin area" || stage.Kind != enums.StageKindCustom ||
		!reflect.DeepEqual(stage.Verdicts, []enums.Action{enums.ActionChallenge}) || stage.Cost != enums.StageCostMemory {
		t.Fatalf("%+v", stage)
	}
	if valid, err := inspection.NewStageDescription(stage); err != nil || !reflect.DeepEqual(valid, stage) {
		t.Fatal(err)
	}
}

// PHP ComponentTest: "has no stage id before it is stored"
func TestHasNoStageIDBeforeItIsStored(t *testing.T) {
	c, err := components.FromValues(definition(nil))
	if err != nil {
		t.Fatal(err)
	}
	const message = "A component has no stage id before it is stored."
	if _, err := c.StageID(); !errors.Is(err, components.ErrNoStageID) || err.Error() != message {
		t.Fatal(err)
	}
	if _, err := c.Describe(); !errors.Is(err, components.ErrNoStageID) || err.Error() != message {
		t.Fatal(err)
	}
}

// PHP ComponentTest: "reads the component id from a stage id"
func TestReadsTheComponentIDFromAStageID(t *testing.T) {
	if id, ok := components.IDOf("component:12"); !ok || id != 12 {
		t.Fatal(id, ok)
	}
	for _, s := range []string{"component:0", "component:x", "ip", "component:1234567890123456789"} {
		if _, ok := components.IDOf(s); ok {
			t.Fatal(s)
		}
	}
	if id, ok := components.IDOf("component:123456789012345678"); !ok || id != 123456789012345678 {
		t.Fatal(id)
	}
}

// PHP ComponentTest: "refuses a definition that does not fit, naming the field"
func TestRefusesADefinitionThatDoesNotFitNamingTheField(t *testing.T) {
	cond := func(fields map[string]any) map[string]any { return map[string]any{"conditions": []any{fields}} }
	many := make([]any, 21)
	for i := range many {
		many[i] = map[string]any{"field": "method", "operator": "equals", "value": "GET"}
	}
	cases := []struct {
		name      string
		overrides map[string]any
		field     string
	}{
		{"no name", map[string]any{"name": " "}, "name"},
		{"a name that is not text", map[string]any{"name": 5.0}, "name"},
		{"a name too long", map[string]any{"name": strings.Repeat("a", 101)}, "name"},
		{"a name on two lines", map[string]any{"name": "a\nb"}, "name"},
		{"a description that is not text", map[string]any{"description": []any{}}, "description"},
		{"a description too long", map[string]any{"description": strings.Repeat("a", 501)}, "description"},
		{"a description with a control character", map[string]any{"description": "a\x07"}, "description"},
		{"no match", map[string]any{"match": "some"}, "match"},
		{"no action", map[string]any{"action": "queue"}, "action"},
		{"no conditions", map[string]any{"conditions": []any{}}, "conditions"},
		{"conditions not a list", map[string]any{"conditions": map[string]any{"a": []any{}}}, "conditions"},
		{"too many conditions", map[string]any{"conditions": many}, "conditions"},
		{"a condition that is not an array", map[string]any{"conditions": []any{"x"}}, "conditions.0.field"},
		{"an unknown field", cond(map[string]any{"field": "cookie", "operator": "equals", "value": "a"}), "conditions.0.field"},
		{"an unknown operator", cond(map[string]any{"field": "path", "operator": "regex", "value": "/a"}), "conditions.0.operator"},
		{"an operator the field does not take", cond(map[string]any{"field": "ip", "operator": "equals", "value": "192.0.2.1"}), "conditions.0.operator"},
		{"a value that is not text", cond(map[string]any{"field": "path", "operator": "equals", "value": 1.0}), "conditions.0.value"},
		{"a blank value", cond(map[string]any{"field": "path", "operator": "equals", "value": " "}), "conditions.0.value"},
		{"a value too long", cond(map[string]any{"field": "path", "operator": "equals", "value": "/" + strings.Repeat("a", 512)}), "conditions.0.value"},
		{"a value with a control character", cond(map[string]any{"field": "user_agent", "operator": "contains", "value": "bot\x00"}), "conditions.0.value"},
		{"a path without a slash", cond(map[string]any{"field": "path", "operator": "prefix", "value": "admin"}), "conditions.0.value"},
		{"a path with a trailing slash", cond(map[string]any{"field": "path", "operator": "equals", "value": "/admin/"}), "conditions.0.value"},
		{"a path with a doubled slash", cond(map[string]any{"field": "path", "operator": "prefix", "value": "//admin"}), "conditions.0.value"},
		{"a path with a dot segment", cond(map[string]any{"field": "path", "operator": "prefix", "value": "/x/../admin"}), "conditions.0.value"},
		{"a path percent-encoded", cond(map[string]any{"field": "path", "operator": "glob", "value": "/%61dmin/*"}), "conditions.0.value"},
		{"a pattern with too many stars", cond(map[string]any{"field": "path", "operator": "glob", "value": "/" + strings.Repeat("*a", 9)}), "conditions.0.value"},
		{"a method not known", cond(map[string]any{"field": "method", "operator": "equals", "value": "get"}), "conditions.0.value"},
		{"an address that is not one", cond(map[string]any{"field": "ip", "operator": "in_range", "value": "192.0.2.300"}), "conditions.0.value"},
		{"a header without a name", cond(map[string]any{"field": "header", "operator": "present"}), "conditions.0.header"},
		{"a header name that is not text", cond(map[string]any{"field": "header", "operator": "present", "header": 5.0}), "conditions.0.header"},
		{"a header name with a space", cond(map[string]any{"field": "header", "operator": "present", "header": "X Key"}), "conditions.0.header"},
		{"a header name on another field", cond(map[string]any{"field": "path", "operator": "prefix", "value": "/", "header": "X-Key"}), "conditions.0.header"},
		{`a value for "present"`, cond(map[string]any{"field": "header", "operator": "present", "header": "X-Key", "value": "a"}), "conditions.0.value"},
		{"negate that is not a boolean", cond(map[string]any{"field": "method", "operator": "equals", "value": "GET", "negate": "yes"}), "conditions.0.negate"},
		// Go: a missing name, and a missing value for an operator that takes one.
		{"a name missing", map[string]any{"name": nil}, "name"},
		{"a value missing", cond(map[string]any{"field": "path", "operator": "equals", "value": nil}), "conditions.0.value"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data := definition(c.overrides)
			for k, v := range c.overrides {
				if v == nil {
					delete(data, k)
				}
			}
			_, err := components.FromValues(data)
			var invalid *components.InvalidComponentError
			if !errors.As(err, &invalid) || invalid.Field != c.field || !errors.Is(err, components.ErrInvalidComponent) {
				t.Fatalf("%v", err)
			}
		})
	}
}

// Go: the error keeps its cause, and a condition's error stays reachable
// under its new field.
func TestKeepsTheCauseOfARefusal(t *testing.T) {
	_, err := components.NewCondition(enums.ConditionFieldIP, enums.ConditionOperatorInRange, "nope", "", false)
	if !errors.Is(err, ipnet.ErrInvalidRange) || err.Error() != `"nope" is not a valid IP address or CIDR range.` {
		t.Fatal(err)
	}
	var invalid *components.InvalidComponentError
	errors.As(err, &invalid)
	under := invalid.Under("conditions.3")
	if under.Field != "conditions.3.value" || under.Error() != err.Error() || !errors.Is(under, ipnet.ErrInvalidRange) {
		t.Fatal(under)
	}
	if bare := (&components.InvalidComponentError{Message: "m"}).Under("conditions"); bare.Field != "conditions" {
		t.Fatal(bare.Field)
	}
}

// Go: NewComponent checks the match and the action, which a Go caller can
// give any value of.
func TestRefusesAnUnknownMatchOrAction(t *testing.T) {
	conditions := []*components.Condition{condition(t, enums.ConditionFieldMethod, enums.ConditionOperatorEquals, "GET", "", false)}
	if _, err := components.NewComponent("n", "", "some", enums.ComponentActionDeny, conditions); err == nil {
		t.Fatal("match")
	}
	if _, err := components.NewComponent("n", "", enums.ComponentMatchAll, "queue", conditions); err == nil {
		t.Fatal("action")
	}
	if _, err := components.NewComponent("n", "tab\there\nand a line", enums.ComponentMatchAll, enums.ComponentActionDeny, conditions); err != nil {
		t.Fatal(err)
	}
}

// PHP ComponentTest: "says how to write a path the application sees"
func TestSaysHowToWriteAPathTheApplicationSees(t *testing.T) {
	_, err := components.FromValues(definition(map[string]any{"conditions": []any{
		map[string]any{"field": "path", "operator": "prefix", "value": "/%61dmin//users/"},
	}}))
	if err == nil || !strings.Contains(err.Error(), `trailing "/": /admin/users`) {
		t.Fatal(err)
	}
}

// PHP ComponentTest: "refuses an id that is not positive"
func TestRefusesAnIDThatIsNotPositive(t *testing.T) {
	c, err := components.FromValues(definition(nil))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.WithID(0); err == nil || !strings.Contains(err.Error(), "positive") {
		t.Fatal(err)
	}
}

// PHP ComponentTest: "matches each field by its operator"
func TestMatchesEachFieldByItsOperator(t *testing.T) {
	const (
		path   = enums.ConditionFieldPath
		method = enums.ConditionFieldMethod
		header = enums.ConditionFieldHeader
		ua     = enums.ConditionFieldUserAgent
		ip     = enums.ConditionFieldIP
		equals = enums.ConditionOperatorEquals
		prefix = enums.ConditionOperatorPrefix
		globOp = enums.ConditionOperatorGlob
		has    = enums.ConditionOperatorContains
		sent   = enums.ConditionOperatorPresent
		in     = enums.ConditionOperatorInRange
	)
	type cond struct {
		field         enums.ConditionField
		operator      enums.ConditionOperator
		value, header string
	}
	type vp = inspection.VisitorParams
	cases := []struct {
		name    string
		c       cond
		v       vp
		matches bool
	}{
		{"path equals", cond{path, equals, "/login", ""}, vp{Path: "/login"}, true},
		{"path equals is case-sensitive", cond{path, equals, "/login", ""}, vp{Path: "/Login"}, false},
		{"path equals ignores a trailing slash", cond{path, equals, "/login", ""}, vp{Path: "/login/"}, true},
		{"path prefix", cond{path, prefix, "/api", ""}, vp{Path: "/api/v1/users"}, true},
		{"path prefix, the path itself", cond{path, prefix, "/webhooks", ""}, vp{Path: "/webhooks"}, true},
		{"path prefix stops at a segment", cond{path, prefix, "/webhooks", ""}, vp{Path: "/webhooksevil"}, false},
		{"path prefix, the root", cond{path, prefix, "/", ""}, vp{Path: "/anything"}, true},
		{"path prefix, another path", cond{path, prefix, "/api", ""}, vp{Path: "/apix"}, false},
		{"path prefix, percent-encoded", cond{path, prefix, "/admin", ""}, vp{Path: "/%61dmin/users"}, true},
		{"path prefix, doubled slashes", cond{path, prefix, "/admin", ""}, vp{Path: "//admin"}, true},
		{"path prefix, dot segments", cond{path, prefix, "/admin", ""}, vp{Path: "/x/../admin"}, true},
		{"path prefix, trailing slash", cond{path, prefix, "/admin", ""}, vp{Path: "/admin/"}, true},
		{"path glob, percent-encoded", cond{path, globOp, "/wp-*.php", ""}, vp{Path: "/wp-login%2Ephp"}, true},
		{"path glob", cond{path, globOp, "/wp-*.php", ""}, vp{Path: "/wp-login.php"}, true},
		{"path glob, no match", cond{path, globOp, "/wp-*.php", ""}, vp{Path: "/wp-login.php5"}, false},
		{"method", cond{method, equals, "POST", ""}, vp{Method: "post"}, true},
		{"method, another", cond{method, equals, "POST", ""}, vp{Method: "GET"}, false},
		{"GET also matches HEAD", cond{method, equals, "GET", ""}, vp{Method: "HEAD"}, true},
		{"HEAD does not match GET", cond{method, equals, "HEAD", ""}, vp{Method: "GET"}, false},
		{"header present", cond{header, sent, "", "X-Api-Key"}, vp{Headers: map[string]string{"x-api-key": "k"}}, true},
		{"header blank is not present", cond{header, sent, "", "X-Api-Key"}, vp{Headers: map[string]string{"X-Api-Key": " "}}, false},
		{"header missing is not present", cond{header, sent, "", "X-Api-Key"}, vp{}, false},
		{"header equals", cond{header, equals, "yes", "X-Test"}, vp{Headers: map[string]string{"X-Test": "yes"}}, true},
		{"header equals is exact", cond{header, equals, "yes", "X-Test"}, vp{Headers: map[string]string{"X-Test": "Yes"}}, false},
		{"header equals, missing", cond{header, equals, "yes", "X-Test"}, vp{}, false},
		{"header contains", cond{header, has, "sqlmap", "X-Scanner"}, vp{Headers: map[string]string{"X-Scanner": "SQLMap/1.8"}}, true},
		{"header contains, missing", cond{header, has, "sqlmap", "X-Scanner"}, vp{}, false},
		{"user agent contains", cond{ua, has, "python-requests", ""}, vp{UserAgent: "Python-Requests/2.31"}, true},
		{"user agent equals", cond{ua, equals, "curl/8.0", ""}, vp{UserAgent: "CURL/8.0"}, true},
		{"user agent equals, another", cond{ua, equals, "curl/8.0", ""}, vp{UserAgent: "curl/8.0.1"}, false},
		{"ip in a range", cond{ip, in, "2001:db8::/32", ""}, vp{IP: "2001:db8::1"}, true},
		{"ip outside a range", cond{ip, in, "2001:db8::/32", ""}, vp{IP: "192.0.2.1"}, false},
		{"ip one address", cond{ip, in, "192.0.2.1", ""}, vp{IP: "192.0.2.1"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := visitor(t, c.v)
			plain := condition(t, c.c.field, c.c.operator, c.c.value, c.c.header, false)
			negated := condition(t, c.c.field, c.c.operator, c.c.value, c.c.header, true)
			if plain.Matches(v) != c.matches || negated.Matches(v) != !c.matches {
				t.Fatal("mismatch")
			}
		})
	}
}

// PHP ComponentTest: "needs every condition, or any"
func TestNeedsEveryConditionOrAny(t *testing.T) {
	cases := []struct {
		name         string
		match        enums.ComponentMatch
		path, method string
		matches      bool
	}{
		{"all, both hold", enums.ComponentMatchAll, "/api/x", "POST", true},
		{"all, one holds", enums.ComponentMatchAll, "/api/x", "GET", false},
		{"any, one holds", enums.ComponentMatchAny, "/home", "POST", true},
		{"any, none holds", enums.ComponentMatchAny, "/home", "GET", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			component, err := components.NewComponent("API writes", "", c.match, enums.ComponentActionDeny, []*components.Condition{
				condition(t, enums.ConditionFieldPath, enums.ConditionOperatorPrefix, "/api", "", false),
				condition(t, enums.ConditionFieldMethod, enums.ConditionOperatorEquals, "POST", "", false),
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := component.Matches(visitor(t, inspection.VisitorParams{Method: c.method, Path: c.path})); got != c.matches {
				t.Fatal(got)
			}
		})
	}
}

// PHP ComponentTest: `reads a path with "//", "." or ".." the safe way for what it does`
func TestReadsAPathTheSafeWayForWhatItDoes(t *testing.T) {
	prefix := func(t *testing.T, value string, negate bool) *components.Condition {
		return condition(t, enums.ConditionFieldPath, enums.ConditionOperatorPrefix, value, "", negate)
	}
	equals := func(t *testing.T, value string) *components.Condition {
		return condition(t, enums.ConditionFieldPath, enums.ConditionOperatorEquals, value, "", false)
	}
	post := func(t *testing.T) *components.Condition {
		return condition(t, enums.ConditionFieldMethod, enums.ConditionOperatorEquals, "POST", "", false)
	}
	allow, deny, challenge := enums.ComponentActionAllow, enums.ComponentActionDeny, enums.ComponentActionChallenge
	cases := []struct {
		name         string
		action       enums.ComponentAction
		conditions   func(t *testing.T) []*components.Condition
		method, path string
		matches      bool
	}{
		{"an allow, its own path", allow, func(t *testing.T) []*components.Condition {
			return []*components.Condition{prefix(t, "/webhooks", false)}
		}, "POST", "/webhooks/github", true},
		{"an allow, borrowed through ..", allow, func(t *testing.T) []*components.Condition {
			return []*components.Condition{prefix(t, "/webhooks", false)}
		}, "POST", "/x/../webhooks", false},
		{"an allow, left through ..", allow, func(t *testing.T) []*components.Condition {
			return []*components.Condition{prefix(t, "/webhooks", false)}
		}, "POST", "/webhooks/../admin", false},
		{"an allow, borrowed through //", allow, func(t *testing.T) []*components.Condition {
			return []*components.Condition{equals(t, "/webhooks/github")}
		}, "POST", "/webhooks//github", false},
		{"an allow, a dot segment inside its own path", allow, func(t *testing.T) []*components.Condition {
			return []*components.Condition{prefix(t, "/webhooks", false)}
		}, "POST", "/webhooks/./github", true},
		{"an allow, encoded only", allow, func(t *testing.T) []*components.Condition {
			return []*components.Condition{prefix(t, "/webhooks", false)}
		}, "POST", "/%77ebhooks/github", true},
		{"an allow, a trailing slash", allow, func(t *testing.T) []*components.Condition {
			return []*components.Condition{prefix(t, "/webhooks", false)}
		}, "POST", "/webhooks//", true},
		{"an allow, a leading //", allow, func(t *testing.T) []*components.Condition {
			return []*components.Condition{prefix(t, "/webhooks", false)}
		}, "POST", "//webhooks", false},
		{"an allow, an encoded trailing /", allow, func(t *testing.T) []*components.Condition {
			return []*components.Condition{prefix(t, "/webhooks", false)}
		}, "POST", "/webhooks%2F", false},
		{"an allow, an encoded leading /", allow, func(t *testing.T) []*components.Condition {
			return []*components.Condition{prefix(t, "/webhooks", false)}
		}, "POST", "/%2Fwebhooks", false},
		{"an allow, an empty segment below it", allow, func(t *testing.T) []*components.Condition {
			return []*components.Condition{prefix(t, "/webhooks", false)}
		}, "POST", "/webhooks//github", false},
		{"a deny, an encoded trailing /", deny, func(t *testing.T) []*components.Condition { return []*components.Condition{prefix(t, "/admin", false)} }, "GET", "/admin%2F", true},
		{"a deny, a leading //", deny, func(t *testing.T) []*components.Condition { return []*components.Condition{prefix(t, "/admin", false)} }, "GET", "//admin", true},
		{"an allow, a negated path dodged through ..", allow, func(t *testing.T) []*components.Condition { return []*components.Condition{prefix(t, "/admin", true)} }, "GET", "/admin/../home", false},
		{"a deny, its own path", deny, func(t *testing.T) []*components.Condition { return []*components.Condition{prefix(t, "/admin", false)} }, "GET", "/admin", true},
		{"a deny, reached through ..", deny, func(t *testing.T) []*components.Condition { return []*components.Condition{prefix(t, "/admin", false)} }, "GET", "/x/../admin", true},
		{"a deny, routed past ..", deny, func(t *testing.T) []*components.Condition { return []*components.Condition{prefix(t, "/admin", false)} }, "GET", "/admin/../home", true},
		{"a deny, another path", deny, func(t *testing.T) []*components.Condition { return []*components.Condition{prefix(t, "/admin", false)} }, "GET", "/x/../home", false},
		{"a challenge, reached through //", challenge, func(t *testing.T) []*components.Condition { return []*components.Condition{equals(t, "/login")} }, "GET", "/x//../login", true},
		{"a deny on POST and not /api, dodged through ..", deny, func(t *testing.T) []*components.Condition {
			return []*components.Condition{post(t), prefix(t, "/api", true)}
		}, "POST", "/login/../api", true},
		{"a deny on POST and not /api, the API itself", deny, func(t *testing.T) []*components.Condition {
			return []*components.Condition{post(t), prefix(t, "/api", true)}
		}, "POST", "/api/orders", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			component, err := components.NewComponent("Paths", "", enums.ComponentMatchAll, c.action, c.conditions(t))
			if err != nil {
				t.Fatal(err)
			}
			if got := component.Matches(visitor(t, inspection.VisitorParams{Method: c.method, Path: c.path})); got != c.matches {
				t.Fatal(got)
			}
		})
	}
}

// PHP ComponentTest: "gives the component action as a verdict with its name, or passes"
func TestGivesTheComponentActionAsAVerdictWithItsNameOrPasses(t *testing.T) {
	cases := []struct {
		action  enums.ComponentAction
		verdict enums.Action
	}{
		{enums.ComponentActionAllow, enums.ActionAllow},
		{enums.ComponentActionDeny, enums.ActionDeny},
		{enums.ComponentActionChallenge, enums.ActionChallenge},
	}
	ctx := context.Background()
	for _, c := range cases {
		t.Run(string(c.action), func(t *testing.T) {
			component, err := components.NewComponent("Probe paths", "", enums.ComponentMatchAny, c.action, []*components.Condition{
				condition(t, enums.ConditionFieldPath, enums.ConditionOperatorGlob, "/.env*", "", false),
			})
			if err != nil {
				t.Fatal(err)
			}
			stage := components.NewStage(component)
			if stage.Component() != component {
				t.Fatal("component")
			}
			given, err := stage.Inspect(ctx, visitor(t, inspection.VisitorParams{Path: "/.env.backup"}))
			if err != nil || given == nil || given.Action() != c.verdict || given.Reason() != enums.ReasonCustomRule || given.Detail() != "Probe paths" {
				t.Fatalf("%v %v", given, err)
			}
			if passed, err := stage.Inspect(ctx, visitor(t, inspection.VisitorParams{Path: "/home"})); passed != nil || err != nil {
				t.Fatal(passed, err)
			}
		})
	}
}

// PHP ComponentTest: "matches a glob with stars for any run of characters"
// (and CoverageEdgesTest: "Glob::matches returns false when a middle
// segment is missing")
func TestMatchesAGlobWithStarsForAnyRunOfCharacters(t *testing.T) {
	cases := []struct {
		pattern, subject string
		matches          bool
	}{
		{"/a", "/a", true},
		{"/a", "/b", false},
		{"*", "", true},
		{"/*", "/x/y/z", true},
		{"/api/*/users", "/api/v1/users", true},
		{"/api/*/users", "/api/v1/users/2", false},
		{"/a*b*c", "/abc", true},
		{"/a*b*c", "/aXbYc", true},
		{"/a*b*c", "/acb", false},
		{"/a**b", "/ab", true},
		{"/ab*ba", "/aba", false},
		{"/x*", "/", false},
		{"*.php", "/index.php", true},
		{"/a*a*a*a*a*a*a*b", "/" + strings.Repeat("a", 5000), false},
		{"a*b*c", "aXc", false},
		{"a*b*c", "axbxc", true},
	}
	for _, c := range cases {
		if got := glob.Matches(c.pattern, c.subject); got != c.matches {
			t.Errorf("Matches(%q, %.20q) = %v", c.pattern, c.subject, got)
		}
	}
}

// PHP ComponentTest: "stays fast on a long path whatever the pattern"
func TestStaysFastOnALongPathWhateverThePattern(t *testing.T) {
	subject := "/" + strings.Repeat("a", 8000)
	start := time.Now()
	for range 100 {
		glob.Matches("/*a*a*a*a*a*a*a*b", subject)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatal(elapsed)
	}
}

// Go only: ConditionFromValues reads one condition on its own, as
// FromValues reads each of a component's.
func TestConditionFromValuesReadsOneCondition(t *testing.T) {
	c, err := components.ConditionFromValues(map[string]any{"field": "path", "operator": "prefix", "value": "/admin"})
	if err != nil || c.Field() != enums.ConditionFieldPath || c.Value() != "/admin" {
		t.Fatal(c, err)
	}
	var invalid *components.InvalidComponentError
	c, err = components.ConditionFromValues(map[string]any{"field": "path", "operator": "prefix", "value": "admin"})
	if c != nil || !errors.As(err, &invalid) || invalid.Field != "value" || err.Error() != `A path starts with "/".` {
		t.Fatal(c, err)
	}
}
