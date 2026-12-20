package actions

import (
	"context"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/logs"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/settings"
)

// MaxLogDays is the longest log retention, a hundred years: enough for any
// retention, small enough to subtract (PHP PruneExpired::MAX_LOG_DAYS).
const MaxLogDays = settings.MaxLogDays

// PruneExpired is the scheduled clean-up: delete rules that have expired
// and log entries older than the retention (PHP PruneExpired). Never on
// the request path. It dispatches events.ExpiredPruned.
type PruneExpired struct {
	rules  rules.RuleRepository
	logs   logs.Repository
	clock  contracts.Clock
	events contracts.EventDispatcher
}

// NewPruneExpired returns the action. events may be nil.
func NewPruneExpired(rules rules.RuleRepository, logs logs.Repository, clock contracts.Clock, events contracts.EventDispatcher) *PruneExpired {
	return &PruneExpired{rules: rules, logs: logs, clock: clock, events: events}
}

// Prune deletes the expired rules and the log entries older than logDays
// days (nil keeps them all; the setting "logs.retention_days" as
// settings.Settings.NullableInt reads it), and returns how many of each.
// It returns an error wrapping ErrInvalidArgument when logDays is below
// one or above MaxLogDays.
func (a *PruneExpired) Prune(ctx context.Context, logDays *int) (*events.ExpiredPruned, error) {
	if logDays != nil && (*logDays < 1 || *logDays > MaxLogDays) {
		return nil, invalid("Logs must be kept between 1 and %d days, %d given.", MaxLogDays, *logDays)
	}
	now := a.clock.Now()
	prunedRules, err := a.rules.Prune(ctx, now)
	if err != nil {
		return nil, err
	}
	pruned := &events.ExpiredPruned{Rules: prunedRules}
	if logDays != nil {
		if pruned.Logs, err = a.logs.Prune(ctx, after(now, -int64(*logDays)*86400)); err != nil {
			return nil, err
		}
	}
	return pruned, dispatch(ctx, a.events, pruned)
}
