package edge_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/rules"
)

func forEdge(t *testing.T, d *edge.DesiredBlocklist, e edge.Blocklist) edge.DesiredSet {
	t.Helper()
	set, err := d.For(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// PHP DesiredBlocklistTest: "takes the active permanent bans, most recent
// first, and never the temporary ones or allows"
func TestTakesTheActivePermanentBansMostRecentFirst(t *testing.T) {
	b := newBanStore(t)
	b.ban("1.1.1.1", 30, enums.RuleTypeDeny, 0)
	b.ban("2.2.2.2", 10, enums.RuleTypeDeny, 0)
	b.ban("3.3.3.3", 20, enums.RuleTypeTemporaryDeny, 600)
	b.ban("4.4.4.4", 5, enums.RuleTypeAllow, 0)
	b.ban("5.5.5.5", 1, enums.RuleTypeDeny, 600)
	b.ban("6.6.6.6", 40, enums.RuleTypeDeny, 600)

	desired := forEdge(t, b.desired(nil, edge.DefaultMaxEntries), newFakeEdge(100))
	if got := cidrList(desired.Entries); !slices.Equal(got, []string{"5.5.5.5/32", "2.2.2.2/32", "1.1.1.1/32", "6.6.6.6/32"}) {
		t.Errorf("entries = %q", got)
	}
	if desired.Entries[0].Reason() != enums.ReasonManualBan || len(desired.Excluded) != 0 || desired.OverCap != 0 {
		t.Errorf("desired = %+v", desired)
	}
}

// PHP DesiredBlocklistTest: "leaves out reserved, never-block, allowed and
// trusted bot addresses, and counts them"
func TestLeavesOutReservedNeverBlockAllowedAndTrustedBotAddresses(t *testing.T) {
	b := newBanStore(t)
	for i, ip := range []string{"10.0.0.1", "192.168.1.1", "127.0.0.1", "::1", "fe80::1", "2001:db8::1", "8.8.8.8", "66.249.66.1", "9.9.9.9", "1.1.1.1", "2606:4700::1111"} {
		b.ban(ip, i+1, enums.RuleTypeDeny, 0)
	}
	safety, err := edge.NewSafety([]string{"8.8.8.8", "2606:4700::/32"}, []string{"9.9.9.0/24"}, func(_ context.Context, ip string) (bool, error) {
		return ip == "66.249.66.1", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	desired := forEdge(t, b.desired(safety, edge.DefaultMaxEntries), newFakeEdge(100))
	if got := cidrList(desired.Entries); !slices.Equal(got, []string{"1.1.1.1/32"}) {
		t.Errorf("entries = %q", got)
	}
	want := []edge.ExclusionCount{{Why: "reserved", Count: 6}, {Why: "never_block", Count: 2}, {Why: "trusted_bot", Count: 1}, {Why: "allowed", Count: 1}}
	if !slices.Equal(desired.Excluded, want) {
		t.Errorf("excluded = %v", desired.Excluded)
	}
}

// PHP DesiredBlocklistTest: "keeps the most recent bans up to the cap and
// counts the rest"
func TestKeepsTheMostRecentBansUpToTheCapAndCountsTheRest(t *testing.T) {
	b := newBanStore(t)
	for i := 1; i <= 7; i++ {
		b.ban(ipv4(0x01010100+uint32(i)), 100-i, enums.RuleTypeDeny, 0)
	}
	desired := forEdge(t, b.desired(nil, 3), newFakeEdge(100))
	if got := cidrList(desired.Entries); !slices.Equal(got, []string{"1.1.1.7/32", "1.1.1.6/32", "1.1.1.5/32"}) || desired.OverCap != 4 {
		t.Errorf("entries = %q, over cap %d", got, desired.OverCap)
	}
}

// PHP DesiredBlocklistTest: "leaves out bans a stage asked for with an
// expiry, and puts the manual bans first"
func TestLeavesOutBansAStageAskedForWithAnExpiryAndPutsTheManualBansFirst(t *testing.T) {
	b := newBanStore(t)
	automatic := func(ip string, secondsAgo, expiresIn int, reason enums.Reason) {
		expires := time.Time{}
		if expiresIn != 0 {
			expires = b.in(expiresIn)
		}
		b.save(rules.Deny(ip, reason, b.ago(secondsAgo), expires))
	}
	b.ban("1.1.1.1", 50, enums.RuleTypeDeny, 0)
	b.ban("1.1.1.2", 40, enums.RuleTypeDeny, 600)
	automatic("2.2.2.1", 1, 86400, enums.ReasonHoneypot)
	automatic("2.2.2.2", 2, 0, enums.ReasonHoneypot)
	automatic("2.2.2.3", 3, 0, enums.ReasonSecondlyLimit)
	automatic("2.2.2.4", 4, 600, enums.ReasonSecondlyLimit)

	all := forEdge(t, b.desired(nil, edge.DefaultMaxEntries), newFakeEdge(100))
	capped := forEdge(t, b.desired(nil, 3), newFakeEdge(100))
	// Newer automatic bans never push the manual ones out.
	if got := cidrList(all.Entries); !slices.Equal(got, []string{"1.1.1.2/32", "1.1.1.1/32", "2.2.2.2/32", "2.2.2.3/32"}) {
		t.Errorf("all = %q", got)
	}
	// Of the bans pushed: the expiring automatic ones are never counted.
	if got := cidrList(capped.Entries); !slices.Equal(got, []string{"1.1.1.2/32", "1.1.1.1/32", "2.2.2.2/32"}) || capped.OverCap != 1 {
		t.Errorf("capped = %q, over cap %d", got, capped.OverCap)
	}
	now := b.clock.Now()
	day := now.Add(24 * time.Hour)
	for _, c := range []struct {
		rule   func() (rules.Rule, error)
		pushes bool
	}{
		{func() (rules.Rule, error) { return rules.Deny("2.2.2.1", enums.ReasonHoneypot, now, day) }, false},
		{func() (rules.Rule, error) { return rules.Deny("2.2.2.1", enums.ReasonHoneypot, now, time.Time{}) }, true},
		{func() (rules.Rule, error) { return rules.Deny("2.2.2.1", enums.ReasonManualBan, now, day) }, true},
		{func() (rules.Rule, error) { return rules.TemporaryDeny("2.2.2.1", enums.ReasonSecondlyLimit, now, day) }, false},
	} {
		rule, _ := c.rule()
		if edge.Pushes(rule) != c.pushes {
			t.Errorf("Pushes(%v %v %v) != %v", rule.Type(), rule.Reason(), rule.ExpiresAt(), c.pushes)
		}
	}
}

// PHP DesiredBlocklistTest: "reads only the bans it pushes, however many
// expiring automatic bans there are"
func TestReadsOnlyTheBansItPushes(t *testing.T) {
	b := newBanStore(t)
	for i := 1; i <= 3*edge.DesiredBlocklistPage; i++ {
		b.save(rules.Deny(ipv4(0x0A000000+uint32(i)), enums.ReasonHoneypot, b.clock.Now(), b.in(86400)))
	}
	b.ban("1.1.1.1", 5, enums.RuleTypeDeny, 0)
	reads := &readCountingRules{RuleRepository: b.rules}
	d, _ := edge.NewDesiredBlocklist(reads, nil, edge.DefaultMaxEntries)
	desired := forEdge(t, d, newFakeEdge(100))
	if got := cidrList(desired.Entries); !slices.Equal(got, []string{"1.1.1.1/32"}) || reads.read != 1 || reads.listed != 0 {
		t.Errorf("entries %q, read %d, listed %d", got, reads.read, reads.listed)
	}
	if _, err := reads.List(context.Background(), "", 10, 0); err != nil || reads.listed != 10 {
		t.Errorf("list counted %d", reads.listed)
	}
}

// PHP DesiredBlocklistTest: "stops at the cap among the manual bans"
func TestStopsAtTheCapAmongTheManualBans(t *testing.T) {
	b := newBanStore(t)
	for i := 1; i <= 4; i++ {
		b.ban(ipv4(0x01010100+uint32(i)), 100-i, enums.RuleTypeDeny, 0)
	}
	b.save(rules.Deny("2.2.2.2", enums.ReasonHoneypot, b.clock.Now(), time.Time{}))
	desired := forEdge(t, b.desired(nil, 2), newFakeEdge(100))
	if got := cidrList(desired.Entries); !slices.Equal(got, []string{"1.1.1.4/32", "1.1.1.3/32"}) || desired.OverCap != 3 {
		t.Errorf("entries = %q, over cap %d", got, desired.OverCap)
	}
}

// PHP DesiredBlocklistTest: "reads every page of rules"
func TestReadsEveryPageOfRules(t *testing.T) {
	b := newBanStore(t)
	for i := 1; i <= edge.DesiredBlocklistPage+20; i++ {
		b.ban(ipv4(0x01020000+uint32(i)), i, enums.RuleTypeDeny, 0)
	}
	desired := forEdge(t, b.desired(nil, 10_000), newFakeEdge(100))
	if len(desired.Entries) != edge.DesiredBlocklistPage+20 || desired.Entries[0].CIDR() != "1.2.0.1/32" || desired.OverCap != 0 {
		t.Errorf("%d entries, first %s", len(desired.Entries), desired.Entries[0].CIDR())
	}
}

// PHP DesiredBlocklistTest: "takes the bans in the provider's form,
// merging them and checking the widened range again"
func TestTakesTheBansInTheProvidersFormMergingThemAndCheckingTheWidenedRangeAgain(t *testing.T) {
	b := newBanStore(t)
	b.ban("2606:4700:10::1", 1, enums.RuleTypeDeny, 0)
	b.ban("2606:4700:10::2", 2, enums.RuleTypeDeny, 0)
	b.ban("2a00:1450:4001::5", 3, enums.RuleTypeDeny, 0)
	b.ban("1.1.1.1", 4, enums.RuleTypeDeny, 0)
	b.ban("1.1.1.2", 5, enums.RuleTypeDeny, 0)

	// A provider that holds IPv6 bans as /64 and refuses IPv4 1.1.1.2.
	fake := newFakeEdge(100)
	fake.normalize = func(entry edge.Entry) (edge.Entry, bool) {
		switch {
		case entry.CIDR() == "1.1.1.2/32":
			return entry, false
		case entry.Family() == enums.IPFamilyV6:
			widened, err := edge.NewEntry(entry.Notation()+"/64", entry.Reason(), entry.Since())
			return widened, err == nil
		}
		return entry, true
	}
	safety, _ := edge.NewSafety([]string{"2a00:1450:4001::10"}, nil, nil)
	desired := forEdge(t, b.desired(safety, edge.DefaultMaxEntries), fake)
	if got := cidrList(desired.Entries); !slices.Equal(got, []string{"2606:4700:10::/64", "1.1.1.1/32"}) {
		t.Errorf("entries = %q", got)
	}
	if want := []edge.ExclusionCount{{Why: "never_block", Count: 1}, {Why: "unsupported", Count: 1}}; !slices.Equal(desired.Excluded, want) {
		t.Errorf("excluded = %v", desired.Excluded)
	}
}

// failingRules fails EdgeBans or CountEdgeBans.
type failingRules struct {
	rules.RuleRepository
	bans, count error
}

func (f failingRules) EdgeBans(ctx context.Context, manual bool, limit int, after *rules.Rule) ([]rules.Rule, error) {
	if f.bans != nil {
		return nil, f.bans
	}
	return f.RuleRepository.EdgeBans(ctx, manual, limit, after)
}

func (f failingRules) CountEdgeBans(context.Context) (int, error) { return 0, f.count }

// PHP DesiredBlocklistTest: "lets a failing repository or safety check
// through, so nothing is pushed"
func TestLetsAFailingRepositoryOrSafetyCheckThrough(t *testing.T) {
	b := newBanStore(t)
	b.ban("1.1.1.1", 1, enums.RuleTypeDeny, 0)
	b.ban("1.1.1.2", 2, enums.RuleTypeDeny, 0)
	storeDown := &RuntimeException{"store down"}
	safety, _ := edge.NewSafety(nil, nil, func(context.Context, string) (bool, error) { return false, storeDown })
	for name, d := range map[string]*edge.DesiredBlocklist{
		"safety": b.desired(safety, 10),
		"bans":   must(edge.NewDesiredBlocklist(failingRules{RuleRepository: b.rules, bans: storeDown}, nil, 10)),
		"count":  must(edge.NewDesiredBlocklist(failingRules{RuleRepository: b.rules, count: storeDown}, nil, 1)),
	} {
		if _, err := d.For(context.Background(), newFakeEdge(100)); !errors.Is(err, storeDown) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// PHP DesiredBlocklistTest: "refuses a cap below one"
func TestRefusesACapBelowOne(t *testing.T) {
	_, err := edge.NewDesiredBlocklist(nil, nil, 0)
	if settingKey(t, err) != "max_entries" || err.Error() != "max_entries must be at least 1, 0 given." {
		t.Errorf("err = %v", err)
	}
}

// PHP DesiredBlocklistTest: "refuses never-block and allowed entries that
// are not addresses" (Go types rule out an entry that is not a string)
func TestRefusesNeverBlockAndAllowedEntriesThatAreNotAddresses(t *testing.T) {
	for _, c := range []struct {
		neverBlock, allowed []string
		key, message        string
	}{
		{[]string{"1.2.3"}, nil, "never_block", `Every entry of never_block must be an IP address or CIDR range, "1.2.3" given.`},
		{nil, []string{"42"}, "allowed", `Every entry of allowed must be an IP address or CIDR range, "42" given.`},
	} {
		_, err := edge.NewSafety(c.neverBlock, c.allowed, nil)
		if settingKey(t, err) != c.key || err.Error() != c.message {
			t.Errorf("err = %v", err)
		}
	}
}

// PHP DesiredBlocklistTest: "asks about trusted bots only for single
// addresses"
func TestAsksAboutTrustedBotsOnlyForSingleAddresses(t *testing.T) {
	var asked []string
	safety, _ := edge.NewSafety(nil, nil, func(_ context.Context, ip string) (bool, error) {
		asked = append(asked, ip)
		return false, nil
	})
	ctx := context.Background()
	for _, c := range []struct {
		entry string
		want  enums.EdgeExclusion
	}{{"8.8.8.0/24", ""}, {"8.8.8.8", ""}, {"100.64.0.0/9", enums.EdgeExclusionReserved}} {
		if got, err := safety.Exclusion(ctx, mustEntry(t, c.entry)); got != c.want || err != nil {
			t.Errorf("Exclusion(%s) = %q, %v", c.entry, got, err)
		}
	}
	if !slices.Equal(asked, []string{"8.8.8.8"}) {
		t.Errorf("asked = %q", asked)
	}
}
