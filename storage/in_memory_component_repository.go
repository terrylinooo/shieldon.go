package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"sync"

	"github.com/terrylinooo/shieldon.go/components"
)

// InMemoryComponentRepository is a components.Repository that lives in the
// current process: the components built in the panel, for tests, demos and
// a single server whose components need not outlive it. Ids count from 1
// and are never given twice, as an auto-increment column's. It is safe for
// concurrent use.
//
// The components are kept as they were checked when stored, so none is
// ever broken: Survey reports no problem.
type InMemoryComponentRepository struct {
	mu   sync.Mutex
	byID map[int64]*components.Component
	next int64
}

var _ components.Repository = (*InMemoryComponentRepository)(nil)

// NewInMemoryComponentRepository returns an empty repository.
func NewInMemoryComponentRepository() *InMemoryComponentRepository {
	return &InMemoryComponentRepository{byID: map[int64]*components.Component{}, next: 1}
}

// sorted returns the components by id. Call it holding mu.
func (r *InMemoryComponentRepository) sorted() []*components.Component {
	ids := make([]int64, 0, len(r.byID))
	for id := range r.byID {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	list := make([]*components.Component, len(ids))
	for i, id := range ids {
		list[i] = r.byID[id]
	}
	return list
}

// All returns every component, by id.
func (r *InMemoryComponentRepository) All(_ context.Context) ([]*components.Component, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sorted(), nil
}

// Only returns the components among ids, by id.
func (r *InMemoryComponentRepository) Only(_ context.Context, ids []int64) ([]*components.Component, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var list []*components.Component
	for _, c := range r.sorted() {
		if slices.Contains(ids, c.ID()) {
			list = append(list, c)
		}
	}
	return list, nil
}

// Survey returns every component, and no problem.
func (r *InMemoryComponentRepository) Survey(ctx context.Context) ([]*components.Component, map[int64]string, error) {
	all, _ := r.All(ctx)
	return all, map[int64]string{}, nil
}

// Find returns a component, or nil when there is none.
func (r *InMemoryComponentRepository) Find(_ context.Context, id int64) (*components.Component, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.byID[id], nil
}

// Add stores a new component under the next id and returns it with it.
func (r *InMemoryComponentRepository) Add(_ context.Context, component *components.Component) (*components.Component, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// The next id is always positive.
	stored, _ := component.WithID(r.next)
	r.byID[r.next] = stored
	r.next++
	return stored, nil
}

// Update replaces a stored component and reports whether there was one.
func (r *InMemoryComponentRepository) Update(_ context.Context, component *components.Component) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byID[component.ID()]; !ok {
		return false, nil
	}
	r.byID[component.ID()] = component
	return true, nil
}

// Delete deletes a component and reports whether there was one.
func (r *InMemoryComponentRepository) Delete(_ context.Context, id int64) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byID[id]; !ok {
		return false, nil
	}
	delete(r.byID, id)
	return true, nil
}

// Count returns how many components are stored.
func (r *InMemoryComponentRepository) Count(_ context.Context) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.byID), nil
}

// Version returns a hash of every stored component, by id with its
// definition: the same components give the same version.
func (r *InMemoryComponentRepository) Version(_ context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	type stored struct {
		ID         int64                 `json:"id"`
		Definition components.Definition `json:"definition"`
	}
	list := []stored{}
	for _, c := range r.sorted() {
		list = append(list, stored{ID: c.ID(), Definition: c.Definition()})
	}
	// A list of plain values always encodes.
	data, _ := json.Marshal(list)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16]), nil
}
