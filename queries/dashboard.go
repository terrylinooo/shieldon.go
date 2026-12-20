// Package queries holds the read models of the admin panel (PHP Queries):
// the dashboard's figures.
package queries

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/rules"
)

// ErrInvalidArgument is wrapped by every error this package returns for a
// value that does not fit (PHP InvalidArgumentException).
var ErrInvalidArgument = errors.New("queries: invalid argument")

type daysError struct{ days int }

func (e *daysError) Error() string {
	return fmt.Sprintf("The dashboard covers between 1 and %d days, %d given.", MaxDays, e.days)
}
func (e *daysError) Unwrap() error { return ErrInvalidArgument }

const (
	// MaxDays is the longest period the dashboard covers.
	MaxDays = 90
	// DefaultDays is the period PHP's Dashboard covers by default.
	DefaultDays = 7

	day = 86_400
)

// Dashboard computes the figures on the admin panel's dashboard: the
// active rules by type, what the firewall did in the last day and the last
// days days, and how many requests it stopped in each of those days (PHP
// Dashboard).
//
// Days are the 24-hour spans ending with the current second, not calendar
// days, so no time zone is involved: the panel labels them in the reader's
// own. Every figure is one count on the stores, 3 + 2 x actions + days in
// all (about twenty for a week, a hundred and more for MaxDays), so this
// belongs in the panel, never on the request path.
type Dashboard struct {
	rules rules.RuleRepository
	logs  logs.Repository
	clock contracts.Clock
	days  int
}

// NewDashboard returns a dashboard over days days (DefaultDays in PHP). It
// returns an error wrapping ErrInvalidArgument when days is not between 1
// and MaxDays. A nil clock is clock.System, as in the stores.
func NewDashboard(ruleRepo rules.RuleRepository, logRepo logs.Repository, c contracts.Clock, days int) (*Dashboard, error) {
	if days < 1 || days > MaxDays {
		return nil, &daysError{days: days}
	}
	if c == nil {
		c = clock.System{}
	}
	return &Dashboard{rules: ruleRepo, logs: logRepo, clock: c, days: days}, nil
}

// Stats computes the figures now (PHP __invoke). It returns the first error
// of a store.
func (d *Dashboard) Stats(ctx context.Context) (DashboardStats, error) {
	now := d.clock.Now()
	// Until is exclusive: end a second after now so the entries of this
	// very second are counted too.
	end := now.Unix() + 1
	start := end - int64(d.days)*day
	stats := DashboardStats{GeneratedAt: now, Days: d.days, Rules: map[enums.RuleType]int{}, Daily: []DailyCount{}}
	for _, t := range enums.RuleTypes() {
		n, err := d.rules.Count(ctx, t)
		if err != nil {
			return DashboardStats{}, err
		}
		stats.Rules[t] = n
	}
	for since := start; since < end; since += day {
		n, err := d.count(ctx, now, since, since+day, "")
		if err != nil {
			return DashboardStats{}, err
		}
		stats.Daily = append(stats.Daily, DailyCount{Since: at(now, since), Count: n})
	}
	var err error
	if stats.LastDay, err = d.byAction(ctx, now, end-day, end); err != nil {
		return DashboardStats{}, err
	}
	if stats.Period, err = d.byAction(ctx, now, start, end); err != nil {
		return DashboardStats{}, err
	}
	return stats, nil
}

func (d *Dashboard) byAction(ctx context.Context, now time.Time, since, until int64) (map[enums.Action]int, error) {
	counts := map[enums.Action]int{}
	for _, a := range enums.Actions() {
		n, err := d.count(ctx, now, since, until, a)
		if err != nil {
			return nil, err
		}
		counts[a] = n
	}
	return counts, nil
}

func (d *Dashboard) count(ctx context.Context, now time.Time, since, until int64, action enums.Action) (int, error) {
	// The bounds are whole seconds and the page the default, so the query
	// is always valid.
	q, _ := logs.NewQuery(logs.ForAction(action), logs.Since(at(now, since)), logs.Until(at(now, until)))
	return d.logs.Count(ctx, q)
}

// at is the Unix time ts in the location of now (PHP setTimestamp on the
// clock's time).
func at(now time.Time, ts int64) time.Time { return time.Unix(ts, 0).In(now.Location()) }
