package panel

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/terrylinooo/shieldon.go/access"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/ipnet"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/probes"
	"github.com/terrylinooo/shieldon.go/queries"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/settings"
)

// The read-only pages after the sign-in (PHP DashboardController,
// RuleController, LogController, AuditController, UserController,
// SettingsController, EdgeController): what they read and how they write
// it, as the contract's schemas say.

// The largest pages of the lists.
const (
	maxRulesPerPage = 100
	maxLogsPerPage  = 100
	maxAuditPerPage = 100
)

// stamp is a time as the contract writes it, or null for the zero time.
func stamp(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := timeText(t)
	return &s
}

// ruleBody is the contract's Rule.
type ruleBody struct {
	IP            string    `json:"ip"`
	Type          string    `json:"type"`
	Reason        string    `json:"reason"`
	CreatedAt     *string   `json:"created_at"`
	ExpiresAt     *string   `json:"expires_at"`
	SecondsLeft   *int64    `json:"seconds_left"`
	Attempts      int       `json:"attempts"`
	LastAttemptAt *string   `json:"last_attempt_at"`
	Edge          *ruleEdge `json:"edge,omitempty"`
}

// listedRule is a rule of the list, whose edge place is always given
// (null for a rule never pushed).
type listedRule struct {
	ruleBody
	Edge *ruleEdge `json:"edge"`
}

func toRule(r rules.Rule, now time.Time) ruleBody {
	body := ruleBody{
		IP:            r.IP(),
		Type:          string(r.Type()),
		Reason:        string(r.Reason()),
		CreatedAt:     stamp(r.CreatedAt()),
		ExpiresAt:     stamp(r.ExpiresAt()),
		Attempts:      r.Attempts(),
		LastAttemptAt: stamp(r.LastAttemptAt()),
	}
	if left, ok := r.SecondsLeft(now); ok {
		body.SecondsLeft = &left
	}
	return body
}

// getDashboard answers GET /api/dashboard: the week's figures and how the
// firewall is set up.
func (p *Panel) getDashboard(c *call) reply {
	ctx := c.ctx()
	f := &p.firewall
	// 7 days is within queries.MaxDays.
	dashboard, _ := queries.NewDashboard(f.Rules, f.Logs, p.clock, queries.DefaultDays)
	stats, err := dashboard.Stats(ctx)
	if err != nil {
		return p.failure(c.r, "the firewall's stores failed", err)
	}
	s, err := f.settings(ctx)
	if err != nil {
		return p.failure(c.r, "the settings cannot be read", err)
	}
	stages, err := f.stages(ctx)
	if err != nil {
		return p.failure(c.r, "the pipeline cannot be read", err)
	}
	daily := make([]map[string]any, len(stats.Daily))
	for i, d := range stats.Daily {
		daily[i] = map[string]any{"since": timeText(d.Since), "count": d.Count}
	}
	captcha, _ := s.Get("captcha.driver")
	seconds, _ := s.Get("bans.temporary_seconds")
	escalation, _ := s.Get("bans.escalation.enabled")
	return jsonReply(http.StatusOK, map[string]any{
		"stats": map[string]any{
			"generated_at": timeText(stats.GeneratedAt),
			"days":         stats.Days,
			"rules":        stats.Rules,
			"last_day":     stats.LastDay,
			"period":       stats.Period,
			"daily":        daily,
		},
		"status": map[string]any{
			"enabled":               !f.Disabled,
			"stages":                stages,
			"captcha_driver":        captcha,
			"temporary_ban_seconds": seconds,
			"escalation":            escalation,
			"logs":                  !f.LogsDisabled,
		},
	})
}

// coreNames are the short names of the built-in stages' classes in the
// PHP package, which the frontend labels (Dashboard.status.stages: "keep
// the Core names where the port keeps them"), by stage id.
var coreNames = map[string]string{
	"ip": "IpRule", "rule_list": "RuleListRule", "trusted_bots": "TrustedBotRule", "honeypot": "HoneypotRule",
	"probes": "ProbeRule", "user_agent": "UserAgentRule", "header": "HeaderRule", "rdns": "RdnsRule",
	"frequency": "FrequencyFilter", "cookie": "CookieFilter", "referer": "RefererFilter",
	"multi_session": "MultiSessionFilter", "session_limit": "SessionLimitFilter",
}

// stages returns the stages switched on, in the order they run (PHP
// names a stage by its class): a built-in stage by its Core class's name,
// an app's stage by its type's name without the package path, a component
// by its id ("component:<id>").
func (f *firewall) stages(ctx context.Context) ([]string, error) {
	stages := []string{}
	if f.Pipeline == nil {
		return stages, nil
	}
	layout, err := f.Pipeline(ctx)
	if err != nil {
		return nil, err
	}
	for _, entry := range layout.Enabled() {
		stages = append(stages, stageName(entry))
	}
	return stages, nil
}

func stageName(entry pipeline.Entry) string {
	id := entry.ID()
	if name, ok := coreNames[id]; ok && entry.Source == enums.StageSourceBuiltin {
		return name
	}
	if entry.TypeName != "" {
		return inspection.ShortName(entry.TypeName)
	}
	return id
}

// listRules answers GET /api/rules?type=&page=&per_page=, or ?ip= for one
// address: newest first, each with its place at the edge.
func (p *Panel) listRules(c *call) reply {
	q := newListQuery(readInput(c.r))
	ip := q.text("ip", 0)
	ruleType := enums.RuleType(q.oneOf("type", values(enums.RuleTypes())))
	pg := q.paging(maxRulesPerPage)
	if !q.errs.empty() {
		return invalid(q.errs)
	}
	ctx := c.ctx()
	f := &p.firewall
	var list []rules.Rule
	var total int
	if ip != "" {
		canonical, ok := ipnet.Canonical(ip)
		if !ok {
			return invalidField("ip", fmt.Sprintf(`"%s" is not a valid IP address.`, ip))
		}
		rule, err := f.Rules.Find(ctx, canonical)
		if err != nil {
			return p.failure(c.r, "the rule store failed", err)
		}
		if rule != nil && (ruleType == "" || rule.Type() == ruleType) {
			list = []rules.Rule{*rule}
		}
		total, pg.page = len(list), 1
	} else {
		var err error
		if list, err = f.Rules.List(ctx, ruleType, pg.perPage, pg.offset()); err == nil {
			total, err = f.Rules.Count(ctx, ruleType)
		}
		if err != nil {
			return p.failure(c.r, "the rule store failed", err)
		}
	}
	places := f.places(ctx, list, p)
	now := p.clock.Now()
	data := make([]listedRule, len(list))
	for i, rule := range list {
		data[i] = listedRule{ruleBody: toRule(rule, now), Edge: places[rule.IP()]}
	}
	return jsonReply(http.StatusOK, map[string]any{"data": data, "meta": pg.meta(total)})
}

// places returns where each permanent ban of list stands at the edge, by
// address; a failure to read it gives none rather than failing the list.
func (f *firewall) places(ctx context.Context, list []rules.Rule, p *Panel) map[string]*ruleEdge {
	s, err := f.settings(ctx)
	var places map[string]*ruleEdge
	if err == nil {
		places, err = f.edge(ctx, s).forRules(ctx, list)
	}
	if err != nil {
		p.logger.ErrorContext(ctx, "shieldon panel: the edge state cannot be read", "error", err)
	}
	return places
}

// values returns the values of an enum's cases.
func values[T ~string](cases []T) []string {
	out := make([]string, len(cases))
	for i, c := range cases {
		out[i] = string(c)
	}
	return out
}

// getRule answers GET /api/rules/{ip}: 404 for an address without a rule
// (or not an address).
func (p *Panel) getRule(c *call) reply {
	ip, ok := ipnet.Canonical(c.param("ip"))
	var rule *rules.Rule
	if ok {
		var err error
		if rule, err = p.firewall.Rules.Find(c.ctx(), ip); err != nil {
			return p.failure(c.r, "the rule store failed", err)
		}
	}
	if rule == nil {
		return jsonReply(http.StatusNotFound, map[string]string{"message": "No rule for this address."})
	}
	return jsonReply(http.StatusOK, map[string]any{"data": toRule(*rule, p.clock.Now())})
}

// logBody is the contract's LogEntry.
type logBody struct {
	ID         int64   `json:"id"`
	IP         string  `json:"ip"`
	Action     string  `json:"action"`
	Reason     *string `json:"reason"`
	Detail     *string `json:"detail"`
	Method     string  `json:"method"`
	Path       string  `json:"path"`
	UserAgent  string  `json:"user_agent"`
	OccurredAt string  `json:"occurred_at"`
}

// listLogs answers GET /api/logs?ip=&action=&reason=&since=&until=&page=&per_page=:
// the firewall log, newest first.
func (p *Panel) listLogs(c *call) reply {
	q := newListQuery(readInput(c.r))
	ip := q.text("ip", 0)
	action := q.oneOf("action", values(enums.Actions()))
	reason := q.oneOf("reason", values(enums.Reasons()))
	since, until := q.time("since"), q.time("until")
	pg := q.paging(maxLogsPerPage)
	if !q.errs.empty() {
		return invalid(q.errs)
	}
	opts := []logs.QueryOption{
		logs.ForAction(enums.Action(action)), logs.ForReason(enums.Reason(reason)),
		logs.Since(since), logs.Until(until), logs.Limit(pg.perPage), logs.Offset(pg.offset()),
	}
	if ip != "" {
		if _, ok := ipnet.Canonical(ip); !ok {
			return invalidField("ip", fmt.Sprintf(`"%s" is not a valid IP address.`, ip))
		}
		opts = append(opts, logs.ForIP(ip))
	}
	// Every option is checked above.
	query, _ := logs.NewQuery(opts...)
	ctx := c.ctx()
	entries, err := p.firewall.Logs.Query(ctx, query)
	var total int
	if err == nil {
		total, err = p.firewall.Logs.Count(ctx, query)
	}
	if err != nil {
		return p.failure(c.r, "the log store failed", err)
	}
	data := make([]logBody, len(entries))
	for i, e := range entries {
		data[i] = logBody{
			ID: e.ID(), IP: e.IP(), Action: string(e.Action()), Reason: text(string(e.Reason())), Detail: text(e.Detail()),
			Method: e.Method(), Path: e.Path(), UserAgent: e.UserAgent(), OccurredAt: timeText(e.OccurredAt()),
		}
	}
	return jsonReply(http.StatusOK, map[string]any{"data": data, "meta": pg.meta(total)})
}

// auditBody is the contract's AuditEntry.
type auditBody struct {
	ID    int64 `json:"id"`
	Actor struct {
		Type string  `json:"type"`
		ID   *string `json:"id"`
		Name string  `json:"name"`
	} `json:"actor"`
	Event     string         `json:"event"`
	Resource  string         `json:"resource"`
	Target    *string        `json:"target"`
	Before    map[string]any `json:"before"`
	After     map[string]any `json:"after"`
	IP        *string        `json:"ip"`
	UserAgent *string        `json:"user_agent"`
	CreatedAt string         `json:"created_at"`
}

func toAudit(e AuditEntry) auditBody {
	body := auditBody{
		ID: e.ID, Event: e.Event, Resource: e.Resource, Target: text(e.Target), Before: e.Before, After: e.After,
		IP: text(e.IP), UserAgent: text(e.UserAgent), CreatedAt: timeText(e.At),
	}
	body.Actor.Type, body.Actor.ID, body.Actor.Name = string(e.ActorType), text(e.ActorID), e.ActorName
	return body
}

// listAudit answers GET /api/audit?actor=&resource=&event=&since=&until=&page=&per_page=:
// the audit log, newest first.
func (p *Panel) listAudit(c *call) reply {
	q := newListQuery(readInput(c.r))
	query := AuditQuery{
		Actor:    q.text("actor", maxAuditActorName),
		Resource: q.oneOf("resource", enums.AuditResources()),
		Event:    q.oneOf("event", values(enums.AuditEvents())),
		Since:    q.time("since"),
		Until:    q.time("until"),
	}
	pg := q.paging(maxAuditPerPage)
	if !q.errs.empty() {
		return invalid(q.errs)
	}
	query.Limit, query.Offset = pg.perPage, pg.offset()
	ctx := c.ctx()
	entries, err := p.audit.Query(ctx, query)
	var total int
	if err == nil {
		total, err = p.audit.Count(ctx, query)
	}
	if err != nil {
		return p.failure(c.r, "the audit log failed", err)
	}
	data := make([]auditBody, len(entries))
	for i, e := range entries {
		data[i] = toAudit(e)
	}
	return jsonReply(http.StatusOK, map[string]any{"data": data, "meta": pg.meta(total)})
}

// listUsers answers GET /api/users: the accounts, the permission matrix
// with each role's preset, and the two-factor policy.
func (p *Panel) listUsers(c *call) reply {
	ctx := c.ctx()
	accounts, err := p.accounts.All(ctx)
	if err != nil {
		return p.failure(c.r, "the account store failed", err)
	}
	roles, err := p.policy.Roles(ctx)
	if err != nil {
		return p.failure(c.r, "the two-factor policy failed", err)
	}
	data := make([]accountBody, len(accounts))
	for i, a := range accounts {
		data[i] = toBody(a)
	}
	var matrix []map[string]any
	for _, resource := range enums.AccessResources() {
		matrix = append(matrix, map[string]any{
			"resource":   string(resource),
			"actions":    values(resource.Actions()),
			"owner_only": resource == enums.AccessResourceUsers,
		})
	}
	presets := map[string][]string{}
	for _, role := range enums.Roles() {
		presets[string(role)] = access.Grant(role, nil).List()
	}
	policy := values(roles)
	slices.SortFunc(policy, func(a, b string) int {
		ra, _ := enums.ParseRole(a)
		rb, _ := enums.ParseRole(b)
		return slices.Index(enums.Roles(), ra) - slices.Index(enums.Roles(), rb)
	})
	return jsonReply(http.StatusOK, map[string]any{"data": data, "matrix": matrix, "roles": presets, "policy": map[string]any{"roles": policy}})
}

// settingBody is the contract's Setting.
type settingBody struct {
	Key         string   `json:"key"`
	Type        string   `json:"type"`
	Min         *int64   `json:"min"`
	Max         *int64   `json:"max"`
	Choices     []string `json:"choices"`
	Suggestions []string `json:"suggestions"`
	Value       any      `json:"value"`
	Default     any      `json:"default"`
	Stored      bool     `json:"stored"`
	// Set and DefaultSet are a credential's alone.
	Set        *bool   `json:"set,omitempty"`
	DefaultSet *bool   `json:"default_set,omitempty"`
	Stage      *string `json:"stage"`
}

// getSettings answers GET /api/settings: every setting that can be changed
// at run time but the pipeline's, with its type, bounds, value in force
// and default; a credential only as set or not, and only with
// edge_credentials:view.
func (p *Panel) getSettings(c *call) reply {
	f := &p.firewall
	s, err := f.settings(c.ctx())
	if err != nil {
		return p.failure(c.r, "the settings cannot be read", err)
	}
	// The defaults resolved on their own when the panel was built.
	defaults, _ := f.defaultSettings()
	credentials := c.who.permissions.Has(enums.AccessResourceEdgeCredentials.Permission(enums.AccessActionView))
	list := []settingBody{}
	for _, setting := range f.Schema.All() {
		key := setting.Key()
		if isPipeline(key) {
			continue
		}
		body := settingBody{Key: key, Type: string(setting.Type()), Choices: []string{}, Suggestions: []string{}, Stored: s.IsStored(key)}
		value, _ := s.Get(key)
		def, _ := defaults.Get(key)
		if setting.Type() == enums.SettingTypeSecret {
			if !credentials {
				continue
			}
			set, defaultSet := value != nil, def != nil
			body.Set, body.DefaultSet = &set, &defaultSet
			list = append(list, body)
			continue
		}
		if n, ok := setting.Min(); ok {
			body.Min = &n
		}
		if n, ok := setting.Max(); ok {
			body.Max = &n
		}
		body.Value, body.Default = value, def
		body.Choices = choices(key, setting, s, f)
		if key == "edge.drivers" {
			for _, d := range edgeDrivers {
				body.Suggestions = append(body.Suggestions, d.name)
			}
		}
		body.Stage = stageOf(key)
		list = append(list, body)
	}
	return jsonReply(http.StatusOK, map[string]any{"settings": list})
}

// isPipeline reports whether key is one of the pipeline's settings, which
// change on the Rule components page only.
func isPipeline(key string) bool { return len(key) > 9 && key[:9] == "pipeline." }

// choices returns what the Settings page offers for a setting: the CAPTCHA
// drivers, the probe groups (the catalogue's, and any name the setting
// holds that it lost), or the setting's own.
func choices(key string, setting settings.Setting, s *settings.Settings, f *firewall) []string {
	switch key {
	case "captcha.driver":
		return slices.Clone(f.CaptchaDrivers)
	case "probes.disabled_groups", "probes.enabled_groups":
		groups := probeGroups(key == "probes.enabled_groups")
		held, _ := s.Strings(key)
		for _, name := range held {
			if !slices.Contains(groups, name) {
				groups = append(groups, name)
			}
		}
		return groups
	}
	return append([]string{}, setting.Choices()...)
}

// probeGroups returns the catalogue's groups a setting switches: those
// off by default for probes.enabled_groups, the others for
// probes.disabled_groups.
func probeGroups(enabled bool) []string {
	var names []string
	for _, group := range probes.DefaultGroups() {
		if slices.Contains(probes.DefaultOff(), group.Name) == enabled {
			names = append(names, group.Name)
		}
	}
	return names
}

// stageOf returns the id of the built-in stage whose option key is (by
// the prefixes the stage declares), nil for none.
func stageOf(key string) *string {
	for _, stage := range pipeline.BuiltinStages() {
		d := stage.Describe()
		for _, prefix := range d.Settings {
			if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
				id := d.ID
				return &id
			}
		}
	}
	return nil
}

// syncBody is the contract's EdgeSync.
type syncBody struct {
	Name       string         `json:"name"`
	Provider   string         `json:"provider"`
	SyncedAt   string         `json:"synced_at"`
	Succeeded  bool           `json:"succeeded"`
	Added      int            `json:"added"`
	Removed    int            `json:"removed"`
	Unchanged  int            `json:"unchanged"`
	Duplicates int            `json:"duplicates"`
	Excluded   map[string]int `json:"excluded"`
	OverCap    int            `json:"over_cap"`
	Held       *int           `json:"held"`
	Error      *string        `json:"error"`
}

func toSync(r edge.SyncRecord) syncBody {
	excluded := map[string]int{}
	for _, e := range r.Excluded {
		excluded[e.Why] = e.Count
	}
	return syncBody{
		Name: r.Name, Provider: r.Provider, SyncedAt: timeText(r.SyncedAt), Succeeded: r.Succeeded(),
		Added: r.Added, Removed: r.Removed, Unchanged: r.Unchanged, Duplicates: r.Duplicates,
		Excluded: excluded, OverCap: r.OverCap, Held: r.Held, Error: text(r.Error),
	}
}

// getEdge answers GET /api/edge: the edge firewalls switched on, what
// stops each from being built, and the last sync of each (null when the
// state cannot be read).
func (p *Panel) getEdge(c *call) reply {
	ctx := c.ctx()
	f := &p.firewall
	body := map[string]any{"drivers": []string{}, "dry_run": false, "max_entries": 1000, "problems": map[string]string{}}
	if s, err := f.settings(ctx); err != nil {
		body["problems"] = map[string]string{"edge": describeEdge(err)}
	} else {
		e := f.edge(ctx, s)
		body["drivers"], body["problems"] = append([]string{}, e.names...), e.problems
		body["dry_run"], _ = s.Bool("edge.dry_run", false)
		body["max_entries"], _ = s.Int("edge.max_entries", 1000)
	}
	var syncs []syncBody
	if records, err := f.EdgeState.Syncs(ctx); err == nil {
		syncs = []syncBody{}
		for _, r := range records {
			syncs = append(syncs, toSync(r))
		}
	}
	body["syncs"] = syncs
	body["trusted_proxy"] = text(string(f.TrustedEdge))
	return jsonReply(http.StatusOK, body)
}
