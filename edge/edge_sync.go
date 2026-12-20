package edge

import (
	"context"
	"regexp"
	"strconv"
)

// Provider is an edge firewall's driver under a name of your choice, such
// as "cloudflare" (FromSettings gives them).
type Provider struct {
	Name      string
	Blocklist Blocklist
}

// Sync makes each edge firewall's list hold the site's permanent bans, and
// nothing else: reconciliation, not a stream of changes (PHP EdgeSync).
//
// Each run works out what a provider should hold (DesiredBlocklist), reads
// what it holds, and applies the difference in batches, removals first so
// a full list has room (duplicate items the provider holds for one entry,
// then entries that should not be there). Whatever went wrong last time (a
// failed batch, an outage, a ban lifted or expired meanwhile, an entry
// added or deleted by hand at the provider) is therefore put right by the
// next run. Run it from a scheduled job, and after bans if you want them
// at the edge sooner; one run at a time per list.
//
// Run never fails: every failure is in its provider's result, and stops
// that provider for this run only. It is not meant for the request path,
// which an edge outage then never reaches.
type Sync struct {
	desired   *DesiredBlocklist
	providers []Provider
}

// NewSync returns the sync of providers, in their order. It returns an
// *InvalidSettingError (with an empty Key) when a name is empty, a number
// (PHP keys a numeric name by the integer), or given twice, or a provider
// has no Blocklist, or desired is nil.
func NewSync(desired *DesiredBlocklist, providers []Provider) (*Sync, error) {
	if desired == nil {
		return nil, invalidSetting("", "An edge sync needs a desired blocklist.")
	}
	seen := map[string]bool{}
	for _, p := range providers {
		if err := checkProviderName(p.Name, seen); err != nil {
			return nil, err
		}
		if p.Blocklist == nil {
			return nil, invalidSetting("", `The edge provider "%s" has no driver.`, p.Name)
		}
		seen[p.Name] = true
	}
	return &Sync{desired: desired, providers: append([]Provider(nil), providers...)}, nil
}

func checkProviderName(name string, seen map[string]bool) error {
	if name == "" || isIntKey(name) {
		return invalidSetting("", "An edge provider's name must not be empty or a number.")
	}
	if seen[name] {
		return invalidSetting("", `An edge provider's name must be unique; "%s" is given twice.`, name)
	}
	return nil
}

var phpIntKey = regexp.MustCompile(`^(0|-?[1-9][0-9]*)$`)

// isIntKey reports whether PHP keys an array by name as an integer: a
// decimal integer without leading zeros or "+", within int64.
func isIntKey(name string) bool {
	if !phpIntKey.MatchString(name) {
		return false
	}
	_, err := strconv.ParseInt(name, 10, 64)
	return err == nil
}

// Names returns the providers' names, in order.
func (s *Sync) Names() []string {
	names := make([]string, len(s.providers))
	for i, p := range s.providers {
		names[i] = p.Name
	}
	return names
}

// Run syncs every provider, in order, and returns their results; with
// dryRun, it only works out and reports the difference, changing nothing.
func (s *Sync) Run(ctx context.Context, dryRun bool) []SyncResult {
	results := make([]SyncResult, len(s.providers))
	for i, p := range s.providers {
		results[i] = s.sync(ctx, p.Name, p.Blocklist, dryRun)
	}
	return results
}

func (s *Sync) sync(ctx context.Context, name string, edge Blocklist, dryRun bool) SyncResult {
	provider := edge.Provider()
	failed := func(err error) SyncResult {
		return SyncResult{Name: name, Provider: provider, DryRun: dryRun, Error: Describe(err)}
	}
	desired, err := s.desired.For(ctx, edge)
	if err != nil {
		return failed(err)
	}
	current, err := edge.Read(ctx)
	if err != nil {
		return failed(err)
	}

	wanted := NewSet(desired.Entries, nil, nil, nil)
	toAdd := []Entry{}
	for _, entry := range desired.Entries {
		if !current.Has(entry) {
			toAdd = append(toAdd, entry)
		}
	}
	toRemove := []Entry{}
	for _, entry := range current.Entries() {
		if !wanted.Has(entry) {
			toRemove = append(toRemove, entry)
		}
	}
	duplicates := current.Duplicates()
	unchanged := current.Count() - len(toRemove)
	result := func(added, removed int, held Set, err error) SyncResult {
		r := SyncResult{
			Name: name, Provider: provider, DryRun: dryRun, ToAdd: toAdd, ToRemove: toRemove,
			Added: added, Removed: removed, Unchanged: unchanged,
			Excluded: desired.Excluded, OverCap: desired.OverCap, Duplicates: len(duplicates),
			Held: held.entries.keys(),
		}
		if err != nil {
			r.Error = Describe(err)
		}
		return r
	}
	if dryRun {
		return result(0, 0, current, nil)
	}

	batch := max(1, edge.BatchSize())
	added, removed := 0, 0
	apply := func(current Set, add, remove []Entry) (Set, error) { return edge.Apply(ctx, current, add, remove) }
	for _, chunk := range chunks(duplicates, batch) {
		next, err := apply(current.WithDuplicates(chunk), nil, nil)
		if err != nil {
			return result(added, removed, current, err)
		}
		current = next
		removed += len(chunk)
	}
	for _, chunk := range chunks(toRemove, batch) {
		next, err := apply(current, nil, chunk)
		if err != nil {
			return result(added, removed, current, err)
		}
		current = next
		removed += len(chunk)
	}
	for _, chunk := range chunks(toAdd, batch) {
		next, err := apply(current, chunk, nil)
		if err != nil {
			return result(added, removed, current, err)
		}
		current = next
		added += len(chunk)
	}
	return result(added, removed, current, nil)
}

// chunks splits items into slices of at most size (PHP array_chunk).
func chunks[T any](items []T, size int) [][]T {
	var out [][]T
	for start := 0; start < len(items); start += size {
		out = append(out, items[start:min(start+size, len(items))])
	}
	return out
}
