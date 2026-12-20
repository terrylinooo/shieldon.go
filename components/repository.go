package components

import "context"

// Repository is where the components built in the panel are kept
// (PHP Contracts\ComponentRepository; it lives here because it names
// Component). The firewall reads Only on every request that runs a
// component, so an implementation should serve it from a cache shared by
// every server, refresh that cache on every change, and build only the
// components asked for.
//
// Every method returns an error when the store fails or ctx is done; a
// stored component that does not fit (a row edited by hand) is an
// *InvalidComponentError where the method says so.
type Repository interface {
	// All returns every component, by id. A stored component that does
	// not fit is an *InvalidComponentError.
	All(ctx context.Context) ([]*Component, error)

	// Only returns the stored components among ids, by id; an id with none
	// is left out. One that does not fit is an *InvalidComponentError.
	Only(ctx context.Context, ids []int64) ([]*Component, error)

	// Survey returns every stored component that fits, and why each other
	// one does not, by its id: what the panel and the doctor list, so a
	// broken one can be found and deleted.
	Survey(ctx context.Context) ([]*Component, map[int64]string, error)

	// Find returns a component, or nil when there is none. A stored
	// component that does not fit is an *InvalidComponentError.
	Find(ctx context.Context, id int64) (*Component, error)

	// Add stores a new component and returns it with its id.
	Add(ctx context.Context, component *Component) (*Component, error)

	// Update replaces a stored component (by its id) and reports whether
	// there was one.
	Update(ctx context.Context, component *Component) (bool, error)

	// Delete deletes a component, one that does not fit included, and
	// reports whether there was one.
	Delete(ctx context.Context, id int64) (bool, error)

	// Count returns how many components are stored, those that do not fit
	// included.
	Count(ctx context.Context) (int, error)

	// Version returns a hash of every stored component as it stands, which
	// changes with any add, update or delete: the panel sends it back with
	// a change, so a change made meanwhile by someone else is noticed
	// (409).
	Version(ctx context.Context) (string, error)
}
