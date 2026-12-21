package edge_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/rules"
)

func awsConfig() edge.AWSWAFConfig {
	cfg := edge.DefaultAWSWAFConfig()
	cfg.AccessKeyID, cfg.SecretAccessKey, cfg.Region = awsKey, awsSecret, "us-east-1"
	return cfg
}

func awsWAF(t *testing.T, http edge.Sender, pauses *[]int, ipv6 bool, sessionToken string) *edge.AWSWAFIPSets {
	t.Helper()
	cfg := awsConfig()
	cfg.IPv4SetName, cfg.IPv4SetID = "shieldon-v4", awsV4ID
	if ipv6 {
		cfg.IPv6SetName, cfg.IPv6SetID = "shieldon-v6", awsV6ID
	}
	cfg.SessionToken = sessionToken
	cfg.Clock = clock.NewFrozen(time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC))
	cfg.Pause = func(_ context.Context, millis int) error {
		if pauses != nil {
			*pauses = append(*pauses, millis)
		}
		return nil
	}
	list, err := edge.NewAWSWAFIPSets(http, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func expectAWSFailure(t *testing.T, err error, message string) {
	t.Helper()
	expectEdgeFailure(t, err, "AWS WAF", message, awsSecret)
}

const (
	getIPSet    = "AWSWAF_20190729.GetIPSet"
	updateIPSet = "AWSWAF_20190729.UpdateIPSet"
)

// PHP AwsWafIpSetsTest: "reads both IP sets, signed, with their lock
// tokens"
func TestReadsBothIPSetsSignedWithTheirLockTokens(t *testing.T) {
	api := newFakeAWSWAF("REGIONAL", "us-east-1")
	api.sets[awsV4ID].Addresses = []string{"192.0.2.44/32", "198.51.100.0/24", "192.0.2.44/32"}
	api.sets[awsV6ID].Addresses = []string{"1111:0000:0000:0000:0000:0000:0000:0111/128"}

	set := readSet(t, awsWAF(t, api, nil, true, ""))
	v4, _ := set.Version("ipv4")
	v6, _ := set.Version("ipv6")
	if !slices.Equal(cidrList(set.Entries()), []string{"192.0.2.44/32", "198.51.100.0/24", "1111::111/128"}) ||
		v4 != api.sets[awsV4ID].LockToken || v6 != api.sets[awsV6ID].LockToken ||
		!slices.Equal(set.Duplicates(), []string{"ipv4 192.0.2.44/32"}) || !slices.Equal(api.actions(), []string{getIPSet, getIPSet}) {
		t.Errorf("set %q %q %q, actions %q", cidrList(set.Entries()), v4, set.Duplicates(), api.actions())
	}
	sameJSON(t, api.requests[0].Body, map[string]any{"Name": "shieldon-v4", "Id": awsV4ID, "Scope": "REGIONAL"})
	if api.requests[0].Headers["X-Amz-Date"] != "20261201T080000Z" || !strings.HasPrefix(api.requests[0].Headers["Authorization"],
		"AWS4-HMAC-SHA256 Credential="+awsKey+"/20261201/us-east-1/wafv2/aws4_request, SignedHeaders=content-type;host;x-amz-date;x-amz-target, Signature=") {
		t.Errorf("headers = %v", api.requests[0].Headers)
	}
}

// PHP AwsWafIpSetsTest: "updates only the sets a batch touches, with
// fresh lock tokens, keeping the description"
func TestUpdatesOnlyTheSetsABatchTouchesWithFreshLockTokensKeepingTheDescription(t *testing.T) {
	api := newFakeAWSWAF("REGIONAL", "us-east-1")
	api.sets[awsV4ID].Addresses = []string{"192.0.2.44/32", "198.51.100.0/24"}
	list := awsWAF(t, api, nil, true, "")
	current := readSet(t, list)
	api.requests = nil
	banned, _ := edge.NewEntry("203.0.113.9", enums.ReasonManualBan, time.Time{})

	after := apply(t, list, current, []edge.Entry{banned, mustEntry(t, "2001:db8::/48")}, entries(t, "192.0.2.44"))
	v4, _ := after.Version("ipv4")
	v6, _ := after.Version("ipv6")
	if !slices.Equal(api.sets[awsV4ID].Addresses, []string{"198.51.100.0/24", "203.0.113.9/32"}) || api.sets[awsV4ID].Description != "Shieldon bans" ||
		!slices.Equal(api.sets[awsV6ID].Addresses, []string{"2001:db8::/48"}) || api.sets[awsV6ID].Description != "" ||
		!slices.Equal(api.actions(), []string{getIPSet, updateIPSet, getIPSet, updateIPSet}) ||
		v4 != api.sets[awsV4ID].LockToken || v6 != api.sets[awsV6ID].LockToken ||
		!slices.Equal(cidrList(after.Entries()), []string{"198.51.100.0/24", "203.0.113.9/32", "2001:db8::/48"}) {
		t.Errorf("sets %+v %+v, actions %q", api.sets[awsV4ID], api.sets[awsV6ID], api.actions())
	}
	if strings.Contains(api.requests[3].Body, "Description") {
		t.Errorf("a description was sent for the IPv6 set: %s", api.requests[3].Body)
	}

	api.requests = nil
	apply(t, list, after, nil, entries(t, "2001:db8::/48"))
	if !slices.Equal(api.actions(), []string{getIPSet, updateIPSet}) || len(api.sets[awsV6ID].Addresses) != 0 {
		t.Errorf("actions %q, v6 %q", api.actions(), api.sets[awsV6ID].Addresses)
	}
	sameJSON(t, api.requests[1].Body, map[string]any{"Name": "shieldon-v6", "Id": awsV6ID, "Scope": "REGIONAL", "Addresses": []string{}, "LockToken": v6})
}

// PHP AwsWafIpSetsTest: "removes duplicate addresses by writing the set
// once more"
func TestRemovesDuplicateAddressesByWritingTheSetOnceMore(t *testing.T) {
	api := newFakeAWSWAF("REGIONAL", "us-east-1")
	api.sets[awsV4ID].Addresses = []string{"192.0.2.44/32", "192.0.2.44/32"}
	list := awsWAF(t, api, nil, true, "")
	after := apply(t, list, readSet(t, list), nil, nil)
	if !slices.Equal(api.sets[awsV4ID].Addresses, []string{"192.0.2.44/32"}) || len(after.Duplicates()) != 0 || api.count("UpdateIPSet") != 1 {
		t.Errorf("addresses %q, updates %d", api.sets[awsV4ID].Addresses, api.count("UpdateIPSet"))
	}
}

// PHP AwsWafIpSetsTest: "reads again and keeps a change made meanwhile
// when the lock token is stale"
func TestReadsAgainAndKeepsAChangeMadeMeanwhileWhenTheLockTokenIsStale(t *testing.T) {
	api := newFakeAWSWAF("REGIONAL", "us-east-1")
	list := awsWAF(t, api, nil, true, "")
	current := readSet(t, list)
	edits := 0
	api.beforeUpdate = func(f *fakeAWSWAF) {
		if edits == 0 {
			f.sets[awsV4ID].Addresses = append(f.sets[awsV4ID].Addresses, "9.9.9.9/32")
			f.sets[awsV4ID].LockToken = f.token()
		}
		edits++
	}
	apply(t, list, current, entries(t, "203.0.113.9"), nil)
	if !slices.Equal(api.sets[awsV4ID].Addresses, []string{"9.9.9.9/32", "203.0.113.9/32"}) ||
		!slices.Equal(api.actions(), []string{getIPSet, getIPSet, getIPSet, updateIPSet, getIPSet, updateIPSet}) {
		t.Errorf("addresses %q, actions %q", api.sets[awsV4ID].Addresses, api.actions())
	}
}

// PHP AwsWafIpSetsTest: "gives up after three stale lock tokens"
func TestGivesUpAfterThreeStaleLockTokens(t *testing.T) {
	api := newFakeAWSWAF("REGIONAL", "us-east-1")
	api.beforeUpdate = func(f *fakeAWSWAF) { f.sets[awsV4ID].LockToken = f.token() }
	_, err := awsWAF(t, api, nil, true, "").Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.9"), nil)
	expectAWSFailure(t, err, "AWS WAF answered with HTTP 400: WAFOptimisticLockException: AWS WAF couldn’t save your changes because someone changed the resource after you started to edit it. Reapply your changes.")
	if api.count("UpdateIPSet") != edge.AWSWAFMaxAttempts {
		t.Errorf("%d updates", api.count("UpdateIPSet"))
	}
}

// PHP AwsWafIpSetsTest: "waits longer each time an update is throttled"
func TestWaitsLongerEachTimeAnUpdateIsThrottled(t *testing.T) {
	api := newFakeAWSWAF("REGIONAL", "us-east-1")
	api.throttle = 2
	var pauses []int
	apply(t, awsWAF(t, api, &pauses, true, ""), edge.Set{}, entries(t, "203.0.113.9"), nil)
	if !slices.Equal(pauses, []int{1000, 2000}) || !slices.Equal(api.sets[awsV4ID].Addresses, []string{"203.0.113.9/32"}) {
		t.Errorf("pauses %v", pauses)
	}
	api.throttle = 3
	_, err := awsWAF(t, api, nil, true, "").Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.10"), nil)
	expectAWSFailure(t, err, "AWS WAF answered with HTTP 400: ThrottlingException: Rate exceeded")
}

// PHP AwsWafIpSetsTest: "waits with usleep by default" (Go: sleeps, and
// gives up with the context)
func TestAWSWaitsWithSleepByDefault(t *testing.T) {
	api := newFakeAWSWAF("REGIONAL", "us-east-1")
	api.throttle = 1
	cfg := awsConfig()
	cfg.IPv4SetName, cfg.IPv4SetID, cfg.RetryMillis = "shieldon-v4", awsV4ID, 1
	list, _ := edge.NewAWSWAFIPSets(api, cfg)
	apply(t, list, edge.Set{}, entries(t, "203.0.113.9"), nil)
	if !slices.Equal(api.sets[awsV4ID].Addresses, []string{"203.0.113.9/32"}) {
		t.Errorf("addresses %q", api.sets[awsV4ID].Addresses)
	}
	api.throttle = 1
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := list.Apply(ctx, edge.Set{}, entries(t, "203.0.113.10"), nil); err != context.Canceled {
		t.Errorf("err = %v", err)
	}
}

// PHP AwsWafIpSetsTest: "refuses to fill a set past its 10,000 addresses"
func TestRefusesToFillASetPastIts10000Addresses(t *testing.T) {
	api := newFakeAWSWAF("REGIONAL", "us-east-1")
	for i := uint32(1); i <= 10_000; i++ {
		api.sets[awsV4ID].Addresses = append(api.sets[awsV4ID].Addresses, ipv4(0x08000000+i)+"/32")
	}
	_, err := awsWAF(t, api, nil, true, "").Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.9"), nil)
	expectAWSFailure(t, err, "AWS WAF can hold 10000 entries here and 10001 are wanted; lower max_entries.")
	if api.count("UpdateIPSet") != 0 {
		t.Error("updated")
	}
}

// PHP AwsWafIpSetsTest: "works with CloudFront and temporary credentials"
func TestWorksWithCloudFrontAndTemporaryCredentials(t *testing.T) {
	api := newFakeAWSWAF("CLOUDFRONT", "us-east-1")
	cfg := awsConfig()
	cfg.Scope, cfg.IPv6SetName, cfg.IPv6SetID, cfg.SessionToken = enums.AWSWAFScopeCloudFront, "shieldon-v6", awsV6ID, "FwoGZXIvYXdzEJr-session"
	list, err := edge.NewAWSWAFIPSets(api, cfg)
	if err != nil {
		t.Fatal(err)
	}
	apply(t, list, readSet(t, list), entries(t, "2001:db8::1"), nil)
	if !slices.Equal(api.sets[awsV6ID].Addresses, []string{"2001:db8::1/128"}) || generic(api.requests[0].Body).(map[string]any)["Scope"] != "CLOUDFRONT" ||
		api.requests[0].Headers["X-Amz-Security-Token"] != "FwoGZXIvYXdzEJr-session" ||
		!strings.Contains(api.requests[0].Headers["Authorization"], "SignedHeaders=content-type;host;x-amz-date;x-amz-security-token;x-amz-target,") {
		t.Errorf("requests = %+v", api.requests[0])
	}
}

// PHP AwsWafIpSetsTest: "syncs the IP sets with the site's permanent
// bans, end to end"
func TestSyncsTheIPSetsWithTheSitesPermanentBansEndToEnd(t *testing.T) {
	b := newBanStore(t)
	b.save(rules.Deny("1.1.1.1", enums.ReasonManualBan, b.clock.Now(), time.Time{}))
	b.save(rules.Deny("2606:4700::1", enums.ReasonManualBan, b.clock.Now(), time.Time{}))
	b.save(rules.Deny("2.2.2.2", enums.ReasonSecondlyLimit, b.ago(3600), time.Time{}))
	api := newFakeAWSWAF("REGIONAL", "us-east-1")
	api.sets[awsV4ID].Addresses = []string{"2.2.2.2/32", "3.3.3.3/32"}
	sync := newSync(t, b.desired(nil, edge.DefaultMaxEntries), edge.Provider{Name: "aws", Blocklist: awsWAF(t, api, nil, true, "")})

	if got := runOne(t, sync, true).Summary(); got != "aws (AWS WAF): dry run, would add 2 and remove 1, 1 unchanged" || api.count("UpdateIPSet") != 0 {
		t.Errorf("dry = %s", got)
	}
	if got := runOne(t, sync, false).Summary(); got != "aws (AWS WAF): 2 added, 1 removed, 1 unchanged" ||
		!slices.Equal(api.sets[awsV4ID].Addresses, []string{"2.2.2.2/32", "1.1.1.1/32"}) || !slices.Equal(api.sets[awsV6ID].Addresses, []string{"2606:4700::1/128"}) {
		t.Errorf("run = %s, %q %q", got, api.sets[awsV4ID].Addresses, api.sets[awsV6ID].Addresses)
	}
	if _, err := b.rules.Delete(context.Background(), "2606:4700::1"); err != nil {
		t.Fatal(err)
	}
	if got := runOne(t, sync, false).Summary(); got != "aws (AWS WAF): 0 added, 1 removed, 2 unchanged" || len(api.sets[awsV6ID].Addresses) != 0 {
		t.Errorf("again = %s", got)
	}
}

// PHP AwsWafIpSetsTest: "files a hand-made IPv4-mapped item of the IPv6
// set apart from the IPv4 ban, and drops it"
func TestFilesAHandMadeIPv4MappedItemOfTheIPv6SetApartAndDropsIt(t *testing.T) {
	b := newBanStore(t)
	b.save(rules.Deny("1.1.1.1", enums.ReasonManualBan, b.clock.Now(), time.Time{}))
	api := newFakeAWSWAF("REGIONAL", "us-east-1")
	api.sets[awsV6ID].Addresses = []string{"::ffff:1.1.1.1/128", "2001:db8::/48"}
	list := awsWAF(t, api, nil, true, "")
	if set := readSet(t, list); !slices.Equal(cidrList(set.Entries()), []string{"2001:db8::/48"}) || !slices.Equal(set.Duplicates(), []string{"ipv6 ::ffff:1.1.1.1/128"}) {
		t.Errorf("set %q %q", cidrList(set.Entries()), set.Duplicates())
	}
	sync := newSync(t, b.desired(nil, edge.DefaultMaxEntries), edge.Provider{Name: "aws", Blocklist: list})
	if got := runOne(t, sync, false).Summary(); got != "aws (AWS WAF): 1 added, 2 removed, 0 unchanged; 1 duplicate items" ||
		!slices.Equal(api.sets[awsV4ID].Addresses, []string{"1.1.1.1/32"}) || len(api.sets[awsV6ID].Addresses) != 0 || len(readSet(t, list).Duplicates()) != 0 {
		t.Errorf("run = %s, %q %q", got, api.sets[awsV4ID].Addresses, api.sets[awsV6ID].Addresses)
	}
}

// PHP AwsWafIpSetsTest: "holds IPv4 and IPv6, but neither without its set
// nor /0"
func TestHoldsIPv4AndIPv6ButNeitherWithoutItsSetNorSlash0(t *testing.T) {
	both := awsWAF(t, newFakeAWSWAF("REGIONAL", "us-east-1"), nil, true, "")
	v4 := awsWAF(t, newFakeAWSWAF("REGIONAL", "us-east-1"), nil, false, "")
	held := func(list edge.Blocklist, r string) bool { _, ok := list.Normalize(mustEntry(t, r)); return ok }
	if !held(both, "2001:db8::1") || held(v4, "2001:db8::1") || !held(v4, "1.0.0.0/1") || held(v4, "0.0.0.0/0") ||
		both.Provider() != "AWS WAF" || both.BatchSize() != 10_000 {
		t.Error("normalize")
	}
}

// PHP AwsWafIpSetsTest: "reports AWS's errors with the secrets redacted"
func TestReportsAWSsErrorsWithTheSecretsRedacted(t *testing.T) {
	http := always(response(403, encode(map[string]any{"__type": "AccessDeniedException", "Message": "key " + awsSecret + " and token session-secret-1 refused"})))
	_, err := awsWAF(t, http, nil, true, "session-secret-1").Read(context.Background())
	expectAWSFailure(t, err, "AWS WAF answered with HTTP 403: AccessDeniedException: key [redacted] and token [redacted] refused")
}

// PHP AwsWafIpSetsTest: "refuses answers it does not understand"
func TestRefusesAWSAnswersItDoesNotUnderstand(t *testing.T) {
	for name, c := range map[string]struct {
		answer  edge.Response
		message string
	}{
		"not JSON":                 {response(200, "<html>"), "AWS WAF answered with HTTP 200."},
		"error without a type":     {response(500, `{"__type": 42}`), "AWS WAF answered with HTTP 500."},
		"error type in the header": {edge.Response{Status: 400, Headers: map[string]string{"x-amzn-errortype": "WAFNonexistentItemException:http://internal"}}, "AWS WAF answered with HTTP 400: WAFNonexistentItemException"},
		"no lock token":            {response(200, `{"IPSet": {"IPAddressVersion": "IPV4", "Addresses": []}}`), "AWS WAF gave an unexpected answer: an IP set without addresses or lock token."},
		"addresses not a list":     {response(200, `{"IPSet": {"IPAddressVersion": "IPV4", "Addresses": {"a": "1.1.1.1/32"}}, "LockToken": "t"}`), "AWS WAF gave an unexpected answer: an IP set without addresses or lock token."},
		"address not a string":     {response(200, `{"IPSet": {"IPAddressVersion": "IPV4", "Addresses": [42]}, "LockToken": "t"}`), "AWS WAF gave an unexpected answer: an IP set without addresses or lock token."},
		"wrong version":            {response(200, `{"IPSet": {"IPAddressVersion": "IPV6", "Addresses": []}, "LockToken": "t"}`), "AWS WAF gave an unexpected answer: the ipv4 IP set is not an IPV4 set; give each address version its own set."},
		"unreadable address":       {response(200, `{"IPSet": {"IPAddressVersion": "IPV4", "Addresses": ["nope"]}, "LockToken": "t"}`), "AWS WAF gave an unexpected answer: an address that cannot be read."},
		"no addresses":             {response(200, `{"IPSet": {"IPAddressVersion": "IPV4"}, "LockToken": "t", "Next": 1}`), "AWS WAF gave an unexpected answer: the ipv6 IP set is not an IPV6 set; give each address version its own set."},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := awsWAF(t, always(c.answer), nil, true, "").Read(context.Background())
			expectAWSFailure(t, err, c.message)
		})
	}
}

// PHP AwsWafIpSetsTest: "refuses an update answer without the next lock
// token"
func TestRefusesAnUpdateAnswerWithoutTheNextLockToken(t *testing.T) {
	calls := 0
	http := scripted(func(string, string) edge.Response {
		calls++
		if calls == 1 {
			return response(200, `{"IPSet": {"IPAddressVersion": "IPV6", "Addresses": []}, "LockToken": "t"}`)
		}
		return response(200, `{}`)
	})
	_, err := awsWAF(t, http, nil, true, "").Apply(context.Background(), edge.Set{}, entries(t, "2001:db8::1"), nil)
	expectAWSFailure(t, err, "AWS WAF gave an unexpected answer: no lock token after the update.")
}

// Go only: a failure to reach AWS while reading or updating stops the
// batch.
func TestStopsWhenAWSCannotBeReached(t *testing.T) {
	for _, failAt := range []int{1, 2} {
		calls := 0
		http := failingHTTP{fail: func() bool { calls++; return calls == failAt }, next: newFakeAWSWAF("REGIONAL", "us-east-1")}
		_, err := awsWAF(t, http, nil, true, "").Apply(context.Background(), edge.Set{}, entries(t, "203.0.113.9"), nil)
		expectAWSFailure(t, err, "AWS WAF could not be reached (network error).")
	}
}

// PHP AwsWafIpSetsTest: "reaches a GovCloud Region at its amazonaws.com
// endpoint"
func TestReachesAGovCloudRegionAtItsAmazonawsComEndpoint(t *testing.T) {
	api := newFakeAWSWAF("REGIONAL", "us-gov-west-1")
	cfg := awsConfig()
	cfg.Region, cfg.IPv4SetName, cfg.IPv4SetID = "us-gov-west-1", "shieldon-v4", awsV4ID
	list, _ := edge.NewAWSWAFIPSets(api, cfg)
	if v4, _ := readSet(t, list).Version("ipv4"); v4 != api.sets[awsV4ID].LockToken || api.requests[0].URL != "https://wafv2.us-gov-west-1.amazonaws.com/" {
		t.Errorf("version %q, url %s", v4, api.requests[0].URL)
	}
}

// PHP AwsWafIpSetsTest: "refuses malformed settings without quoting a
// secret"
func TestRefusesMalformedAWSSettingsWithoutQuotingASecret(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*edge.AWSWAFConfig)
		key    string
	}{
		"CloudFront elsewhere": {func(c *edge.AWSWAFConfig) {
			c.Region, c.Scope, c.IPv4SetName, c.IPv4SetID = "eu-west-1", enums.AWSWAFScopeCloudFront, "a", awsV4ID
		}, "aws_region"},
		"China Region":    {func(c *edge.AWSWAFConfig) { c.Region, c.IPv4SetName, c.IPv4SetID = "cn-north-1", "a", awsV4ID }, "aws_region"},
		"isolated Region": {func(c *edge.AWSWAFConfig) { c.Region, c.IPv4SetName, c.IPv4SetID = "us-isob-east-1", "a", awsV4ID }, "aws_region"},
		"unknown scope":   {func(c *edge.AWSWAFConfig) { c.Scope, c.IPv4SetName, c.IPv4SetID = "GLOBAL", "a", awsV4ID }, "aws_scope"},
		"no set":          {func(*edge.AWSWAFConfig) {}, "aws_ipv4_set_name"},
		"name without id": {func(c *edge.AWSWAFConfig) { c.IPv4SetName = "shieldon-v4" }, "aws_ipv4_set_id"},
		"id without name": {func(c *edge.AWSWAFConfig) { c.IPv6SetID = awsV6ID }, "aws_ipv6_set_name"},
		"bad name":        {func(c *edge.AWSWAFConfig) { c.IPv4SetName, c.IPv4SetID = "shieldon bans", awsV4ID }, "aws_ipv4_set_name"},
		"upper-case id":   {func(c *edge.AWSWAFConfig) { c.IPv4SetName, c.IPv4SetID = "a", strings.ToUpper(awsV4ID) }, "aws_ipv4_set_id"},
		"batch of zero":   {func(c *edge.AWSWAFConfig) { c.IPv4SetName, c.IPv4SetID, c.BatchSize = "a", awsV4ID, 0 }, "aws_batch_size"},
		"negative wait":   {func(c *edge.AWSWAFConfig) { c.IPv4SetName, c.IPv4SetID, c.RetryMillis = "a", awsV4ID, -1 }, "aws_batch_size"},
		"bad access key":  {func(c *edge.AWSWAFConfig) { c.AccessKeyID = "AKID-1" }, "aws_access_key_id"},
	} {
		cfg := awsConfig()
		c.change(&cfg)
		_, err := edge.NewAWSWAFIPSets(newFakeAWSWAF("REGIONAL", "us-east-1"), cfg)
		if settingKey(t, err) != c.key || strings.Contains(err.Error(), awsSecret) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// PHP AwsWafIpSetsTest: "keeps the secret key out of var_dump() and
// serialize()"
func TestKeepsTheAWSSecretKeyOutOfPrinting(t *testing.T) {
	list := awsWAF(t, newFakeAWSWAF("REGIONAL", "us-east-1"), nil, true, "session-secret-1")
	for _, verb := range []string{"%v", "%+v", "%#v"} {
		shown := fmt.Sprintf(verb, *list)
		if strings.Contains(shown, awsSecret) || strings.Contains(shown, "session-secret-1") {
			t.Errorf("%s: %s", verb, shown)
		}
	}
}
