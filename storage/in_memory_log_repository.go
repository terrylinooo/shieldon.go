package storage

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/terrylinooo/shieldon.go/internal/storeerr"
	"github.com/terrylinooo/shieldon.go/logs"
)

// InMemoryLogRepository is a logs.Repository that lives in the current
// process. Meant for tests. It is safe for concurrent use.
type InMemoryLogRepository struct {
	mu      sync.Mutex
	entries []logs.Entry // oldest first
	nextID  int64
}

var _ logs.Repository = (*InMemoryLogRepository)(nil)

// NewInMemoryLogRepository returns an empty repository.
func NewInMemoryLogRepository() *InMemoryLogRepository {
	return &InMemoryLogRepository{nextID: 1}
}

// Append stores an entry with the next id. It refuses the zero Entry
// with an error wrapping ErrInvalidArgument.
func (r *InMemoryLogRepository) Append(_ context.Context, entry logs.Entry) error {
	if entry.IsZero() {
		return storeerr.ZeroEntry()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = append(r.entries, entry.WithID(r.nextID))
	r.nextID++
	return nil
}

// Query returns the matching entries, newest first.
func (r *InMemoryLogRepository) Query(_ context.Context, q logs.Query) ([]logs.Entry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	matches := r.matching(q)
	sort.Slice(matches, func(i, j int) bool {
		a, b := matches[i], matches[j]
		if !a.OccurredAt().Equal(b.OccurredAt()) {
			return a.OccurredAt().After(b.OccurredAt())
		}
		return a.ID() > b.ID()
	})
	if q.Offset() >= len(matches) {
		return []logs.Entry{}, nil
	}
	return matches[q.Offset():min(len(matches), q.Offset()+q.Limit())], nil
}

// Count returns the number of matching entries.
func (r *InMemoryLogRepository) Count(_ context.Context, q logs.Query) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.matching(q)), nil
}

// Prune deletes the entries that occurred before cutoff.
func (r *InMemoryLogRepository) Prune(_ context.Context, cutoff time.Time) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	kept := r.entries[:0]
	for _, e := range r.entries {
		if e.OccurredAt().Unix() >= cutoff.Unix() {
			kept = append(kept, e)
		}
	}
	pruned := len(r.entries) - len(kept)
	r.entries = kept
	return pruned, nil
}

func (r *InMemoryLogRepository) matching(q logs.Query) []logs.Entry {
	matches := []logs.Entry{}
	for _, e := range r.entries {
		if q.Matches(e) {
			matches = append(matches, e)
		}
	}
	return matches
}
