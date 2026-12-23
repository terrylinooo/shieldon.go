package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/enums"
)

// The golden cases of contracts/panel/cases, replayed against the port
// (README "Replaying the cases"). This stage serves the shell and the
// logo, so the cases replayed are those whose every step calls one of
// them; the rest wait for the API. The actor's sign-in, which the
// contract does through the API, is a session saved as the sign-in will
// save it (and replaced by the real sign-in when the API lands).
var shellOperations = []string{"getLoginPage", "getShellHome", "getShellPage", "getLogo"}

const contractDir = "../contracts/panel"

type contractCase struct {
	OperationID string `json:"operationId"`
	Actor       struct {
		User *string `json:"user"`
	} `json:"actor"`
	Steps []struct {
		OperationID string `json:"operationId"`
		Request     struct {
			Method  string            `json:"method"`
			Path    string            `json:"path"`
			Query   map[string]string `json:"query"`
			Headers map[string]string `json:"headers"`
		} `json:"request"`
		Expected struct {
			Status  int               `json:"status"`
			Headers map[string]string `json:"headers"`
			Body    json.RawMessage   `json:"body"`
			HTML    *struct {
				Bootstrap json.RawMessage `json:"bootstrap"`
			} `json:"html"`
			Empty bool `json:"empty"`
		} `json:"expected"`
	} `json:"steps"`
}

type contractSeed struct {
	Now    time.Time `json:"now"`
	Client struct {
		UserAgent string `json:"user_agent"`
	} `json:"client"`
	Users []struct {
		ID        int64  `json:"id"`
		Username  string `json:"username"`
		Name      string `json:"name"`
		Role      string `json:"role"`
		Password  string `json:"password"`
		TwoFactor *struct {
			Secret      string     `json:"secret"`
			ConfirmedAt *time.Time `json:"confirmed_at"`
		} `json:"two_factor"`
	} `json:"users"`
	TwoFactorPolicy []enums.Role `json:"two_factor_policy"`
}

func readJSON(t *testing.T, path string, into any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// seeded returns a panel over the seed's accounts and policy, at its now.
func seeded(t *testing.T, seed contractSeed) *fixture {
	t.Helper()
	f := newFixture(t, func(o *Options) { o.TwoFactorPolicy = NewMemoryTwoFactorPolicy(seed.TwoFactorPolicy...) })
	f.clock.Set(seed.Now)
	ctx := context.Background()
	for _, u := range seed.Users {
		hash, _ := testHasher.Hash(u.Password)
		role, _ := enums.ParseRole(u.Role)
		id, err := f.accounts.Insert(ctx, Account{Username: u.Username, Name: u.Name, Role: role, PasswordHash: hash})
		if err != nil || id != u.ID {
			t.Fatalf("seed %s: %d, %v", u.Username, id, err)
		}
		if u.TwoFactor != nil {
			tf := TwoFactor{Secret: u.TwoFactor.Secret}
			if u.TwoFactor.ConfirmedAt != nil {
				tf.ConfirmedAt = *u.TwoFactor.ConfirmedAt
			}
			_ = f.accounts.SetTwoFactor(ctx, id, tf, seed.Now)
		}
	}
	return f
}

func TestReplaysTheShellCases(t *testing.T) {
	var seed contractSeed
	readJSON(t, filepath.Join(contractDir, "seed.json"), &seed)
	var doc struct {
		Paths map[string]map[string]struct {
			OperationID string                     `json:"operationId"`
			Responses   map[string]json.RawMessage `json:"responses"`
		} `json:"paths"`
	}
	readJSON(t, filepath.Join(contractDir, "openapi.json"), &doc)
	documented := map[string][]string{}
	for _, ops := range doc.Paths {
		for _, op := range ops {
			for status := range op.Responses {
				documented[op.OperationID] = append(documented[op.OperationID], status)
			}
		}
	}

	files, _ := filepath.Glob(filepath.Join(contractDir, "cases", "*.json"))
	replayed := 0
	for _, file := range files {
		var c contractCase
		readJSON(t, file, &c)
		inScope := len(c.Steps) > 0
		for _, step := range c.Steps {
			inScope = inScope && slices.Contains(shellOperations, step.OperationID)
		}
		if !inScope {
			continue
		}
		replayed++
		t.Run(filepath.Base(file), func(t *testing.T) {
			f := seeded(t, seed)
			var cookies []*http.Cookie
			if c.Actor.User != nil {
				a, found, _ := f.accounts.FindByUsername(context.Background(), *c.Actor.User)
				if !found {
					t.Fatalf("no seed user %s", *c.Actor.User)
				}
				cookies = append(cookies, f.signIn(t, a))
			}
			for i, step := range c.Steps {
				target := "http://localhost/shieldon" + step.Request.Path
				r := httptest.NewRequest(step.Request.Method, target, nil)
				r.Header.Set("User-Agent", seed.Client.UserAgent)
				if strings.HasPrefix(step.Request.Path, "/api/") {
					r.Header.Set("Accept", "application/json")
					r.Header.Set("X-Requested-With", "XMLHttpRequest")
				} else {
					r.Header.Set("Accept", "text/html,application/xhtml+xml")
				}
				for name, value := range step.Request.Headers {
					r.Header.Set(name, value)
				}
				for _, cookie := range cookies {
					r.AddCookie(cookie)
				}
				w := httptest.NewRecorder()
				f.panel.ServeHTTP(w, r)
				cookies = append(cookies, w.Result().Cookies()...)
				where := fmt.Sprintf("step %d (%s %s)", i, step.Request.Method, step.Request.Path)

				if w.Code != step.Expected.Status {
					t.Fatalf("%s: status %d, want %d", where, w.Code, step.Expected.Status)
				}
				if !slices.Contains(documented[step.OperationID], fmt.Sprint(w.Code)) {
					t.Errorf("%s: %d is not documented for %s", where, w.Code, step.OperationID)
				}
				compareHeaders(t, where, w, step.Expected.Headers, len(step.Expected.Body) > 0 || step.Expected.HTML != nil)
				switch {
				case len(step.Expected.Body) > 0:
					matchJSON(t, where, w.Body.Bytes(), step.Expected.Body)
				case step.Expected.HTML != nil:
					m := configPattern.FindSubmatch(w.Body.Bytes())
					if m == nil {
						t.Fatalf("%s: no bootstrap", where)
					}
					matchJSON(t, where, m[1], step.Expected.HTML.Bootstrap)
				case step.Expected.Empty && w.Body.Len() > 0:
					t.Errorf("%s: a body", where)
				}
			}
		})
	}
	if replayed != 11 {
		t.Fatalf("replayed %d cases", replayed)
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
	var g, e any
	dg := json.NewDecoder(bytes.NewReader(got))
	dg.UseNumber()
	de := json.NewDecoder(bytes.NewReader(want))
	de.UseNumber()
	if err := dg.Decode(&g); err != nil {
		t.Fatalf("%s: %v in %s", where, err, got)
	}
	_ = de.Decode(&e)
	if problem := match(g, e, "$"); problem != "" {
		t.Errorf("%s: %s\ngot  %s\nwant %s", where, problem, got, want)
	}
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
		var g, w any
		dg := json.NewDecoder(strings.NewReader(c.got))
		dg.UseNumber()
		_ = dg.Decode(&g)
		dw := json.NewDecoder(strings.NewReader(c.want))
		dw.UseNumber()
		_ = dw.Decode(&w)
		if ok := match(g, w, "$") == ""; ok != c.ok {
			t.Errorf("%s against %s: %v", c.got, c.want, ok)
		}
	}
}
