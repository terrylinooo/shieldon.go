package panel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/auth"
)

// The golden cases of contracts/panel/cases, replayed against the port
// (README "Replaying the cases"): every case whose steps call only
// operations the panel serves (the operations table), each on a freshly
// loaded seed at its now, its actor signed in through the API, compared
// as the README says and held to openapi.json.

type contractStep struct {
	OperationID string            `json:"operationId"`
	Advance     int64             `json:"advance"`
	Repeat      int               `json:"repeat"`
	Capture     map[string]string `json:"capture"`
	Request     struct {
		Method  string            `json:"method"`
		Path    string            `json:"path"`
		Query   map[string]string `json:"query"`
		Headers map[string]string `json:"headers"`
		Body    json.RawMessage   `json:"body"`
		CSRF    *bool             `json:"csrf"`
	} `json:"request"`
	Expected struct {
		Status  int               `json:"status"`
		Headers map[string]string `json:"headers"`
		Body    json.RawMessage   `json:"body"`
		HTML    *struct {
			Bootstrap json.RawMessage `json:"bootstrap"`
		} `json:"html"`
		Bytes *struct {
			SHA256 string `json:"sha256"`
			Length int    `json:"length"`
		} `json:"bytes"`
		Empty bool `json:"empty"`
	} `json:"expected"`
}

type contractCase struct {
	OperationID string `json:"operationId"`
	Actor       struct {
		User *string `json:"user"`
		Sudo *bool   `json:"sudo"`
	} `json:"actor"`
	Steps []contractStep `json:"steps"`
}

// laterCases are the cases of operations this stage serves that also
// call one a later stage serves, with that one: until it lands, only the
// steps before the first such call are replayed (and compared), the rest
// is skipped. Any other case of a served operation that cannot be
// replayed fails the test.
var laterCases = map[string]string{
	"confirmPassword.json":            "createUser",
	"disableTwoFactor--required.json": "updateTwoFactorPolicy",
}

// inScopeCases is how many cases this stage replays whole.
const inScopeCases = 193

// prefixCases is how many of laterCases have steps before their first
// later-stage call, replayed up to it (disableTwoFactor--required starts
// with one).
const prefixCases = 1

// screens are the page cases (getShellPage--screen-{page}) of this stage's
// pages, which must be among them; another page's waits for that page's
// API, and is skipped with it.
var screens = []string{
	"getLoginPage--screen-login.json", "getShellPage--screen-account.json",
	"getShellHome--screen-dashboard.json", "getShellPage--screen-rules.json",
	"getShellPage--screen-logs.json", "getShellPage--screen-audit.json", "getShellPage--screen-users.json",
	"getShellPage--screen-settings.json", "getShellPage--screen-system.json", "getShellPage--screen-edge.json",
	"getShellPage--screen-edge-blocklist.json", "getShellPage--screen-edge-ranges.json", "getShellPage--screen-components.json",
}

// openAPI is contracts/panel/openapi.json, decoded with json.Number.
type openAPI struct {
	schemaDoc
	operations map[string]map[string]any // by operationId
	methods    map[string][2]string      // operationId: method, path
}

func readOpenAPI(t testing.TB) openAPI {
	t.Helper()
	var raw json.RawMessage
	readJSON(t, filepath.Join(contractDir, "openapi.json"), &raw)
	root := decodeNumbers(t, raw).(map[string]any)
	doc := openAPI{schemaDoc: schemaDoc{root: root}, operations: map[string]map[string]any{}, methods: map[string][2]string{}}
	for path, item := range root["paths"].(map[string]any) {
		for method, op := range item.(map[string]any) {
			o := op.(map[string]any)
			id := o["operationId"].(string)
			doc.operations[id] = o
			doc.methods[id] = [2]string{strings.ToUpper(method), path}
		}
	}
	return doc
}

// check holds an answer to what openapi.json documents for id: a status
// it documents, and a body that fits the schema given for it (an HTML
// shell's bootstrap, ShellBootstrap).
func (d openAPI) check(t *testing.T, where, id string, w *httptest.ResponseRecorder, bootstrap []byte) {
	t.Helper()
	responses := d.operations[id]["responses"].(map[string]any)
	r, ok := responses[strconv.Itoa(w.Code)].(map[string]any)
	if !ok {
		t.Errorf("%s: %d is not documented for %s", where, w.Code, id)
		return
	}
	content, _ := d.resolve(r)["content"].(map[string]any)
	var schema map[string]any
	body := w.Body.Bytes()
	switch {
	case bootstrap != nil:
		schema, body = map[string]any{"$ref": "#/components/schemas/ShellBootstrap"}, bootstrap
	case content["application/json"] != nil:
		schema = asSchema(asSchema(content["application/json"])["schema"])
	default:
		return
	}
	if errs := d.errors(decodeNumbers(t, body), schema, "$"); len(errs) > 0 {
		t.Errorf("%s: the answer does not fit openapi.json: %v\n%s", where, errs, body)
	}
}

// replay is one case's client: its cookies, the latest CSRF token and the
// values captured.
type replay struct {
	t        *testing.T
	f        *fixture
	seed     contractSeed
	cookies  map[string]*http.Cookie
	token    string
	captures map[string]any
}

func (rp *replay) send(method, path string, query, headers map[string]string, body []byte, csrf bool) *httptest.ResponseRecorder {
	target := "http://localhost/shieldon" + path
	if len(query) > 0 {
		values := url.Values{}
		for name, value := range query {
			values.Set(name, value)
		}
		target += "?" + values.Encode()
	}
	r := httptest.NewRequest(method, target, bytes.NewReader(body))
	r.RemoteAddr = rp.seed.Client.IP + ":40000"
	r.Header.Set("User-Agent", rp.seed.Client.UserAgent)
	if strings.HasPrefix(path, "/api/") {
		r.Header.Set("Accept", "application/json")
		r.Header.Set("X-Requested-With", "XMLHttpRequest")
	} else {
		r.Header.Set("Accept", "text/html,application/xhtml+xml")
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet && csrf {
		r.Header.Set("X-CSRF-TOKEN", rp.token)
	}
	for name, value := range headers {
		r.Header.Set(name, value)
	}
	for _, cookie := range rp.cookies {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	rp.f.panel.ServeHTTP(w, r)
	for _, cookie := range w.Result().Cookies() {
		rp.cookies[cookie.Name] = cookie
	}
	// The latest CSRF token: the shell's, or a JSON answer's csrf_token.
	var token struct {
		Shell *string `json:"csrfToken"`
		API   *string `json:"csrf_token"`
	}
	if m := configPattern.FindSubmatch(w.Body.Bytes()); m != nil {
		_ = json.Unmarshal(m[1], &token)
	} else {
		_ = json.Unmarshal(w.Body.Bytes(), &token)
	}
	for _, t := range []*string{token.Shell, token.API} {
		if t != nil {
			rp.token = *t
		}
	}
	return w
}

func (rp *replay) call(method, path string, body any) *httptest.ResponseRecorder {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	return rp.send(method, path, nil, nil, data, true)
}

// signIn is the actor's sign-in (README "The actor"): the guest's session,
// then the password and, when asked, the TOTP code at the clock's time;
// 20 minutes before now without sudo mode.
func (rp *replay) signIn(c contractCase) {
	rp.t.Helper()
	if c.Actor.Sudo != nil && !*c.Actor.Sudo {
		rp.f.clock.Set(rp.seed.Now.Add(-20 * time.Minute))
		defer rp.f.clock.Set(rp.seed.Now)
	}
	rp.call(http.MethodGet, "/api/auth/session", nil)
	if c.Actor.User == nil {
		return
	}
	i := slices.IndexFunc(rp.seed.Users, func(u seedUser) bool { return u.Username == *c.Actor.User })
	user := rp.seed.Users[i]
	w := rp.call(http.MethodPost, "/api/auth/login", map[string]string{"username": user.Username, "password": user.Password})
	var state struct {
		State string `json:"state"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &state)
	if state.State == "two_factor" {
		code, _ := auth.TOTPCode(user.TwoFactor.Secret, rp.f.clock.Now().Unix())
		w = rp.call(http.MethodPost, "/api/auth/two-factor", map[string]string{"code": code})
	}
	if w.Code != http.StatusOK {
		rp.t.Fatalf("signing in as %s: %d %s", user.Username, w.Code, w.Body)
	}
}

// fill replaces the placeholders of a request's body: <capture:name> and
// <totp:name> (README "Requests").
func (rp *replay) fill(v any) any {
	switch v := v.(type) {
	case string:
		if name, ok := strings.CutPrefix(v, "<capture:"); ok && strings.HasSuffix(name, ">") {
			return rp.captures[strings.TrimSuffix(name, ">")]
		}
		if name, ok := strings.CutPrefix(v, "<totp:"); ok && strings.HasSuffix(name, ">") {
			secret, _ := rp.captures[strings.TrimSuffix(name, ">")].(string)
			code, _ := auth.TOTPCode(secret, rp.f.clock.Now().Unix())
			return code
		}
	case map[string]any:
		for key, item := range v {
			v[key] = rp.fill(item)
		}
	case []any:
		for i, item := range v {
			v[i] = rp.fill(item)
		}
	}
	return v
}

// capture keeps values of an answer for the later steps: a dot path into
// the body.
func (rp *replay) capture(body []byte, paths map[string]string) {
	if len(paths) == 0 {
		return
	}
	var v any
	_ = json.Unmarshal(body, &v)
	for name, path := range paths {
		node := v
		for _, part := range strings.Split(path, ".") {
			switch n := node.(type) {
			case map[string]any:
				node = n[part]
			case []any:
				i, _ := strconv.Atoi(part)
				node = n[i]
			}
		}
		rp.captures[name] = node
	}
}

func TestReplaysTheCasesOfThisStage(t *testing.T) { replayCases(t, memoryStores) }

// The cases again, on the SQL stores (over SQLite: sqlStores).
func TestReplaysTheCasesOnTheSQLStores(t *testing.T) { replayCases(t, sqlStores) }

func replayCases(t *testing.T, stores storesFunc) {
	seed := readSeed(t)
	doc := readOpenAPI(t)
	served := map[string]bool{}
	for _, op := range operations {
		served[op.ID] = true
	}
	files, _ := filepath.Glob(filepath.Join(contractDir, "cases", "*.json"))
	var later []string
	replayed, prefixed := 0, 0
	for _, file := range files {
		name := filepath.Base(file)
		var c contractCase
		readJSON(t, file, &c)
		var missing []string
		for _, step := range c.Steps {
			if !served[step.OperationID] && !slices.Contains(missing, step.OperationID) {
				missing = append(missing, step.OperationID)
			}
		}
		if len(missing) > 0 {
			later = append(later, name)
			if slices.Contains(screens, name) {
				t.Errorf("%s, a page of this stage, is skipped: it needs %v", name, missing)
			}
			screen := strings.Contains(name, "--screen-")
			if served[c.OperationID] && !screen && laterCases[name] != strings.Join(missing, ",") {
				t.Errorf("%s: a case of %s, which this stage serves, is skipped: it needs %v", name, c.OperationID, missing)
			}
			if _, listed := laterCases[name]; listed {
				first := slices.IndexFunc(c.Steps, func(step contractStep) bool { return !served[step.OperationID] })
				if first > 0 {
					prefixed++
					prefix := c
					prefix.Steps = c.Steps[:first]
					t.Run(name+"/prefix", func(t *testing.T) { replayCase(t, seed, stores, doc, prefix) })
				}
			}
			continue
		}
		if _, listed := laterCases[name]; listed {
			t.Errorf("%s is replayable now: take it out of laterCases", name)
		}
		replayed++
		t.Run(name, func(t *testing.T) { replayCase(t, seed, stores, doc, c) })
	}
	t.Logf("replayed %d of %d cases; skipped %d that need a later stage's operations, of them these of an operation served here (their leading steps replayed: %d): %v",
		replayed, len(files), len(later), prefixed, laterList())
	if testing.Verbose() {
		t.Logf("skipped: %v", later)
	}
	if replayed != inScopeCases {
		t.Errorf("replayed %d cases, not %d", replayed, inScopeCases)
	}
	if prefixed != prefixCases {
		t.Errorf("replayed the leading steps of %d cases, not %d", prefixed, prefixCases)
	}
}

func laterList() []string {
	list := make([]string, 0, len(laterCases))
	for name, needs := range laterCases {
		list = append(list, name+" (needs "+needs+")")
	}
	sort.Strings(list)
	return list
}

func replayCase(t *testing.T, seed contractSeed, stores storesFunc, doc openAPI, c contractCase) {
	rp := &replay{t: t, f: seededOn(t, seed, stores), seed: seed, cookies: map[string]*http.Cookie{}, captures: map[string]any{}}
	rp.signIn(c)
	for i, step := range c.Steps {
		if step.Advance > 0 {
			rp.f.clock.Advance(time.Duration(step.Advance) * time.Second)
		}
		var body []byte
		if len(step.Request.Body) > 0 {
			var v any
			_ = json.Unmarshal(step.Request.Body, &v)
			body, _ = json.Marshal(rp.fill(v))
		}
		csrf := step.Request.CSRF == nil || *step.Request.CSRF
		for n := range max(1, step.Repeat) {
			where := fmt.Sprintf("step %d.%d (%s %s)", i, n, step.Request.Method, step.Request.Path)
			w := rp.send(step.Request.Method, step.Request.Path, step.Request.Query, step.Request.Headers, body, csrf)
			compareStep(t, where, doc, step, w)
			rp.capture(w.Body.Bytes(), step.Capture)
		}
	}
}

func compareStep(t *testing.T, where string, doc openAPI, step contractStep, w *httptest.ResponseRecorder) {
	t.Helper()
	e := step.Expected
	if w.Code != e.Status {
		t.Fatalf("%s: status %d, want %d: %s", where, w.Code, e.Status, w.Body)
	}
	compareHeaders(t, where, w, e.Headers, len(e.Body) > 0 || e.HTML != nil || e.Bytes != nil)
	var bootstrap []byte
	switch {
	case len(e.Body) > 0:
		matchJSON(t, where, w.Body.Bytes(), e.Body)
	case e.HTML != nil:
		m := configPattern.FindSubmatch(w.Body.Bytes())
		if m == nil {
			t.Fatalf("%s: no bootstrap", where)
		}
		bootstrap = m[1]
		matchJSON(t, where, bootstrap, e.HTML.Bootstrap)
	case e.Bytes != nil:
		sum := sha256.Sum256(w.Body.Bytes())
		if hex.EncodeToString(sum[:]) != e.Bytes.SHA256 || w.Body.Len() != e.Bytes.Length {
			t.Errorf("%s: other bytes", where)
		}
	case e.Empty && w.Body.Len() > 0:
		t.Errorf("%s: a body", where)
	}
	doc.check(t, where, step.OperationID, w, bootstrap)
}

// The operations table holds what openapi.json says of each operation it
// serves: method, path, auth, permission, sudo and route limit (PHP
// PanelContractTest, the routes against the document). The document's
// other operations are a later stage's.
func TestTheOperationsAreTheContracts(t *testing.T) {
	doc := readOpenAPI(t)
	for _, op := range operations {
		o, found := doc.operations[op.ID]
		if !found {
			t.Errorf("%s is not in openapi.json", op.ID)
			continue
		}
		if mp := doc.methods[op.ID]; mp != [2]string{op.Method, op.Path} {
			t.Errorf("%s: %s %s, the document says %v", op.ID, op.Method, op.Path, mp)
		}
		if o["x-shieldon-auth"] != string(op.Auth) || o["x-shieldon-sudo"] != op.Sudo {
			t.Errorf("%s: auth %s sudo %v, the document says %v %v", op.ID, op.Auth, op.Sudo, o["x-shieldon-auth"], o["x-shieldon-sudo"])
		}
		var permission []string
		switch p := o["x-shieldon-permission"].(type) {
		case string:
			permission = []string{p}
		case []any:
			permission = asList(p)
		}
		if !slices.Equal(permission, op.Permission) {
			t.Errorf("%s: permission %v, the document says %v", op.ID, op.Permission, permission)
		}
		var limit *routeLimit
		if l, ok := o["x-shieldon-throttle"].(map[string]any); ok {
			n, _ := l["limit"].(json.Number).Int64()
			m, _ := l["minutes"].(json.Number).Int64()
			limit = &routeLimit{Limit: int(n), Minutes: int(m), Bucket: l["bucket"].(string)}
		}
		if (limit == nil) != (op.Throttle == nil) || (limit != nil && *limit != *op.Throttle) {
			t.Errorf("%s: throttle %v, the document says %v", op.ID, op.Throttle, limit)
		}
	}
	if later := len(doc.operations) - len(operations); later != 32 {
		t.Errorf("%d operations of the document are not served, not 32: update the count as the stages land", later)
	}
}

// comparedHeaders are the headers a case holds (README "What is
// compared").
var comparedHeaders = []string{
	"content-type", "location", "cache-control", "x-robots-tag", "x-content-type-options",
	"x-frame-options", "content-security-policy", "retry-after", "x-ratelimit-limit", "x-ratelimit-remaining",
}

func compareHeaders(t *testing.T, where string, w *httptest.ResponseRecorder, expected map[string]string, hasBody bool) {
	t.Helper()
	h := w.Header()
	shellOrImage := w.Code == 200 && (strings.HasPrefix(h.Get("Content-Type"), "text/html") || strings.HasPrefix(h.Get("Content-Type"), "image/"))
	for _, name := range comparedHeaders {
		values := h.Values(name)
		want, named := expected[name]
		switch {
		case name == "content-type" && (!hasBody || w.Code == http.StatusFound) && !named:
			continue
		case (name == "x-ratelimit-limit" || name == "x-ratelimit-remaining") && w.Code != http.StatusTooManyRequests:
			continue
		case (name == "cache-control" || name == "x-robots-tag" || name == "x-content-type-options") && !shellOrImage:
			continue
		}
		if len(values) == 0 {
			if named {
				t.Errorf("%s: no %s, want %q", where, name, want)
			}
			continue
		}
		got := values[0]
		switch name {
		case "content-type":
			got, _, _ = strings.Cut(strings.ToLower(got), ";")
		case "location":
			got = strings.TrimPrefix(got, "http://localhost")
		case "cache-control":
			parts := strings.Split(got, ",")
			for i := range parts {
				parts[i] = strings.ToLower(strings.TrimSpace(parts[i]))
			}
			sort.Strings(parts)
			got = strings.Join(parts, ", ")
		case "content-security-policy":
			policies := slices.Clone(values)
			for i := range policies {
				policies[i] = strings.TrimSpace(policies[i])
			}
			sort.Strings(policies)
			got = strings.Join(policies, ", ")
		}
		if !named || got != want {
			t.Errorf("%s: %s is %q, want %q (named %v)", where, name, got, want, named)
		}
	}
}

func matchJSON(t *testing.T, where string, got, want []byte) {
	t.Helper()
	if problem := match(decodeNumbers(t, got), ecosystemStages(decodeNumbers(t, want)), "$"); problem != "" {
		t.Errorf("%s: %s\ngot  %s\nwant %s", where, problem, got, want)
	}
}

// ecosystemStages returns want with the description of every pipeline
// stage that is not a component's (a PipelineStage whose source is not
// "panel") taken as any string: the cases record the PHP package's
// wording, which quotes its runtime, and a port answers its own (README,
// "What is compared"; PipelineStage.description is x-shieldon-ecosystem).
// A component's description is the text stored with it, compared as
// recorded.
func ecosystemStages(want any) any {
	switch w := want.(type) {
	case map[string]any:
		_, described := w["described"]
		if source, ok := w["source"].(string); ok && source != "panel" && described {
			if _, ok := w["description"].(string); ok {
				w["description"] = "<any:string>"
			}
		}
		for _, value := range w {
			ecosystemStages(value)
		}
	case []any:
		for _, value := range w {
			ecosystemStages(value)
		}
	}
	return want
}

// match compares an answer with what a case expects, placeholders
// included; it returns what differs, "" for nothing.
func match(got, want any, at string) string {
	if s, ok := want.(string); ok && strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">") {
		kinds, typed := strings.CutPrefix(s[1:len(s)-1], "any:")
		if s == "<any>" || s == "<ecosystem>" {
			return ""
		}
		if typed {
			for _, kind := range strings.Split(kinds, "|") {
				if kind == jsonKind(got) || (kind == "number" && jsonKind(got) == "integer") {
					return ""
				}
			}
			return fmt.Sprintf("%s: %v is not %s", at, got, kinds)
		}
	}
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok || len(g) != len(w) {
			return fmt.Sprintf("%s: %v is not an object with the keys of %v", at, got, w)
		}
		for key, value := range w {
			if _, found := g[key]; !found {
				return fmt.Sprintf("%s: no %s", at, key)
			}
			if problem := match(g[key], value, at+"."+key); problem != "" {
				return problem
			}
		}
		return ""
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return fmt.Sprintf("%s: %v is not a list of %d", at, got, len(w))
		}
		for i := range w {
			if problem := match(g[i], w[i], fmt.Sprintf("%s[%d]", at, i)); problem != "" {
				return problem
			}
		}
		return ""
	}
	if jsonKind(got) != jsonKind(want) || fmt.Sprint(got) != fmt.Sprint(want) {
		return fmt.Sprintf("%s: %v, want %v", at, got, want)
	}
	return ""
}

func jsonKind(v any) string {
	switch v := v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case json.Number:
		if strings.ContainsAny(v.String(), ".eE") {
			return "number"
		}
		return "integer"
	case []any:
		return "array"
	}
	return "object"
}

// A built-in or an app stage's description is the port's own; a
// component's is compared as recorded.
func TestTheReplayTakesAStagesDescriptionAsThePorts(t *testing.T) {
	want := `{"stages":[{"source":"builtin","described":true,"description":"PHP's"},{"source":"panel","described":true,"description":"Stored"}]}`
	for _, c := range []struct {
		got string
		ok  bool
	}{
		{`{"stages":[{"source":"builtin","described":true,"description":"Go's"},{"source":"panel","described":true,"description":"Stored"}]}`, true},
		{`{"stages":[{"source":"builtin","described":true,"description":1},{"source":"panel","described":true,"description":"Stored"}]}`, false},
		{`{"stages":[{"source":"builtin","described":true,"description":"Go's"},{"source":"panel","described":true,"description":"Other"}]}`, false},
	} {
		if ok := match(decodeNumbers(t, []byte(c.got)), ecosystemStages(decodeNumbers(t, []byte(want))), "$") == ""; ok != c.ok {
			t.Errorf("%s: %v", c.got, ok)
		}
	}
}

func TestTheReplayCatchesWhatDiffers(t *testing.T) {
	for _, c := range []struct {
		got, want string
		ok        bool
	}{
		{`{"a":1}`, `{"a":"<any:integer>"}`, true},
		{`{"a":1.5}`, `{"a":"<any:number>"}`, true},
		{`{"a":1}`, `{"a":"<any:number>"}`, true},
		{`{"a":null}`, `{"a":"<any:string|null>"}`, true},
		{`{"a":[1,{}]}`, `{"a":"<any:array>"}`, true},
		{`{"a":true}`, `{"a":"<any>"}`, true},
		{`{"a":"x"}`, `{"a":"<ecosystem>"}`, true},
		{`{"a":1}`, `{"a":"<any:string>"}`, false},
		{`{"a":1}`, `{"b":1}`, false},
		{`{"a":1,"b":2}`, `{"a":1}`, false},
		{`{"a":1.0}`, `{"a":1}`, false},
		{`[1,2]`, `[1]`, false},
		{`[1,2]`, `[1,3]`, false},
		{`[1,{}]`, `[1,{}]`, true},
		{`"<x>"`, `"<x>"`, true},
		{`1`, `{}`, false},
	} {
		if ok := match(decodeNumbers(t, []byte(c.got)), decodeNumbers(t, []byte(c.want)), "$") == ""; ok != c.ok {
			t.Errorf("%s against %s: %v", c.got, c.want, ok)
		}
	}
}
