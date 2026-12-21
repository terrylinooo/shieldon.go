package edge

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
)

// Azure WAF's API and limits.
const (
	AzureWAFProvider              = "Azure WAF"
	AzureARM                      = "https://management.azure.com"
	AzureFrontDoorAPI             = "2024-02-01"
	AzureApplicationGatewayAPI    = "2024-05-01"
	AzureMaxRules                 = 100 // custom rules a policy holds at most
	AzureMaxValues                = 600 // IP ranges one rule holds at most (Front Door; Application Gateway with CRS 3.2 or DRS)
	AzureApplicationGatewayValues = 540 // IP ranges one Application Gateway match condition holds with CRS 3.1 or older, the default there
	AzureMaxAttempts              = 3   // writes of one batch, the first included
)

// AzureWAFConfig configures an AzureWAFPolicy. Start from
// DefaultAzureWAFConfig, which has PHP's defaults.
type AzureWAFConfig struct {
	SubscriptionID string
	ResourceGroup  string
	PolicyName     string
	// Type is front_door (the default) or application_gateway.
	Type enums.AzureWAFPolicyType
	// RulePrefix names Shieldon's rules, before their number: letters and
	// digits, starting with a letter ("ShieldonBans").
	RulePrefix string
	// FirstPriority is the priority of the first of Shieldon's rules; the
	// next MaxRules - 1 are reserved for the others (90).
	FirstPriority int
	// MaxRules is the most rules Shieldon keeps, 1 to 100 (10).
	MaxRules int
	// ValuesPerRule is the number of ranges per rule, at most 600; 0
	// means 600 on Front Door and 540 on Application Gateway.
	ValuesPerRule int
	// MatchVariable is the address a Front Door rule compares
	// (SocketAddr); Application Gateway rules compare RemoteAddr.
	MatchVariable enums.AzureMatchVariable
	// IPv6 pushes IPv6 bans too (Front Door only); off by default, since
	// the Front Door reference does not say whether IPMatch takes them.
	IPv6 bool
	// Clock dates the access tokens; nil means the system clock.
	Clock contracts.Clock
	// PollMillis is the wait between two reads of a policy still being
	// updated, and before a write is tried again (1000).
	PollMillis int
	// MaxPolls is the number of reads before the update is reported as
	// still running (120).
	MaxPolls int
	// Pause waits between polls; nil sleeps.
	Pause PauseFunc
}

// DefaultAzureWAFConfig returns the configuration with PHP's defaults and
// no subscription, resource group or policy.
func DefaultAzureWAFConfig() AzureWAFConfig {
	return AzureWAFConfig{
		Type: enums.AzureWAFPolicyTypeFrontDoor, RulePrefix: "ShieldonBans", FirstPriority: 90, MaxRules: 10,
		MatchVariable: enums.AzureMatchVariableSocketAddr, PollMillis: 1000, MaxPolls: 120,
	}
}

// AzureWAFPolicy is the custom rules of an Azure WAF policy, on Front Door
// or on Application Gateway, that block the banned addresses with an
// IPMatch condition, through Azure Resource Manager (PHP AzureWafPolicy):
//
//   - Front Door: Microsoft.Network/FrontDoorWebApplicationFirewallPolicies
//     (https://learn.microsoft.com/en-us/rest/api/frontdoorservice/webapplicationfirewall/policies/create-or-update),
//     whose PUT may answer 202 and finish later.
//   - Application Gateway: Microsoft.Network/ApplicationGatewayWebApplicationFirewallPolicies
//     (https://learn.microsoft.com/en-us/rest/api/application-gateway/web-application-firewall-policies/create-or-update).
//
// A policy is read and written whole. The driver owns the custom rules
// named "{RulePrefix}1", "{RulePrefix}2", ... with the priorities from
// FirstPriority up, and leaves every other rule and setting as it reads
// them. One rule holds at most ValuesPerRule ranges, so the entries are
// split across as many rules as they need, up to MaxRules.
//
// Limits (https://learn.microsoft.com/en-us/azure/azure-resource-manager/management/azure-subscription-service-limits):
// 100 custom rules per policy on both; 600 IP ranges per custom rule on
// Front Door; 540 IP ranges per match condition on Application Gateway,
// 600 with CRS 3.2 or DRS. Priorities are unique in a policy, from 1 to
// 100 on Application Gateway, whose IPMatch takes IPv4 only.
//
// Apply reads the policy again, applies the batch to the rules as they
// are then, and writes it with the etag it read, in the body and in
// If-Match. The two references document the etag but no If-Match
// parameter; when Azure refuses a write as a conflict (HTTP 409 or 412)
// the driver reads and tries again, up to AzureMaxAttempts, and when it
// does not check, the last write wins and the next run converges.
//
// Signs in with an Entra ID app's client secret (AzureClientCredentials);
// the app needs read and write on the one policy.
type AzureWAFPolicy struct {
	http           Sender
	credentials    *AzureClientCredentials
	subscriptionID string
	resourceGroup  string
	policyName     string
	policyType     enums.AzureWAFPolicyType
	rulePrefix     string
	ours           *regexp.Regexp
	firstPriority  int
	maxRules       int
	valuesPerRule  int
	matchVariable  enums.AzureMatchVariable
	ipv6           bool
	clock          contracts.Clock
	pollMillis     int
	maxPolls       int
	pause          PauseFunc
}

var _ Blocklist = (*AzureWAFPolicy)(nil)

var (
	// PHP's \w under /u (PCRE2 10.44, UCP): letters, digits, nonspacing
	// marks and connector punctuation (the underscore among them).
	azureResourceGroup = regexp.MustCompile(`^[-\p{L}\p{N}\p{Mn}\p{Pc}.()]{0,89}[-\p{L}\p{N}\p{Mn}\p{Pc}()]$`)
	azurePolicyName    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
	azureRulePrefix    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,99}$`)
)

// NewAzureWAFPolicy returns the driver of the policy cfg names, signing in
// with credentials. It returns an *InvalidSettingError when an id, a
// name, the type, the match variable or a number is malformed, or
// credentials is nil (empty Key). A nil http means NewHTTPSender(nil).
func NewAzureWAFPolicy(http Sender, credentials *AzureClientCredentials, cfg AzureWAFConfig) (*AzureWAFPolicy, error) {
	if credentials == nil {
		return nil, invalidSetting("", "The Azure WAF edge needs client credentials.")
	}
	http = httpOrDefault(http)
	if !azureGUID.MatchString(cfg.SubscriptionID) {
		return nil, invalidSetting("azure_subscription_id", "The Azure subscription id must be a GUID.")
	}
	if !azureResourceGroup.MatchString(cfg.ResourceGroup) {
		return nil, invalidSetting("azure_resource_group", "The Azure resource group must be 1 to 90 letters, digits, periods, underscores, hyphens and parentheses, not ending in a period.")
	}
	if !azurePolicyName.MatchString(cfg.PolicyName) {
		return nil, invalidSetting("azure_policy_name", "The Azure WAF policy name must be 1 to 128 letters, digits, periods, underscores and hyphens.")
	}
	if _, ok := enums.ParseAzureWAFPolicyType(string(cfg.Type)); !ok {
		return nil, invalidSetting("azure_policy_type", "azure_policy_type must be front_door or application_gateway.")
	}
	if _, ok := enums.ParseAzureMatchVariable(string(cfg.MatchVariable)); !ok {
		return nil, invalidSetting("azure_match_variable", "azure_match_variable must be SocketAddr or RemoteAddr.")
	}
	if !azureRulePrefix.MatchString(cfg.RulePrefix) {
		return nil, invalidSetting("azure_rule_prefix", "The Azure rule prefix must be letters and digits, starting with a letter, at most 100.")
	}
	if cfg.MaxRules < 1 || cfg.MaxRules > AzureMaxRules {
		return nil, invalidSetting("azure_max_rules", "The Azure WAF rules Shieldon keeps must be 1 to 100.")
	}
	isGateway := cfg.Type == enums.AzureWAFPolicyTypeApplicationGateway
	least := 0
	if isGateway {
		least = 1
	}
	if cfg.FirstPriority < least || (isGateway && cfg.FirstPriority+cfg.MaxRules-1 > 100) {
		return nil, invalidSetting("azure_first_priority", "The Azure rule priorities must be at least 0, and from 1 to 100 on Application Gateway, all of them.")
	}
	values := cfg.ValuesPerRule
	if values == 0 {
		values = AzureMaxValues
		if isGateway {
			values = AzureApplicationGatewayValues
		}
	}
	if values < 1 || values > AzureMaxValues || cfg.PollMillis < 0 || cfg.MaxPolls < 1 {
		return nil, invalidSetting("azure_values_per_rule", "The Azure ranges per rule must be 1 to 600, the poll interval at least 0 and the polls at least 1.")
	}
	c := cfg.Clock
	if c == nil {
		c = clock.System{}
	}
	return &AzureWAFPolicy{
		http: http, credentials: credentials, subscriptionID: cfg.SubscriptionID, resourceGroup: cfg.ResourceGroup,
		policyName: cfg.PolicyName, policyType: cfg.Type, rulePrefix: cfg.RulePrefix,
		ours:          regexp.MustCompile(`^` + cfg.RulePrefix + `[1-9][0-9]{0,2}$`),
		firstPriority: cfg.FirstPriority, maxRules: cfg.MaxRules, valuesPerRule: values,
		matchVariable: cfg.MatchVariable, ipv6: cfg.IPv6, clock: c,
		pollMillis: cfg.PollMillis, maxPolls: cfg.MaxPolls, pause: pauseOrSleep(cfg.Pause),
	}, nil
}

// Provider returns "Azure WAF".
func (a *AzureWAFPolicy) Provider() string { return AzureWAFProvider }

// BatchSize returns Capacity: the policy is written whole, so one batch
// may be as large as the rules hold.
func (a *AzureWAFPolicy) BatchSize() int { return a.Capacity() }

// ValuesPerRule returns the ranges one rule holds.
func (a *AzureWAFPolicy) ValuesPerRule() int { return a.valuesPerRule }

// Capacity returns the most entries the rules hold.
func (a *AzureWAFPolicy) Capacity() int { return a.maxRules * a.valuesPerRule }

func (a *AzureWAFPolicy) frontDoor() bool {
	return a.policyType == enums.AzureWAFPolicyTypeFrontDoor
}

// Normalize keeps IPv4, and IPv6 on Front Door when asked.
func (a *AzureWAFPolicy) Normalize(entry Entry) (Entry, bool) {
	if entry.Family() == enums.IPFamilyV4 {
		return entry, true
	}
	return entry, a.ipv6 && a.frontDoor()
}

// Read reads Shieldon's rules, with the policy's etag.
func (a *AzureWAFPolicy) Read(ctx context.Context) (Set, error) {
	policy, etag, err := a.get(ctx)
	if err != nil {
		return Set{}, err
	}
	held, repeated, err := a.held(policy)
	if err != nil {
		return Set{}, err
	}
	return NewSet(held.list(), nil, map[string]string{"policy": etag}, repeated), nil
}

// Apply writes the policy with the batch applied to the rules as they are
// now.
func (a *AzureWAFPolicy) Apply(ctx context.Context, current Set, add, remove []Entry) (Set, error) {
	for attempt := 1; ; attempt++ {
		policy, etag, err := a.get(ctx)
		if err != nil {
			return Set{}, err
		}
		held, _, err := a.held(policy)
		if err != nil {
			return Set{}, err
		}
		for _, entry := range remove {
			held.remove(entry.CIDR())
		}
		for _, entry := range add {
			held.put(entry)
		}
		if held.len() > a.Capacity() {
			return Set{}, TooMany(AzureWAFProvider, held.len(), a.Capacity(), "raise azure_max_rules (a policy holds 100 custom rules) or lower max_entries.")
		}
		others, err := a.others(policy)
		if err != nil {
			return Set{}, err
		}
		a.setRules(policy, append(others, a.build(held.list())...))

		headers := map[string]string{"Content-Type": "application/json"}
		if etag != "" {
			headers["If-Match"] = etag
		}
		response, err := a.send(ctx, "PUT", headers, encodeJSON(policy))
		if err != nil {
			return Set{}, err
		}
		if response.IsSuccessful() {
			etag, err := a.settle(ctx, response)
			if err != nil {
				return Set{}, err
			}
			return current.With(add, remove, map[string]string{"policy": etag}), nil
		}
		if attempt < AzureMaxAttempts && (response.Status == 409 || response.Status == 412) {
			if err := a.pause(ctx, a.pollMillis); err != nil {
				return Set{}, err
			}
			continue
		}
		return Set{}, a.refused(response)
	}
}

// settle returns the etag of the policy once the write is done: at once
// for a 200 or 201 that says so, after polling the policy for a 202 or an
// update still in progress. It returns a *SyncFailedError when the update
// failed or is still running after the last poll.
func (a *AzureWAFPolicy) settle(ctx context.Context, response Response) (string, error) {
	policy := decodeObject(response.Body)
	pending := response.Status == 202 || policy == nil
	for poll := 0; ; poll++ {
		state := dig(policy, "properties", "provisioningState")
		if state == "Failed" || state == "Canceled" {
			return "", OperationFailed(AzureWAFProvider, fmt.Sprintf("the policy update ended %s", state))
		}
		if !pending && (state == nil || state == "Succeeded") {
			return stringOr(dig(policy, "etag"), ""), nil
		}
		if poll >= a.maxPolls {
			return "", StillPending(AzureWAFProvider, a.pollMillis*a.maxPolls/1000)
		}
		if err := a.pause(ctx, a.pollMillis); err != nil {
			return "", err
		}
		var err error
		if policy, _, err = a.get(ctx); err != nil {
			return "", err
		}
		pending = false
	}
}

// get returns the policy as Azure holds it, and its etag ("" without
// one).
func (a *AzureWAFPolicy) get(ctx context.Context) (map[string]any, string, error) {
	response, err := a.send(ctx, "GET", map[string]string{"Accept": "application/json"}, "")
	if err != nil {
		return nil, "", err
	}
	policy := decodeObject(response.Body)
	if !response.IsSuccessful() {
		return nil, "", a.refused(response)
	}
	if _, ok := dig(policy, "properties").(map[string]any); !ok {
		return nil, "", Unexpected(AzureWAFProvider, "a policy without properties")
	}
	etag := dig(policy, "etag")
	if etag == nil {
		if header, ok := response.Header("etag"); ok {
			etag = header
		}
	}
	return policy, stringOr(etag, ""), nil
}

// held returns the entries Shieldon's rules hold, keyed by CIDR, and the
// values that repeat one. It returns a *SyncFailedError when a value
// cannot be read.
func (a *AzureWAFPolicy) held(policy map[string]any) (entryMap, []string, error) {
	held := entryMap{at: map[string]placed{}}
	var repeated []string
	valuesKey := "matchValues"
	if a.frontDoor() {
		valuesKey = "matchValue"
	}
	for _, rule := range a.rules(policy) {
		if !a.isOurs(rule) {
			continue
		}
		conditions, _ := dig(rule, "matchConditions").([]any)
		for _, condition := range conditions {
			values, isList := dig(condition, valuesKey).([]any)
			if dig(condition, "operator") != "IPMatch" || !isList {
				continue
			}
			for _, value := range values {
				entry, err := NewEntry(stringOr(value, ""), "", time.Time{})
				if err != nil {
					return entryMap{}, nil, Unexpected(AzureWAFProvider, "a value of Shieldon's rules that is not an IP address")
				}
				if held.has(entry.CIDR()) {
					repeated = append(repeated, value.(string))
					continue
				}
				held.put(entry)
			}
		}
	}
	return held, repeated, nil
}

// others returns the policy's custom rules that are not Shieldon's, as
// they are. It returns a *SyncFailedError when one of them holds a
// priority reserved for Shieldon's rules.
func (a *AzureWAFPolicy) others(policy map[string]any) ([]any, error) {
	others := []any{}
	last := a.firstPriority + a.maxRules - 1
	for _, rule := range a.rules(policy) {
		if a.isOurs(rule) {
			continue
		}
		if priority, ok := jsonInt(dig(rule, "priority")); ok && priority >= int64(a.firstPriority) && priority <= int64(last) {
			name := stringOr(dig(rule, "name"), "")
			if len(name) > 128 {
				name = name[:128]
			}
			return nil, Unexpected(AzureWAFProvider, fmt.Sprintf(
				`the custom rule "%s" has priority %d, which is kept for Shieldon's rules (%d to %d); move it or change azure_first_priority`,
				name, priority, a.firstPriority, last))
		}
		others = append(others, rule)
	}
	return others, nil
}

// build returns Shieldon's rules for entries, ValuesPerRule each.
func (a *AzureWAFPolicy) build(entries []Entry) []any {
	var rules []any
	for i, chunk := range chunks(entries, a.valuesPerRule) {
		values := make([]string, len(chunk))
		for j, entry := range chunk {
			values[j] = entry.Notation()
		}
		name := a.rulePrefix + strconv.Itoa(i+1)
		priority := a.firstPriority + i
		if a.frontDoor() {
			rules = append(rules, object{
				{"name", name}, {"priority", priority}, {"enabledState", "Enabled"}, {"ruleType", "MatchRule"},
				{"matchConditions", []any{object{
					{"matchVariable", string(a.matchVariable)}, {"operator", "IPMatch"},
					{"negateCondition", false}, {"matchValue", values},
				}}},
				{"action", "Block"},
			})
			continue
		}
		rules = append(rules, object{
			{"name", name}, {"priority", priority}, {"state", "Enabled"}, {"ruleType", "MatchRule"},
			{"matchConditions", []any{object{
				{"matchVariables", []any{object{{"variableName", "RemoteAddr"}}}},
				{"operator", "IPMatch"}, {"matchValues", values},
			}}},
			{"action", "Block"},
		})
	}
	return rules
}

func (a *AzureWAFPolicy) isOurs(rule any) bool {
	name, ok := dig(rule, "name").(string)
	return ok && a.ours.MatchString(name)
}

// rules returns the custom rules: properties.customRules.rules on Front
// Door, properties.customRules on Application Gateway.
func (a *AzureWAFPolicy) rules(policy map[string]any) []any {
	path := []string{"properties", "customRules"}
	if a.frontDoor() {
		path = append(path, "rules")
	}
	rules, _ := dig(policy, path...).([]any)
	return rules
}

// setRules puts rules in policy, as get returned it, with its properties.
func (a *AzureWAFPolicy) setRules(policy map[string]any, rules []any) {
	properties := policy["properties"].(map[string]any)
	if !a.frontDoor() {
		properties["customRules"] = rules
		return
	}
	list, ok := properties["customRules"].(map[string]any)
	if !ok {
		list = map[string]any{}
		properties["customRules"] = list
	}
	list["rules"] = rules
}

// send sends one request for the policy, signed in.
func (a *AzureWAFPolicy) send(ctx context.Context, method string, headers map[string]string, body string) (Response, error) {
	token, err := a.credentials.AccessToken(ctx, a.http, a.clock)
	if err != nil {
		return Response{}, err
	}
	headers["Authorization"] = "Bearer " + token
	kind, version := "ApplicationGatewayWebApplicationFirewallPolicies", AzureApplicationGatewayAPI
	if a.frontDoor() {
		kind, version = "FrontDoorWebApplicationFirewallPolicies", AzureFrontDoorAPI
	}
	url := fmt.Sprintf("%s/subscriptions/%s/resourceGroups/%s/providers/Microsoft.Network/%s/%s?api-version=%s",
		AzureARM, a.subscriptionID, rawURLEncode(a.resourceGroup), kind, a.policyName, version)
	return a.http.Send(ctx, AzureWAFProvider, method, url, headers, body)
}

// refused returns Azure's error: {"error": {"code", "message"}}, or
// {"code", "message"} on Front Door.
func (a *AzureWAFPolicy) refused(response Response) *SyncFailedError {
	json, _ := response.JSON()
	failure := dig(json, "error")
	if !isArray(failure) {
		failure = json
	}
	detail := stringOr(dig(failure, "code"), "")
	if message, ok := dig(failure, "message").(string); ok {
		detail += ": " + message
	}
	return Refused(AzureWAFProvider, response.Status, strings.Trim(detail, ": "))
}

// decodeObject returns body decoded when it is a JSON object, or nil.
// Objects are kept as objects, so that what is written back keeps "{}"
// where Azure sent one.
func decodeObject(body string) map[string]any {
	v, _ := decodeJSON(body)
	object, _ := v.(map[string]any)
	return object
}
