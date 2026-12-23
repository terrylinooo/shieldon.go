package panel

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
	"unicode/utf8"
)

// The query filters of the lists, validated as Laravel's rules for them
// (nullable, integer, min, max, in, regex, date): one message per input,
// the first rule it fails.

// listQuery is one request's query, read as Laravel reads it (readInput:
// trimmed, an empty value none), with the errors found so far.
type listQuery struct {
	in   map[string]any
	errs *fieldErrors
}

func newListQuery(in map[string]any) *listQuery { return &listQuery{in: in, errs: &fieldErrors{}} }

// text returns the input name, "" for none (and for anything but a
// string, refused); maxLength in characters, 0 for no limit.
func (q *listQuery) text(name string, maxLength int) string {
	value, given := q.in[name]
	if !given || value == nil {
		return ""
	}
	s, ok := value.(string)
	switch {
	case !ok:
		q.errs.add(name, fmt.Sprintf("The %s field must be a string.", label(name)))
		return ""
	case maxLength > 0 && utf8.RuneCountInString(s) > maxLength:
		q.errs.add(name, fmt.Sprintf("The %s field must not be greater than %d characters.", label(name), maxLength))
		return ""
	}
	return s
}

// oneOf returns the input name when it is one of choices, "" for none
// (and for another value, refused).
func (q *listQuery) oneOf(name string, choices []string) string {
	s := q.text(name, 0)
	for _, choice := range choices {
		if s == choice {
			return s
		}
	}
	if s != "" {
		q.errs.add(name, fmt.Sprintf("The selected %s is invalid.", label(name)))
	}
	return ""
}

// integerSyntax is what PHP's FILTER_VALIDATE_INT takes, trimmed.
var integerSyntax = regexp.MustCompile(`^[+-]?(0|[1-9][0-9]*)$`)

// integer returns the input name, between low and high, or def without
// it (and for a value refused).
func (q *listQuery) integer(name string, def, low, high int) int {
	s := q.text(name, 0)
	if s == "" {
		return def
	}
	n, err := strconv.ParseInt(s, 10, 64)
	switch {
	case !integerSyntax.MatchString(s) || err != nil:
		q.errs.add(name, fmt.Sprintf("The %s field must be an integer.", label(name)))
	case n < int64(low):
		q.errs.add(name, fmt.Sprintf("The %s field must be at least %d.", label(name), low))
	case n > int64(high):
		q.errs.add(name, fmt.Sprintf("The %s field must not be greater than %d.", label(name), high))
	default:
		return int(n)
	}
	return def
}

// iso8601 is the time the filters take: a date, or a date and time with
// optional seconds, fraction and offset (not PHP's relative words).
var iso8601 = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})(?:T(\d{2}:\d{2})(?::(\d{2})(\.\d{1,6})?)?(Z|[+-]\d{2}:?\d{2})?)?$`)

// time returns the input name as a time, the zero time without it (and
// for a value refused). A time without an offset is UTC, the app's time
// zone.
func (q *listQuery) time(name string) time.Time {
	s := q.text(name, 0)
	if s == "" {
		return time.Time{}
	}
	m := iso8601.FindStringSubmatch(s)
	if m == nil {
		q.errs.add(name, fmt.Sprintf("The %s field format is invalid.", label(name)))
		return time.Time{}
	}
	date, clockTime, seconds, fraction, offset := m[1], m[2], m[3], m[4], m[5]
	if clockTime == "" {
		clockTime = "00:00"
	}
	if seconds == "" {
		seconds = "00"
	}
	// PHP's strtotime, which Laravel's date rule asks, takes the hour 24
	// and the second 60 and rolls them over: so does this.
	var carry time.Duration
	if clockTime[:2] == "24" {
		clockTime, carry = "00"+clockTime[2:], 24*time.Hour
	}
	if seconds == "60" {
		seconds, carry = "59", carry+time.Second
	}
	switch {
	case offset == "" || offset == "Z":
		offset = "+00:00"
	case len(offset) == 5:
		offset = offset[:3] + ":" + offset[3:]
	}
	t, err := time.Parse("2006-01-02T15:04:05.999999-07:00", date+"T"+clockTime+":"+seconds+fraction+offset)
	if err != nil {
		q.errs.add(name, fmt.Sprintf("The %s field must be a valid date.", label(name)))
		return time.Time{}
	}
	return t.Add(carry)
}

// paging is a page of a list: the page asked for, how many a page holds,
// and the meta an answer gives (Paging).
type paging struct {
	page, perPage int
}

// paging reads page (from 1) and per_page (25 by default, at most
// maxPerPage).
func (q *listQuery) paging(maxPerPage int) paging {
	return paging{page: q.integer("page", 1, 1, 1000000), perPage: q.integer("per_page", 25, 1, maxPerPage)}
}

func (pg paging) offset() int { return (pg.page - 1) * pg.perPage }

// meta is the answer's Paging for total items.
func (pg paging) meta(total int) map[string]int {
	return map[string]int{"total": total, "page": pg.page, "per_page": pg.perPage, "last_page": max(1, (total+pg.perPage-1)/pg.perPage)}
}
