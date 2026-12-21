package edge_test

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/rules"
)

func azureCredentials(t *testing.T, secret string) *edge.AzureClientCredentials {
	t.Helper()
	c, err := edge.NewAzureClientCredentials(azureTenant, azureClient, secret)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

type azureOptions struct {
	credentials   *edge.AzureClientCredentials
	maxRules      int
	valuesPerRule int
	matchVariable enums.AzureMatchVariable
	ipv6          bool
	maxPolls      int
	clock         *clock.Frozen
}

func azureConfig(frontDoor bool) edge.AzureWAFConfig {
	cfg := edge.DefaultAzureWAFConfig()
	cfg.SubscriptionID, cfg.ResourceGroup, cfg.PolicyName = azureSubscription, "rg-web", "ShieldonPolicy"
	if !frontDoor {
		cfg.PolicyName, cfg.Type = "shieldon-policy", enums.AzureWAFPolicyTypeApplicationGateway
	}
	return cfg
}

func azureWAF(t *testing.T, http edge.Sender, pauses *[]int, frontDoor bool, o azureOptions) *edge.AzureWAFPolicy {
	t.Helper()
	cfg := azureConfig(frontDoor)
	cfg.MaxRules, cfg.ValuesPerRule, cfg.IPv6 = 10, o.valuesPerRule, o.ipv6
	if o.maxRules != 0 {
		cfg.MaxRules = o.maxRules
	}
	if o.matchVariable != "" {
		cfg.MatchVariable = o.matchVariable
	}
	if o.maxPolls != 0 {
		cfg.MaxPolls = o.maxPolls
	}
	cfg.Clock = clock.NewFrozenAt(1_765_000_000)
	if o.clock != nil {
		cfg.Clock = o.clock
	}
	cfg.Pause = func(_ context.Context, millis int) error {
		if pauses != nil {
			*pauses = append(*pauses, millis)
		}
		return nil
	}
	credentials := o.credentials
	if credentials == nil {
		credentials = azureCredentials(t, azureSecret)
	}
	waf, err := edge.NewAzureWAFPolicy(http, credentials, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return waf
}

func expectAzureFailure(t *testing.T, err error, message string) {
	t.Helper()
	expectEdgeFailure(t, err, "Azure WAF", message, azureSecret)
}

func frontDoorRule(name string, priority int, values []string) map[string]any {
	return map[string]any{
		"name": name, "priority": priority, "enabledState": "Enabled", "ruleType": "MatchRule",
		"matchConditions": []any{map[string]any{"matchVariable": "SocketAddr", "operator": "IPMatch", "negateCondition": false, "matchValue": values}},
		"action":          "Block",
	}
}

// signedIn answers Entra ID's sign-in, and the rest with answer.
func signedIn(answer func(method, url string) edge.Response) *scriptedHTTP {
	return scripted(func(method, url string) edge.Response {
		if strings.Contains(url, "login") {
			return response(200, `{"access_token": "t", "expires_in": 3600}`)
		}
		return answer(method, url)
	})
}

func oursEqual(t *testing.T, api *fakeAzure, want map[string]azureRule) {
	t.Helper()
	if got := api.ours(); !reflect.DeepEqual(got, want) {
		t.Errorf("ours = %v, want %v", got, want)
	}
}

// PHP AzureWafPolicyTest: "signs in with the client secret and keeps the
// token until it is about to expire"
func TestSignsInWithTheClientSecretAndKeepsTheTokenUntilItIsAboutToExpire(t *testing.T) {
	api := newFakeAzure(true)
	frozen := clock.NewFrozenAt(1_765_000_000)
	waf := azureWAF(t, api, nil, true, azureOptions{clock: frozen})
	readSet(t, waf)
	readSet(t, waf)
	frozen.Advance((3599 - 60) * time.Second)
	readSet(t, waf)
	if api.signIns != 2 || api.requests[0].Headers["Content-Type"] != "application/x-www-form-urlencoded" || api.requests[1].Headers["Authorization"] != "Bearer "+azureToken {
		t.Errorf("sign-ins %d, %+v", api.signIns, api.requests[:2])
	}
}

// PHP AzureWafPolicyTest: "reports a sign-in Entra ID refuses, with the
// secret redacted"
func TestReportsASignInEntraIDRefusesWithTheSecretRedacted(t *testing.T) {
	http := always(response(401, encode(map[string]any{"error": "invalid_client", "error_description": "AADSTS7000215: Invalid client secret provided: " + azureSecret})))
	_, err := azureWAF(t, http, nil, true, azureOptions{}).Read(context.Background())
	expectAzureFailure(t, err, "Azure WAF could not sign in (HTTP 401): invalid_client: AADSTS7000215: Invalid client secret provided: [redacted]")
}

// PHP AzureWafPolicyTest: "reads only Shieldon's rules, with the policy's
// etag"
func TestReadsOnlyShieldonsRulesWithThePolicysEtag(t *testing.T) {
	api := newFakeAzure(true)
	api.setRules(append(api.rules(), frontDoorRule("ShieldonBans1", 90, []string{"192.0.2.44", "198.51.100.7/32"}),
		frontDoorRule("ShieldonBans2", 91, []string{"192.0.2.44/32", "2001:db8::/48"}), frontDoorRule("ShieldonBansOld", 200, []string{"203.0.113.1"})))
	set := readSet(t, azureWAF(t, api, nil, true, azureOptions{}))
	if v, _ := set.Version("policy"); !slices.Equal(cidrList(set.Entries()), []string{"192.0.2.44/32", "198.51.100.7/32", "2001:db8::/48"}) ||
		!slices.Equal(set.Duplicates(), []string{"192.0.2.44/32"}) || v != `W/"2"` {
		t.Errorf("set %q %q %q", cidrList(set.Entries()), set.Duplicates(), v)
	}
}

// PHP AzureWafPolicyTest: "splits the entries across rules and keeps
// everything else in the policy as it was"
func TestSplitsTheEntriesAcrossRulesAndKeepsEverythingElseInThePolicy(t *testing.T) {
	api := newFakeAzure(true)
	api.setRules(append(api.rules(), frontDoorRule("ShieldonBans1", 90, []string{"192.0.2.44", "192.0.2.45"}), frontDoorRule("ShieldonBans3", 92, []string{"192.0.2.46"})))
	waf := azureWAF(t, api, nil, true, azureOptions{valuesPerRule: 2})
	current := readSet(t, waf)
	banned, _ := edge.NewEntry("203.0.113.9", enums.ReasonManualBan, time.Time{})

	after := apply(t, waf, current, []edge.Entry{banned, mustEntry(t, "203.0.113.0/28")}, entries(t, "192.0.2.45"))
	last := api.requests[len(api.requests)-1]
	put := generic(last.Body).(map[string]any)
	oursEqual(t, api, map[string]azureRule{
		"ShieldonBans1": {90, []string{"192.0.2.44", "192.0.2.46"}},
		"ShieldonBans2": {91, []string{"203.0.113.9", "203.0.113.0/28"}},
	})
	if api.rules()[0].(map[string]any)["name"] != "AllowOffice" || !reflect.DeepEqual(api.rules()[1], generic(encode(frontDoorRule("ShieldonBans1", 90, []string{"192.0.2.44", "192.0.2.46"})))) {
		t.Errorf("rules = %v", api.rules())
	}
	if !strings.Contains(last.Body, `"tags":{}`) || dig(put, "sku", "name") != "Premium_AzureFrontDoor" ||
		dig(put, "properties", "managedRules", "managedRuleSets").([]any)[0].(map[string]any)["ruleSetType"] != "Microsoft_DefaultRuleSet" ||
		last.Headers["If-Match"] != `W/"2"` {
		t.Errorf("put = %s", last.Body)
	}
	if v, _ := after.Version("policy"); v != `W/"3"` || !slices.Equal(cidrList(after.Entries()), []string{"192.0.2.44/32", "192.0.2.46/32", "203.0.113.9/32", "203.0.113.0/28"}) {
		t.Errorf("after %q %q", v, cidrList(after.Entries()))
	}

	apply(t, waf, after, nil, entries(t, "192.0.2.44", "192.0.2.46", "203.0.113.9", "203.0.113.0/28"))
	if len(api.ours()) != 0 || len(api.rules()) != 1 {
		t.Errorf("rules = %v", api.rules())
	}
}

func dig(v any, keys ...string) any {
	for _, key := range keys {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[key]
	}
	return v
}

// PHP AzureWafPolicyTest: "writes Application Gateway rules in its own
// shape, IPv4 only"
func TestWritesApplicationGatewayRulesInItsOwnShapeIPv4Only(t *testing.T) {
	api := newFakeAzure(false)
	waf := azureWAF(t, api, nil, false, azureOptions{})
	apply(t, waf, readSet(t, waf), entries(t, "203.0.113.9"), nil)
	want := map[string]any{
		"name": "ShieldonBans1", "priority": 90, "state": "Enabled", "ruleType": "MatchRule",
		"matchConditions": []any{map[string]any{"matchVariables": []any{map[string]any{"variableName": "RemoteAddr"}}, "operator": "IPMatch", "matchValues": []string{"203.0.113.9"}}},
		"action":          "Block",
	}
	if !reflect.DeepEqual(api.rules()[1], generic(encode(want))) {
		t.Errorf("rule = %v", api.rules()[1])
	}
	ipv6 := azureWAF(t, api, nil, false, azureOptions{ipv6: true})
	_, v6 := waf.Normalize(mustEntry(t, "2001:db8::1"))
	_, v6Asked := ipv6.Normalize(mustEntry(t, "2001:db8::1"))
	if readSet(t, waf).Count() != 1 || v6 || v6Asked || waf.BatchSize() != 5400 || waf.ValuesPerRule() != 540 {
		t.Errorf("batch %d, values %d", waf.BatchSize(), waf.ValuesPerRule())
	}
}

// PHP AzureWafPolicyTest: "takes IPv6 on Front Door only when asked, and
// compares the address chosen"
func TestTakesIPv6OnFrontDoorOnlyWhenAsked(t *testing.T) {
	api := newFakeAzure(true)
	waf := azureWAF(t, api, nil, true, azureOptions{ipv6: true, matchVariable: enums.AzureMatchVariableRemoteAddr})
	apply(t, waf, edge.Set{}, entries(t, "2001:db8::1"), nil)
	_, plain := azureWAF(t, api, nil, true, azureOptions{}).Normalize(mustEntry(t, "2001:db8::1"))
	_, asked := waf.Normalize(mustEntry(t, "2001:db8::1"))
	condition := dig(api.rules()[1], "matchConditions").([]any)[0]
	if plain || !asked || dig(condition, "matchVariable") != "RemoteAddr" || waf.Provider() != "Azure WAF" || waf.BatchSize() != 6000 {
		t.Errorf("condition %v, batch %d", condition, waf.BatchSize())
	}
}

// PHP AzureWafPolicyTest: "creates the Front Door rule list when the
// policy has none"
func TestCreatesTheFrontDoorRuleListWhenThePolicyHasNone(t *testing.T) {
	api := newFakeAzure(true)
	delete(api.properties(), "customRules")
	apply(t, azureWAF(t, api, nil, true, azureOptions{}), edge.Set{}, entries(t, "203.0.113.9"), nil)
	oursEqual(t, api, map[string]azureRule{"ShieldonBans1": {90, []string{"203.0.113.9"}}})
}

// PHP AzureWafPolicyTest: "reads again and keeps a change made meanwhile
// when the etag is stale"
func TestReadsAgainAndKeepsAChangeMadeMeanwhileWhenTheEtagIsStale(t *testing.T) {
	api := newFakeAzure(true)
	var pauses []int
	puts := 0
	api.beforePut = func(f *fakeAzure) {
		if puts == 0 {
			f.setRules(append(f.rules(), frontDoorRule("ShieldonBans1", 90, []string{"9.9.9.9"})))
		}
		puts++
	}
	apply(t, azureWAF(t, api, &pauses, true, azureOptions{}), edge.Set{}, entries(t, "203.0.113.9"), nil)
	count := 0
	for _, r := range api.requests {
		if r.Method == "PUT" {
			count++
		}
	}
	oursEqual(t, api, map[string]azureRule{"ShieldonBans1": {90, []string{"9.9.9.9", "203.0.113.9"}}})
	if !slices.Equal(pauses, []int{1000}) || count != 2 {
		t.Errorf("pauses %v, puts %d", pauses, count)
	}
}

// PHP AzureWafPolicyTest: "gives up after three conflicts"
func TestGivesUpAfterThreeConflicts(t *testing.T) {
	api := newFakeAzure(true)
	api.beforePut = func(f *fakeAzure) { f.setRules(f.rules()) }
	_, err := azureWAF(t, api, nil, true, azureOptions{}).Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.9"), nil)
	expectAzureFailure(t, err, "Azure WAF answered with HTTP 412: PreconditionFailed: The condition specified using HTTP conditional header(s) is not met.")
}

// PHP AzureWafPolicyTest: "waits for a Front Door update Azure accepted to
// finish"
func TestWaitsForAFrontDoorUpdateAzureAcceptedToFinish(t *testing.T) {
	api := newFakeAzure(true)
	api.accepted = true
	api.updatingReads = 2
	var pauses []int
	after := apply(t, azureWAF(t, api, &pauses, true, azureOptions{}), edge.Set{}, entries(t, "203.0.113.9"), nil)
	if v, _ := after.Version("policy"); !slices.Equal(pauses, []int{1000, 1000}) || v != api.policy["etag"] {
		t.Errorf("pauses %v, version %q", pauses, v)
	}
	api.updatingReads = 10
	_, err := azureWAF(t, api, nil, true, azureOptions{maxPolls: 2}).Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.10"), nil)
	expectAzureFailure(t, err, "Azure WAF was still applying the change after about 2 seconds; the next run picks up where it stands.")
}

// PHP AzureWafPolicyTest: "reports an update that ended Failed"
func TestReportsAnUpdateThatEndedFailed(t *testing.T) {
	calls := 0
	http := signedIn(func(method, _ string) edge.Response {
		if method == "PUT" {
			return response(202, "")
		}
		calls++
		if calls == 1 {
			return response(200, `{"properties": {"customRules": {"rules": []}}, "etag": "e1"}`)
		}
		return response(200, `{"properties": {"provisioningState": "Failed"}}`)
	})
	_, err := azureWAF(t, http, nil, true, azureOptions{}).Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.9"), nil)
	expectAzureFailure(t, err, "Azure WAF could not apply the change: the policy update ended Failed")
}

// PHP AzureWafPolicyTest: "takes the etag from the header and writes
// without If-Match when there is none"
func TestTakesTheEtagFromTheHeaderAndWritesWithoutIfMatchWhenThereIsNone(t *testing.T) {
	answers := []edge.Response{
		{Status: 200, Body: `{"properties": {}}`, Headers: map[string]string{"etag": "from-header"}},
		response(200, `{"properties": {}}`),
		response(200, `{"properties": {}}`),
		response(200, `{"properties": {"provisioningState": "Succeeded"}}`),
	}
	http := signedIn(func(string, string) edge.Response {
		next := answers[0]
		answers = answers[1:]
		return next
	})
	waf := azureWAF(t, http, nil, true, azureOptions{})
	if v, _ := readSet(t, waf).Version("policy"); v != "from-header" {
		t.Errorf("version = %q", v)
	}
	after := apply(t, waf, edge.Set{}, entries(t, "203.0.113.9"), nil)
	if _, ok := http.requests[3].Headers["If-Match"]; ok {
		t.Error("If-Match sent")
	}
	if v, ok := after.Version("policy"); v != "" || !ok {
		t.Errorf("version = %q", v)
	}
}

// PHP AzureWafPolicyTest: "refuses more entries than the rules hold"
func TestRefusesMoreEntriesThanTheRulesHold(t *testing.T) {
	_, err := azureWAF(t, newFakeAzure(true), nil, true, azureOptions{maxRules: 1, valuesPerRule: 2}).
		Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.1", "203.0.113.2", "203.0.113.3"), nil)
	expectAzureFailure(t, err, "Azure WAF can hold 2 entries here and 3 are wanted; raise azure_max_rules (a policy holds 100 custom rules) or lower max_entries.")
}

// PHP AzureWafPolicyTest: "refuses to take over a priority another rule
// holds"
func TestRefusesToTakeOverAPriorityAnotherRuleHolds(t *testing.T) {
	api := newFakeAzure(true)
	api.setRules(append(api.rules(), map[string]any{"name": "Geo", "priority": 95, "ruleType": "MatchRule", "action": "Block", "matchConditions": []any{}}))
	_, err := azureWAF(t, api, nil, true, azureOptions{}).Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.9"), nil)
	expectAzureFailure(t, err, `Azure WAF gave an unexpected answer: the custom rule "Geo" has priority 95, which is kept for Shieldon's rules (90 to 99); move it or change azure_first_priority.`)

	// Go only: a long name is cut.
	api.setRules(append(api.rules()[:1], map[string]any{"name": strings.Repeat("G", 200), "priority": 90}))
	_, err = azureWAF(t, api, nil, true, azureOptions{}).Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.9"), nil)
	expectAzureFailure(t, err, `Azure WAF gave an unexpected answer: the custom rule "`+strings.Repeat("G", 128)+`" has priority 90, which is kept for Shieldon's rules (90 to 99); move it or change azure_first_priority.`)
}

// PHP AzureWafPolicyTest: "syncs the policy with the site's permanent
// bans, end to end"
func TestSyncsThePolicyWithTheSitesPermanentBansEndToEnd(t *testing.T) {
	b := newBanStore(t)
	b.save(rules.Deny("1.1.1.1", enums.ReasonManualBan, b.clock.Now(), time.Time{}))
	b.save(rules.Deny("2606:4700::1", enums.ReasonManualBan, b.clock.Now(), time.Time{}))
	api := newFakeAzure(true)
	api.setRules(append(api.rules(), frontDoorRule("ShieldonBans1", 90, []string{"3.3.3.3"})))
	sync := newSync(t, b.desired(nil, edge.DefaultMaxEntries), edge.Provider{Name: "azure", Blocklist: azureWAF(t, api, nil, true, azureOptions{})})
	if got := runOne(t, sync, false).Summary(); got != "azure (Azure WAF): 1 added, 1 removed, 0 unchanged; left out: 1 unsupported" {
		t.Error(got)
	}
	oursEqual(t, api, map[string]azureRule{"ShieldonBans1": {90, []string{"1.1.1.1"}}})
	if got := runOne(t, sync, false).Summary(); got != "azure (Azure WAF): 0 added, 0 removed, 1 unchanged; left out: 1 unsupported" {
		t.Error(got)
	}
}

// PHP AzureWafPolicyTest: "reports Azure's errors"
func TestReportsAzuresErrors(t *testing.T) {
	for name, c := range map[string]struct {
		answer  edge.Response
		message string
	}{
		"ARM error":        {azureError(403, "AuthorizationFailed", "The client does not have authorization to perform action."), "Azure WAF answered with HTTP 403: AuthorizationFailed: The client does not have authorization to perform action."},
		"Front Door error": {response(400, `{"code": "BadRequest", "message": "Invalid policy"}`), "Azure WAF answered with HTTP 400: BadRequest: Invalid policy"},
		"HTML":             {response(503, "<html>"), "Azure WAF answered with HTTP 503."},
		"not an object":    {response(200, "[]"), "Azure WAF gave an unexpected answer: a policy without properties."},
		"no properties":    {response(200, `{"name": "x"}`), "Azure WAF gave an unexpected answer: a policy without properties."},
		"unreadable value": {response(200, `{"properties": {"customRules": {"rules": [{"name": "ShieldonBans1", "matchConditions": [{"operator": "IPMatch", "matchValue": ["nope"]}]}]}}}`), "Azure WAF gave an unexpected answer: a value of Shieldon's rules that is not an IP address."},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := azureWAF(t, signedIn(func(string, string) edge.Response { return c.answer }), nil, true, azureOptions{}).Read(context.Background())
			expectAzureFailure(t, err, c.message)
		})
	}
}

// Go only: a failure to reach Azure stops the batch wherever it happens.
func TestStopsWhenAzureCannotBeReached(t *testing.T) {
	for _, failAt := range []int{1, 2, 3, 4} {
		calls := 0
		api := newFakeAzure(true)
		api.accepted = true
		http := failingHTTP{fail: func() bool { calls++; return calls == failAt }, next: api}
		_, err := azureWAF(t, http, nil, true, azureOptions{}).Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.9"), nil)
		expectAzureFailure(t, err, "Azure WAF could not be reached (network error).")
	}
	// The policy's held entries are checked before writing too.
	http := signedIn(func(string, string) edge.Response {
		return response(200, `{"properties": {"customRules": {"rules": [{"name": "ShieldonBans1", "matchConditions": [{"operator": "IPMatch", "matchValue": ["nope"]}]}]}}}`)
	})
	_, err := azureWAF(t, http, nil, true, azureOptions{}).Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.9"), nil)
	expectAzureFailure(t, err, "Azure WAF gave an unexpected answer: a value of Shieldon's rules that is not an IP address.")
	// A write refused for good, and a write given up with the context.
	refused := signedIn(func(method, _ string) edge.Response {
		if method == "PUT" {
			return azureError(400, "BadRequest", "Invalid policy")
		}
		return response(200, `{"properties": {}}`)
	})
	_, err = azureWAF(t, refused, nil, true, azureOptions{}).Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.9"), nil)
	expectAzureFailure(t, err, "Azure WAF answered with HTTP 400: BadRequest: Invalid policy")
}

// PHP AzureWafPolicyTest: "skips conditions of its rules that are not IP
// matches"
func TestSkipsConditionsOfItsRulesThatAreNotIPMatches(t *testing.T) {
	http := signedIn(func(string, string) edge.Response {
		return response(200, `{"properties": {"customRules": {"rules": [{"name": "ShieldonBans1", "matchConditions": [{"operator": "GeoMatch", "matchValue": ["TW"]}, {"operator": "IPMatch"}]}, {"name": "ShieldonBans2", "matchConditions": "x"}, "junk"]}}}`)
	})
	if n := readSet(t, azureWAF(t, http, nil, true, azureOptions{})).Count(); n != 0 {
		t.Errorf("count = %d", n)
	}
}

// PHP AzureWafPolicyTest: "waits with usleep by default" (Go: sleeps, and
// gives up with the context)
func TestAzureWaitsWithSleepByDefault(t *testing.T) {
	api := newFakeAzure(true)
	api.accepted = true
	cfg := azureConfig(true)
	cfg.PollMillis = 1
	waf, _ := edge.NewAzureWAFPolicy(api, azureCredentials(t, azureSecret), cfg)
	apply(t, waf, edge.Set{}, entries(t, "203.0.113.9"), nil)
	oursEqual(t, api, map[string]azureRule{"ShieldonBans1": {90, []string{"203.0.113.9"}}})

	for _, setUp := range []func(){
		func() { api.accepted = true },
		func() { api.accepted = false; api.beforePut = func(f *fakeAzure) { f.setRules(f.rules()) } },
	} {
		setUp()
		ctx, cancel := context.WithCancel(context.Background())
		paused := 0
		cfg.Pause = func(ctx context.Context, millis int) error {
			paused++
			cancel()
			return ctx.Err()
		}
		waf, _ := edge.NewAzureWAFPolicy(api, azureCredentials(t, azureSecret), cfg)
		if _, err := waf.Apply(ctx, edge.Set{}, entries(t, "203.0.113.10"), nil); err != context.Canceled || paused != 1 {
			t.Errorf("err = %v, paused %d", err, paused)
		}
	}
}

// PHP AzureWafPolicyTest: "refuses malformed settings"
func TestRefusesMalformedAzureSettings(t *testing.T) {
	gateway := enums.AzureWAFPolicyTypeApplicationGateway
	for name, c := range map[string]struct {
		change func(*edge.AzureWAFConfig)
		key    string
	}{
		"subscription":                      {func(c *edge.AzureWAFConfig) { c.SubscriptionID = "sub" }, "azure_subscription_id"},
		"resource group ending in a period": {func(c *edge.AzureWAFConfig) { c.ResourceGroup = "rg." }, "azure_resource_group"},
		"policy":                            {func(c *edge.AzureWAFConfig) { c.PolicyName = "a/b" }, "azure_policy_name"},
		"type":                              {func(c *edge.AzureWAFConfig) { c.Type = "cdn" }, "azure_policy_type"},
		"match variable":                    {func(c *edge.AzureWAFConfig) { c.MatchVariable = "socketaddr" }, "azure_match_variable"},
		"prefix":                            {func(c *edge.AzureWAFConfig) { c.RulePrefix = "Shieldon-Bans" }, "azure_rule_prefix"},
		"no rules":                          {func(c *edge.AzureWAFConfig) { c.RulePrefix, c.FirstPriority, c.MaxRules = "S", 1, 0 }, "azure_max_rules"},
		"too many rules":                    {func(c *edge.AzureWAFConfig) { c.FirstPriority, c.MaxRules = 1, 101 }, "azure_max_rules"},
		"negative priority":                 {func(c *edge.AzureWAFConfig) { c.FirstPriority = -1 }, "azure_first_priority"},
		"gateway priority 0":                {func(c *edge.AzureWAFConfig) { c.Type, c.FirstPriority = gateway, 0 }, "azure_first_priority"},
		"gateway priorities past 100":       {func(c *edge.AzureWAFConfig) { c.Type, c.FirstPriority, c.MaxRules = gateway, 95, 10 }, "azure_first_priority"},
		"values per rule":                   {func(c *edge.AzureWAFConfig) { c.FirstPriority, c.MaxRules, c.ValuesPerRule = 1, 1, 601 }, "azure_values_per_rule"},
		"negative values per rule":          {func(c *edge.AzureWAFConfig) { c.ValuesPerRule = -1 }, "azure_values_per_rule"},
		"no polls":                          {func(c *edge.AzureWAFConfig) { c.FirstPriority, c.MaxRules, c.MaxPolls = 1, 1, 0 }, "azure_values_per_rule"},
		"negative interval":                 {func(c *edge.AzureWAFConfig) { c.PollMillis = -1 }, "azure_values_per_rule"},
	} {
		cfg := azureConfig(true)
		c.change(&cfg)
		_, err := edge.NewAzureWAFPolicy(newFakeAzure(true), azureCredentials(t, azureSecret), cfg)
		if settingKey(t, err) != c.key {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// PHP AzureWafPolicyTest: "refuses malformed credentials without quoting
// the secret"
func TestRefusesMalformedAzureCredentialsWithoutQuotingTheSecret(t *testing.T) {
	for name, c := range map[string]struct {
		args [3]string
		key  string
	}{
		"tenant": {[3]string{"contoso tenant", azureClient, azureSecret}, "azure_tenant_id"},
		"client": {[3]string{azureTenant, "app", azureSecret}, "azure_client_id"},
		"secret": {[3]string{azureTenant, azureClient, "se cret"}, "azure_client_secret"},
	} {
		_, err := edge.NewAzureClientCredentials(c.args[0], c.args[1], c.args[2])
		if settingKey(t, err) != c.key || strings.Contains(err.Error(), "se cret") {
			t.Errorf("%s: %v", name, err)
		}
	}
	credentials := azureCredentials(t, azureSecret)
	if credentials.TenantID() != azureTenant || credentials.ClientID() != azureClient {
		t.Error(credentials.TenantID(), credentials.ClientID())
	}
}

// PHP AzureWafPolicyTest: "keeps the client secret and the token out of
// var_dump() and serialize()"
func TestKeepsTheClientSecretAndTheTokenOutOfPrinting(t *testing.T) {
	credentials := azureCredentials(t, azureSecret)
	if token, err := credentials.AccessToken(context.Background(), newFakeAzure(true), clock.NewFrozenAt(1_765_000_000)); err != nil || token != azureToken {
		t.Fatalf("token %q, %v", token, err)
	}
	waf := azureWAF(t, newFakeAzure(true), nil, true, azureOptions{credentials: credentials})
	for _, verb := range []string{"%v", "%+v", "%#v"} {
		for _, shown := range []string{fmt.Sprintf(verb, *waf), fmt.Sprintf(verb, credentials)} {
			if strings.Contains(shown, azureSecret) || strings.Contains(shown, azureToken) {
				t.Errorf("%s: %s", verb, shown)
			}
		}
	}
}

// Go only: the policy is written back as PHP's json_encode() writes it,
// every character outside ASCII and every control character escaped.
func TestWritesThePolicyBackAsPHPWritesIt(t *testing.T) {
	api := newFakeAzure(true)
	api.policy["tags"] = map[string]any{"note": "é😀\b\f\n\r\t\"\\\x01/~\x7f"}
	apply(t, azureWAF(t, api, nil, true, azureOptions{}), edge.Set{}, entries(t, "203.0.113.9"), nil)
	body := api.requests[len(api.requests)-1].Body
	if want := `"tags":{"note":"\u00e9\ud83d\ude00\b\f\n\r\t\"\\\u0001/~` + "\x7f" + `"}`; !strings.Contains(body, want) {
		t.Errorf("body = %s", body)
	}
}
