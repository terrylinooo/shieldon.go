package storage_test

// Stage 2 ported the in-memory stores the detection stages' tests run on,
// with these direct tests; stage 4 runs the contract suites every store
// passes on them too (contracts_test.go).

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

func TestPagingChecksTheLimitAndTheOffset(t *testing.T) {
	if err := storage.CheckPaging(1, 0); err != nil {
		t.Fatal(err)
	}
	if err := storage.CheckPaging(storage.MaxLimit, 5); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		limit, offset int
		message       string
	}{
		{0, 0, "The limit must be between 1 and 1000, 0 given."},
		{1001, 0, "The limit must be between 1 and 1000, 1001 given."},
		{1, -1, "The offset cannot be negative, -1 given."},
	} {
		err := storage.CheckPaging(c.limit, c.offset)
		if !errors.Is(err, storage.ErrInvalidArgument) || err.Error() != c.message {
			t.Errorf("%v", err)
		}
	}
}

func TestPoolKeepsArrivalOrderAndDropsIdleMembers(t *testing.T) {
	members, position := storage.TouchPool(nil, "a", 100, 60)
	if position != 1 || len(members) != 1 || members[0].ID != "ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb" {
		t.Fatalf("%v %d", members, position)
	}
	members, position = storage.TouchPool(members, "b", 110, 60)
	if position != 2 {
		t.Fatal(position)
	}
	members, position = storage.TouchPool(members, "a", 120, 60)
	if position != 1 || members[0].Seen != 120 {
		t.Fatal("an existing member keeps its place")
	}
	// b was last seen at 110: idle for 61 seconds at 171.
	members, position = storage.TouchPool(members, "c", 171, 60)
	if position != 2 || len(members) != 2 {
		t.Fatalf("%v %d", members, position)
	}
}

// A corrupt cache entry may list a member twice; PHP's array keys cannot,
// so the pool keeps each member once and positions match PHP's.
func TestPoolKeepsADuplicatedMemberOnce(t *testing.T) {
	a, _ := storage.TouchPool(nil, "a", 100, 60)
	b, _ := storage.TouchPool(nil, "b", 100, 60)
	corrupt := []storage.PoolMember{a[0], a[0], b[0], a[0]}
	members, position := storage.TouchPool(corrupt, "b", 110, 60)
	if position != 2 || len(members) != 2 || members[0].ID != a[0].ID || members[1].Seen != 110 {
		t.Fatalf("%v %d", members, position)
	}
	// An idle first copy is dropped; the live copy keeps its place.
	idle := storage.PoolMember{ID: a[0].ID, Seen: 0}
	members, position = storage.TouchPool([]storage.PoolMember{idle, b[0], a[0]}, "c", 110, 60)
	if position != 3 || len(members) != 3 || members[1].ID != a[0].ID {
		t.Fatalf("%v %d", members, position)
	}
}

func TestInMemoryCounterStoreCountsWithinTheTTL(t *testing.T) {
	ctx := context.Background()
	c := clock.NewFrozenAt(1000)
	s := storage.NewInMemoryCounterStore(c)
	for want := 1; want <= 3; want++ {
		if got, err := s.Increment(ctx, "k", 10); err != nil || got != want {
			t.Fatalf("%d %v", got, err)
		}
	}
	if got, _ := s.Get(ctx, "k"); got != 3 {
		t.Fatal(got)
	}
	if got, _ := s.Get(ctx, "missing"); got != 0 {
		t.Fatal(got)
	}
	c.Advance(10 * time.Second)
	if got, _ := s.Get(ctx, "k"); got != 0 {
		t.Fatal("expired counter read")
	}
	if got, _ := s.Increment(ctx, "k", 10); got != 1 {
		t.Fatal("expired counter not restarted")
	}
	c.Advance(10 * time.Second)
	if got, _ := s.Increment(ctx, "k", 10); got != 1 {
		t.Fatal("expired counter not restarted on increment")
	}
	if err := s.Forget(ctx, "k"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, "k"); got != 0 {
		t.Fatal("forgotten counter read")
	}
}

func TestInMemoryCounterStoreTracksPools(t *testing.T) {
	ctx := context.Background()
	c := clock.NewFrozenAt(1000)
	s := storage.NewInMemoryCounterStore(c)
	for i, member := range []string{"a", "b", "a", "c"} {
		want := []int{1, 2, 1, 3}[i]
		if got, err := s.Touch(ctx, "p", member, 60); err != nil || got != want {
			t.Fatalf("%s: %d %v", member, got, err)
		}
	}
	if err := s.ForgetPool(ctx, "p"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Touch(ctx, "p", "c", 60); got != 1 {
		t.Fatal("forgotten pool kept members")
	}
}

func TestInMemoryCounterStoreRefusesATTLBelowOneSecond(t *testing.T) {
	ctx := context.Background()
	s := storage.NewInMemoryCounterStore(nil)
	if _, err := s.Increment(ctx, "k", 0); !errors.Is(err, storage.ErrInvalidArgument) || err.Error() != "The TTL must be at least one second, 0 given." {
		t.Fatal(err)
	}
	if _, err := s.Touch(ctx, "p", "m", 0); !errors.Is(err, storage.ErrInvalidArgument) {
		t.Fatal(err)
	}
	// The system clock by default.
	if got, err := s.Increment(ctx, "k", 1); got != 1 || err != nil {
		t.Fatal(got, err)
	}
}

func TestInMemoryCounterStoreSweepsExpiredEntriesEveryThousandWrites(t *testing.T) {
	ctx := context.Background()
	c := clock.NewFrozenAt(1000)
	s := storage.NewInMemoryCounterStore(c)
	_, _ = s.Increment(ctx, "old", 5)
	_, _ = s.Touch(ctx, "idle", "m", 5)
	_, _ = s.Touch(ctx, "mixed", "gone", 5)
	c.Advance(3 * time.Hour)
	_, _ = s.Touch(ctx, "mixed", "kept", 7200)
	for i := 5; i < 1000; i++ {
		_, _ = s.Increment(ctx, fmt.Sprintf("live-%d", i), 7200)
	}
	// The 1000th write swept: the old counter, the idle pool and the idle
	// member are gone, the rest stays.
	if got, _ := s.Get(ctx, "live-999"); got != 1 {
		t.Fatal("live counter swept")
	}
	if got, _ := s.Touch(ctx, "mixed", "kept", 7200); got != 1 {
		t.Fatalf("idle member kept: position %d", got)
	}
	if got, _ := s.Touch(ctx, "idle", "other", 5); got != 1 {
		t.Fatal("idle pool kept")
	}
}

func TestInMemoryCounterStoreIsSafeForConcurrentUse(t *testing.T) {
	ctx := context.Background()
	s := storage.NewInMemoryCounterStore(clock.NewFrozenAt(1000))
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = s.Increment(ctx, "k", 60)
			_, _ = s.Touch(ctx, "p", "m", 60)
		}()
	}
	wg.Wait()
	if got, _ := s.Get(ctx, "k"); got != 50 {
		t.Fatal(got)
	}
}

type ruleFixture struct {
	clock *clock.Frozen
	repo  *storage.InMemoryRuleRepository
}

func newRuleFixture() ruleFixture {
	c := clock.NewFrozenAt(1_700_000_000)
	return ruleFixture{clock: c, repo: storage.NewInMemoryRuleRepository(c)}
}

func (f ruleFixture) saver(t *testing.T) func(rules.Rule, error) rules.Rule {
	return func(rule rules.Rule, err error) rules.Rule {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if err := f.repo.Save(context.Background(), rule); err != nil {
			t.Fatal(err)
		}
		return rule
	}
}

func (f ruleFixture) at(seconds int) time.Time {
	return f.clock.Now().Add(time.Duration(seconds) * time.Second)
}

func ips(list []rules.Rule) []string {
	out := []string{}
	for _, r := range list {
		out = append(out, r.IP())
	}
	return out
}

func TestInMemoryRuleRepositoryFindsSavesAndDeletes(t *testing.T) {
	ctx := context.Background()
	f := newRuleFixture()
	if got, err := f.repo.Find(ctx, "192.0.2.1"); got != nil || err != nil {
		t.Fatal("found nothing")
	}
	saved := f.saver(t)(rules.TemporaryDeny("192.0.2.1", enums.ReasonHourlyLimit, f.at(0), f.at(60)))
	if got, _ := f.repo.Find(ctx, "192.0.2.1"); !reflect.DeepEqual(*got, saved) {
		t.Fatal("find")
	}
	if ok, _ := f.repo.Delete(ctx, "192.0.2.1", enums.RuleTypeDeny); ok {
		t.Fatal("deleted a rule of another type")
	}
	if ok, _ := f.repo.Delete(ctx, "192.0.2.1", enums.RuleTypeDeny, enums.RuleTypeTemporaryDeny); !ok {
		t.Fatal("not deleted")
	}
	if ok, _ := f.repo.Delete(ctx, "192.0.2.1"); ok {
		t.Fatal("deleted twice")
	}
	f.saver(t)(rules.TemporaryDeny("192.0.2.1", enums.ReasonHourlyLimit, f.at(0), f.at(60)))
	f.clock.Advance(60 * time.Second)
	if got, _ := f.repo.Find(ctx, "192.0.2.1"); got != nil {
		t.Fatal("expired rule found")
	}
	if ok, _ := f.repo.Delete(ctx, "192.0.2.1"); !ok {
		t.Fatal("an expired rule is deleted too")
	}
}

func TestInMemoryRuleRepositoryRecordsAttemptsEscalatesAndLifts(t *testing.T) {
	ctx := context.Background()
	f := newRuleFixture()
	if n, _ := f.repo.RecordAttempt(ctx, "192.0.2.1", 5, 1800); n != 0 {
		t.Fatal("attempt without a rule")
	}
	if ok, _ := f.repo.Escalate(ctx, "192.0.2.1"); ok {
		t.Fatal("escalated nothing")
	}
	if ok, _ := f.repo.Lift(ctx, "192.0.2.1"); ok {
		t.Fatal("lifted nothing")
	}
	f.saver(t)(rules.TemporaryDeny("192.0.2.1", enums.ReasonHourlyLimit, f.at(0), f.at(600)))
	f.clock.Advance(2 * time.Second)
	if n, _ := f.repo.RecordAttempt(ctx, "192.0.2.1", 5, 1800); n != 1 {
		t.Fatal(n)
	}
	if ok, _ := f.repo.Escalate(ctx, "192.0.2.1"); !ok {
		t.Fatal("not escalated")
	}
	got, _ := f.repo.Find(ctx, "192.0.2.1")
	if got.Type() != enums.RuleTypeDeny || !got.ExpiresAt().IsZero() {
		t.Fatalf("%+v", got)
	}
	if ok, _ := f.repo.Escalate(ctx, "192.0.2.1"); ok {
		t.Fatal("escalated a ban")
	}
	if ok, _ := f.repo.Lift(ctx, "192.0.2.1"); ok {
		t.Fatal("lifted a ban")
	}
	f.saver(t)(rules.TemporaryDeny("192.0.2.2", enums.ReasonHourlyLimit, f.at(0), f.at(600)))
	if ok, _ := f.repo.Lift(ctx, "192.0.2.2"); !ok {
		t.Fatal("not lifted")
	}
	if got, _ := f.repo.Find(ctx, "192.0.2.2"); got != nil {
		t.Fatal("lifted rule found")
	}
}

func TestInMemoryRuleRepositoryListsAndCountsNewestFirst(t *testing.T) {
	ctx := context.Background()
	f := newRuleFixture()
	f.saver(t)(rules.Allow("192.0.2.1", f.at(0), time.Time{}))
	f.saver(t)(rules.Deny("192.0.2.3", enums.ReasonManualBan, f.at(10), time.Time{}))
	f.saver(t)(rules.Deny("192.0.2.2", enums.ReasonManualBan, f.at(10), time.Time{}))
	f.saver(t)(rules.TemporaryDeny("192.0.2.4", enums.ReasonHourlyLimit, f.at(5), f.at(30)))
	list, err := f.repo.List(ctx, "", 10, 0)
	if err != nil || !reflect.DeepEqual(ips(list), []string{"192.0.2.2", "192.0.2.3", "192.0.2.4", "192.0.2.1"}) {
		t.Fatalf("%v %v", ips(list), err)
	}
	if list, _ := f.repo.List(ctx, enums.RuleTypeDeny, 1, 1); !reflect.DeepEqual(ips(list), []string{"192.0.2.3"}) {
		t.Fatal(ips(list))
	}
	if list, _ := f.repo.List(ctx, "", 10, 9); len(list) != 0 || list == nil {
		t.Fatal("past the end")
	}
	if _, err := f.repo.List(ctx, "", 0, 0); !errors.Is(err, storage.ErrInvalidArgument) {
		t.Fatal(err)
	}
	if n, _ := f.repo.Count(ctx, ""); n != 4 {
		t.Fatal(n)
	}
	if n, _ := f.repo.Count(ctx, enums.RuleTypeDeny); n != 2 {
		t.Fatal(n)
	}
	f.clock.Advance(30 * time.Second)
	if n, _ := f.repo.Count(ctx, ""); n != 3 {
		t.Fatal("expired rule counted")
	}
}

func TestInMemoryRuleRepositoryPagesTheEdgeBansByKey(t *testing.T) {
	ctx := context.Background()
	f := newRuleFixture()
	f.saver(t)(rules.Deny("192.0.2.1", enums.ReasonManualBan, f.at(0), f.at(600)))
	f.saver(t)(rules.Deny("192.0.2.2", enums.ReasonManualBan, f.at(10), time.Time{}))
	f.saver(t)(rules.Deny("192.0.2.3", enums.ReasonManualBan, f.at(10), time.Time{}))
	f.saver(t)(rules.Deny("192.0.2.4", enums.ReasonHoneypot, f.at(5), time.Time{}))
	f.saver(t)(rules.Deny("192.0.2.5", enums.ReasonHoneypot, f.at(5), f.at(600)))
	f.saver(t)(rules.TemporaryDeny("192.0.2.6", enums.ReasonHourlyLimit, f.at(5), f.at(600)))
	f.saver(t)(rules.Allow("192.0.2.7", f.at(5), time.Time{}))
	manual, err := f.repo.EdgeBans(ctx, true, 2, nil)
	if err != nil || !reflect.DeepEqual(ips(manual), []string{"192.0.2.2", "192.0.2.3"}) {
		t.Fatalf("%v %v", ips(manual), err)
	}
	next, _ := f.repo.EdgeBans(ctx, true, 2, &manual[1])
	if !reflect.DeepEqual(ips(next), []string{"192.0.2.1"}) {
		t.Fatal(ips(next))
	}
	next, _ = f.repo.EdgeBans(ctx, true, 2, &manual[0])
	if !reflect.DeepEqual(ips(next), []string{"192.0.2.3", "192.0.2.1"}) {
		t.Fatal(ips(next))
	}
	automatic, _ := f.repo.EdgeBans(ctx, false, 10, nil)
	if !reflect.DeepEqual(ips(automatic), []string{"192.0.2.4"}) {
		t.Fatal(ips(automatic))
	}
	if n, _ := f.repo.CountEdgeBans(ctx); n != 4 {
		t.Fatal(n)
	}
	if _, err := f.repo.EdgeBans(ctx, true, 0, nil); !errors.Is(err, storage.ErrInvalidArgument) {
		t.Fatal(err)
	}
}

func TestInMemoryRuleRepositoryPrunesExpiredRules(t *testing.T) {
	ctx := context.Background()
	f := newRuleFixture()
	f.saver(t)(rules.Deny("192.0.2.1", enums.ReasonManualBan, f.at(0), f.at(60)))
	f.saver(t)(rules.Deny("192.0.2.2", enums.ReasonManualBan, f.at(0), f.at(61)))
	f.saver(t)(rules.Allow("192.0.2.3", f.at(0), time.Time{}))
	if n, err := f.repo.Prune(ctx, f.at(60)); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if ok, _ := f.repo.Delete(ctx, "192.0.2.1"); ok {
		t.Fatal("pruned rule left")
	}
	// The system clock by default.
	if got, _ := storage.NewInMemoryRuleRepository(nil).Find(ctx, "192.0.2.1"); got != nil {
		t.Fatal("empty repository")
	}
}
