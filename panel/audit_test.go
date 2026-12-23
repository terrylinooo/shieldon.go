package panel

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/enums"
)

// auditStoreSuite runs what every AuditStore must do against the stores
// open returns.
func auditStoreSuite(t *testing.T, open func(t *testing.T) AuditStore) {
	ctx := context.Background()
	at := func(minutes int) time.Time { return seedNow.Add(time.Duration(minutes) * time.Minute) }
	store := open(t)
	for _, e := range []AuditEntry{
		{ActorType: enums.AuditActorTypeAccount, ActorID: "1", ActorName: "Ada 100%_Admin!", Event: "login.succeeded", Resource: "auth", IP: "192.0.2.1", UserAgent: "UA", At: at(0)},
		{ActorType: enums.AuditActorTypeAccount, ActorID: "2", ActorName: "Alan", Event: "rule.created", Resource: "rules", Target: "203.0.113.7",
			After: map[string]any{"type": "deny", "attempts": json.Number("2")}, At: at(10)},
		{ActorType: enums.AuditActorTypeConsole, ActorName: "Console", Event: "rule.deleted", Resource: "rules", Before: map[string]any{"ip": "203.0.113.7"}, At: at(10)},
	} {
		if err := store.Record(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	query := func(q AuditQuery) []string {
		t.Helper()
		entries, err := store.Query(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		n, err := store.Count(ctx, AuditQuery{Actor: q.Actor, Resource: q.Resource, Event: q.Event, Since: q.Since, Until: q.Until})
		if err != nil || (q.Limit == 0 && q.Offset == 0 && n != len(entries)) {
			t.Fatalf("count %d of %d, %v", n, len(entries), err)
		}
		var names []string
		for _, e := range entries {
			names = append(names, e.ActorName)
		}
		return names
	}
	for _, c := range []struct {
		q    AuditQuery
		want string
	}{
		{AuditQuery{}, "Console,Alan,Ada 100%_Admin!"},
		{AuditQuery{Actor: "ada"}, "Ada 100%_Admin!"},
		// LIKE's own characters are taken as written.
		{AuditQuery{Actor: "0%_a"}, "Ada 100%_Admin!"},
		{AuditQuery{Actor: "n!"}, "Ada 100%_Admin!"},
		{AuditQuery{Actor: "%"}, "Ada 100%_Admin!"},
		{AuditQuery{Resource: "rules"}, "Console,Alan"},
		{AuditQuery{Event: "rule.created"}, "Alan"},
		{AuditQuery{Since: at(5)}, "Console,Alan"},
		{AuditQuery{Until: at(10)}, "Ada 100%_Admin!"},
		{AuditQuery{Limit: 1, Offset: 1}, "Alan"},
		{AuditQuery{Offset: 2}, "Ada 100%_Admin!"},
		{AuditQuery{Limit: 2, Offset: -1}, "Console,Alan"},
	} {
		if got := strings.Join(query(c.q), ","); got != c.want {
			t.Errorf("%+v: %q, want %q", c.q, got, c.want)
		}
	}
	entries, _ := store.Query(ctx, AuditQuery{})
	system, alan, ada := entries[0], entries[1], entries[2]
	if ada.ID == 0 || ada.ActorID != "1" || ada.IP != "192.0.2.1" || ada.UserAgent != "UA" || !ada.At.Equal(at(0)) || ada.Before != nil || ada.After != nil ||
		alan.Target != "203.0.113.7" || alan.After["type"] != "deny" || alan.After["attempts"] != json.Number("2") ||
		system.ActorType != enums.AuditActorTypeConsole || system.ActorID != "" || system.Before["ip"] != "203.0.113.7" {
		t.Fatalf("%+v", entries)
	}
	// Prune deletes what was recorded before the time, to the second.
	if n, err := store.Prune(ctx, at(10).Add(999*time.Millisecond)); err != nil || n != 1 {
		t.Fatalf("pruned %d, %v", n, err)
	}
	if got := strings.Join(query(AuditQuery{}), ","); got != "Console,Alan" {
		t.Fatalf("after the prune: %q", got)
	}
	if n, err := store.Prune(ctx, at(0)); err != nil || n != 0 {
		t.Fatalf("pruned %d, %v", n, err)
	}
}

func TestMemoryAuditStore(t *testing.T) {
	auditStoreSuite(t, func(*testing.T) AuditStore { return NewMemoryAuditStore() })
}

// The memory store keeps its newest entries only: a flood of failed
// sign-ins cannot grow it without bound.
func TestTheMemoryAuditStoreKeepsItsNewestEntries(t *testing.T) {
	ctx := context.Background()
	if NewMemoryAuditStore().capacity() != DefaultMemoryAuditEntries || NewLimitedMemoryAuditStore(0).capacity() != DefaultMemoryAuditEntries ||
		(&MemoryAuditStore{}).capacity() != DefaultMemoryAuditEntries {
		t.Fatal("the default limit")
	}
	store := NewLimitedMemoryAuditStore(3)
	record := func(minutes ...int) {
		t.Helper()
		for _, m := range minutes {
			if err := store.Record(ctx, AuditEntry{ActorName: "guest", Event: EventLoginFailed, At: seedNow.Add(time.Duration(m) * time.Minute)}); err != nil {
				t.Fatal(err)
			}
		}
	}
	ids := func() []int64 {
		t.Helper()
		entries, err := store.Query(ctx, AuditQuery{})
		if err != nil {
			t.Fatal(err)
		}
		n, _ := store.Count(ctx, AuditQuery{})
		var ids []int64
		for _, e := range entries {
			ids = append(ids, e.ID)
		}
		if n != len(ids) {
			t.Fatalf("count %d of %d", n, len(ids))
		}
		return ids
	}
	record(1, 2, 3, 4, 5)
	if got := ids(); !slices.Equal(got, []int64{5, 4, 3}) || len(store.ring) != 3 {
		t.Fatalf("%v", got)
	}
	// A prune of a wrapped ring keeps the order, and the ids go on.
	if n, _ := store.Prune(ctx, seedNow.Add(4*time.Minute)); n != 1 {
		t.Fatalf("pruned %d", n)
	}
	record(6, 7, 8)
	if got := ids(); !slices.Equal(got, []int64{8, 7, 6}) {
		t.Fatalf("%v", got)
	}
}

func TestSQLAuditStore(t *testing.T) {
	for _, b := range sqlBackends() {
		t.Run(b.name, func(t *testing.T) {
			auditStoreSuite(t, func(t *testing.T) AuditStore { return NewSQLAuditStore(b.open(t)) })
		})
	}
	ctx := context.Background()
	d := onSQLite(t, enums.DialectSQLite)
	store := NewSQLAuditStore(d)
	// Damaged details are none.
	if _, err := d.DB().ExecContext(ctx, "INSERT INTO "+sqlTestPrefix+"panel_audit (actor_type, actor_name, event, resource, before_json, created_at) VALUES ('account', 'Ada', 'x', 'y', '{oops', 1)"); err != nil {
		t.Fatal(err)
	}
	if entries, err := store.Query(ctx, AuditQuery{}); err != nil || len(entries) != 1 || entries[0].Before != nil {
		t.Fatalf("%+v, %v", entries, err)
	}
	// An actor type this store does not know reads as a guest.
	if _, err := d.DB().ExecContext(ctx, "INSERT INTO "+sqlTestPrefix+"panel_audit (actor_type, actor_name, event, resource, created_at) VALUES ('robot', 'R2', 'x', 'y', 2)"); err != nil {
		t.Fatal(err)
	}
	if entries, err := store.Query(ctx, AuditQuery{Actor: "r2"}); err != nil || len(entries) != 1 || entries[0].ActorType != enums.AuditActorTypeGuest {
		t.Fatalf("%+v, %v", entries, err)
	}
	// The database gone.
	_ = d.DB().Close()
	if _, err := store.Query(ctx, AuditQuery{}); err == nil {
		t.Fatal("no error")
	}
	if _, err := store.Prune(ctx, seedNow); err == nil {
		t.Fatal("no error")
	}
}

// Each text is cut to its column, by characters.
func TestTheAuditEntriesAreClipped(t *testing.T) {
	long := strings.Repeat("é", 600)
	e := clipped(AuditEntry{ActorID: long, ActorName: long, Target: long, IP: long, UserAgent: long})
	for _, c := range []struct {
		got  string
		want int
	}{{e.ActorID, maxAuditActorID}, {e.ActorName, maxAuditActorName}, {e.Target, maxAuditTarget}, {e.IP, maxAuditIP}, {e.UserAgent, maxAuditUserAgent}} {
		if n := len([]rune(c.got)); n != c.want {
			t.Errorf("%d characters, want %d", n, c.want)
		}
	}
}
