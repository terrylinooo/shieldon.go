package storage

import (
	"crypto/sha256"
	"encoding/hex"
)

// PoolMember is one member of a pool: the SHA-256 hash of its id, and when
// it was last seen (Unix seconds).
type PoolMember struct {
	ID   string
	Seen int64
}

// TouchPool is the pool arithmetic of CounterStore.Touch for stores that
// keep a pool as one list of members in the order they joined, with when
// they were last seen (PHP Pool::touch).
//
// It drops members idle longer than ttl, marks member (by its SHA-256 hash,
// so session ids never reach the store) as seen at now, and returns the
// updated pool with member's 1-based position. A member listed twice (a
// corrupt entry; PHP's array keys cannot repeat) is kept once, where it
// first appears among the live members. Public API for store
// implementations.
func TouchPool(members []PoolMember, member string, now int64, ttl int) ([]PoolMember, int) {
	sum := sha256.Sum256([]byte(member))
	id := hex.EncodeToString(sum[:])
	kept := make([]PoolMember, 0, len(members)+1)
	seen := make(map[string]bool, len(members)+1)
	found := 0
	for _, m := range members {
		if now-m.Seen > int64(ttl) || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		if m.ID == id {
			// Updating an existing member keeps its place, so order stays
			// by arrival.
			m.Seen = now
			found = len(kept) + 1
		}
		kept = append(kept, m)
	}
	if found == 0 {
		kept = append(kept, PoolMember{ID: id, Seen: now})
		found = len(kept)
	}
	return kept, found
}
