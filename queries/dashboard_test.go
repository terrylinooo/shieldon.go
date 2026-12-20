package queries_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/queries"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

type fixture struct {
	clock *clock.Frozen
	rules *storage.InMemoryRuleRepository
	logs  *storage.InMemoryLogRepository
}

func newFixture() fixture {
	c := clock.NewFrozenAt(1_728_000_000)
	return fixture{clock: c, rules: storage.NewInMemoryRuleRepository(c), logs: storage.NewInMemoryLogRepository()}
}

func (f fixture) log(t *testing.T, action enums.Action, secondsAgo int64) {
	t.Helper()
	e, err := logs.NewEntry("192.0.2.9", action, enums.ReasonMinutelyLimit, f.clock.Now().Add(-time.Duration(secondsAgo)*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	_ = f.logs.Append(t.Context(), e)
}

func (f fixture) stats(t *testing.T, days int) queries.DashboardStats {
	t.Helper()
	d, err := queries.NewDashboard(f.rules, f.logs, f.clock, days)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := d.Stats(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return stats
}

func TestCountsTheActiveRulesByType(t *testing.T) {
	f := newFixture()
	now := f.clock.Now()
	save := func(r rules.Rule, err error) {
		if err != nil {
			t.Fatal(err)
		}
		_ = f.rules.Save(t.Context(), r)
	}
	save(rules.Allow("192.0.2.1", now, time.Time{}))
	save(rules.Deny("192.0.2.2", enums.ReasonManualBan, now, time.Time{}))
	save(rules.Deny("192.0.2.3", enums.ReasonManualBan, now, time.Time{}))
	save(rules.TemporaryDeny("192.0.2.4", enums.ReasonMinutelyLimit, now.Add(-2*time.Hour), now.Add(-time.Hour)))
	save(rules.TemporaryDeny("192.0.2.5", enums.ReasonMinutelyLimit, now, now.Add(time.Hour)))
	want := map[enums.RuleType]int{enums.RuleTypeAllow: 1, enums.RuleTypeDeny: 2, enums.RuleTypeTemporaryDeny: 1}
	if got := f.stats(t, queries.DefaultDays).Rules; !reflect.DeepEqual(got, want) {
		t.Errorf("rules = %v", got)
	}
}

func TestCountsTheLogsOfTheLastDayAndThePeriodByAction(t *testing.T) {
	f := newFixture()
	f.log(t, enums.ActionDeny, 0)
	f.log(t, enums.ActionDeny, 86_399)
	f.log(t, enums.ActionChallenge, 86_400)
	f.log(t, enums.ActionQueue, 3*86_400)
	f.log(t, enums.ActionDeny, 7*86_400)
	stats := f.stats(t, queries.DefaultDays)
	if !stats.GeneratedAt.Equal(f.clock.Now()) || stats.Days != 7 {
		t.Errorf("generated %v, days %d", stats.GeneratedAt, stats.Days)
	}
	lastDay := map[enums.Action]int{enums.ActionAllow: 0, enums.ActionDeny: 2, enums.ActionChallenge: 0, enums.ActionQueue: 0}
	period := map[enums.Action]int{enums.ActionAllow: 0, enums.ActionDeny: 2, enums.ActionChallenge: 1, enums.ActionQueue: 1}
	if !reflect.DeepEqual(stats.LastDay, lastDay) || !reflect.DeepEqual(stats.Period, period) {
		t.Errorf("last day %v, period %v", stats.LastDay, stats.Period)
	}
}

func TestCountsTheLogsOfEach24HoursEndingWithTheCurrentSecondOldestFirst(t *testing.T) {
	f := newFixture()
	f.log(t, enums.ActionDeny, 0)
	f.log(t, enums.ActionDeny, 86_401)
	f.log(t, enums.ActionChallenge, 86_401)
	f.log(t, enums.ActionDeny, 2*86_400+5)
	end := f.clock.Now().Unix() + 1
	want := []queries.DailyCount{
		{Since: clock.At(end - 3*86_400), Count: 1},
		{Since: clock.At(end - 2*86_400), Count: 2},
		{Since: clock.At(end - 86_400), Count: 1},
	}
	if got := f.stats(t, 3).Daily; !reflect.DeepEqual(got, want) {
		t.Errorf("daily = %v", got)
	}
}

func TestRefusesAPeriodItWasNotMadeFor(t *testing.T) {
	f := newFixture()
	for _, days := range []int{0, 91} {
		_, err := queries.NewDashboard(f.rules, f.logs, f.clock, days)
		if !errors.Is(err, queries.ErrInvalidArgument) || err.Error() != "The dashboard covers between 1 and 90 days, "+map[int]string{0: "0", 91: "91"}[days]+" given." {
			t.Errorf("%d: %v", days, err)
		}
	}
}

// A nil clock is the system clock, as in the stores, not a panic in Stats.
func TestReadsTheSystemClockWhenGivenNone(t *testing.T) {
	f := newFixture()
	d, err := queries.NewDashboard(f.rules, f.logs, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	before := time.Now().Add(-time.Second)
	stats, err := d.Stats(t.Context())
	if err != nil || stats.GeneratedAt.Before(before) {
		t.Errorf("stats at %v: %v", stats.GeneratedAt, err)
	}
}

func TestKeepsTheClocksLocation(t *testing.T) {
	f := newFixture()
	zone := time.FixedZone("UTC+8", 8*3600)
	f.clock.Set(f.clock.Now().In(zone))
	if got := f.stats(t, 1).Daily[0].Since.Location(); got != zone {
		t.Errorf("location = %v", got)
	}
}

var errStore = errors.New("store down")

type failingRules struct{ rules.RuleRepository }

func (failingRules) Count(context.Context, enums.RuleType) (int, error) { return 0, errStore }

type failingLogs struct {
	logs.Repository
	calls, failAt int
}

func (l *failingLogs) Count(ctx context.Context, q logs.Query) (int, error) {
	l.calls++
	if l.calls == l.failAt {
		return 0, errStore
	}
	return l.Repository.Count(ctx, q)
}

func TestReturnsTheFirstStoreError(t *testing.T) {
	f := newFixture()
	d, _ := queries.NewDashboard(failingRules{f.rules}, f.logs, f.clock, 1)
	if _, err := d.Stats(t.Context()); !errors.Is(err, errStore) {
		t.Errorf("rules: %v", err)
	}
	// One daily count, then four for the last day and four for the period.
	for _, failAt := range []int{1, 2, 6} {
		d, _ := queries.NewDashboard(f.rules, &failingLogs{Repository: f.logs, failAt: failAt}, f.clock, 1)
		if _, err := d.Stats(t.Context()); !errors.Is(err, errStore) {
			t.Errorf("log count %d: %v", failAt, err)
		}
	}
}
