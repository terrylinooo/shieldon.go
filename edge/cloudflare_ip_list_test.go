package edge_test

import (
	"context"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/rules"
)

type cloudflareOptions struct {
	batchSize, maxPolls int
}

func cloudflare(t *testing.T, http edge.Sender, pauses *[]int, opts ...cloudflareOptions) *edge.CloudflareIPList {
	t.Helper()
	cfg := edge.DefaultCloudflareConfig()
	cfg.AccountID, cfg.ListID, cfg.APIToken = fakes.CloudflareAccount, fakes.CloudflareList, fakes.CloudflareToken
	for _, o := range opts {
		cfg.BatchSize, cfg.MaxPolls = o.batchSize, o.maxPolls
	}
	cfg.Pause = func(_ context.Context, millis int) error {
		if pauses != nil {
			*pauses = append(*pauses, millis)
		}
		return nil
	}
	list, err := edge.NewCloudflareIPList(http, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// expectEdgeFailure checks that err is a *SyncFailedError of provider
// with message, without the token.
func expectEdgeFailure(t *testing.T, err error, provider, message string, secrets ...string) {
	t.Helper()
	failed := failure(t, err)
	if failed.Error() != message || failed.Provider != provider {
		t.Errorf("failure = %q (%s), want %q", failed.Error(), failed.Provider, message)
	}
	for _, secret := range secrets {
		if strings.Contains(failed.Error(), secret) {
			t.Errorf("%q quotes a secret", failed.Error())
		}
	}
}

func expectCloudflareFailure(t *testing.T, err error, message string) {
	t.Helper()
	expectEdgeFailure(t, err, "Cloudflare", message, fakes.CloudflareToken)
}

func readSet(t *testing.T, list edge.Blocklist) edge.Set {
	t.Helper()
	set, err := list.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func apply(t *testing.T, list edge.Blocklist, current edge.Set, add, remove []edge.Entry) edge.Set {
	t.Helper()
	set, err := list.Apply(context.Background(), current, add, remove)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func entries(t *testing.T, ranges ...string) []edge.Entry {
	out := []edge.Entry{}
	for _, r := range ranges {
		out = append(out, mustEntry(t, r))
	}
	return out
}

// PHP CloudflareIpListTest: "reads every page of the list, at most 500
// items a page"
func TestReadsEveryPageOfTheListAtMost500ItemsAPage(t *testing.T) {
	api := fakes.NewCloudflare()
	for i := uint32(1); i <= 1100; i++ {
		api.Seed(ipv4(0x08000000 + i))
	}
	api.Seed("2606:4700:0000::0001", "9.9.9.0/24")

	set := readSet(t, cloudflare(t, api, nil))
	if ref, _ := set.Ref(mustEntry(t, "9.9.9.0/24")); set.Count() != 1102 || !set.Has(mustEntry(t, "2606:4700::1")) || ref != fakes.MD5("9.9.9.0/24") {
		t.Errorf("count %d, ref %q", set.Count(), ref)
	}
	var queries []string
	for _, r := range api.Requests {
		u, _ := url.Parse(r.URL)
		queries = append(queries, u.RawQuery)
	}
	if !slices.Equal(queries, []string{"per_page=500", "per_page=500&cursor=500", "per_page=500&cursor=1000"}) {
		t.Errorf("queries = %q", queries)
	}
	if !reflect.DeepEqual(api.Requests[0].Headers, map[string]string{"Authorization": "Bearer " + fakes.CloudflareToken, "Accept": "application/json"}) || api.Requests[0].Body != "" {
		t.Errorf("request = %+v", api.Requests[0])
	}
}

// PHP CloudflareIpListTest: "removes the items Cloudflare holds twice for
// one entry, so a hand edit converges"
func TestRemovesTheItemsCloudflareHoldsTwiceForOneEntry(t *testing.T) {
	api := fakes.NewCloudflare()
	api.PendingPolls = 0
	api.Seed("8.8.8.8", "::ffff:8.8.8.8", "2606:4700::/64", "2606:4700::1/64")
	list := cloudflare(t, api, nil)

	set := readSet(t, list)
	if ref, _ := set.Ref(mustEntry(t, "8.8.8.8")); set.Count() != 2 || ref != fakes.MD5("8.8.8.8") ||
		!slices.Equal(set.Duplicates(), []string{fakes.MD5("::ffff:8.8.8.8"), fakes.MD5("2606:4700::1/64")}) {
		t.Errorf("set: %d %q %q", set.Count(), ref, set.Duplicates())
	}
	after := apply(t, list, set, nil, nil)
	if !slices.Equal(api.IPs(), []string{"8.8.8.8", "2606:4700::/64"}) || len(after.Duplicates()) != 0 {
		t.Errorf("ips %q", api.IPs())
	}
	sameJSON(t, api.Requests[1].Body, map[string]any{"items": []any{map[string]any{"id": fakes.MD5("::ffff:8.8.8.8")}, map[string]any{"id": fakes.MD5("2606:4700::1/64")}}})
}

// PHP CloudflareIpListTest: "removes by id and adds with a comment,
// waiting for each bulk operation"
func TestRemovesByIDAndAddsWithACommentWaitingForEachBulkOperation(t *testing.T) {
	api := fakes.NewCloudflare()
	api.Seed("7.7.7.7", "6.6.6.6")
	var pauses []int
	list := cloudflare(t, api, &pauses)
	current := readSet(t, list)
	taipei := time.FixedZone("Asia/Taipei", 8*3600)
	since := time.Date(2026, 12, 1, 16, 0, 0, 0, taipei)
	banned, _ := edge.NewEntry("1.1.1.1", enums.ReasonManualBan, since)

	after := apply(t, list, current, []edge.Entry{banned, mustEntry(t, "2606:4700::/48")}, entries(t, "7.7.7.7", "5.5.5.5"))

	path := "/accounts/" + fakes.CloudflareAccount + "/rules/lists/" + fakes.CloudflareList + "/items"
	operations := "/accounts/" + fakes.CloudflareAccount + "/rules/lists/bulk_operations/"
	if !slices.Equal(api.IPs(), []string{"6.6.6.6", "1.1.1.1", "2606:4700::/48"}) {
		t.Errorf("ips = %q", api.IPs())
	}
	comments := map[string]string{}
	for _, item := range api.Items {
		comments[item.ID] = item.Comment
	}
	if comments[fakes.MD5("1.1.1.1")] != "Shieldon: manual_ban since 2026-12-01T08:00:00Z" || comments[fakes.MD5("2606:4700::/48")] != "Shieldon" {
		t.Errorf("comments = %v", comments)
	}
	want := []string{
		"GET " + path, "DELETE " + path,
		"GET " + operations + fmt.Sprintf("%032x", 1), "GET " + operations + fmt.Sprintf("%032x", 1),
		"POST " + path,
		"GET " + operations + fmt.Sprintf("%032x", 2), "GET " + operations + fmt.Sprintf("%032x", 2),
	}
	if !slices.Equal(api.Calls(), want) {
		t.Errorf("calls = %q", api.Calls())
	}
	sameJSON(t, api.Requests[1].Body, map[string]any{"items": []any{map[string]any{"id": fakes.MD5("7.7.7.7")}}})
	if api.Requests[1].Headers["Content-Type"] != "application/json" || !slices.Equal(pauses, []int{1000, 1000}) ||
		!slices.Equal(cidrList(after.Entries()), []string{"6.6.6.6/32", "1.1.1.1/32", "2606:4700::/48"}) {
		t.Errorf("pauses %v, after %q", pauses, cidrList(after.Entries()))
	}
}

// PHP CloudflareIpListTest: "sends nothing for an empty batch or entries
// it holds no id for"
func TestSendsNothingForAnEmptyBatchOrEntriesItHoldsNoIDFor(t *testing.T) {
	api := fakes.NewCloudflare()
	after := apply(t, cloudflare(t, api, nil), edge.Set{}, nil, entries(t, "7.7.7.7"))
	if len(api.Requests) != 0 || after.Count() != 0 {
		t.Errorf("requests %d", len(api.Requests))
	}
}

// PHP CloudflareIpListTest: "syncs a list with the site's permanent bans,
// end to end"
func TestSyncsAListWithTheSitesPermanentBansEndToEnd(t *testing.T) {
	b := newBanStore(t)
	b.save(rules.Deny("1.1.1.1", enums.ReasonManualBan, b.clock.Now(), time.Time{}))
	b.save(rules.Deny("2.2.2.2", enums.ReasonSecondlyLimit, b.ago(3600), time.Time{}))
	api := fakes.NewCloudflare()
	api.PendingPolls = 0
	api.Seed("2.2.2.2", "3.3.3.3")
	sync := newSync(t, b.desired(nil, edge.DefaultMaxEntries), edge.Provider{Name: "cloudflare", Blocklist: cloudflare(t, api, nil)})

	dry := runOne(t, sync, true)
	requests := len(api.Requests)
	if dry.Summary() != "cloudflare (Cloudflare): dry run, would add 1 and remove 1, 1 unchanged" || !slices.Equal(api.IPs(), []string{"2.2.2.2", "3.3.3.3"}) {
		t.Errorf("dry = %s", dry.Summary())
	}
	for _, r := range api.Requests {
		if r.Method != "GET" {
			t.Errorf("dry run sent %s", r.Method)
		}
	}
	if got := runOne(t, sync, false).Summary(); got != "cloudflare (Cloudflare): 1 added, 1 removed, 1 unchanged" ||
		!slices.Equal(api.IPs(), []string{"2.2.2.2", "1.1.1.1"}) || len(api.Requests) <= requests {
		t.Errorf("run = %s, ips %q", got, api.IPs())
	}
	if _, err := b.rules.Delete(context.Background(), "1.1.1.1"); err != nil {
		t.Fatal(err)
	}
	if got := runOne(t, sync, false).Summary(); got != "cloudflare (Cloudflare): 0 added, 1 removed, 1 unchanged" || !slices.Equal(api.IPs(), []string{"2.2.2.2"}) {
		t.Errorf("again = %s, ips %q", got, api.IPs())
	}
}

// PHP CloudflareIpListTest: "reports Cloudflare's errors with the token
// redacted"
func TestReportsCloudflaresErrorsWithTheTokenRedacted(t *testing.T) {
	http := always(fakes.CloudflareError(400, 10021, "token "+fakes.CloudflareToken+" is not valid"))
	_, err := cloudflare(t, http, nil).Read(context.Background())
	expectCloudflareFailure(t, err, "Cloudflare answered with HTTP 400: 10021 token [redacted] is not valid")
}

// PHP CloudflareIpListTest: "reports a refused token"
func TestReportsARefusedToken(t *testing.T) {
	cfg := edge.DefaultCloudflareConfig()
	cfg.AccountID, cfg.ListID, cfg.APIToken = fakes.CloudflareAccount, fakes.CloudflareList, "wrong-token"
	list, _ := edge.NewCloudflareIPList(fakes.NewCloudflare(), cfg)
	_, err := list.Read(context.Background())
	expectCloudflareFailure(t, err, "Cloudflare answered with HTTP 403: 10000 Authentication error")
}

// PHP CloudflareIpListTest: "refuses answers that are not a successful API
// result"
func TestRefusesAnswersThatAreNotASuccessfulAPIResult(t *testing.T) {
	for name, c := range map[string]struct {
		answer  edge.Response
		message string
	}{
		"HTML error page":     {response(502, "<html>Bad gateway</html>"), "Cloudflare answered with HTTP 502."},
		"200 without success": {response(200, `{"success":false,"errors":[{"message":"no code"},"junk",{"code":1}]}`), "Cloudflare answered with HTTP 200: no code"},
		"errors not a list":   {response(200, `{"success":false,"errors":"bad"}`), "Cloudflare answered with HTTP 200."},
		"no result":           {response(200, `{"success":true,"result":null}`), "Cloudflare gave an unexpected answer: the list items are missing."},
		"not an IP item":      {fakes.CloudflareOK([]any{map[string]any{"id": fakes.MD5("a"), "asn": 13335}}, nil), "Cloudflare gave an unexpected answer: an item without an IP address; the list must be an IP list of its own."},
		"item not an object":  {fakes.CloudflareOK([]any{"8.8.8.8"}, nil), "Cloudflare gave an unexpected answer: an item without an IP address; the list must be an IP list of its own."},
		"unreadable IP":       {fakes.CloudflareOK([]any{map[string]any{"id": fakes.MD5("a"), "ip": "not-an-ip"}}, nil), "Cloudflare gave an unexpected answer: an item whose IP address cannot be read."},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := cloudflare(t, always(c.answer), nil).Read(context.Background())
			expectCloudflareFailure(t, err, c.message)
		})
	}
}

// PHP CloudflareIpListTest: "stops when Cloudflare hands out the same page
// twice"
func TestStopsWhenCloudflareHandsOutTheSamePageTwice(t *testing.T) {
	http := always(fakes.CloudflareOK([]any{}, map[string]any{"cursors": map[string]any{"after": "same"}}))
	_, err := cloudflare(t, http, nil).Read(context.Background())
	expectCloudflareFailure(t, err, "Cloudflare gave an unexpected answer: the same page of the list twice.")
	if len(http.requests) != 2 {
		t.Errorf("%d requests", len(http.requests))
	}
}

// PHP CloudflareIpListTest: "stops after the most pages any account can
// hold"
func TestStopsAfterTheMostPagesAnyAccountCanHold(t *testing.T) {
	page := 0
	http := scripted(func(string, string) edge.Response {
		page++
		return fakes.CloudflareOK([]any{}, map[string]any{"cursors": map[string]any{"after": fmt.Sprintf("p%d", page)}})
	})
	_, err := cloudflare(t, http, nil).Read(context.Background())
	expectCloudflareFailure(t, err, "Cloudflare gave an unexpected answer: more than 1001 pages of list items.")
	if len(http.requests) != edge.CloudflareMaxPages {
		t.Errorf("%d requests", len(http.requests))
	}
}

// PHP CloudflareIpListTest: "reports a bulk operation that failed, is
// unknown or stays pending"
func TestReportsABulkOperationThatFailedIsUnknownOrStaysPending(t *testing.T) {
	for name, c := range map[string]struct {
		statuses []map[string]any
		message  string
		polls    int
	}{
		"failed":                  {[]map[string]any{{"status": "running"}, {"status": "failed", "error": "quota exceeded"}}, "Cloudflare could not apply the change: quota exceeded", 2},
		"failed without a reason": {[]map[string]any{{"status": "failed"}}, "Cloudflare could not apply the change.", 1},
		"unknown status":          {[]map[string]any{{"status": "paused"}}, "Cloudflare gave an unexpected answer: an unknown state of the change.", 1},
		"no status":               {[]map[string]any{{}}, "Cloudflare gave an unexpected answer: an unknown state of the change.", 1},
		"still pending":           {nil, "Cloudflare was still applying the change after about 3 seconds; the next run picks up where it stands.", 3},
	} {
		t.Run(name, func(t *testing.T) {
			answers := slices.Clone(c.statuses)
			http := scripted(func(method, _ string) edge.Response {
				if method == "POST" {
					return fakes.CloudflareOK(map[string]any{"operation_id": "op-1"}, nil)
				}
				if len(answers) == 0 {
					return fakes.CloudflareOK(map[string]any{"status": "pending"}, nil)
				}
				next := answers[0]
				answers = answers[1:]
				return fakes.CloudflareOK(next, nil)
			})
			_, err := cloudflare(t, http, nil, cloudflareOptions{1000, 3}).Apply(context.Background(), edge.Set{}, entries(t, "1.1.1.1"), nil)
			expectCloudflareFailure(t, err, c.message)
			if len(http.requests) != 1+c.polls || !strings.HasSuffix(http.requests[len(http.requests)-1].URL, "/rules/lists/bulk_operations/op-1") {
				t.Errorf("%d requests", len(http.requests))
			}
		})
	}
}

// PHP CloudflareIpListTest: "refuses a change without a usable operation
// id"
func TestRefusesAChangeWithoutAUsableOperationID(t *testing.T) {
	for _, result := range []map[string]any{{}, {"operation_id": 42}, {"operation_id": "../../lists"}} {
		http := always(fakes.CloudflareOK(result, nil))
		_, err := cloudflare(t, http, nil).Apply(context.Background(), edge.Set{}, entries(t, "1.1.1.1"), nil)
		expectCloudflareFailure(t, err, "Cloudflare gave an unexpected answer: no operation id for the change.")
		if len(http.requests) != 1 {
			t.Errorf("%d requests", len(http.requests))
		}
	}
}

// PHP CloudflareIpListTest: "waits with usleep by default" (Go: sleeps,
// and gives up with the context)
func TestWaitsWithSleepByDefault(t *testing.T) {
	api := fakes.NewCloudflare()
	cfg := edge.DefaultCloudflareConfig()
	cfg.AccountID, cfg.ListID, cfg.APIToken, cfg.PollMillis = fakes.CloudflareAccount, fakes.CloudflareList, fakes.CloudflareToken, 1
	list, _ := edge.NewCloudflareIPList(api, cfg)
	apply(t, list, edge.Set{}, entries(t, "1.1.1.1"), nil)
	if !slices.Equal(api.IPs(), []string{"1.1.1.1"}) {
		t.Errorf("ips = %q", api.IPs())
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := list.Apply(ctx, edge.Set{}, entries(t, "2.2.2.2"), nil); err != context.Canceled {
		t.Errorf("err = %v", err)
	}
}

// PHP CloudflareIpListTest: "holds the ranges a Cloudflare IP list takes"
func TestHoldsTheRangesACloudflareIPListTakes(t *testing.T) {
	list := cloudflare(t, fakes.NewCloudflare(), nil)
	for r, held := range map[string]bool{"1.1.1.1": true, "1.0.0.0/8": true, "0.0.0.0/7": false, "2606:4700::1": true, "2600::/12": true, "2600::/11": false} {
		entry := mustEntry(t, r)
		if got, ok := list.Normalize(entry); ok != held || got != entry {
			t.Errorf("Normalize(%s) = %v", r, ok)
		}
	}
	if list.Provider() != "Cloudflare" || list.BatchSize() != 1000 {
		t.Error(list.Provider(), list.BatchSize())
	}
}

// PHP CloudflareIpListTest: "refuses malformed settings without quoting
// the token"
func TestRefusesMalformedCloudflareSettingsWithoutQuotingTheToken(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*edge.CloudflareConfig)
		key    string
	}{
		"account id":         {func(c *edge.CloudflareConfig) { c.AccountID = "not-an-id" }, "cloudflare_account_id"},
		"upper-case list id": {func(c *edge.CloudflareConfig) { c.ListID = strings.ToUpper(fakes.CloudflareList) }, "cloudflare_list_id"},
		"token with a space": {func(c *edge.CloudflareConfig) { c.APIToken = "tok en" }, "cloudflare_api_token"},
		"empty token":        {func(c *edge.CloudflareConfig) { c.APIToken = "" }, "cloudflare_api_token"},
		"batch of zero":      {func(c *edge.CloudflareConfig) { c.BatchSize = 0 }, "cloudflare_batch_size"},
		"batch too large":    {func(c *edge.CloudflareConfig) { c.BatchSize = 10_001 }, "cloudflare_batch_size"},
		"negative interval":  {func(c *edge.CloudflareConfig) { c.PollMillis = -1 }, "cloudflare_batch_size"},
		"no polls":           {func(c *edge.CloudflareConfig) { c.MaxPolls = 0 }, "cloudflare_batch_size"},
	} {
		cfg := edge.DefaultCloudflareConfig()
		cfg.AccountID, cfg.ListID, cfg.APIToken = fakes.CloudflareAccount, fakes.CloudflareList, fakes.CloudflareToken
		c.change(&cfg)
		_, err := edge.NewCloudflareIPList(fakes.NewCloudflare(), cfg)
		if settingKey(t, err) != c.key || strings.Contains(err.Error(), "tok en") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// PHP CloudflareIpListTest: "keeps the token out of var_dump() and
// serialize()" (Go: out of fmt's verbs and encoding/json)
func TestKeepsTheTokenOutOfPrinting(t *testing.T) {
	list := cloudflare(t, fakes.NewCloudflare(), nil)
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		if strings.Contains(fmt.Sprintf(verb, list), fakes.CloudflareToken) || strings.Contains(fmt.Sprintf(verb, *list), fakes.CloudflareToken) {
			t.Errorf("%s shows the token", verb)
		}
	}
}

// Go only: a failure to reach Cloudflare stops the batch wherever it
// happens, and errors sent as an object are read in key order.
func TestStopsWhenCloudflareCannotBeReached(t *testing.T) {
	for _, failAt := range []int{1, 2} {
		calls := 0
		api := fakes.NewCloudflare()
		api.Seed("7.7.7.7")
		current := readSet(t, cloudflare(t, api, nil))
		http := failingHTTP{fail: func() bool { calls++; return calls == failAt }, next: api}
		_, err := cloudflare(t, http, nil).Apply(context.Background(), current, nil, entries(t, "7.7.7.7"))
		expectCloudflareFailure(t, err, "Cloudflare could not be reached (network error).")
	}
	http := always(response(400, `{"success":false,"errors":{"0":{"code":5,"message":"first"},"1":{"message":"second"}}}`))
	_, err := cloudflare(t, http, nil).Read(context.Background())
	expectCloudflareFailure(t, err, "Cloudflare answered with HTTP 400: 5 first; second")
}
