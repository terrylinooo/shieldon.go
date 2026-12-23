package panel

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/terrylinooo/shieldon.go/enums"
)

// The audit events of signing in and of the account's own changes (PHP
// AuditEvent; enums.AuditEvents lists them all).
const (
	EventLogin                    = string(enums.AuditEventSessionLogin)
	EventLoginFailed              = string(enums.AuditEventSessionLoginFailed)
	EventTwoFactorFailed          = string(enums.AuditEventSessionTwoFactorFailed)
	EventConfirmed                = string(enums.AuditEventSessionConfirm)
	EventConfirmFailed            = string(enums.AuditEventSessionConfirmFailed)
	EventLogout                   = string(enums.AuditEventSessionLogout)
	EventPasswordChanged          = string(enums.AuditEventAccountPassword)
	EventTwoFactorEnabled         = string(enums.AuditEventAccountTwoFactorEnabled)
	EventTwoFactorSetupFailed     = string(enums.AuditEventAccountTwoFactorSetupFail)
	EventTwoFactorDisabled        = string(enums.AuditEventAccountTwoFactorDisabled)
	EventRecoveryCodesRegenerated = string(enums.AuditEventAccountRecoveryCodes)
)

// The longest values an audit entry keeps, in characters (the columns of
// the PHP package's shieldon_audit table, and of panel_audit): longer
// ones are cut when the panel records the entry.
const (
	maxAuditActorID   = 64
	maxAuditActorName = 191
	maxAuditTarget    = 255
	maxAuditIP        = 45
	maxAuditUserAgent = 512
)

// AuditEntry is one event of the audit log: who did what to what, from
// where. It holds no secret: never a password, a code, a TOTP secret or a
// recovery code (After says which kind of second factor was used, and how
// many recovery codes are left).
type AuditEntry struct {
	// ID is the store's, from 1 in the order entries are recorded; 0
	// before Record.
	ID int64
	// ActorType is who acted: an account, or a guest (a failed sign-in);
	// the console and an API key in entries others record.
	ActorType enums.AuditActorType
	// ActorID is the account's (or key's) id, "" for a guest or the
	// console.
	ActorID string
	// ActorName is the name the actor is recorded under: the username,
	// "guest", "console".
	ActorName string
	// Event is one of enums.AuditEvents (the Event constants for the
	// panel's own); Resource is its part before the dot ("session",
	// "account").
	Event    string
	Resource string
	// Target is what the event is about (the username), "" for nothing.
	Target string
	// Before and After are the event's details, as JSON objects; nil for
	// none.
	Before map[string]any
	After  map[string]any
	// IP and UserAgent are the request's, as the throttle sees the
	// address; "" for none.
	IP        string
	UserAgent string
	// At is when it happened, to the second.
	At time.Time
}

// AuditLog records the audit entries.
type AuditLog interface {
	// Record keeps entry, giving it the next id. It must be safe for
	// concurrent use. The panel logs an error, and the request goes on.
	Record(ctx context.Context, entry AuditEntry) error
}

// AuditStore keeps the audit log, which the Audit log page reads
// (Options.Audit): MemoryAuditStore, SQLAuditStore, or a store of your
// own. Every method must be safe for concurrent use.
type AuditStore interface {
	AuditLog
	// Query returns the entries q selects, newest first (by At, then by
	// id), q.Limit of them from q.Offset.
	Query(ctx context.Context, q AuditQuery) ([]AuditEntry, error)
	// Count returns how many entries q selects, paging aside.
	Count(ctx context.Context, q AuditQuery) (int, error)
	// Prune deletes the entries recorded before before (to the second)
	// and returns how many it deleted (PHP AuditStore::prune, which
	// shieldon:prune runs with shieldon.audit.retention_days).
	Prune(ctx context.Context, before time.Time) (int, error)
}

// AuditQuery selects audit entries (GET /api/audit's filters).
type AuditQuery struct {
	// Actor is part of the name an entry was recorded under, in any case;
	// "" for every actor.
	Actor string
	// Resource and Event are an enums.AuditEvent's resource and value; ""
	// for any.
	Resource string
	Event    string
	// Since (inclusive) and Until (exclusive) bound the time, to the
	// second; the zero time for no bound.
	Since time.Time
	Until time.Time
	// Limit and Offset page the entries; a Limit of 0 or less is no
	// limit, a negative Offset none.
	Limit  int
	Offset int
}

// matches reports whether e is one q selects.
func (q AuditQuery) matches(e AuditEntry) bool {
	return (q.Actor == "" || strings.Contains(strings.ToLower(e.ActorName), strings.ToLower(q.Actor))) &&
		(q.Resource == "" || e.Resource == q.Resource) &&
		(q.Event == "" || e.Event == q.Event) &&
		(q.Since.IsZero() || e.At.Unix() >= q.Since.Unix()) &&
		(q.Until.IsZero() || e.At.Unix() < q.Until.Unix())
}

// DefaultMemoryAuditEntries is how many entries a MemoryAuditStore keeps
// unless told otherwise: the newest; each new one past it drops the
// oldest.
const DefaultMemoryAuditEntries = 10000

// MemoryAuditStore keeps the newest entries of the audit log in memory
// (the default): for tests, and an app whose audit log need not outlive
// the process. It keeps at most its limit of entries
// (DefaultMemoryAuditEntries), so failed sign-ins from many addresses,
// which the throttle limits only per address, cannot grow it without
// bound; past it, the oldest entry goes. SQLAuditStore keeps every entry
// until Prune.
type MemoryAuditStore struct {
	mu sync.Mutex
	// limit is how many entries it keeps; 0 is DefaultMemoryAuditEntries.
	limit int
	// ring holds the entries; once it is full, start is the oldest's
	// index, where the next entry goes.
	ring  []AuditEntry
	start int
	// last is the id given last.
	last int64
}

var _ AuditStore = (*MemoryAuditStore)(nil)

// NewMemoryAuditStore returns an empty store that keeps the newest
// DefaultMemoryAuditEntries entries.
func NewMemoryAuditStore() *MemoryAuditStore {
	return NewLimitedMemoryAuditStore(DefaultMemoryAuditEntries)
}

// NewLimitedMemoryAuditStore returns an empty store that keeps the newest
// limit entries (DefaultMemoryAuditEntries when limit is less than 1).
func NewLimitedMemoryAuditStore(limit int) *MemoryAuditStore {
	return &MemoryAuditStore{limit: limit}
}

func (m *MemoryAuditStore) capacity() int {
	if m.limit < 1 {
		return DefaultMemoryAuditEntries
	}
	return m.limit
}

// Record implements AuditLog: past the limit, the oldest entry goes.
func (m *MemoryAuditStore) Record(_ context.Context, entry AuditEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.last++
	entry.ID = m.last
	entry.At = entry.At.UTC().Truncate(time.Second)
	if len(m.ring) < m.capacity() {
		m.ring = append(m.ring, entry)
		return nil
	}
	m.ring[m.start] = entry
	m.start = (m.start + 1) % len(m.ring)
	return nil
}

// Prune implements AuditStore.
func (m *MemoryAuditStore) Prune(_ context.Context, before time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := make([]AuditEntry, 0, len(m.ring))
	for _, e := range slices.Concat(m.ring[m.start:], m.ring[:m.start]) {
		if e.At.Unix() >= before.Unix() {
			kept = append(kept, e)
		}
	}
	pruned := len(m.ring) - len(kept)
	m.ring, m.start = kept, 0
	return pruned, nil
}

// Query implements AuditStore.
func (m *MemoryAuditStore) Query(_ context.Context, q AuditQuery) ([]AuditEntry, error) {
	m.mu.Lock()
	selected := m.selected(q)
	m.mu.Unlock()
	slices.SortStableFunc(selected, func(a, b AuditEntry) int {
		return cmp.Or(b.At.Compare(a.At), cmp.Compare(b.ID, a.ID))
	})
	selected = selected[min(max(q.Offset, 0), len(selected)):]
	if q.Limit > 0 && q.Limit < len(selected) {
		selected = selected[:q.Limit]
	}
	return selected, nil
}

// Count implements AuditStore.
func (m *MemoryAuditStore) Count(_ context.Context, q AuditQuery) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.selected(q)), nil
}

func (m *MemoryAuditStore) selected(q AuditQuery) []AuditEntry {
	var selected []AuditEntry
	for _, e := range m.ring {
		if q.matches(e) {
			selected = append(selected, e)
		}
	}
	return selected
}

// clip returns s cut to n characters.
func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// clipped returns entry with each text cut to its column's length.
func clipped(entry AuditEntry) AuditEntry {
	entry.ActorID = clip(entry.ActorID, maxAuditActorID)
	entry.ActorName = clip(entry.ActorName, maxAuditActorName)
	entry.Target = clip(entry.Target, maxAuditTarget)
	entry.IP = clip(entry.IP, maxAuditIP)
	entry.UserAgent = clip(entry.UserAgent, maxAuditUserAgent)
	return entry
}

// record writes an event of account's (nil: a guest's) to the audit log.
func (p *Panel) record(c *call, account *Account, event, target string, after map[string]any) {
	entry := AuditEntry{
		ActorType: enums.AuditActorTypeGuest,
		ActorName: "guest",
		Event:     event,
		Resource:  strings.SplitN(event, ".", 2)[0],
		Target:    target,
		After:     after,
		IP:        p.clientIP(c.r),
		UserAgent: c.r.UserAgent(),
		At:        p.clock.Now().UTC().Truncate(time.Second),
	}
	if account != nil {
		entry.ActorType, entry.ActorID, entry.ActorName = enums.AuditActorTypeAccount, strconv.FormatInt(account.ID, 10), account.Username
	}
	if err := p.audit.Record(c.ctx(), clipped(entry)); err != nil {
		p.logger.ErrorContext(c.ctx(), "shieldon panel: the audit log failed", "event", event, "error", err)
	}
}
