package clock

import "time"

// Whole-second UTC times, the precision every store keeps (PHP
// Clock\Timestamp). Stores save times as Unix timestamps, so records are
// built with these helpers: a record read back from any store equals the
// one saved.

// At returns the Unix time ts in UTC.
func At(ts int64) time.Time { return time.Unix(ts, 0).UTC() }

// Truncate drops the fraction of a second and returns t in UTC.
func Truncate(t time.Time) time.Time { return At(t.Unix()) }

// Nullable returns At(*ts), or the zero time (PHP null) when ts is nil.
func Nullable(ts *int64) time.Time {
	if ts == nil {
		return time.Time{}
	}
	return At(*ts)
}
