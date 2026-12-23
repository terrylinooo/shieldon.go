package panel

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/enums"
)

// routeLimit is an operation's x-shieldon-throttle: requests a client
// address may send in Minutes, counted in Bucket, which operations of the
// same bucket share.
type routeLimit struct {
	Limit   int
	Minutes int
	Bucket  string
}

// operation is one operation of contracts/panel/openapi.json that the
// panel serves, with what the document says of it: who may call it
// (Auth), the permissions it needs (all of them), whether it needs sudo
// mode and its route limit. ServeHTTP checks them in that order, after
// the CSRF token, so a handler sees only a request the contract lets
// through. The contract test holds every field to the document.
//
// Path is the document's, with its parameters in braces ("/api/rules/{ip}");
// a parameter takes one path segment, or what Where gives it (a regular
// expression without anchors, which may span segments, as Laravel's
// where()). The handler reads the values from call.param.
type operation struct {
	ID         string
	Method     string
	Path       string
	Where      map[string]string
	Auth       enums.PanelAuth
	Permission []string
	Sudo       bool
	Throttle   *routeLimit
	handle     func(*Panel, *call) reply
	pattern    *regexp.Regexp
}

// pages are getShellPage's {page}: the pages of the frontend but the
// dashboard.
const pages = `rules|logs|components|components/about|edge|edge/[a-z]+|edge/blocklist/[a-z]+|edge/ranges/[a-z]+|settings|system|users|api-keys|api-docs|api-docs/mcp|approvals|audit|account`

// operations are the operations the panel serves, by path. getShellPage's
// catch-all comes last, so that it never takes another route.
var operations = []operation{
	{ID: "getLoginPage", Method: http.MethodGet, Path: "/login", Auth: enums.PanelAuthGuest, handle: (*Panel).loginPage},
	{ID: "getLogo", Method: http.MethodGet, Path: "/logo", Auth: enums.PanelAuthSignedIn, handle: (*Panel).showLogo},
	{ID: "getSession", Method: http.MethodGet, Path: "/api/auth/session", Auth: enums.PanelAuthGuest, handle: (*Panel).getSession},
	{ID: "login", Method: http.MethodPost, Path: "/api/auth/login", Auth: enums.PanelAuthGuest, handle: (*Panel).login},
	{ID: "verifyTwoFactor", Method: http.MethodPost, Path: "/api/auth/two-factor", Auth: enums.PanelAuthGuest, handle: (*Panel).verifyTwoFactor},
	{ID: "logout", Method: http.MethodPost, Path: "/api/auth/logout", Auth: enums.PanelAuthGuest, handle: (*Panel).logout},
	{ID: "confirmPassword", Method: http.MethodPost, Path: "/api/auth/confirm", Auth: enums.PanelAuthSetup, Throttle: &routeLimit{Limit: 20, Minutes: 1, Bucket: "confirm"}, handle: (*Panel).confirmPassword},
	{ID: "getAccount", Method: http.MethodGet, Path: "/api/account", Auth: enums.PanelAuthSetup, handle: (*Panel).getAccount},
	{ID: "beginTwoFactor", Method: http.MethodPost, Path: "/api/account/two-factor", Auth: enums.PanelAuthSetup, Sudo: true, handle: (*Panel).beginTwoFactor},
	{ID: "disableTwoFactor", Method: http.MethodDelete, Path: "/api/account/two-factor", Auth: enums.PanelAuthSignedIn, Sudo: true, handle: (*Panel).disableTwoFactor},
	{ID: "confirmTwoFactor", Method: http.MethodPost, Path: "/api/account/two-factor/confirm", Auth: enums.PanelAuthSetup, handle: (*Panel).confirmTwoFactor},
	{ID: "regenerateRecoveryCodes", Method: http.MethodPost, Path: "/api/account/two-factor/recovery-codes", Auth: enums.PanelAuthSignedIn, Sudo: true, handle: (*Panel).regenerateRecoveryCodes},
	{ID: "changePassword", Method: http.MethodPut, Path: "/api/account/password", Auth: enums.PanelAuthSignedIn, Throttle: &routeLimit{Limit: 10, Minutes: 1, Bucket: "account"}, handle: (*Panel).changePassword},
	{ID: "getDashboard", Method: http.MethodGet, Path: "/api/dashboard", Auth: enums.PanelAuthSignedIn, Permission: []string{"dashboard:view"}, handle: (*Panel).getDashboard},
	{ID: "listRules", Method: http.MethodGet, Path: "/api/rules", Auth: enums.PanelAuthSignedIn, Permission: []string{"rules:view"}, handle: (*Panel).listRules},
	{ID: "getRule", Method: http.MethodGet, Path: "/api/rules/{ip}", Auth: enums.PanelAuthSignedIn, Permission: []string{"rules:view"}, handle: (*Panel).getRule},
	{ID: "listLogs", Method: http.MethodGet, Path: "/api/logs", Auth: enums.PanelAuthSignedIn, Permission: []string{"logs:view"}, handle: (*Panel).listLogs},
	{ID: "listAudit", Method: http.MethodGet, Path: "/api/audit", Auth: enums.PanelAuthSignedIn, Permission: []string{"audit:view"}, handle: (*Panel).listAudit},
	{ID: "getEdge", Method: http.MethodGet, Path: "/api/edge", Auth: enums.PanelAuthSignedIn, Permission: []string{"edge:view"}, handle: (*Panel).getEdge},
	{ID: "testEdgeProvider", Method: http.MethodPost, Path: "/api/edge/test/{provider}", Where: map[string]string{"provider": driverNames}, Auth: enums.PanelAuthSignedIn,
		Permission: []string{"edge:test"}, Throttle: &routeLimit{Limit: 10, Minutes: 1, Bucket: "edge-test"}, handle: (*Panel).testEdgeProvider},
	{ID: "getEdgeBlocklist", Method: http.MethodGet, Path: "/api/edge/blocklist/{provider}", Where: map[string]string{"provider": driverNames}, Auth: enums.PanelAuthSignedIn,
		Permission: []string{"edge:view"}, handle: (*Panel).getEdgeBlocklist},
	{ID: "listEdgeRanges", Method: http.MethodGet, Path: "/api/edge/ranges", Auth: enums.PanelAuthSignedIn, Permission: []string{"edge:view"}, handle: (*Panel).listEdgeRanges},
	{ID: "getEdgeRanges", Method: http.MethodGet, Path: "/api/edge/ranges/{edge}", Where: map[string]string{"edge": driverNames}, Auth: enums.PanelAuthSignedIn,
		Permission: []string{"edge:view"}, handle: (*Panel).getEdgeRanges},
	{ID: "checkEdgeRange", Method: http.MethodGet, Path: "/api/edge/ranges/{edge}/check", Where: map[string]string{"edge": driverNames}, Auth: enums.PanelAuthSignedIn,
		Permission: []string{"edge:view"}, handle: (*Panel).checkEdgeRange},
	{ID: "getPipeline", Method: http.MethodGet, Path: "/api/components", Auth: enums.PanelAuthSignedIn, Permission: []string{"components:view"}, handle: (*Panel).getPipeline},
	{ID: "checkPipeline", Method: http.MethodPost, Path: "/api/components/pipeline/check", Auth: enums.PanelAuthSignedIn, Permission: []string{"components:view"},
		Throttle: &routeLimit{Limit: 120, Minutes: 1, Bucket: "components-check"}, handle: (*Panel).checkPipeline},
	{ID: "trialPipeline", Method: http.MethodPost, Path: "/api/components/trial", Auth: enums.PanelAuthSignedIn, Permission: []string{"components:view"},
		Throttle: &routeLimit{Limit: 60, Minutes: 1, Bucket: "components-trial"}, handle: (*Panel).trialPipeline},
	{ID: "getProbes", Method: http.MethodGet, Path: "/api/components/probes", Auth: enums.PanelAuthSignedIn, Permission: []string{"components:view"}, handle: (*Panel).getProbes},
	{ID: "testProbe", Method: http.MethodPost, Path: "/api/components/probes/test", Auth: enums.PanelAuthSignedIn, Permission: []string{"components:view"},
		Throttle: &routeLimit{Limit: 60, Minutes: 1, Bucket: "components-probes"}, handle: (*Panel).testProbe},
	{ID: "getSettings", Method: http.MethodGet, Path: "/api/settings", Auth: enums.PanelAuthSignedIn, Permission: []string{"settings:view"}, handle: (*Panel).getSettings},
	{ID: "getSystem", Method: http.MethodGet, Path: "/api/system", Auth: enums.PanelAuthSignedIn, Permission: []string{"system:view"}, handle: (*Panel).getSystem},
	{ID: "runNetworkChecks", Method: http.MethodPost, Path: "/api/system/network-checks", Auth: enums.PanelAuthSignedIn, Permission: []string{"system:view", "edge:test"},
		Throttle: &routeLimit{Limit: 3, Minutes: 1, Bucket: "system-network"}, handle: (*Panel).runNetworkChecks},
	{ID: "listUsers", Method: http.MethodGet, Path: "/api/users", Auth: enums.PanelAuthSignedIn, Permission: []string{"users:view"}, handle: (*Panel).listUsers},
	{ID: "getShellHome", Method: http.MethodGet, Path: "/", Auth: enums.PanelAuthSignedIn, handle: (*Panel).shellPage},
	{ID: "getShellPage", Method: http.MethodGet, Path: "/{page}", Where: map[string]string{"page": pages}, Auth: enums.PanelAuthSignedIn, handle: (*Panel).shellPage},
}

func init() {
	for i := range operations {
		operations[i].pattern = compilePath(operations[i].Path, operations[i].Where)
	}
}

// parameter is a {name} of an operation's path.
var parameter = regexp.MustCompile(`\{([a-z_]+)\}`)

// compilePath returns the expression a route must match to be path's,
// trailing slashes aside ("/" is the panel's home, route ""): each
// parameter a group of its name, of one segment or where[name].
func compilePath(path string, where map[string]string) *regexp.Regexp {
	path = strings.TrimRight(path, "/")
	var b strings.Builder
	b.WriteString("^")
	last := 0
	for _, at := range parameter.FindAllStringSubmatchIndex(path, -1) {
		name := path[at[2]:at[3]]
		constraint, given := where[name]
		if !given {
			constraint = "[^/]+"
		}
		b.WriteString(regexp.QuoteMeta(path[last:at[0]]) + "(?P<" + name + ">" + constraint + ")")
		last = at[1]
	}
	b.WriteString(regexp.QuoteMeta(path[last:]) + "$")
	return regexp.MustCompile(b.String())
}

// matches returns the parameters of route (the path under the panel's,
// without trailing slashes: "" for the panel's home) when it is op's
// path, and false otherwise.
func (op *operation) matches(route string) (map[string]string, bool) {
	found := op.pattern.FindStringSubmatch(route)
	if found == nil {
		return nil, false
	}
	params := map[string]string{}
	for i, name := range op.pattern.SubexpNames() {
		if name != "" {
			params[name] = found[i]
		}
	}
	return params, true
}

// find returns the operation for method and route, with route's
// parameters; without one, the methods route takes (none: 404, some:
// 405).
func find(method, route string) (*operation, map[string]string, []string) {
	var methods []string
	for i := range operations {
		op := &operations[i]
		params, ok := op.matches(route)
		if !ok {
			continue
		}
		if op.Method == method || (method == http.MethodHead && op.Method == http.MethodGet) {
			return op, params, nil
		}
		methods = append(methods, op.Method)
		if op.Method == http.MethodGet {
			methods = append(methods, http.MethodHead)
		}
	}
	return nil, nil, methods
}

// reply writes an answer. A handler returns one, and ServeHTTP saves the
// session (which sets its cookie) before it is written.
type reply func(w http.ResponseWriter)

// call is one request to an operation: its session, who it comes from
// (read once, as PHP's PanelAuth::actor caches it) and the headers the
// route limit adds to whatever is answered.
type call struct {
	p      *Panel
	r      *http.Request
	v      *visit
	op     *operation
	header http.Header
	params map[string]string
	who    *actor
	known  bool
}

func (c *call) ctx() context.Context { return c.r.Context() }

// param returns the value of the path's parameter name ("" without it).
func (c *call) param(name string) string { return c.params[name] }

// actor returns who is signed in, nil for a guest.
func (c *call) actor() (*actor, error) {
	if !c.known {
		who, err := c.p.actor(c.ctx(), c.v)
		if err != nil {
			return nil, err
		}
		c.who, c.known = who, true
	}
	return c.who, nil
}

// account returns the signed-in account of an operation that is not a
// guest's: run has read who signs in before the handler runs. A handler
// of a guest operation that asks for it is a programming error, which
// panics with what went wrong instead of a nil dereference.
func (c *call) account() Account {
	if c.who == nil {
		// A handler of a guest operation asks: a programming error.
		// unreachable: run reads who signs in for every other operation.
		panic("shieldon panel: " + c.op.ID + " asks for the account, but nobody is known to be signed in (Auth is " + string(c.op.Auth) + ")")
	}
	return c.who.account
}

// forget makes the next actor() read the session again: after signing in
// or out.
func (c *call) forget() { c.who, c.known = nil, false }

// dispatch runs op for the request, then saves the session and writes the
// answer.
func (p *Panel) dispatch(w http.ResponseWriter, r *http.Request, op *operation, params map[string]string) {
	v, err := p.sessions.start(r)
	if err != nil {
		p.failure(r, "the session store failed", err)(w)
		return
	}
	c := &call{p: p, r: r, v: v, op: op, header: http.Header{}, params: params}
	answer := p.run(c)
	if err := p.sessions.save(w, r, v); err != nil {
		p.failure(r, "the session store failed", err)(w)
		return
	}
	for name, values := range c.header {
		w.Header()[name] = values
	}
	answer(w)
}

// run checks what the contract asks of op, in the order PHP's routes
// declare their middleware (the CSRF token, the sign-in, the permissions,
// sudo mode, then the route limit), then runs it. The route limit comes
// last: a request turned away before it (401, 403, 419, 423) is not
// counted and carries no X-RateLimit-* headers.
func (p *Panel) run(c *call) reply {
	r := c.r
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		token := r.Header.Get("X-CSRF-TOKEN")
		if c.v.data.CSRFToken == "" || !equal(token, c.v.data.CSRFToken) {
			return csrfMismatch(r)
		}
	}
	if c.op.Auth != enums.PanelAuthGuest {
		who, err := c.actor()
		switch {
		case err != nil:
			return p.failure(r, "the account store failed", err)
		case who == nil && expectsJSON(r):
			return jsonReply(http.StatusUnauthorized, map[string]string{"message": "Unauthenticated.", "reason": "unauthenticated"})
		case who == nil:
			return func(w http.ResponseWriter) { http.Redirect(w, r, p.path+"/login", http.StatusFound) }
		case c.op.Auth == enums.PanelAuthSignedIn && who.mustSetUpTwoFactor && expectsJSON(r):
			return jsonReply(http.StatusForbidden, map[string]string{"message": "Set up two-factor authentication first.", "reason": "two_factor_setup"})
		}
		for _, permission := range c.op.Permission {
			if !who.permissions.Has(permission) {
				return jsonReply(http.StatusForbidden, map[string]string{"message": "You do not have permission to do this.", "reason": "forbidden", "permission": permission})
			}
		}
		if c.op.Sudo && !p.confirmed(c.v) {
			return jsonReply(http.StatusLocked, map[string]string{"message": "Confirm your password to continue.", "reason": "confirm"})
		}
	}
	if c.op.Throttle != nil {
		if answer, err := p.limitRoute(c, *c.op.Throttle); err != nil || answer != nil {
			return p.or500(r, "the counter store failed", err, answer)
		}
	}
	return c.op.handle(p, c)
}

// confirmFor is how long sudo mode lasts after the password, or a code,
// was given (signing in counts).
const confirmFor = 15 * time.Minute

// confirmed reports whether v's account is in sudo mode.
func (p *Panel) confirmed(v *visit) bool {
	at := v.data.ConfirmedAt
	return !at.IsZero() && p.clock.Now().Sub(at) <= confirmFor
}

// limitRoute counts the request against the route's limit (by client
// address) and adds X-RateLimit-Limit and X-RateLimit-Remaining to the
// answer; past the limit it answers 429, as Laravel's ThrottleRequests.
func (p *Panel) limitRoute(c *call, limit routeLimit) (reply, error) {
	key := "shieldon-panel-route:" + limit.Bucket + ":" + digest(p.clientIP(c.r))
	count, retry, err := p.limiter.hit(c.ctx(), key, int64(limit.Minutes)*60)
	if err != nil {
		return nil, err
	}
	c.header.Set("X-RateLimit-Limit", strconv.Itoa(limit.Limit))
	c.header.Set("X-RateLimit-Remaining", strconv.Itoa(max(0, limit.Limit-count)))
	if count <= limit.Limit {
		return nil, nil
	}
	c.header.Set("Retry-After", strconv.FormatInt(retry, 10))
	c.header.Set("X-RateLimit-Reset", strconv.FormatInt(p.clock.Now().Unix()+retry, 10))
	return jsonReply(http.StatusTooManyRequests, map[string]string{"message": "Too Many Attempts."}), nil
}

// csrfMismatch is Laravel's 419: JSON for the API, "Page Expired"
// otherwise.
func csrfMismatch(r *http.Request) reply {
	if expectsJSON(r) {
		return jsonReply(statusPageExpired, map[string]string{"message": "CSRF token mismatch."})
	}
	return func(w http.ResponseWriter) { writeHTMLError(w, statusPageExpired) }
}

// statusPageExpired is Laravel's status for a CSRF token mismatch.
const statusPageExpired = 419

// methodNotAllowed answers 405 with the methods the route takes.
func methodNotAllowed(w http.ResponseWriter, r *http.Request, methods []string) {
	allowed := strings.Join(methods, ", ")
	w.Header().Set("Allow", allowed)
	if expectsJSON(r) {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "The " + r.Method + " method is not supported for this route. Supported methods: " + allowed + "."})
		return
	}
	writeHTMLError(w, http.StatusMethodNotAllowed)
}

// jsonReply answers status with body as JSON.
func jsonReply(status int, body any) reply {
	return func(w http.ResponseWriter) { writeJSON(w, status, body) }
}

// noContent answers 204.
func noContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// or500 returns answer, or a 500 for err.
func (p *Panel) or500(r *http.Request, what string, err error, answer reply) reply {
	if err != nil {
		return p.failure(r, what, err)
	}
	return answer
}
