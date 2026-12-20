package edge_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"net/http"
	"net/http/httptest"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

// banStore is the in-memory rule store the edge tests ban in, at a
// frozen clock (PHP's beforeEach of DesiredBlocklistTest and
// EdgeSyncTest).
type banStore struct {
	t     *testing.T
	clock *clock.Frozen
	rules *storage.InMemoryRuleRepository
}

func newBanStore(t *testing.T) *banStore {
	c := clock.NewFrozenAt(1_765_000_000)
	return &banStore{t: t, clock: c, rules: storage.NewInMemoryRuleRepository(c)}
}

func (b *banStore) save(rule rules.Rule, err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatal(err)
	}
	if err := b.rules.Save(context.Background(), rule); err != nil {
		b.t.Fatal(err)
	}
}

func (b *banStore) ago(seconds int) time.Time {
	return b.clock.Now().Add(-time.Duration(seconds) * time.Second)
}

func (b *banStore) in(seconds int) time.Time {
	return b.clock.Now().Add(time.Duration(seconds) * time.Second)
}

// ban stores a rule of ruleType made secondsAgo, expiring in expiresIn
// seconds (0: never); an allow has the reason ip_allowed, the others
// manual_ban.
func (b *banStore) ban(ip string, secondsAgo int, ruleType enums.RuleType, expiresIn int) {
	b.t.Helper()
	reason := enums.ReasonManualBan
	if ruleType == enums.RuleTypeAllow {
		reason = enums.ReasonIPAllowed
	}
	expires := time.Time{}
	if expiresIn != 0 {
		expires = b.in(expiresIn)
	}
	b.save(rules.NewRule(ip, ruleType, reason, b.ago(secondsAgo), expires, 0, time.Time{}))
}

// deny stores manual bans, the first one second ago, the next two, ...
// (PHP EdgeSyncTest's deny).
func (b *banStore) deny(ips ...string) {
	b.t.Helper()
	for i, ip := range ips {
		b.save(rules.Deny(ip, enums.ReasonManualBan, b.ago(i+1), time.Time{}))
	}
}

func (b *banStore) desired(safety *edge.Safety, maxEntries int) *edge.DesiredBlocklist {
	b.t.Helper()
	d, err := edge.NewDesiredBlocklist(b.rules, safety, maxEntries)
	if err != nil {
		b.t.Fatal(err)
	}
	return d
}

func newSync(t *testing.T, desired *edge.DesiredBlocklist, providers ...edge.Provider) *edge.Sync {
	t.Helper()
	sync, err := edge.NewSync(desired, providers)
	if err != nil {
		t.Fatal(err)
	}
	return sync
}

func runOne(t *testing.T, sync *edge.Sync, dryRun bool) edge.SyncResult {
	t.Helper()
	results := sync.Run(context.Background(), dryRun)
	if len(results) != 1 {
		t.Fatalf("%d results", len(results))
	}
	return results[0]
}

func ipv4(n uint32) string {
	return fmt.Sprintf("%d.%d.%d.%d", n>>24, n>>16&0xFF, n>>8&0xFF, n&0xFF)
}

// failure returns the *SyncFailedError err is, or fails the test.
func failure(t *testing.T, err error) *edge.SyncFailedError {
	t.Helper()
	var failed *edge.SyncFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("not a sync failure: %v", err)
	}
	return failed
}

// settingKey returns the key of the *InvalidSettingError err is, or
// fails the test.
func settingKey(t *testing.T, err error) string {
	t.Helper()
	var invalid *edge.InvalidSettingError
	if !errors.As(err, &invalid) {
		t.Fatalf("not an invalid setting: %v", err)
	}
	return invalid.Key
}

// newLocalServer serves handler on the loopback and returns its URL.
func newLocalServer(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server.URL
}
