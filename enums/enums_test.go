package enums

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// checkCases checks that the cases are distinct, that each parses back to
// itself and that an unknown value does not parse.
func checkCases[T ~string](t *testing.T, name string, cases []T, want []string, parse func(string) (T, bool)) {
	t.Helper()
	got := make([]string, len(cases))
	for i, c := range cases {
		got[i] = string(c)
		back, ok := parse(string(c))
		if !ok || back != c {
			t.Errorf("%s: parse(%q) = %q, %v", name, c, back, ok)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s cases = %q, want %q", name, got, want)
	}
	if v, ok := parse("no-such-case"); ok || v != "" {
		t.Errorf("%s: parse of an unknown value = %q, %v", name, v, ok)
	}
}

// The backing values are the PHP ones, verbatim and in PHP's case order.
func TestCasesKeepThePHPValuesAndOrder(t *testing.T) {
	checkCases(t, "AccessAction", AccessActions(), []string{"view", "create", "update", "delete", "export", "sync", "test"}, ParseAccessAction)
	checkCases(t, "AccessResource", AccessResources(), []string{"dashboard", "rules", "logs", "edge", "edge_credentials", "settings", "components", "users", "api_keys", "audit", "approvals", "system"}, ParseAccessResource)
	checkCases(t, "AuditActorType", AuditActorTypes(), []string{"account", "app_user", "api_key", "console", "guest"}, ParseAuditActorType)
	checkCases(t, "AuditEvent", AuditEvents(), []string{
		"session.login", "session.login_failed", "session.two_factor_failed", "session.confirm", "session.confirm_failed", "session.logout",
		"account.password", "account.two_factor_enabled", "account.two_factor_setup_failed", "account.two_factor_disabled", "account.recovery_codes",
		"users.create", "users.update", "users.password", "users.two_factor_reset", "users.delete", "users.two_factor_policy",
		"api_keys.create", "api_keys.delete", "api_keys.refused",
		"approvals.request", "approvals.approve", "approvals.reject", "approvals.approve_failed",
		"rules.create", "rules.update", "rules.delete", "rules.ban_refused",
		"components.create", "components.update", "components.delete", "components.arrange", "components.reset",
		"settings.update", "settings.logo_update", "settings.logo_delete", "edge_credentials.update",
		"edge.sync", "edge.blocklist_add", "edge.blocklist_remove", "edge.ranges_add", "edge.ranges_remove", "edge.ranges_reset", "edge.ranges_refresh",
	}, ParseAuditEvent)
	checkCases(t, "HealthStatus", HealthStatuses(), []string{"ok", "warn", "fail", "skip"}, ParseHealthStatus)
	checkCases(t, "StorageStatus", StorageStatuses(), []string{"shared", "single_server", "per_request", "uncached", "database", "custom", "unknown", "undefined"}, ParseStorageStatus)
	checkCases(t, "Action", Actions(), []string{"allow", "deny", "challenge", "queue"}, ParseAction)
	checkCases(t, "AlertKind", AlertKinds(), []string{"ban_escalated", "temporary_ban", "manual_ban", "honeypot_ban", "probe_ban", "stage_ban"}, ParseAlertKind)
	checkCases(t, "AWSWAFScope", AWSWAFScopes(), []string{"REGIONAL", "CLOUDFRONT"}, ParseAWSWAFScope)
	checkCases(t, "AzureMatchVariable", AzureMatchVariables(), []string{"SocketAddr", "RemoteAddr"}, ParseAzureMatchVariable)
	checkCases(t, "AzureWAFPolicyType", AzureWAFPolicyTypes(), []string{"front_door", "application_gateway"}, ParseAzureWAFPolicyType)
	checkCases(t, "ChallengeOutcome", ChallengeOutcomes(), []string{"passed", "failed", "denied"}, ParseChallengeOutcome)
	checkCases(t, "ComponentAction", ComponentActions(), []string{"allow", "deny", "challenge"}, ParseComponentAction)
	checkCases(t, "ComponentMatch", ComponentMatches(), []string{"all", "any"}, ParseComponentMatch)
	checkCases(t, "ConditionField", ConditionFields(), []string{"path", "method", "header", "user_agent", "ip"}, ParseConditionField)
	checkCases(t, "ConditionOperator", ConditionOperators(), []string{"equals", "prefix", "glob", "contains", "present", "in_range"}, ParseConditionOperator)
	checkCases(t, "Dialect", Dialects(), []string{"mysql", "pgsql", "sqlite"}, ParseDialect)
	checkCases(t, "DatabaseDriver", DatabaseDrivers(), []string{"memory", "sqlite", "mysql", "pgsql", "file"}, ParseDatabaseDriver)
	checkCases(t, "StoreDriver", StoreDrivers(), []string{"database", "cache", "memory"}, ParseStoreDriver)
	checkCases(t, "PanelAuth", PanelAuths(), []string{"guest", "setup", "signed_in"}, ParsePanelAuth)
	checkCases(t, "EdgeExclusion", EdgeExclusions(), []string{"reserved", "never_block", "allowed", "trusted_bot", "unsupported"}, ParseEdgeExclusion)
	checkCases(t, "FindingSeverity", FindingSeverities(), []string{"error", "warning"}, ParseFindingSeverity)
	checkCases(t, "IPFamily", IPFamilies(), []string{"ipv4", "ipv6"}, ParseIPFamily)
	checkCases(t, "LogoFormat", LogoFormats(), []string{"png", "jpeg", "webp", "svg"}, ParseLogoFormat)
	checkCases(t, "LogoProblem", LogoProblems(), []string{"too_large", "unsupported", "unsafe_svg"}, ParseLogoProblem)
	checkCases(t, "OrderProblem", OrderProblems(), []string{
		"allow_after_filter", "custom_allow_after_filter", "manual_rules_shadowed", "bans_skipped",
		"custom_bans_skipped", "allow_list_shadowed", "bans_over_allow_list", "custom_allow_before_ip",
		"crawlers_blocked", "ban_before_allow", "deny_after_filter", "costly_before_cheap",
		"session_limit_unguarded", "stored_rules_off", "nothing_enabled",
	}, ParseOrderProblem)
	checkCases(t, "Reason", Reasons(), []string{
		"ip_allowed", "trusted_bot", "ip_denied", "user_agent_denied", "header_denied", "rdns_denied",
		"fake_trusted_bot", "manual_ban", "honeypot", "scan_probe", "secondly_limit", "minutely_limit",
		"hourly_limit", "daily_limit", "missing_js_cookie", "missing_referer", "too_many_sessions",
		"online_limit_reached", "custom_rule",
	}, ParseReason)
	checkCases(t, "Role", Roles(), []string{"owner", "admin", "operator", "viewer"}, ParseRole)
	checkCases(t, "RuleType", RuleTypes(), []string{"allow", "deny", "temporary_deny"}, ParseRuleType)
	checkCases(t, "SettingType", SettingTypes(), []string{"bool", "int", "nullable_int", "string", "nullable_string", "strings", "ip_ranges", "names", "secret"}, ParseSettingType)
	checkCases(t, "StageCost", StageCosts(), []string{"memory", "database", "counters", "dns"}, ParseStageCost)
	checkCases(t, "StageKind", StageKinds(), []string{"rule", "filter", "custom"}, ParseStageKind)
	checkCases(t, "StageSource", StageSources(), []string{"builtin", "app", "panel"}, ParseStageSource)
	checkCases(t, "TrialOutcome", TrialOutcomes(), []string{"off", "skipped", "passed", "decided", "not_reached"}, ParseTrialOutcome)
	checkCases(t, "TrustedEdge", TrustedEdges(), []string{"cloudflare", "aws", "google", "azure"}, ParseTrustedEdge)
}

func TestAccessResourceActionsAndPermissions(t *testing.T) {
	want := map[AccessResource]string{
		AccessResourceDashboard:       "view",
		AccessResourceRules:           "view create update delete",
		AccessResourceLogs:            "view export",
		AccessResourceEdge:            "view create update delete sync test",
		AccessResourceEdgeCredentials: "view update",
		AccessResourceSettings:        "view update",
		AccessResourceComponents:      "view create update delete",
		AccessResourceUsers:           "view create update delete",
		AccessResourceAPIKeys:         "view create update delete",
		AccessResourceAudit:           "view",
		AccessResourceApprovals:       "view update",
		AccessResourceSystem:          "view",
	}
	for _, r := range AccessResources() {
		var got []string
		for _, a := range r.Actions() {
			got = append(got, string(a))
		}
		if strings.Join(got, " ") != want[r] {
			t.Errorf("%s actions = %q, want %q", r, got, want[r])
		}
	}
	if got := AccessResource("nothing").Actions(); got != nil {
		t.Errorf("unknown resource actions = %q", got)
	}
	if got := AccessResourceEdgeCredentials.Permission(AccessActionUpdate); got != "edge_credentials:update" {
		t.Errorf("Permission = %q", got)
	}
}

func TestComponentActionVerdict(t *testing.T) {
	for _, c := range []struct {
		action ComponentAction
		want   Action
	}{{ComponentActionAllow, ActionAllow}, {ComponentActionDeny, ActionDeny}, {ComponentActionChallenge, ActionChallenge}} {
		if got := c.action.Verdict(); got != c.want {
			t.Errorf("%s.Verdict() = %s, want %s", c.action, got, c.want)
		}
	}
}

func TestConditionFieldOperators(t *testing.T) {
	want := map[ConditionField][]ConditionOperator{
		ConditionFieldPath:      {ConditionOperatorPrefix, ConditionOperatorEquals, ConditionOperatorGlob},
		ConditionFieldMethod:    {ConditionOperatorEquals},
		ConditionFieldHeader:    {ConditionOperatorPresent, ConditionOperatorEquals, ConditionOperatorContains},
		ConditionFieldUserAgent: {ConditionOperatorContains, ConditionOperatorEquals},
		ConditionFieldIP:        {ConditionOperatorInRange},
	}
	for _, f := range ConditionFields() {
		if got := f.Operators(); !slices.Equal(got, want[f]) {
			t.Errorf("%s operators = %q, want %q", f, got, want[f])
		}
	}
	if got := ConditionField("cookie").Operators(); got != nil {
		t.Errorf("unknown field operators = %q", got)
	}
}

// tests/Core/Storage/DatabaseTest.php: "quotes identifiers per dialect".
func TestQuotesIdentifiersPerDialect(t *testing.T) {
	for d, want := range map[Dialect]string{DialectMySQL: "`t`", DialectPostgreSQL: `"t"`, DialectSQLite: `"t"`} {
		if got := d.Quote("t"); got != want {
			t.Errorf("%s.Quote = %s, want %s", d, got, want)
		}
	}
}

// tests/Core/Storage/DatabaseTest.php: "builds an upsert per dialect".
func TestBuildsAnUpsertPerDialect(t *testing.T) {
	if got, want := DialectMySQL.Upsert("`t`", []string{"a", "b"}, []string{"a"}, []string{"b"}),
		"INSERT INTO `t` (a, b) VALUES (?, ?) ON DUPLICATE KEY UPDATE b = VALUES(b)"; got != want {
		t.Errorf("mysql upsert = %q, want %q", got, want)
	}
	if got, want := DialectPostgreSQL.Upsert(`"t"`, []string{"a", "b"}, []string{"a"}, []string{"b"}),
		`INSERT INTO "t" (a, b) VALUES (?, ?) ON CONFLICT (a) DO UPDATE SET b = excluded.b`; got != want {
		t.Errorf("pgsql upsert = %q, want %q", got, want)
	}
	if got, want := DialectSQLite.Upsert(`"t"`, []string{"a", "b", "c"}, []string{"a", "b"}, []string{"c", "b"}),
		`INSERT INTO "t" (a, b, c) VALUES (?, ?, ?) ON CONFLICT (a, b) DO UPDATE SET c = excluded.c, b = excluded.b`; got != want {
		t.Errorf("sqlite upsert = %q, want %q", got, want)
	}
}

func TestLogoFormatMIMEType(t *testing.T) {
	want := []string{"image/png", "image/jpeg", "image/webp", "image/svg+xml"}
	for i, f := range LogoFormats() {
		if got := f.MIMEType(); got != want[i] {
			t.Errorf("%s.MIMEType() = %q, want %q", f, got, want[i])
		}
	}
	if got := LogoFormat("gif").MIMEType(); got != "" {
		t.Errorf("unknown format MIME type = %q", got)
	}
}

func TestOrderProblemSeverityAndConfirmation(t *testing.T) {
	errorsWanted := []OrderProblem{OrderProblemAllowAfterFilter, OrderProblemManualRulesShadowed, OrderProblemBansSkipped, OrderProblemAllowListShadowed}
	confirm := []OrderProblem{OrderProblemCustomBansSkipped, OrderProblemCustomAllowBeforeIP, OrderProblemStoredRulesOff, OrderProblemNothingEnabled}
	for _, p := range OrderProblems() {
		wantSeverity := FindingSeverityWarning
		if slices.Contains(errorsWanted, p) {
			wantSeverity = FindingSeverityError
		}
		if got := p.Severity(); got != wantSeverity {
			t.Errorf("%s.Severity() = %s, want %s", p, got, wantSeverity)
		}
		if got := p.NeedsConfirmation(); got != slices.Contains(confirm, p) {
			t.Errorf("%s.NeedsConfirmation() = %v", p, got)
		}
	}
}

// tests/Core/CoverageEdgesTest.php: "StageCost::rank orders costs from
// cheapest to dearest".
func TestStageCostRankOrdersCostsFromCheapestToDearest(t *testing.T) {
	for i, c := range StageCosts() {
		if got := c.Rank(); got != i {
			t.Errorf("%s.Rank() = %d, want %d", c, got, i)
		}
	}
}

// tests/Core/Http/EdgeRangesTest.php: "names the edges, Google also as gcp".
func TestNamesTheEdgesGoogleAlsoAsGcp(t *testing.T) {
	for name, want := range map[string]TrustedEdge{" Cloudflare ": TrustedEdgeCloudflare, "gcp": TrustedEdgeGoogle, "AZURE": TrustedEdgeAzure} {
		got, err := TrustedEdgeFromName(name)
		if err != nil || got != want {
			t.Errorf("TrustedEdgeFromName(%q) = %q, %v; want %q", name, got, err, want)
		}
	}
	if TrustedEdgeCloudflare.Header() != "CF-Connecting-IP" || TrustedEdgeAzure.Header() != "X-Azure-SocketIP" ||
		TrustedEdgeAWS.Header() != "X-Forwarded-For" || TrustedEdgeGoogle.Header() != "X-Forwarded-For" {
		t.Error("unexpected headers")
	}
	if TrustedEdgeGoogle.TrailingHops() != 1 || TrustedEdgeAWS.TrailingHops() != 0 {
		t.Error("unexpected trailing hops")
	}
	var labels []string
	for _, e := range TrustedEdges() {
		labels = append(labels, e.Label())
	}
	if want := []string{"Cloudflare", "Amazon CloudFront", "Google Cloud Load Balancing", "Azure Front Door"}; !slices.Equal(labels, want) {
		t.Errorf("labels = %q, want %q", labels, want)
	}
	if got := TrustedEdge("akamai").Label(); got != "akamai" {
		t.Errorf("unknown edge label = %q", got)
	}
}

// tests/Core/Http/EdgeRangesTest.php: "refuses an unknown edge".
func TestRefusesAnUnknownEdge(t *testing.T) {
	_, err := TrustedEdgeFromName(" Akamai")
	var unknown *UnknownTrustedEdgeError
	if !errors.As(err, &unknown) || unknown.Name != "akamai" {
		t.Fatalf("err = %v, want *UnknownTrustedEdgeError", err)
	}
	if !strings.Contains(err.Error(), `cloudflare, aws, google (or gcp) or azure, "akamai" given`) {
		t.Errorf("message = %q", err.Error())
	}
}

// PHP's trim() strips only " \t\n\r\0\x0B" and strtolower() folds ASCII
// only: Unicode spaces, form feed and the Kelvin sign are not stripped or
// folded, while a trailing NUL is stripped.
func TestTrustedEdgeNamesUsePHPTrimAndASCIIFolding(t *testing.T) {
	for name, want := range map[string]TrustedEdge{"aws\x00": TrustedEdgeAWS, "\x0bGCP\r\n": TrustedEdgeGoogle} {
		if got, err := TrustedEdgeFromName(name); err != nil || got != want {
			t.Errorf("TrustedEdgeFromName(%q) = %q, %v; want %q", name, got, err, want)
		}
	}
	for name, kept := range map[string]string{
		"aws\f":          "aws\f",
		"\u00a0aws":      "\u00a0aws",
		"\u0085google\f": "\u0085google\f",
		"\u212aAZURE":    "\u212aazure",
	} {
		_, err := TrustedEdgeFromName(name)
		var unknown *UnknownTrustedEdgeError
		if !errors.As(err, &unknown) || unknown.Name != kept {
			t.Errorf("TrustedEdgeFromName(%q) = %v; want an *UnknownTrustedEdgeError naming %q", name, err, kept)
		}
	}
}

func TestDatabaseDriverDialect(t *testing.T) {
	for d, want := range map[DatabaseDriver]Dialect{
		DatabaseDriverSQLite: DialectSQLite, DatabaseDriverMySQL: DialectMySQL, DatabaseDriverPostgreSQL: DialectPostgreSQL,
	} {
		if got, ok := d.Dialect(); !ok || got != want {
			t.Errorf("%s.Dialect() = %q, %v", d, got, ok)
		}
	}
	for _, d := range []DatabaseDriver{DatabaseDriverMemory, DatabaseDriverFile} {
		if got, ok := d.Dialect(); ok || got != "" {
			t.Errorf("%s.Dialect() = %q, %v", d, got, ok)
		}
	}
}

func TestAuditEventsHaveTheirResources(t *testing.T) {
	if r := AuditEventEdgeCredentialsUpdate.Resource(); r != "edge_credentials" {
		t.Errorf("resource %q", r)
	}
	want := []string{"session", "account", "users", "api_keys", "approvals", "rules", "components", "settings", "edge_credentials", "edge"}
	if got := AuditResources(); !slices.Equal(got, want) {
		t.Errorf("resources %v", got)
	}
}
