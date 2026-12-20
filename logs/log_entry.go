package logs

import (
	"time"
	"unicode/utf8"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// The column sizes every store shares, in bytes.
const (
	MaxDetail    = 255
	MaxMethod    = 16
	MaxPath      = 2048
	MaxUserAgent = 512
)

// Entry is one thing the firewall did to one visitor (PHP LogEntry).
//
// Text that comes from the request is visitor-controlled: it is made valid
// UTF-8 (each invalid sequence becomes U+FFFD, as PHP's
// htmlspecialchars(ENT_SUBSTITUTE) marks it) and cut to the column sizes
// every store shares, so any request can be logged. Session ids are never
// logged. Reason and Detail are "" for none (PHP null); ID is 0 before the
// entry is stored.
type Entry struct {
	ip         string
	action     enums.Action
	reason     enums.Reason
	occurredAt time.Time
	detail     string
	method     string
	path       string
	userAgent  string
	id         int64
}

// EntryOption sets an optional field of NewEntry.
type EntryOption func(*Entry)

// WithDetail sets the detail (PHP default null, here "").
func WithDetail(detail string) EntryOption { return func(e *Entry) { e.detail = detail } }

// WithMethod sets the request method (default "GET").
func WithMethod(method string) EntryOption { return func(e *Entry) { e.method = method } }

// WithPath sets the request path (default "/").
func WithPath(path string) EntryOption { return func(e *Entry) { e.path = path } }

// WithUserAgent sets the User-Agent (default "").
func WithUserAgent(userAgent string) EntryOption {
	return func(e *Entry) { e.userAgent = userAgent }
}

// WithEntryID sets the id a repository assigned (default 0, none).
func WithEntryID(id int64) EntryOption { return func(e *Entry) { e.id = id } }

// NewEntry returns an entry. It returns an error wrapping
// ErrInvalidArgument when the IP is not valid, the action is not one of
// enums.Actions or the reason is neither "" nor one of enums.Reasons (PHP's
// enum types cannot hold such a value).
func NewEntry(ip string, action enums.Action, reason enums.Reason, occurredAt time.Time, opts ...EntryOption) (Entry, error) {
	canonical, ok := ipnet.Canonical(ip)
	if !ok {
		return Entry{}, invalid(`"%s" is not a valid IP address.`, ip)
	}
	if err := checkAction(action, false); err != nil {
		return Entry{}, err
	}
	if err := checkReason(reason); err != nil {
		return Entry{}, err
	}
	e := Entry{action: action, reason: reason, method: "GET", path: "/"}
	for _, opt := range opts {
		opt(&e)
	}
	e.ip = canonical
	e.occurredAt = clock.Truncate(occurredAt)
	e.detail = clip(e.detail, MaxDetail)
	e.method = clip(phpstr.Upper(e.method), MaxMethod)
	e.path = clip(e.path, MaxPath)
	e.userAgent = clip(e.userAgent, MaxUserAgent)
	return e, nil
}

// FromVerdict returns the entry for a verdict on a visitor, without the
// session id.
func FromVerdict(visitor *inspection.Visitor, verdict *inspection.Verdict, occurredAt time.Time) (Entry, error) {
	return NewEntry(visitor.IP(), verdict.Action(), verdict.Reason(), occurredAt,
		WithDetail(verdict.Detail()),
		WithMethod(visitor.Method()),
		WithPath(visitor.Path()),
		WithUserAgent(visitor.UserAgent()),
	)
}

// WithID returns a copy of the entry with the id a repository assigned.
func (e Entry) WithID(id int64) Entry {
	e.id = id
	return e
}

// IsZero reports whether e is the zero Entry, which NewEntry never
// returns; repositories refuse to store it.
func (e Entry) IsZero() bool { return e.ip == "" }

// IP returns the address, in canonical form.
func (e Entry) IP() string { return e.ip }

// Action returns what the firewall did.
func (e Entry) Action() enums.Action { return e.action }

// Reason returns why, or "" for none.
func (e Entry) Reason() enums.Reason { return e.reason }

// OccurredAt returns when, to the second, in UTC.
func (e Entry) OccurredAt() time.Time { return e.occurredAt }

// Detail returns the verdict's detail, or "" for none.
func (e Entry) Detail() string { return e.detail }

// Method returns the request method, upper-cased.
func (e Entry) Method() string { return e.method }

// Path returns the request path.
func (e Entry) Path() string { return e.path }

// UserAgent returns the User-Agent.
func (e Entry) UserAgent() string { return e.userAgent }

// ID returns the id the repository assigned, or 0 before the entry is
// stored.
func (e Entry) ID() int64 { return e.id }

// clip returns valid UTF-8 of at most max bytes, never ending in a cut
// character.
func clip(text string, max int) string {
	if !utf8.ValidString(text) {
		text = phpstr.Scrub(text)
	}
	if len(text) <= max {
		return text
	}
	text = text[:max]
	if utf8.ValidString(text) {
		return text
	}
	// The text was valid before the cut, so only its last character is
	// cut: drop its lead byte and the continuation bytes kept from it.
	i := len(text) - 1
	for text[i]&0xC0 == 0x80 {
		i--
	}
	return text[:i]
}
