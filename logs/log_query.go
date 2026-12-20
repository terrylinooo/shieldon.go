package logs

import (
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/paging"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// Query says which log entries to read, and which page of them (PHP
// LogQuery).
//
// Every filter is optional: "" (or the zero time) means any. Since is
// inclusive and Until exclusive, to the second.
type Query struct {
	ip     string
	action enums.Action
	reason enums.Reason
	since  time.Time
	until  time.Time
	limit  int
	offset int
}

// QueryOption sets a filter or the page of NewQuery.
type QueryOption func(*queryInput)

type queryInput struct {
	ip            *string
	action        enums.Action
	reason        enums.Reason
	since, until  time.Time
	limit, offset int
}

// ForIP keeps the entries of one address, in any spelling.
func ForIP(ip string) QueryOption { return func(q *queryInput) { q.ip = &ip } }

// ForAction keeps the entries of one action.
func ForAction(action enums.Action) QueryOption {
	return func(q *queryInput) { q.action = action }
}

// ForReason keeps the entries of one reason.
func ForReason(reason enums.Reason) QueryOption {
	return func(q *queryInput) { q.reason = reason }
}

// Since keeps the entries that occurred at or after t.
func Since(t time.Time) QueryOption { return func(q *queryInput) { q.since = t } }

// Until keeps the entries that occurred before t.
func Until(t time.Time) QueryOption { return func(q *queryInput) { q.until = t } }

// Limit sets the page size (default 50, at most storage.MaxLimit).
func Limit(limit int) QueryOption { return func(q *queryInput) { q.limit = limit } }

// Offset sets how many entries to skip (default 0).
func Offset(offset int) QueryOption { return func(q *queryInput) { q.offset = offset } }

// NewQuery returns a query. It returns an error wrapping
// ErrInvalidArgument when the IP is not valid, the action or reason filter
// is not "" or one of enums.Actions or enums.Reasons, the limit is not
// between 1 and 1000 or the offset is negative.
func NewQuery(opts ...QueryOption) (Query, error) {
	in := queryInput{limit: 50}
	for _, opt := range opts {
		opt(&in)
	}
	q := Query{action: in.action, reason: in.reason, limit: in.limit, offset: in.offset}
	if in.ip != nil {
		canonical, ok := ipnet.Canonical(*in.ip)
		if !ok {
			return Query{}, invalid(`"%s" is not a valid IP address.`, *in.ip)
		}
		q.ip = canonical
	}
	if err := checkAction(in.action, true); err != nil {
		return Query{}, err
	}
	if err := checkReason(in.reason); err != nil {
		return Query{}, err
	}
	if !in.since.IsZero() {
		q.since = clock.Truncate(in.since)
	}
	if !in.until.IsZero() {
		q.until = clock.Truncate(in.until)
	}
	if problem := paging.Problem(in.limit, in.offset); problem != "" {
		return Query{}, &argumentError{msg: problem}
	}
	return q, nil
}

// IP returns the address filter, canonical, or "" for any.
func (q Query) IP() string { return q.ip }

// Action returns the action filter, or "" for any.
func (q Query) Action() enums.Action { return q.action }

// Reason returns the reason filter, or "" for any.
func (q Query) Reason() enums.Reason { return q.reason }

// Since returns the inclusive lower bound, or the zero time for none.
func (q Query) Since() time.Time { return q.since }

// Until returns the exclusive upper bound, or the zero time for none.
func (q Query) Until() time.Time { return q.until }

// Limit returns the page size.
func (q Query) Limit() int { return q.limit }

// Offset returns how many matching entries the page skips.
func (q Query) Offset() int { return q.offset }

// Matches reports whether an entry passes the filters. Stores that cannot
// filter in their query language use it.
func (q Query) Matches(e Entry) bool {
	at := e.occurredAt.Unix()
	return (q.ip == "" || q.ip == e.ip) &&
		(q.action == "" || q.action == e.action) &&
		(q.reason == "" || q.reason == e.reason) &&
		(q.since.IsZero() || at >= q.since.Unix()) &&
		(q.until.IsZero() || at < q.until.Unix())
}
