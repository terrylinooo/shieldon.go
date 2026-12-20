package alerts

import (
	"context"
	"fmt"
	"regexp"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
)

const (
	// DefaultWindow is the default length of a window, in seconds.
	DefaultWindow = 600
	// DefaultLookback is the default number of past windows a summary
	// waits in.
	DefaultLookback = 6
	// DefaultScope is the default scope of the counts.
	DefaultScope = "default"
	// MaxLookback is the most past windows a summary may wait in: each is
	// one read of the store per kind when a window's first alert comes and
	// on every Due.
	MaxLookback = 1000
	// MaxSpan is the longest a count may be kept, the window times the
	// lookback plus one, in seconds: 366 days.
	MaxSpan = 31_622_400
)

var scopePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// ThrottleConfig configures a Throttle. Start from DefaultThrottleConfig.
type ThrottleConfig struct {
	// Window is the length of a window in seconds.
	Window int
	// Lookback is how many past windows a summary waits in, unclaimed.
	Lookback int
	// Scope is which counts the throttle shares: letters, digits, "_",
	// "-" and ".".
	Scope string
}

// DefaultThrottleConfig returns PHP's defaults: 10-minute windows, an
// hour of lookback, the "default" scope.
func DefaultThrottleConfig() ThrottleConfig {
	return ThrottleConfig{Window: DefaultWindow, Lookback: DefaultLookback, Scope: DefaultScope}
}

// Throttle lets one alert of each kind through per window and counts the
// rest, so a flood of bans costs one message plus one summary, not one per
// ban (PHP AlertThrottle).
//
// Windows are fixed and aligned to the Unix epoch (10 minutes by default),
// not to the first alert: two alerts on either side of a boundary, such as
// 10:09:59 and 10:10:00, are both sent. The first alert of a kind in a
// window is sent; the others are counted. Once the window is over, its
// count is reported once, in a Suppressed summary: by the first alert of a
// later window, or by Due, which you schedule so a summary also goes out
// when no new alert follows. The counts of every past window still waiting
// are summed into one summary per kind, so a hit never brings more than
// one summary with it. Counts are kept for Lookback windows after their
// own (an hour by default), so a late or skipped run still finds them; a
// window older than that, with no alert and no Due since, is dropped
// unreported. The counts are keyed by the window's length too, so changing
// Window (or Scope) starts afresh: the summaries still waiting under the
// old length are dropped unreported.
//
// The counts live in the contracts.CounterStore, so every process sharing
// the store shares the throttle. Each step is one increment: on a store
// that increments atomically two workers never both send the first alert
// of a window or both send one summary. On one that reads, then writes
// (storage/cachestore), they now and then may, and a count may come out
// short. A ban counted by a slow worker after its window's summary went
// out is not reported.
type Throttle struct {
	counters contracts.CounterStore
	clock    contracts.Clock
	window   int
	lookback int
	scope    string
}

// NewThrottle returns a throttle on counters. A nil clock is clock.System,
// as in the stores. It returns an *InvalidSettingError (key "counters")
// when counters is nil, and when the window is less than one second, the
// lookback less than one window or more than MaxLookback, the two together
// keep counts longer than MaxSpan, or the scope is malformed. Strict on
// purpose: pass constants, or validate values that come from a user's
// settings first.
func NewThrottle(counters contracts.CounterStore, c contracts.Clock, cfg ThrottleConfig) (*Throttle, error) {
	if counters == nil {
		return nil, invalidSetting("counters", "The alert throttle needs a counter store.")
	}
	if c == nil {
		c = clock.System{}
	}
	if cfg.Window < 1 {
		return nil, invalidSetting("window", "The alert window must last at least one second, %d given.", cfg.Window)
	}
	if cfg.Lookback < 1 || cfg.Lookback > MaxLookback {
		return nil, invalidSetting("lookback", "The alert lookback must be from one to %d windows, %d given.", MaxLookback, cfg.Lookback)
	}
	// Divided rather than multiplied, which could overflow.
	if MaxSpan/(cfg.Lookback+1) < cfg.Window {
		return nil, invalidSetting("window", "The alert window (%d seconds) times the lookback plus one (%d) must not exceed 366 days.", cfg.Window, cfg.Lookback+1)
	}
	if !scopePattern.MatchString(cfg.Scope) {
		return nil, invalidSetting("scope", `The alert scope must be made of letters, digits, "_", "-" and ".".`)
	}
	return &Throttle{counters: counters, clock: c, window: cfg.Window, lookback: cfg.Lookback, scope: cfg.Scope}, nil
}

// Window returns the length of a window in seconds.
func (t *Throttle) Window() int { return t.window }

// Lookback returns how many past windows a summary waits in.
func (t *Throttle) Lookback() int { return t.lookback }

// Scope returns which counts the throttle shares.
func (t *Throttle) Scope() string { return t.scope }

// Hit counts one alert of kind. It is sent when it is the first of its
// kind in the current window; the summary of the earlier windows that are
// still due comes with it. It returns the store's error, if any.
func (t *Throttle) Hit(ctx context.Context, kind enums.AlertKind) (ThrottleDecision, error) {
	index := t.index()
	count, err := t.counters.Increment(ctx, t.key(kind, index), t.ttl())
	if err != nil || count != 1 {
		return ThrottleDecision{}, err
	}
	summary, err := t.claimAll(ctx, kind, index)
	if err != nil {
		return ThrottleDecision{}, err
	}
	return ThrottleDecision{Send: true, Summary: summary}, nil
}

// Due returns the summaries of past windows that no one has sent yet, one
// per kind that had alerts held back, in the order of kinds. Each window
// is counted once, across every worker; run it at least once per window to
// send them on time. It returns the store's error, if any.
func (t *Throttle) Due(ctx context.Context, kinds []enums.AlertKind) ([]Suppressed, error) {
	index := t.index()
	var due []Suppressed
	for _, kind := range kinds {
		summary, err := t.claimAll(ctx, kind, index)
		if err != nil {
			return nil, err
		}
		if summary != nil {
			due = append(due, *summary)
		}
	}
	return due, nil
}

// claimAll sums the past windows of kind that held alerts back and that no
// one has claimed yet into one summary; nil when there are none.
func (t *Throttle) claimAll(ctx context.Context, kind enums.AlertKind, current int64) (*Suppressed, error) {
	held := 0
	first, last := int64(0), int64(0)
	found := false
	for index := current - int64(t.lookback); index < current; index++ {
		count, err := t.claim(ctx, kind, index)
		if err != nil {
			return nil, err
		}
		if count > 0 {
			held += count
			if !found {
				first, found = index, true
			}
			last = index
		}
	}
	if !found {
		return nil, nil
	}
	window := int64(t.window)
	// held is at least one, so this cannot fail.
	summary, _ := NewSuppressed(kind, held, clock.At(first*window), clock.At((last+1)*window))
	return &summary, nil
}

// claim returns how many alerts window index held back, if no one has
// claimed them yet; zero otherwise.
func (t *Throttle) claim(ctx context.Context, kind enums.AlertKind, index int64) (int, error) {
	count, err := t.counters.Get(ctx, t.key(kind, index))
	if err != nil || count-1 < 1 {
		return 0, err
	}
	claimed, err := t.counters.Increment(ctx, t.key(kind, index)+":summary", t.ttl())
	if err != nil || claimed != 1 {
		return 0, err
	}
	return count - 1, nil
}

func (t *Throttle) index() int64 { return t.clock.Now().Unix() / int64(t.window) }

func (t *Throttle) key(kind enums.AlertKind, index int64) string {
	return fmt.Sprintf("shieldon:alert:%s:%s:%d:%d", t.scope, kind, t.window, index)
}

// ttl is how long a window's counts are kept: they are read during the
// Lookback windows after it, so they outlive the window they count.
func (t *Throttle) ttl() int { return (t.lookback + 1) * t.window }
