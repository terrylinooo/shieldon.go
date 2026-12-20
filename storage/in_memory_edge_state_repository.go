package storage

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/internal/edgestate"
)

// InMemoryEdgeStateRepository is an edge.StateRepository that lives in the
// current process. Meant for tests and for a sync whose state nothing else
// reads. It is safe for concurrent use.
type InMemoryEdgeStateRepository struct {
	mu    sync.Mutex
	syncs map[string]edge.SyncRecord
	held  map[string]map[string]bool // CIDRs held, by provider name
}

var _ edge.StateRepository = (*InMemoryEdgeStateRepository)(nil)

// NewInMemoryEdgeStateRepository returns an empty repository.
func NewInMemoryEdgeStateRepository() *InMemoryEdgeStateRepository {
	return &InMemoryEdgeStateRepository{syncs: map[string]edge.SyncRecord{}, held: map[string]map[string]bool{}}
}

// Record keeps result as its provider's last run.
func (r *InMemoryEdgeStateRepository) Record(_ context.Context, result edge.SyncResult, at time.Time) error {
	if err := edgestate.CheckName(result.Name); err != nil {
		return err
	}
	if result.DryRun {
		return nil
	}
	record := edge.SyncRecordFromResult(result, at)
	// Read back as a store would: the exclusions sorted by reason.
	record.Excluded = edgestate.DecodeExcluded(edgestate.EncodeExcluded(record.Excluded))
	r.mu.Lock()
	defer r.mu.Unlock()
	r.syncs[result.Name] = record
	if result.Held != nil {
		held := make(map[string]bool, len(result.Held))
		for _, cidr := range result.Held {
			held[cidr] = true
		}
		r.held[result.Name] = held
	}
	return nil
}

// Syncs returns the last run of each provider, by name.
func (r *InMemoryEdgeStateRepository) Syncs(_ context.Context) ([]edge.SyncRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	records := make([]edge.SyncRecord, 0, len(r.syncs))
	for _, record := range r.syncs {
		records = append(records, record)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].Name < records[j].Name })
	return records, nil
}

// Holders tells which providers held each of cidrs.
func (r *InMemoryEdgeStateRepository) Holders(_ context.Context, cidrs []string) (map[string][]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	holders := map[string][]string{}
	for _, cidr := range cidrs {
		if _, done := holders[cidr]; done {
			continue
		}
		for name, held := range r.held {
			if held[cidr] {
				holders[cidr] = append(holders[cidr], name)
			}
		}
	}
	return edgestate.Sorted(holders), nil
}

// Entries returns a page of the entries name held, sorted by CIDR.
func (r *InMemoryEdgeStateRepository) Entries(_ context.Context, name, search string, limit, offset int) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	matching := r.matching(name, search)
	offset, limit = max(0, offset), max(0, limit)
	if offset >= len(matching) {
		return []string{}, nil
	}
	return matching[offset:min(len(matching), offset+limit)], nil
}

// CountEntries returns how many entries Entries has for name and search.
func (r *InMemoryEdgeStateRepository) CountEntries(_ context.Context, name, search string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.matching(name, search)), nil
}

func (r *InMemoryEdgeStateRepository) matching(name, search string) []string {
	search, ok := edgestate.Search(search)
	cidrs := []string{}
	if !ok {
		return cidrs
	}
	for cidr := range r.held[name] {
		if strings.Contains(cidr, search) {
			cidrs = append(cidrs, cidr)
		}
	}
	sort.Strings(cidrs)
	return cidrs
}

// KeepOnly forgets every provider but names.
func (r *InMemoryEdgeStateRepository) KeepOnly(_ context.Context, names []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for name := range r.syncs {
		if !slices.Contains(names, name) {
			delete(r.syncs, name)
		}
	}
	for name := range r.held {
		if !slices.Contains(names, name) {
			delete(r.held, name)
		}
	}
	return nil
}
