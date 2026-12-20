package edge_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/ipnet"
	"github.com/terrylinooo/shieldon.go/rules"
)

func mustEntry(t *testing.T, text string) edge.Entry {
	t.Helper()
	e, err := edge.NewEntry(text, "", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestKeepsAnEntryInCanonicalCIDRFormWithItsFamily(t *testing.T) {
	v4 := mustEntry(t, "8.8.8.8")
	v6 := mustEntry(t, "2606:4700:0000::0001/64")
	if v4.CIDR() != "8.8.8.8/32" || v4.Family() != enums.IPFamilyV4 || !v4.IsSingleAddress() || v4.Notation() != "8.8.8.8" {
		t.Errorf("v4: %q %q %v %q", v4.CIDR(), v4.Family(), v4.IsSingleAddress(), v4.Notation())
	}
	if v6.CIDR() != "2606:4700::/64" || v6.Family() != enums.IPFamilyV6 || v6.Notation() != "2606:4700::/64" || v6.Range().Prefix() != 64 {
		t.Errorf("v6: %q %q %q %d", v6.CIDR(), v6.Family(), v6.Notation(), v6.Range().Prefix())
	}
	if got := mustEntry(t, "::ffff:8.8.4.4").CIDR(); got != "8.8.4.4/32" {
		t.Errorf("mapped: %q", got)
	}
}

func TestRefusesAnEntryThatIsNotAnAddressOrRange(t *testing.T) {
	if _, err := edge.NewEntry("8.8.8.300", "", time.Time{}); !errors.Is(err, ipnet.ErrInvalidRange) {
		t.Errorf("err = %v", err)
	}
}

func TestBuildsAnEntryFromAStoredBanToTheSecond(t *testing.T) {
	since := time.Date(2026, 12, 1, 8, 0, 0, 750_000_000, time.UTC)
	rule, err := rules.Deny("1.1.1.1", enums.ReasonManualBan, since, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	entry := edge.EntryFromRule(rule)
	if entry.CIDR() != "1.1.1.1/32" || entry.Reason() != enums.ReasonManualBan || entry.Since().Format("2006-01-02 15:04:05.000000") != "2026-12-01 08:00:00.000000" {
		t.Errorf("entry: %q %q %v", entry.CIDR(), entry.Reason(), entry.Since())
	}
	if !mustEntry(t, "1.1.1.1").Since().IsZero() {
		t.Error("an entry without a ban has a since")
	}
}

func TestSummarizesARun(t *testing.T) {
	a, b := mustEntry(t, "192.0.2.1"), mustEntry(t, "192.0.2.2")
	cases := []struct {
		result edge.SyncResult
		want   string
	}{
		{edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", Added: 2, Removed: 1, Unchanged: 40},
			"cloudflare (Cloudflare): 2 added, 1 removed, 40 unchanged"},
		{edge.SyncResult{Name: "cloudflare", Provider: "Cloudflare", DryRun: true, ToAdd: []edge.Entry{a, b}, ToRemove: []edge.Entry{a}, Unchanged: 3},
			"cloudflare (Cloudflare): dry run, would add 2 and remove 1, 3 unchanged"},
		{edge.SyncResult{
			Name: "cloudflare", Provider: "Cloudflare", Added: 2, Removed: 1, Unchanged: 40, Duplicates: 2,
			Excluded: []edge.ExclusionCount{{Why: "reserved", Count: 1}, {Why: "allowed", Count: 2}}, OverCap: 3, Error: "Cloudflare could not be reached.",
		}, "cloudflare (Cloudflare): 2 added, 1 removed, 40 unchanged; 2 duplicate items; left out: 1 reserved, 2 allowed; at most 3 over the cap; failed: Cloudflare could not be reached."},
	}
	for _, c := range cases {
		if got := c.result.Summary(); got != c.want {
			t.Errorf("Summary() = %q, want %q", got, c.want)
		}
	}
	if !cases[0].result.Succeeded() || cases[2].result.Succeeded() {
		t.Error("Succeeded is wrong")
	}
}

func TestBuildsARecordFromAResultToTheSecond(t *testing.T) {
	record := edge.SyncRecordFromResult(
		edge.SyncResult{Name: "main", Provider: "Fake", Added: 1, Held: []string{"1.1.1.1/32"}},
		time.Unix(1_700_000_000, 750_000_000),
	)
	if !record.SyncedAt.Equal(clock.At(1_700_000_000)) || record.SyncedAt.Nanosecond() != 0 || record.Held == nil || *record.Held != 1 || !record.Succeeded() {
		t.Errorf("record = %+v", record)
	}
	failed := edge.SyncRecordFromResult(edge.SyncResult{Name: "main", Error: "down"}, clock.At(1))
	if failed.Held != nil || failed.Succeeded() {
		t.Errorf("failed = %+v", failed)
	}
}

func cidrList(entries []edge.Entry) []string {
	out := []string{}
	for _, e := range entries {
		out = append(out, e.CIDR())
	}
	return out
}

// PHP EdgeValuesTest: "keeps a set of entries with their ids, versions
// and duplicates, and changes it in batches"
func TestKeepsASetOfEntriesWithTheirIDsVersionsAndDuplicatesAndChangesItInBatches(t *testing.T) {
	a, b, c := mustEntry(t, "1.1.1.1"), mustEntry(t, "1.0.0.1"), mustEntry(t, "9.9.9.9")
	set := edge.NewSet([]edge.Entry{a, b, mustEntry(t, "1.1.1.1/32")},
		map[string]string{"1.1.1.1/32": "id-a", "5.5.5.5/32": "stray"},
		map[string]string{"ipv4": "v1", "ipv6": "w1"}, []string{"dup-1", "dup-2", "dup-1"})

	if set.Count() != 2 || !set.Has(a) || set.Has(c) {
		t.Errorf("count %d, has a %v, has c %v", set.Count(), set.Has(a), set.Has(c))
	}
	if ref, ok := set.Ref(a); ref != "id-a" || !ok {
		t.Errorf("ref a = %q %v", ref, ok)
	}
	if _, ok := set.Ref(b); ok {
		t.Error("b has a ref")
	}
	if v, ok := set.Version("ipv4"); v != "v1" || !ok {
		t.Errorf("version = %q", v)
	}
	if _, ok := set.Version("other"); ok {
		t.Error("other has a version")
	}
	if got := set.Duplicates(); !slices.Equal(got, []string{"dup-1", "dup-2"}) {
		t.Errorf("duplicates = %q", got)
	}
	only := set.WithDuplicates([]string{"dup-2"})
	if ref, _ := only.Ref(a); !slices.Equal(only.Duplicates(), []string{"dup-2"}) || ref != "id-a" {
		t.Errorf("with duplicates: %q %q", only.Duplicates(), ref)
	}
	if !maps.Equal(set.WithDuplicates(nil).Versions(), map[string]string{"ipv4": "v1", "ipv6": "w1"}) {
		t.Error("versions lost")
	}

	after := set.With([]edge.Entry{c}, []edge.Entry{b}, nil)
	if got := cidrList(after.Entries()); !slices.Equal(got, []string{"1.1.1.1/32", "9.9.9.9/32"}) {
		t.Errorf("after = %q", got)
	}
	if ref, _ := after.Ref(a); ref != "id-a" || !maps.Equal(after.Versions(), map[string]string{"ipv4": "v1", "ipv6": "w1"}) || len(after.Duplicates()) != 0 {
		t.Errorf("after: %q %v %q", ref, after.Versions(), after.Duplicates())
	}
	if got := after.With(nil, []edge.Entry{a}, map[string]string{"ipv6": "w2"}).Versions(); !maps.Equal(got, map[string]string{"ipv6": "w2", "ipv4": "v1"}) {
		t.Errorf("versions = %v", got)
	}
	if _, ok := after.With(nil, []edge.Entry{a}, nil).Ref(a); ok || set.Count() != 2 {
		t.Error("removed entry kept its ref, or the set changed")
	}
	// An entry removed and added again goes last; one added again keeps
	// its place.
	again := after.With([]edge.Entry{a}, []edge.Entry{a}, nil).With([]edge.Entry{c}, nil, nil)
	if got := cidrList(again.Entries()); !slices.Equal(got, []string{"9.9.9.9/32", "1.1.1.1/32"}) {
		t.Errorf("again = %q", got)
	}
}

// PHP EdgeValuesTest: "reads a provider answer"
func TestReadsAProviderAnswer(t *testing.T) {
	r := edge.Response{Status: 201, Body: `{"success":true}`, Headers: map[string]string{"etag": `W/"1"`}}
	json, ok := r.JSON()
	if !r.IsSuccessful() || !ok || !reflect.DeepEqual(json, map[string]any{"success": true}) {
		t.Errorf("json = %v %v", json, ok)
	}
	if v, ok := r.Header("ETag"); v != `W/"1"` || !ok {
		t.Errorf("header = %q", v)
	}
	if _, ok := r.Header("Missing"); ok {
		t.Error("missing header found")
	}
	if (edge.Response{Status: 199}).IsSuccessful() || (edge.Response{Status: 300}).IsSuccessful() {
		t.Error("not 2xx is successful")
	}
	for _, body := range []string{"not json", `"text"`, `{"a":1} {}`, "{\"a\":\"\xff\"}", ""} {
		if _, ok := (edge.Response{Status: 200, Body: body}).JSON(); ok {
			t.Errorf("%q decoded", body)
		}
	}
	if list, ok := (edge.Response{Status: 200, Body: `[1, 2.5]`}).JSON(); !ok || !reflect.DeepEqual(list, []any{json1("1"), json1("2.5")}) {
		t.Errorf("list = %#v", list)
	}
}

func json1(n string) any { return json.Number(n) }

// PHP EdgeValuesTest: "words failures without the secrets"
func TestWordsFailuresWithoutTheSecrets(t *testing.T) {
	for _, c := range []struct {
		err  *edge.SyncFailedError
		want string
	}{
		{edge.InvalidRequest("Cloudflare"), "Cloudflare: the request could not be built; check the settings."},
		{edge.Unreachable("Cloudflare", ""), "Cloudflare could not be reached."},
		{edge.Unreachable("Cloudflare", "network error"), "Cloudflare could not be reached (network error)."},
		{edge.Refused("Cloudflare", 502, ""), "Cloudflare answered with HTTP 502."},
		{edge.Refused("Cloudflare", 400, "bad token tok-123\nin tok-1234", "tok-123", "", "tok-1234"), "Cloudflare answered with HTTP 400: bad token [redacted] in [redacted]"},
		{edge.Unexpected("Cloudflare", "no items"), "Cloudflare gave an unexpected answer: no items."},
		{edge.OperationFailed("Cloudflare", ""), "Cloudflare could not apply the change."},
		{edge.OperationFailed("Cloudflare", "quota exceeded for s3cr3t", "s3cr3t"), "Cloudflare could not apply the change: quota exceeded for [redacted]"},
		{edge.StillPending("Cloudflare", 120), "Cloudflare was still applying the change after about 120 seconds; the next run picks up where it stands."},
		{edge.SignInRefused("Azure WAF", 401, " invalid_client \x00", "x"), "Azure WAF could not sign in (HTTP 401): invalid_client"},
		{edge.TooMany("AWS WAF", 3, 2, "lower max_entries."), "AWS WAF can hold 2 entries here and 3 are wanted; lower max_entries."},
	} {
		if c.err.Error() != c.want || !errors.Is(c.err, edge.ErrSyncFailed) {
			t.Errorf("%q, want %q", c.err.Error(), c.want)
		}
	}
	if edge.Unreachable("Cloudflare", "").Provider != "Cloudflare" {
		t.Error("provider")
	}
	long := edge.Refused("X", 400, strings.Repeat("a", 1000)).Error()
	if utf8.RuneCountInString(long) != len("X answered with HTTP 400: ")+edge.SyncFailedMaxDetail {
		t.Errorf("long detail kept %d characters", utf8.RuneCountInString(long))
	}
}

// PHP EdgeValuesTest: "describes only its own exceptions in full"
func TestDescribesOnlyItsOwnErrorsInFull(t *testing.T) {
	setting := edge.NewInvalidSetting("Bad cap.", "max_entries")
	for _, c := range []struct {
		err  error
		want string
	}{
		{edge.Unreachable("Cloudflare", ""), "Cloudflare could not be reached."},
		{setting, "Bad cap."},
		{&RuntimeException{"https://user:pass@db/"}, "edge_test.RuntimeException"},
		{errors.New("secret"), "an error"},
		{fmt.Errorf("at https://secret: %w", context.Canceled), "context canceled"},
		{context.DeadlineExceeded, "context deadline exceeded"},
	} {
		if got := edge.Describe(c.err); got != c.want {
			t.Errorf("Describe(%T) = %q, want %q", c.err, got, c.want)
		}
	}
	if setting.Key != "max_entries" || !errors.Is(setting, edge.ErrInvalidSetting) {
		t.Errorf("key = %q", setting.Key)
	}
}

// PHP EdgeValuesTest: "reports to a closure, or to the error log, and
// survives a closure that fails" (through Build, which reports)
func TestReportsToAFunctionOrToTheLogAndSurvivesAFunctionThatFails(t *testing.T) {
	broken := []edge.ProviderFactory{{Name: "cloudflare", Build: func() (edge.Blocklist, error) {
		return nil, &RuntimeException{"secret"}
	}}}
	var seen []string
	edge.Build([]edge.ProviderFactory{{Name: "cloudflare", Build: func() (edge.Blocklist, error) {
		return nil, edge.NewInvalidSetting("Bad id.", "")
	}}}, func(err error, source string) error {
		seen = append(seen, err.Error()+"|"+source)
		return nil
	}, nil)
	if !slices.Equal(seen, []string{"Bad id.|cloudflare"}) {
		t.Errorf("seen = %q", seen)
	}

	var log strings.Builder
	logger := slog.New(slog.NewTextHandler(&log, nil))
	edge.Build(broken, nil, logger)
	edge.Build(broken, func(error, string) error { return errors.New("secret") }, logger)
	written := log.String()
	if !strings.Contains(written, `Shieldon could not set up the edge provider \"cloudflare\": edge_test.RuntimeException`) ||
		!strings.Contains(written, `Shieldon could not set up the edge provider \"cloudflare\", and the report closure failed too.`) ||
		strings.Contains(written, "secret") {
		t.Error(written)
	}

	// Without a logger, slog.Default() takes it.
	previous := slog.Default()
	defer slog.SetDefault(previous)
	log.Reset()
	slog.SetDefault(logger)
	edge.Build(broken, nil, nil)
	if !strings.Contains(log.String(), "edge_test.RuntimeException") {
		t.Error(log.String())
	}
}
