package edge_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/rules"
)

// The test doubles of the edge tests (PHP tests/Core/Fakes: FakeEdge,
// ReadCountingRules, ScriptedEdgeHttp, FakeAwsWaf, FakeAzure,
// FakeGoogleCloud). FakeCloudflare is fakes.Cloudflare, shared with the
// plain-Go edge test.

// RuntimeException is a foreign error, as PHP's RuntimeException in the
// tests: Describe names it by its type only.
type RuntimeException struct{ message string }

func (e *RuntimeException) Error() string { return e.message }

type edgeBatch struct {
	Add, Remove, Duplicates []string
}

// fakeEdge is an edge firewall in memory, for Sync: keeps its entries,
// counts the batches, and can fail on a given Apply call or on Read (PHP
// FakeEdge).
type fakeEdge struct {
	order       []string
	entries     map[string]edge.Entry
	batches     []edgeBatch
	duplicates  []string
	failOnApply int
	failOnRead  error
	batchSize   int
	normalize   func(edge.Entry) (edge.Entry, bool)
}

func newFakeEdge(batchSize int) *fakeEdge {
	return &fakeEdge{entries: map[string]edge.Entry{}, batchSize: batchSize}
}

func (f *fakeEdge) seed(t *testing.T, ranges ...string) {
	for _, r := range ranges {
		f.put(mustEntry(t, r))
	}
}

func (f *fakeEdge) put(entry edge.Entry) {
	if _, ok := f.entries[entry.CIDR()]; !ok {
		f.order = append(f.order, entry.CIDR())
	}
	f.entries[entry.CIDR()] = entry
}

func (f *fakeEdge) cidrs() []string {
	out := []string{}
	for _, cidr := range f.order {
		if _, ok := f.entries[cidr]; ok {
			out = append(out, cidr)
		}
	}
	return out
}

func (f *fakeEdge) Provider() string { return "Fake" }
func (f *fakeEdge) BatchSize() int   { return f.batchSize }

func (f *fakeEdge) Normalize(entry edge.Entry) (edge.Entry, bool) {
	if f.normalize == nil {
		return entry, true
	}
	return f.normalize(entry)
}

func (f *fakeEdge) Read(context.Context) (edge.Set, error) {
	if f.failOnRead != nil {
		return edge.Set{}, f.failOnRead
	}
	list := []edge.Entry{}
	for _, cidr := range f.cidrs() {
		list = append(list, f.entries[cidr])
	}
	return edge.NewSet(list, nil, map[string]string{"list": "v1"}, f.duplicates), nil
}

func (f *fakeEdge) Apply(_ context.Context, current edge.Set, add, remove []edge.Entry) (edge.Set, error) {
	if f.failOnApply == len(f.batches)+1 {
		return edge.Set{}, &RuntimeException{"apply failed"}
	}
	batch := edgeBatch{Add: cidrsOf(add), Remove: cidrsOf(remove)}
	if d := current.Duplicates(); len(d) > 0 {
		batch.Duplicates = d
		f.duplicates = slices.DeleteFunc(f.duplicates, func(id string) bool { return slices.Contains(d, id) })
	}
	f.batches = append(f.batches, batch)
	for _, entry := range remove {
		delete(f.entries, entry.CIDR())
		f.order = slices.DeleteFunc(f.order, func(c string) bool { return c == entry.CIDR() })
	}
	for _, entry := range add {
		f.put(entry)
	}
	return current.With(add, remove, nil), nil
}

func cidrsOf(entries []edge.Entry) []string {
	out := []string{}
	for _, e := range entries {
		out = append(out, e.CIDR())
	}
	return out
}

// readCountingRules counts the rules read out of a store: read through
// EdgeBans, listed through List (PHP ReadCountingRules).
type readCountingRules struct {
	rules.RuleRepository
	read, listed int
}

func (r *readCountingRules) List(ctx context.Context, ruleType enums.RuleType, limit, offset int) ([]rules.Rule, error) {
	list, err := r.RuleRepository.List(ctx, ruleType, limit, offset)
	r.listed += len(list)
	return list, err
}

func (r *readCountingRules) EdgeBans(ctx context.Context, manual bool, limit int, after *rules.Rule) ([]rules.Rule, error) {
	list, err := r.RuleRepository.EdgeBans(ctx, manual, limit, after)
	r.read += len(list)
	return list, err
}

// scriptedHTTP answers with a function, given the method and URL, and
// keeps every request (PHP ScriptedEdgeHttp).
type scriptedHTTP struct {
	answer   func(method, url string) edge.Response
	requests []fakes.EdgeRequest
}

func scripted(answer func(method, url string) edge.Response) *scriptedHTTP {
	return &scriptedHTTP{answer: answer}
}

func always(response edge.Response) *scriptedHTTP {
	return scripted(func(string, string) edge.Response { return response })
}

func (s *scriptedHTTP) Send(_ context.Context, _, method, url string, headers map[string]string, body string) (edge.Response, error) {
	s.requests = append(s.requests, fakes.EdgeRequest{Method: method, URL: url, Headers: headers, Body: body})
	return s.answer(method, url), nil
}

func response(status int, body string) edge.Response {
	return edge.Response{Status: status, Body: body, Headers: map[string]string{}}
}

func encode(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// generic returns a JSON text as generic values, for comparing; nil when
// it is not JSON.
func generic(text string) any {
	var v any
	_ = json.Unmarshal([]byte(text), &v)
	return v
}

func sameJSON(t *testing.T, got string, want any) {
	t.Helper()
	if !reflect.DeepEqual(generic(got), generic(encode(want))) {
		t.Errorf("JSON = %s, want %s", got, encode(want))
	}
}

// --- AWS WAF -------------------------------------------------------------

const (
	awsKey    = "AKIAIOSFODNN7EXAMPLE"
	awsSecret = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
	awsV4ID   = "a1b2c3d4-5678-90ab-cdef-000000000004"
	awsV6ID   = "a1b2c3d4-5678-90ab-cdef-000000000006"
)

type awsSet struct {
	Name, ID, Version string
	Addresses         []string
	Description       string
	LockToken         string
}

// fakeAWSWAF is the GetIPSet and UpdateIPSet actions of AWS WAF (WAFV2),
// kept in memory (PHP FakeAwsWaf). UpdateIPSet checks the lock token and,
// as AWS does, replaces the description too, clearing it when none is
// sent. beforeUpdate runs before each update is judged, to stand for
// another client's change; throttle answers that many updates with
// ThrottlingException.
type fakeAWSWAF struct {
	sets         map[string]*awsSet
	requests     []fakes.EdgeRequest
	beforeUpdate func(*fakeAWSWAF)
	throttle     int
	tokens       int
	scope        string
	region       string
}

func newFakeAWSWAF(scope, region string) *fakeAWSWAF {
	f := &fakeAWSWAF{scope: scope, region: region, sets: map[string]*awsSet{}}
	f.sets[awsV4ID] = &awsSet{Name: "shieldon-v4", ID: awsV4ID, Version: "IPV4", Addresses: []string{}, Description: "Shieldon bans", LockToken: f.token()}
	f.sets[awsV6ID] = &awsSet{Name: "shieldon-v6", ID: awsV6ID, Version: "IPV6", Addresses: []string{}, LockToken: f.token()}
	return f
}

func (f *fakeAWSWAF) token() string {
	f.tokens++
	return fmt.Sprintf("%08x-0000-4000-8000-%012x", f.tokens, f.tokens)
}

func (f *fakeAWSWAF) actions() []string {
	out := []string{}
	for _, r := range f.requests {
		out = append(out, r.Headers["X-Amz-Target"])
	}
	return out
}

func (f *fakeAWSWAF) count(action string) int {
	n := 0
	for _, a := range f.actions() {
		if a == "AWSWAF_20190729."+action {
			n++
		}
	}
	return n
}

func (f *fakeAWSWAF) Send(_ context.Context, _, method, url string, headers map[string]string, body string) (edge.Response, error) {
	f.requests = append(f.requests, fakes.EdgeRequest{Method: method, URL: url, Headers: headers, Body: body})
	if method != "POST" || url != "https://wafv2."+f.region+".amazonaws.com/" || headers["Content-Type"] != "application/x-amz-json-1.1" {
		return awsError(404, "UnknownOperationException", ""), nil
	}
	date := headers["X-Amz-Date"]
	credential := "AWS4-HMAC-SHA256 Credential=" + awsKey + "/" + date[:min(8, len(date))] + "/" + f.region + "/wafv2/aws4_request, "
	if !strings.HasPrefix(headers["Authorization"], credential) {
		return awsError(400, "IncompleteSignatureException", "The request signature does not conform to AWS standards."), nil
	}
	var input struct {
		Name, Scope string
		ID          string `json:"Id"`
		Addresses   []string
		LockToken   string
		Description *string
	}
	_ = json.Unmarshal([]byte(body), &input)
	set := f.sets[input.ID]
	if set == nil || input.Name != set.Name || input.Scope != f.scope {
		return awsError(400, "WAFNonexistentItemException", "AWS WAF couldn’t perform the operation because your resource doesn’t exist."), nil
	}
	switch headers["X-Amz-Target"] {
	case "AWSWAF_20190729.GetIPSet":
		ipSet := map[string]any{"Name": set.Name, "Id": set.ID, "IPAddressVersion": set.Version, "Addresses": set.Addresses,
			"ARN": "arn:aws:wafv2:" + f.region + ":123456789012:regional/ipset/" + set.Name + "/" + set.ID}
		if set.Description != "" {
			ipSet["Description"] = set.Description
		}
		return edge.Response{Status: 200, Body: encode(map[string]any{"IPSet": ipSet, "LockToken": set.LockToken}), Headers: map[string]string{"content-type": "application/x-amz-json-1.1"}}, nil
	case "AWSWAF_20190729.UpdateIPSet":
		if f.beforeUpdate != nil {
			f.beforeUpdate(f)
		}
		if f.throttle > 0 {
			f.throttle--
			return awsError(400, "ThrottlingException", "Rate exceeded"), nil
		}
		if input.LockToken != set.LockToken {
			return awsError(400, "WAFOptimisticLockException", "AWS WAF couldn’t save your changes because someone changed the resource after you started to edit it. Reapply your changes."), nil
		}
		set.Addresses = append([]string{}, input.Addresses...)
		set.Description = ""
		if input.Description != nil {
			set.Description = *input.Description
		}
		set.LockToken = f.token()
		return response(200, encode(map[string]any{"NextLockToken": set.LockToken})), nil
	}
	return awsError(400, "UnknownOperationException", ""), nil
}

func awsError(status int, kind, message string) edge.Response {
	return edge.Response{Status: status, Body: encode(map[string]any{"__type": "com.amazonaws.wafv2#" + kind, "message": message}),
		Headers: map[string]string{"x-amzn-errortype": kind + ":http://internal.amazon.com/coral/com.amazonaws.wafv2/"}}
}

// --- Azure ---------------------------------------------------------------

const (
	azureTenant       = "72f988bf-86f1-41af-91ab-2d7cd011db47"
	azureClient       = "00001111-aaaa-2222-bbbb-3333cccc4444"
	azureSecret       = "A1bC2dE3fH4iJ5kL6mN7oP8qR9sT0u~secret"
	azureSubscription = "00000000-1111-2222-3333-444444444444"
	azureToken        = "eyJ0eXAiOiJKV1QiLCJhbGciOiJSUzI1NiJ9.arm-token"
)

// fakeAzure is Entra ID's token endpoint for client credentials and one
// Azure WAF policy behind Azure Resource Manager, in memory (PHP
// FakeAzure). A PUT whose If-Match is not the policy's etag is refused
// with 412. On Front Door with accepted, a PUT answers 202 and the policy
// reads as "Updating" updatingReads times. beforePut stands for another
// client's change.
type fakeAzure struct {
	frontDoor     bool
	policy        map[string]any
	etags         int
	requests      []fakes.EdgeRequest
	accepted      bool
	updatingReads int
	beforePut     func(*fakeAzure)
	signIns       int
}

func newFakeAzure(frontDoor bool) *fakeAzure {
	f := &fakeAzure{frontDoor: frontDoor, etags: 1}
	if frontDoor {
		f.policy = jsonObject(`{
			"name": "ShieldonPolicy",
			"id": "/subscriptions/` + azureSubscription + `/resourceGroups/rg-web/providers/Microsoft.Network/FrontDoorWebApplicationFirewallPolicies/ShieldonPolicy",
			"type": "Microsoft.Network/frontdoorwebapplicationfirewallpolicies",
			"location": "Global",
			"tags": {},
			"sku": {"name": "Premium_AzureFrontDoor"},
			"properties": {
				"policySettings": {"enabledState": "Enabled", "mode": "Prevention", "requestBodyCheck": "Enabled"},
				"customRules": {"rules": [{
					"name": "AllowOffice", "priority": 1, "enabledState": "Enabled", "ruleType": "MatchRule",
					"matchConditions": [{"matchVariable": "SocketAddr", "selector": null, "operator": "IPMatch", "negateCondition": false, "matchValue": ["198.51.100.0/24"], "transforms": []}],
					"action": "Allow"
				}]},
				"managedRules": {"managedRuleSets": [{"ruleSetType": "Microsoft_DefaultRuleSet", "ruleSetVersion": "2.1", "ruleSetAction": "Block", "exclusions": [], "ruleGroupOverrides": []}]},
				"frontendEndpointLinks": [],
				"securityPolicyLinks": [],
				"resourceState": "Enabled",
				"provisioningState": "Succeeded"
			}
		}`)
	} else {
		f.policy = jsonObject(`{
			"name": "shieldon-policy",
			"id": "/subscriptions/` + azureSubscription + `/resourceGroups/rg-web/providers/Microsoft.Network/ApplicationGatewayWebApplicationFirewallPolicies/shieldon-policy",
			"type": "Microsoft.Network/applicationgatewaywebapplicationfirewallpolicies",
			"location": "westus",
			"properties": {
				"customRules": [{
					"name": "Rule1", "priority": 1, "ruleType": "MatchRule", "action": "Allow", "state": "Enabled",
					"matchConditions": [{"matchVariables": [{"variableName": "RemoteAddr", "selector": null}], "operator": "IPMatch", "negationConditon": false, "matchValues": ["198.51.100.0/24"], "transforms": []}]
				}],
				"policySettings": {"state": "Enabled", "mode": "Prevention", "requestBodyCheck": true, "maxRequestBodySizeInKb": 128, "fileUploadLimitInMb": 100},
				"managedRules": {"managedRuleSets": [{"ruleSetType": "OWASP", "ruleSetVersion": "3.2"}], "exclusions": []},
				"provisioningState": "Succeeded",
				"resourceState": "Enabled"
			}
		}`)
	}
	f.policy["etag"] = `W/"1"`
	return f
}

func jsonObject(text string) map[string]any {
	var v map[string]any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		// unreachable: the fixtures are valid JSON.
		panic(err)
	}
	return v
}

func (f *fakeAzure) path() string {
	kind := "ApplicationGatewayWebApplicationFirewallPolicies/shieldon-policy"
	if f.frontDoor {
		kind = "FrontDoorWebApplicationFirewallPolicies/ShieldonPolicy"
	}
	return "/subscriptions/" + azureSubscription + "/resourceGroups/rg-web/providers/Microsoft.Network/" + kind
}

func (f *fakeAzure) properties() map[string]any { return f.policy["properties"].(map[string]any) }

// rules returns the custom rules as Azure holds them.
func (f *fakeAzure) rules() []any {
	if f.frontDoor {
		return f.properties()["customRules"].(map[string]any)["rules"].([]any)
	}
	return f.properties()["customRules"].([]any)
}

type azureRule struct {
	Priority int
	Values   []string
}

// ours returns Shieldon's rules: name => priority and values.
func (f *fakeAzure) ours() map[string]azureRule {
	ours := map[string]azureRule{}
	valuesKey := "matchValues"
	if f.frontDoor {
		valuesKey = "matchValue"
	}
	for _, r := range f.rules() {
		rule := r.(map[string]any)
		name := rule["name"].(string)
		if !strings.HasPrefix(name, "ShieldonBans") {
			continue
		}
		condition := rule["matchConditions"].([]any)[0].(map[string]any)
		values := []string{}
		for _, v := range condition[valuesKey].([]any) {
			values = append(values, v.(string))
		}
		ours[name] = azureRule{int(rule["priority"].(float64)), values}
	}
	return ours
}

func (f *fakeAzure) setRules(rules []any) {
	rules = generic(encode(rules)).([]any)
	if f.frontDoor {
		f.properties()["customRules"].(map[string]any)["rules"] = rules
	} else {
		f.properties()["customRules"] = rules
	}
	f.etags++
	f.policy["etag"] = fmt.Sprintf(`W/"%d"`, f.etags)
}

func (f *fakeAzure) Send(_ context.Context, _, method, rawURL string, headers map[string]string, body string) (edge.Response, error) {
	f.requests = append(f.requests, fakes.EdgeRequest{Method: method, URL: rawURL, Headers: headers, Body: body})
	if strings.HasPrefix(rawURL, "https://login.microsoftonline.com/") {
		return f.token(rawURL, body), nil
	}
	if headers["Authorization"] != "Bearer "+azureToken {
		return azureError(401, "InvalidAuthenticationToken", "The access token is invalid."), nil
	}
	version := "2024-05-01"
	if f.frontDoor {
		version = "2024-02-01"
	}
	if rawURL != "https://management.azure.com"+f.path()+"?api-version="+version {
		return azureError(404, "ResourceNotFound", "The Resource was not found."), nil
	}
	switch method {
	case "GET":
		policy := generic(encode(f.policy)).(map[string]any)
		if f.updatingReads > 0 {
			f.updatingReads--
			policy["properties"].(map[string]any)["provisioningState"] = "Updating"
		}
		return edge.Response{Status: 200, Body: encode(policy), Headers: map[string]string{"etag": f.policy["etag"].(string)}}, nil
	case "PUT":
		return f.put(headers, body), nil
	}
	return azureError(405, "MethodNotAllowed", ""), nil
}

func (f *fakeAzure) token(rawURL, body string) edge.Response {
	form, _ := url.ParseQuery(body)
	want := url.Values{"client_id": {azureClient}, "client_secret": {azureSecret}, "scope": {"https://management.azure.com/.default"}, "grant_type": {"client_credentials"}}
	if rawURL != "https://login.microsoftonline.com/"+azureTenant+"/oauth2/v2.0/token" || !reflect.DeepEqual(form, want) {
		return response(401, encode(map[string]any{
			"error": "invalid_client", "error_description": "AADSTS7000215: Invalid client secret provided.\r\nTrace ID: 0000aaaa", "error_codes": []int{7000215},
		}))
	}
	f.signIns++
	return response(200, `{"token_type": "Bearer", "expires_in": 3599, "access_token": "`+azureToken+`"}`)
}

func (f *fakeAzure) put(headers map[string]string, body string) edge.Response {
	if f.beforePut != nil {
		f.beforePut(f)
	}
	if match, ok := headers["If-Match"]; ok && match != f.policy["etag"] {
		return azureError(412, "PreconditionFailed", "The condition specified using HTTP conditional header(s) is not met.")
	}
	policy := generic(body).(map[string]any)
	f.etags++
	policy["etag"] = fmt.Sprintf(`W/"%d"`, f.etags)
	policy["properties"].(map[string]any)["provisioningState"] = "Succeeded"
	f.policy = policy
	if f.accepted {
		f.updatingReads = max(1, f.updatingReads)
		return edge.Response{Status: 202, Body: encode(policy), Headers: map[string]string{"location": "https://management.azure.com/operations/1"}}
	}
	return response(200, encode(policy))
}

func azureError(status int, code, message string) edge.Response {
	return response(status, encode(map[string]any{"error": map[string]any{"code": code, "message": message}}))
}

// --- Google Cloud --------------------------------------------------------

const (
	googleEmail   = "shieldon@acme-prod.iam.gserviceaccount.com"
	googleProject = "acme-prod"
	googleToken   = "ya29.c.b0Aaekm1-access-token"
)

var googleKey = sync.OnceValue(func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		// unreachable: crypto/rand does not fail.
		panic(err)
	}
	return key
})

// serviceAccountKey returns the service account's JSON key, with a
// private key made once per run; project "" leaves project_id out.
func serviceAccountKey(project string) string {
	der, _ := x509.MarshalPKCS8PrivateKey(googleKey())
	key := map[string]any{
		"type": "service_account", "private_key_id": "abc123",
		"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"client_email": googleEmail, "client_id": "1234567890", "token_uri": "https://evil.example/token",
	}
	if project != "" {
		key["project_id"] = project
	}
	return encode(key)
}

type googleGroup struct {
	Type     string
	Items    []string
	Capacity int
}

// fakeGoogleCloud is Google's OAuth token endpoint for service accounts
// and the parts of the Network Security API that GoogleAddressGroups
// uses, in memory (PHP FakeGoogleCloud). The token endpoint checks the
// JWT's signature with the account's public key and its claims. Items
// keep their order; each operation answers "not done" pendingPolls times,
// then done, with failWith as its error.
type fakeGoogleCloud struct {
	groups       map[string]*googleGroup
	requests     []fakes.EdgeRequest
	assertions   []map[string]any
	pendingPolls int
	failWith     string
	expiresIn    int
	operations   map[string]int
	opOrder      int
}

func newFakeGoogleCloud() *fakeGoogleCloud {
	return &fakeGoogleCloud{
		groups: map[string]*googleGroup{
			"shieldon-v4": {Type: "IPV4", Items: []string{}, Capacity: 10_000},
			"shieldon-v6": {Type: "IPV6", Items: []string{}, Capacity: 10_000},
		},
		pendingPolls: 1, expiresIn: 3599, operations: map[string]int{},
	}
}

// calls returns "METHOD path" of every request but the sign-ins.
func (f *fakeGoogleCloud) calls() []string {
	out := []string{}
	for _, r := range f.requests {
		if rest, ok := strings.CutPrefix(r.URL, "https://networksecurity.googleapis.com/v1/"); ok {
			out = append(out, r.Method+" "+rest)
		}
	}
	return out
}

var googleGroupPath = regexp.MustCompile(`^projects/` + googleProject + `/locations/global/addressGroups/([^/:]+)(:\w+)?$`)

func (f *fakeGoogleCloud) Send(_ context.Context, _, method, rawURL string, headers map[string]string, body string) (edge.Response, error) {
	f.requests = append(f.requests, fakes.EdgeRequest{Method: method, URL: rawURL, Headers: headers, Body: body})
	if rawURL == "https://oauth2.googleapis.com/token" {
		return f.token(body), nil
	}
	if headers["Authorization"] != "Bearer "+googleToken {
		return googleError(401, "UNAUTHENTICATED", "Request had invalid authentication credentials."), nil
	}
	path := strings.TrimPrefix(rawURL, "https://networksecurity.googleapis.com/v1/")
	if m := googleGroupPath.FindStringSubmatch(path); m != nil {
		group := f.groups[m[1]]
		switch {
		case group == nil:
			return googleError(404, "NOT_FOUND", "Resource '"+path+"' was not found"), nil
		case method == "GET" && m[2] == "":
			answer := map[string]any{"name": "projects/" + googleProject + "/locations/global/addressGroups/" + m[1], "type": group.Type, "capacity": group.Capacity, "purpose": []string{"CLOUD_ARMOR"}}
			if len(group.Items) > 0 {
				answer["items"] = group.Items
			}
			return response(200, encode(answer)), nil
		case method == "POST" && (m[2] == ":addItems" || m[2] == ":removeItems"):
			return f.change(group, body, m[2] == ":addItems"), nil
		}
		return googleError(404, "NOT_FOUND", "no such method"), nil
	}
	if _, ok := f.operations[path]; ok && method == "GET" {
		f.operations[path]--
		return f.operation(path), nil
	}
	return googleError(404, "NOT_FOUND", "no such path"), nil
}

func (f *fakeGoogleCloud) token(body string) edge.Response {
	form, _ := url.ParseQuery(body)
	jwt := strings.Split(form.Get("assertion"), ".")
	if form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" || len(jwt) != 3 {
		return response(400, `{"error": "invalid_grant", "error_description": "Invalid grant"}`)
	}
	part := func(s string) []byte { b, _ := base64.RawURLEncoding.DecodeString(s); return b }
	digest := sha256.Sum256([]byte(jwt[0] + "." + jwt[1]))
	valid := rsa.VerifyPKCS1v15(&googleKey().PublicKey, crypto.SHA256, digest[:], part(jwt[2])) == nil
	var header, claims map[string]any
	_ = json.Unmarshal(part(jwt[0]), &header)
	_ = json.Unmarshal(part(jwt[1]), &claims)
	if !valid || !reflect.DeepEqual(header, map[string]any{"alg": "RS256", "typ": "JWT"}) {
		return response(400, `{"error": "invalid_grant", "error_description": "Invalid JWT Signature."}`)
	}
	f.assertions = append(f.assertions, claims)
	return response(200, encode(map[string]any{"access_token": googleToken, "expires_in": f.expiresIn, "token_type": "Bearer"}))
}

func (f *fakeGoogleCloud) change(group *googleGroup, body string, add bool) edge.Response {
	var input struct{ Items []string }
	_ = json.Unmarshal([]byte(body), &input)
	for _, item := range input.Items {
		if add {
			group.Items = append(group.Items, item)
		} else {
			group.Items = slices.DeleteFunc(group.Items, func(held string) bool { return held == item })
		}
	}
	f.opOrder++
	name := fmt.Sprintf("projects/%s/locations/global/operations/operation-%d", googleProject, f.opOrder)
	f.operations[name] = f.pendingPolls
	return f.operation(name)
}

func (f *fakeGoogleCloud) operation(name string) edge.Response {
	answer := map[string]any{"name": name, "metadata": map[string]any{"verb": "update"}}
	if f.operations[name] <= 0 {
		answer["done"] = true
		if f.failWith == "" {
			answer["response"] = map[string]any{"@type": "type.googleapis.com/google.cloud.networksecurity.v1.AddressGroup"}
		} else {
			answer["error"] = map[string]any{"code": 9, "message": f.failWith}
		}
	}
	return response(200, encode(answer))
}

func googleError(status int, code, message string) edge.Response {
	return response(status, encode(map[string]any{"error": map[string]any{"code": status, "message": message, "status": code}}))
}

// failingHTTP fails a request when fail says so, as an unreachable
// provider, and passes the others to next.
type failingHTTP struct {
	fail func() bool
	next edge.Sender
}

func (f failingHTTP) Send(ctx context.Context, provider, method, url string, headers map[string]string, body string) (edge.Response, error) {
	if f.fail() {
		return edge.Response{}, edge.Unreachable(provider, "network error")
	}
	return f.next.Send(ctx, provider, method, url, headers, body)
}
