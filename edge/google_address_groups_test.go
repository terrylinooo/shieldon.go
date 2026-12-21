package edge_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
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

type armorOptions struct {
	clock    *clock.Frozen
	ipv4Only bool
	maxPolls int
}

func serviceAccount(t *testing.T, project string) *edge.GoogleServiceAccount {
	t.Helper()
	account, err := edge.NewGoogleServiceAccount(serviceAccountKey(project))
	if err != nil {
		t.Fatal(err)
	}
	return account
}

func cloudArmor(t *testing.T, http edge.Sender, pauses *[]int, o armorOptions) *edge.GoogleAddressGroups {
	t.Helper()
	cfg := edge.DefaultGoogleConfig()
	cfg.IPv4Group, cfg.IPv6Group = "shieldon-v4", "shieldon-v6"
	if o.ipv4Only {
		cfg.IPv6Group = ""
	}
	cfg.Clock = clock.NewFrozenAt(1_765_000_000)
	if o.clock != nil {
		cfg.Clock = o.clock
	}
	if o.maxPolls != 0 {
		cfg.MaxPolls = o.maxPolls
	}
	cfg.Pause = func(_ context.Context, millis int) error {
		if pauses != nil {
			*pauses = append(*pauses, millis)
		}
		return nil
	}
	groups, err := edge.NewGoogleAddressGroups(http, serviceAccount(t, googleProject), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return groups
}

func expectGoogleFailure(t *testing.T, err error, message string) {
	t.Helper()
	expectEdgeFailure(t, err, "Google Cloud Armor", message, googleToken)
}

// googleSignedIn answers Google's sign-in, and the rest with answer.
func googleSignedIn(answer func(method, url string) edge.Response) *scriptedHTTP {
	return scripted(func(method, url string) edge.Response {
		if strings.Contains(url, "oauth2") {
			return response(200, `{"access_token": "t", "expires_in": 3600}`)
		}
		return answer(method, url)
	})
}

// PHP GoogleAddressGroupsTest: "signs in with a JWT the account's key
// signs, and keeps the token until it is about to expire"
func TestSignsInWithAJWTTheAccountsKeySignsAndKeepsTheToken(t *testing.T) {
	api := newFakeGoogleCloud()
	frozen := clock.NewFrozenAt(1_765_000_000)
	groups := cloudArmor(t, api, nil, armorOptions{clock: frozen})
	readSet(t, groups)
	readSet(t, groups)
	want := map[string]any{
		"iss": googleEmail, "scope": "https://www.googleapis.com/auth/cloud-platform", "aud": "https://oauth2.googleapis.com/token",
		"iat": float64(1_765_000_000), "exp": float64(1_765_003_600),
	}
	if len(api.assertions) != 1 || !reflect.DeepEqual(api.assertions[0], want) || api.requests[0].URL != "https://oauth2.googleapis.com/token" ||
		api.requests[0].Headers["Content-Type"] != "application/x-www-form-urlencoded" || api.requests[1].Headers["Authorization"] != "Bearer "+googleToken {
		t.Errorf("assertions %v", api.assertions)
	}
	frozen.Advance((3599 - 61) * time.Second)
	readSet(t, groups)
	if len(api.assertions) != 1 {
		t.Errorf("%d sign-ins", len(api.assertions))
	}
	frozen.Advance(time.Second)
	readSet(t, groups)
	if len(api.assertions) != 2 || api.assertions[1]["iat"] != float64(1_765_003_539) {
		t.Errorf("assertions %v", api.assertions)
	}
}

// PHP GoogleAddressGroupsTest: "reads both address groups"
func TestReadsBothAddressGroups(t *testing.T) {
	api := newFakeGoogleCloud()
	api.groups["shieldon-v4"].Items = []string{"192.0.2.44", "198.51.100.0/24", "192.0.2.44/32"}
	api.groups["shieldon-v6"].Items = []string{"2001:db8::/48"}
	set := readSet(t, cloudArmor(t, api, nil, armorOptions{}))
	if ref, _ := set.Ref(mustEntry(t, "192.0.2.44")); !slices.Equal(cidrList(set.Entries()), []string{"192.0.2.44/32", "198.51.100.0/24", "2001:db8::/48"}) ||
		ref != "192.0.2.44" || !slices.Equal(set.Duplicates(), []string{"ipv4 192.0.2.44/32"}) ||
		!slices.Equal(api.calls(), []string{"GET projects/acme-prod/locations/global/addressGroups/shieldon-v4", "GET projects/acme-prod/locations/global/addressGroups/shieldon-v6"}) {
		t.Errorf("set %q %q, calls %q", cidrList(set.Entries()), set.Duplicates(), api.calls())
	}
}

// PHP GoogleAddressGroupsTest: "removes items as Google holds them and
// adds the new ones, waiting for each operation"
func TestRemovesItemsAsGoogleHoldsThemAndAddsTheNewOnes(t *testing.T) {
	api := newFakeGoogleCloud()
	api.groups["shieldon-v4"].Items = []string{"192.0.2.44/32", "198.51.100.0/24", "192.0.2.44"}
	var pauses []int
	groups := cloudArmor(t, api, &pauses, armorOptions{})
	current := readSet(t, groups)
	banned, _ := edge.NewEntry("203.0.113.9", enums.ReasonManualBan, time.Time{})

	after := apply(t, groups, current, []edge.Entry{banned, mustEntry(t, "2001:db8::/48")}, entries(t, "198.51.100.0/24", "203.0.113.200"))
	group := "projects/acme-prod/locations/global/addressGroups/"
	operation := "projects/acme-prod/locations/global/operations/operation-"
	want := []string{
		"POST " + group + "shieldon-v4:removeItems", "GET " + operation + "1",
		"POST " + group + "shieldon-v4:addItems", "GET " + operation + "2",
		"POST " + group + "shieldon-v6:addItems", "GET " + operation + "3",
	}
	if !slices.Equal(api.groups["shieldon-v4"].Items, []string{"192.0.2.44/32", "203.0.113.9"}) || !slices.Equal(api.groups["shieldon-v6"].Items, []string{"2001:db8::/48"}) ||
		!slices.Equal(api.calls()[2:], want) {
		t.Errorf("items %q %q, calls %q", api.groups["shieldon-v4"].Items, api.groups["shieldon-v6"].Items, api.calls())
	}
	sameJSON(t, api.requests[3].Body, map[string]any{"items": []string{"192.0.2.44", "198.51.100.0/24", "203.0.113.200"}})
	if api.requests[3].Headers["Content-Type"] != "application/json" || !slices.Equal(pauses, []int{1000, 1000, 1000}) ||
		!slices.Equal(cidrList(after.Entries()), []string{"192.0.2.44/32", "203.0.113.9/32", "2001:db8::/48"}) || len(after.Duplicates()) != 0 {
		t.Errorf("pauses %v, after %q", pauses, cidrList(after.Entries()))
	}
}

// PHP GoogleAddressGroupsTest: "does not poll an operation that is done at
// once, nor call for an empty batch"
func TestDoesNotPollAnOperationThatIsDoneAtOnceNorCallForAnEmptyBatch(t *testing.T) {
	api := newFakeGoogleCloud()
	api.pendingPolls = 0
	var pauses []int
	groups := cloudArmor(t, api, &pauses, armorOptions{})
	apply(t, groups, edge.Set{}, entries(t, "203.0.113.9"), nil)
	apply(t, groups, edge.Set{}, nil, nil)
	if !slices.Equal(api.calls(), []string{"POST projects/acme-prod/locations/global/addressGroups/shieldon-v4:addItems"}) || len(pauses) != 0 {
		t.Errorf("calls %q, pauses %v", api.calls(), pauses)
	}
}

// PHP GoogleAddressGroupsTest: "reports an operation that failed or is
// still running"
func TestReportsAnOperationThatFailedOrIsStillRunning(t *testing.T) {
	api := newFakeGoogleCloud()
	api.failWith = "Address group capacity exceeded."
	_, err := cloudArmor(t, api, nil, armorOptions{}).Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.9"), nil)
	expectGoogleFailure(t, err, "Google Cloud Armor could not apply the change: Address group capacity exceeded.")

	api.failWith = ""
	api.pendingPolls = 10
	_, err = cloudArmor(t, api, nil, armorOptions{maxPolls: 3}).Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.9"), nil)
	expectGoogleFailure(t, err, "Google Cloud Armor was still applying the change after about 3 seconds; the next run picks up where it stands.")
}

// PHP GoogleAddressGroupsTest: "reports an operation error without a
// message"
func TestReportsAnOperationErrorWithoutAMessage(t *testing.T) {
	http := googleSignedIn(func(string, string) edge.Response {
		return response(200, `{"name": "projects/p1234/locations/global/operations/op-1", "done": true, "error": {"code": 13}}`)
	})
	_, err := cloudArmor(t, http, nil, armorOptions{}).Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.9"), nil)
	expectGoogleFailure(t, err, "Google Cloud Armor could not apply the change.")
}

// PHP GoogleAddressGroupsTest: "syncs the address groups with the site's
// permanent bans, end to end"
func TestSyncsTheAddressGroupsWithTheSitesPermanentBansEndToEnd(t *testing.T) {
	b := newBanStore(t)
	b.save(rules.Deny("1.1.1.1", enums.ReasonManualBan, b.clock.Now(), time.Time{}))
	b.save(rules.Deny("2606:4700::1", enums.ReasonManualBan, b.clock.Now(), time.Time{}))
	api := newFakeGoogleCloud()
	api.pendingPolls = 0
	api.groups["shieldon-v4"].Items = []string{"3.3.3.3"}
	sync := newSync(t, b.desired(nil, edge.DefaultMaxEntries), edge.Provider{Name: "google", Blocklist: cloudArmor(t, api, nil, armorOptions{})})
	if got := runOne(t, sync, true).Summary(); got != "google (Google Cloud Armor): dry run, would add 2 and remove 1, 0 unchanged" {
		t.Error(got)
	}
	if got := runOne(t, sync, false).Summary(); got != "google (Google Cloud Armor): 2 added, 1 removed, 0 unchanged" ||
		!slices.Equal(api.groups["shieldon-v4"].Items, []string{"1.1.1.1"}) || !slices.Equal(api.groups["shieldon-v6"].Items, []string{"2606:4700::1"}) {
		t.Error(got)
	}
	if got := runOne(t, sync, false).Summary(); got != "google (Google Cloud Armor): 0 added, 0 removed, 2 unchanged" {
		t.Error(got)
	}
}

// PHP GoogleAddressGroupsTest: "removes a hand-made IPv4-mapped item from
// the IPv6 group it is in, and adds the IPv4 ban"
func TestRemovesAHandMadeIPv4MappedItemFromTheIPv6Group(t *testing.T) {
	b := newBanStore(t)
	b.save(rules.Deny("1.1.1.1", enums.ReasonManualBan, b.clock.Now(), time.Time{}))
	api := newFakeGoogleCloud()
	api.pendingPolls = 0
	api.groups["shieldon-v6"].Items = []string{"::ffff:1.1.1.1"}
	groups := cloudArmor(t, api, nil, armorOptions{})
	if set := readSet(t, groups); set.Count() != 0 || !slices.Equal(set.Duplicates(), []string{"ipv6 ::ffff:1.1.1.1"}) {
		t.Errorf("duplicates %q", set.Duplicates())
	}
	sync := newSync(t, b.desired(nil, edge.DefaultMaxEntries), edge.Provider{Name: "google", Blocklist: groups})
	if got := runOne(t, sync, false).Summary(); got != "google (Google Cloud Armor): 1 added, 1 removed, 0 unchanged; 1 duplicate items" ||
		!slices.Equal(api.groups["shieldon-v4"].Items, []string{"1.1.1.1"}) || len(api.groups["shieldon-v6"].Items) != 0 || len(readSet(t, groups).Duplicates()) != 0 {
		t.Error(got)
	}
}

// PHP GoogleAddressGroupsTest: "holds the versions it has a group for"
func TestHoldsTheVersionsItHasAGroupFor(t *testing.T) {
	groups := cloudArmor(t, newFakeGoogleCloud(), nil, armorOptions{ipv4Only: true})
	_, v6 := groups.Normalize(mustEntry(t, "2001:db8::1"))
	_, v4 := groups.Normalize(mustEntry(t, "1.1.1.1"))
	if v6 || !v4 || groups.Provider() != "Google Cloud Armor" || groups.BatchSize() != 1000 || groups.ProjectID() != "acme-prod" {
		t.Error(groups.Provider(), groups.BatchSize(), groups.ProjectID())
	}
	// A removal of an entry Google holds no item for sends its notation.
	api := newFakeGoogleCloud()
	api.pendingPolls = 0
	api.groups["shieldon-v4"].Items = []string{"1.1.1.1"}
	apply(t, cloudArmor(t, api, nil, armorOptions{ipv4Only: true}), edge.Set{}, nil, entries(t, "1.1.1.1", "2001:db8::1"))
	if len(api.groups["shieldon-v4"].Items) != 0 {
		t.Errorf("items %q", api.groups["shieldon-v4"].Items)
	}
}

// PHP GoogleAddressGroupsTest: "reports Google's errors with the token
// redacted"
func TestReportsGooglesErrorsWithTheTokenRedacted(t *testing.T) {
	http := scripted(func(_, url string) edge.Response {
		if strings.Contains(url, "oauth2") {
			return response(200, `{"access_token": "`+googleToken+`", "expires_in": 3600}`)
		}
		return googleError(403, "PERMISSION_DENIED", "Permission 'networksecurity.addressGroups.get' denied for "+googleToken)
	})
	_, err := cloudArmor(t, http, nil, armorOptions{}).Read(context.Background())
	expectGoogleFailure(t, err, "Google Cloud Armor answered with HTTP 403: PERMISSION_DENIED: Permission 'networksecurity.addressGroups.get' denied for [redacted]")
}

// PHP GoogleAddressGroupsTest: "reports a sign-in Google refuses"
func TestReportsASignInGoogleRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		answer  edge.Response
		message string
	}{
		"invalid grant":      {response(400, `{"error": "invalid_grant", "error_description": "Invalid JWT Signature."}`), "Google Cloud Armor could not sign in (HTTP 400): invalid_grant: Invalid JWT Signature."},
		"error only":         {response(401, `{"error": "invalid_client"}`), "Google Cloud Armor could not sign in (HTTP 401): invalid_client"},
		"HTML":               {response(502, "<html>"), "Google Cloud Armor could not sign in (HTTP 502)."},
		"no token":           {response(200, `{"token_type": "Bearer"}`), "Google Cloud Armor gave an unexpected answer: no access token from the sign-in."},
		"no expiry":          {response(200, `{"access_token": "t"}`), "Google Cloud Armor gave an unexpected answer: no access token from the sign-in."},
		"token with a space": {response(200, `{"access_token": "a b", "expires_in": 60}`), "Google Cloud Armor gave an unexpected answer: no access token from the sign-in."},
		"no lifetime":        {response(200, `{"access_token": "t", "expires_in": 0}`), "Google Cloud Armor gave an unexpected answer: no access token from the sign-in."},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := cloudArmor(t, always(c.answer), nil, armorOptions{}).Read(context.Background())
			expectGoogleFailure(t, err, c.message)
		})
	}
	// Go only: Google cannot be reached for the sign-in.
	http := failingHTTP{fail: func() bool { return true }}
	_, err := cloudArmor(t, http, nil, armorOptions{}).Read(context.Background())
	expectGoogleFailure(t, err, "Google Cloud Armor could not be reached (network error).")
}

// PHP GoogleAddressGroupsTest: "takes an expiry sent as a numeric string"
func TestTakesAnExpirySentAsANumericString(t *testing.T) {
	for _, expiry := range []string{`"3600"`, `"99999999999999999999"`, `4102444800000`} {
		http := scripted(func(_, url string) edge.Response {
			if strings.Contains(url, "oauth2") {
				return response(200, `{"access_token": "t", "expires_in": `+expiry+`}`)
			}
			return response(200, `{"type": "IPV4"}`)
		})
		frozen := clock.NewFrozenAt(1_765_000_000)
		groups := cloudArmor(t, http, nil, armorOptions{ipv4Only: true, clock: frozen})
		if readSet(t, groups).Count() != 0 {
			t.Error("entries")
		}
		// A lifetime past a century is kept to a century.
		frozen.Advance(50 * 365 * 24 * time.Hour)
		readSet(t, groups)
		if signIns := strings.Count(fmt.Sprint(http.requests), "oauth2"); expiry != `"3600"` && signIns != 1 {
			t.Errorf("%s: %d sign-ins", expiry, signIns)
		}
	}
}

// PHP GoogleAddressGroupsTest: "refuses answers it does not understand"
func TestRefusesGoogleAnswersItDoesNotUnderstand(t *testing.T) {
	for name, c := range map[string]struct {
		answer  edge.Response
		message string
	}{
		"not JSON":         {response(200, "oops"), "Google Cloud Armor answered with HTTP 200."},
		"wrong type":       {response(200, `{"type": "IPV6"}`), `Google Cloud Armor gave an unexpected answer: the ipv4 address group "shieldon-v4" is not of type IPV4; give each address version its own group.`},
		"items not a list": {response(200, `{"type": "IPV4", "items": "1.1.1.1"}`), "Google Cloud Armor gave an unexpected answer: the address group items are not a list."},
		"unreadable item":  {response(200, `{"type": "IPV4", "items": ["nope"]}`), "Google Cloud Armor gave an unexpected answer: an item that cannot be read."},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := cloudArmor(t, googleSignedIn(func(string, string) edge.Response { return c.answer }), nil, armorOptions{}).Read(context.Background())
			expectGoogleFailure(t, err, c.message)
		})
	}
}

// PHP GoogleAddressGroupsTest: "refuses a change without a usable
// operation name"
func TestRefusesAChangeWithoutAUsableOperationName(t *testing.T) {
	for _, answer := range []string{`{}`, `{"name": "https://evil.example/x"}`, `{"name": "projects/p/locations/global/operations/../../addressGroups/x"}`} {
		http := googleSignedIn(func(string, string) edge.Response { return response(200, answer) })
		_, err := cloudArmor(t, http, nil, armorOptions{}).Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.9"), nil)
		expectGoogleFailure(t, err, "Google Cloud Armor gave an unexpected answer: no operation name for the change.")
	}
}

// Go only: a failure to reach Google while changing or polling stops the
// batch.
func TestStopsWhenGoogleCannotBeReached(t *testing.T) {
	for _, failAt := range []int{2, 3} {
		calls := 0
		http := failingHTTP{fail: func() bool { calls++; return calls == failAt }, next: newFakeGoogleCloud()}
		_, err := cloudArmor(t, http, nil, armorOptions{}).Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.9"), nil)
		expectGoogleFailure(t, err, "Google Cloud Armor could not be reached (network error).")
	}
	calls := 0
	http := failingHTTP{fail: func() bool { calls++; return calls == 2 }, next: newFakeGoogleCloud()}
	_, err := cloudArmor(t, http, nil, armorOptions{}).Read(context.Background())
	expectGoogleFailure(t, err, "Google Cloud Armor could not be reached (network error).")
}

// PHP GoogleAddressGroupsTest: "waits with usleep by default and takes the
// project from the settings" (Go: sleeps, and gives up with the context)
func TestGoogleWaitsWithSleepByDefaultAndTakesTheProjectFromTheSettings(t *testing.T) {
	api := newFakeGoogleCloud()
	cfg := edge.DefaultGoogleConfig()
	cfg.IPv4Group, cfg.ProjectID, cfg.PollMillis = "shieldon-v4", "acme-prod", 1
	groups, err := edge.NewGoogleAddressGroups(api, serviceAccount(t, ""), cfg)
	if err != nil {
		t.Fatal(err)
	}
	apply(t, groups, edge.Set{}, entries(t, "203.0.113.9"), nil)
	if !slices.Equal(api.groups["shieldon-v4"].Items, []string{"203.0.113.9"}) {
		t.Errorf("items %q", api.groups["shieldon-v4"].Items)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := groups.Apply(ctx, edge.Set{}, entries(t, "203.0.113.10"), nil); err != context.Canceled {
		t.Errorf("err = %v", err)
	}
}

// PHP GoogleAddressGroupsTest: "refuses malformed settings"
func TestRefusesMalformedGoogleSettings(t *testing.T) {
	for name, c := range map[string]struct {
		project string
		change  func(*edge.GoogleConfig)
		key     string
	}{
		"no project":      {"", func(c *edge.GoogleConfig) { c.IPv4Group = "a" }, "google_project_id"},
		"bad project":     {googleProject, func(c *edge.GoogleConfig) { c.IPv4Group, c.ProjectID = "a", "Acme Prod" }, "google_project_id"},
		"bad location":    {googleProject, func(c *edge.GoogleConfig) { c.IPv4Group, c.Location = "a", "Global/x" }, "google_location"},
		"no group":        {googleProject, func(*edge.GoogleConfig) {}, "google_ipv4_group"},
		"bad group":       {googleProject, func(c *edge.GoogleConfig) { c.IPv6Group = "a/b" }, "google_ipv6_group"},
		"batch too large": {googleProject, func(c *edge.GoogleConfig) { c.IPv4Group, c.BatchSize = "a", 20_001 }, "google_batch_size"},
		"no polls":        {googleProject, func(c *edge.GoogleConfig) { c.IPv4Group, c.MaxPolls = "a", 0 }, "google_batch_size"},
	} {
		cfg := edge.DefaultGoogleConfig()
		c.change(&cfg)
		_, err := edge.NewGoogleAddressGroups(newFakeGoogleCloud(), serviceAccount(t, c.project), cfg)
		if settingKey(t, err) != c.key {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// PHP GoogleAddressGroupsTest: "refuses a key that is not a service
// account's, without quoting it" (and, in Go, a private key that is not
// RSA)
func TestRefusesAKeyThatIsNotAServiceAccountsWithoutQuotingIt(t *testing.T) {
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(ec)
	ecPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	for name, json := range map[string]string{
		"not JSON":       "-----BEGIN PRIVATE KEY-----",
		"a user key":     `{"type": "authorized_user", "client_email": "a@b", "private_key": "x"}`,
		"no email":       `{"type": "service_account", "private_key": "x"}`,
		"unreadable key": `{"type": "service_account", "client_email": "a@b.c", "private_key": "-----BEGIN PRIVATE KEY-----\nnope\n-----END PRIVATE KEY-----"}`,
		"not PEM":        `{"type": "service_account", "client_email": "a@b.c", "private_key": "nope"}`,
		"an EC key":      encode(map[string]any{"type": "service_account", "client_email": "a@b.c", "private_key": ecPEM}),
	} {
		_, err := edge.NewGoogleServiceAccount(json)
		if settingKey(t, err) != "google_credentials" || strings.Contains(err.Error(), "PRIVATE") {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A PKCS #1 key is read too.
	pkcs1 := encode(map[string]any{"type": "service_account", "client_email": googleEmail, "project_id": googleProject,
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(googleKey())}))})
	account, err := edge.NewGoogleServiceAccount(pkcs1)
	if err != nil || account.ClientEmail() != googleEmail || account.ProjectID() != googleProject {
		t.Errorf("PKCS #1: %v", err)
	}
	if account.Assertion(1) != serviceAccount(t, googleProject).Assertion(1) {
		t.Error("the same key signs differently")
	}
}

// PHP GoogleAddressGroupsTest: "keeps the private key and the token out of
// var_dump() and serialize()"
func TestKeepsThePrivateKeyAndTheTokenOutOfPrinting(t *testing.T) {
	account := serviceAccount(t, googleProject)
	if token, err := account.AccessToken(context.Background(), newFakeGoogleCloud(), clock.NewFrozenAt(1_765_000_000)); err != nil || token != googleToken {
		t.Fatalf("token %q, %v", token, err)
	}
	for _, verb := range []string{"%v", "%+v", "%#v"} {
		shown := fmt.Sprintf(verb, account)
		if strings.Contains(shown, "PRIVATE KEY") || strings.Contains(shown, googleToken) || strings.Contains(shown, googleKey().D.String()) {
			t.Errorf("%s: %s", verb, shown)
		}
	}
}
