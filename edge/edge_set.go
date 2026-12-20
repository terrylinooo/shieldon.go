package edge

// Set is what an edge firewall holds, as a driver read it (PHP EdgeSet):
// the entries, each one's id at the provider when removing it needs one,
// the versions the provider gave the lists the set is kept in, for a
// driver whose updates must name them, and the ids of duplicate items.
//
// Versions are keyed by the driver's own name for each list: AWS WAF
// keeps IPv4 and IPv6 in two IP sets, each with its own lock token, keyed
// by enums.IPFamily value ("ipv4", "ipv6"); a provider with one list and
// one ETag (Azure) uses one key.
//
// Duplicates are the provider's ids of items that come out as an entry
// the set already holds ("192.0.2.1" next to "::ffff:192.0.2.1", or
// "2001:db8::1/64" next to "2001:db8::/64"), as a hand edit can leave
// them. Sync removes them, so the list converges on one item per entry.
//
// A driver hands it to Blocklist.Apply back, and gets the set after the
// change, so batches can follow one another without reading the set
// again. A Set is a value: its methods never change it.
type Set struct {
	entries    entryMap
	refs       map[string]string
	versions   map[string]string
	duplicates []string
}

// NewSet returns the set of entries (an entry given twice is kept once,
// at its first place, as the last given), with refs (the provider's id of
// an entry, keyed by Entry.CIDR; ids of entries not in the set are
// dropped), versions (the provider's version of each list, keyed by the
// driver's name for the list) and duplicates (the provider's ids of items
// that repeat an entry of the set; repeated ids are kept once).
func NewSet(entries []Entry, refs, versions map[string]string, duplicates []string) Set {
	return newSet(newEntryMap(entries), refs, versions, duplicates)
}

func newSet(entries entryMap, refs, versions map[string]string, duplicates []string) Set {
	kept := map[string]string{}
	for cidr, ref := range refs {
		if entries.has(cidr) {
			kept[cidr] = ref
		}
	}
	seen := map[string]bool{}
	unique := []string{}
	for _, id := range duplicates {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	return Set{entries: entries, refs: kept, versions: copyMap(versions), duplicates: unique}
}

// Entries returns the entries, in the order they came.
func (s Set) Entries() []Entry { return s.entries.list() }

// Count returns how many entries the set holds.
func (s Set) Count() int { return s.entries.len() }

// Has reports whether the set holds entry.
func (s Set) Has(entry Entry) bool { return s.entries.has(entry.CIDR()) }

// Ref returns the provider's id of entry, or false when it has none here.
func (s Set) Ref(entry Entry) (string, bool) {
	ref, ok := s.refs[entry.CIDR()]
	return ref, ok
}

// Version returns the provider's version of the list named key, or false.
func (s Set) Version(key string) (string, bool) {
	version, ok := s.versions[key]
	return version, ok
}

// Versions returns the provider's versions of the lists, keyed by the
// driver's name for each list.
func (s Set) Versions() map[string]string { return copyMap(s.versions) }

// Duplicates returns the provider's ids of items that repeat an entry of
// this set.
func (s Set) Duplicates() []string { return append([]string{}, s.duplicates...) }

// WithDuplicates returns this set with only ids as its duplicates, so that
// Sync can hand them to Blocklist.Apply in batches.
func (s Set) WithDuplicates(ids []string) Set {
	return newSet(s.entries, s.refs, s.versions, ids)
}

// With returns this set after adding add, removing remove and its
// duplicates. Added entries have no id until the set is read again.
// versions are the provider's new versions of the lists changed; the
// others are kept.
func (s Set) With(add, remove []Entry, versions map[string]string) Set {
	entries := s.entries.clone()
	for _, entry := range remove {
		entries.remove(entry.CIDR())
	}
	for _, entry := range add {
		entries.put(entry)
	}
	merged := copyMap(s.versions)
	for key, version := range versions {
		merged[key] = version
	}
	return newSet(entries, s.refs, merged, nil)
}

func copyMap(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// entryMap is entries keyed by CIDR in the order they were put, as a PHP
// array keyed by CIDR: putting a key held keeps its place, putting one
// removed puts it last. Removal is O(1); the order skips removed places.
type entryMap struct {
	order []string
	at    map[string]placed
}

type placed struct {
	entry Entry
	index int
}

func newEntryMap(entries []Entry) entryMap {
	m := entryMap{at: map[string]placed{}}
	for _, entry := range entries {
		m.put(entry)
	}
	return m
}

func (m *entryMap) put(entry Entry) {
	cidr := entry.CIDR()
	if p, ok := m.at[cidr]; ok {
		m.at[cidr] = placed{entry, p.index}
		return
	}
	m.at[cidr] = placed{entry, len(m.order)}
	m.order = append(m.order, cidr)
}

func (m *entryMap) remove(cidr string) { delete(m.at, cidr) }

func (m entryMap) has(cidr string) bool {
	_, ok := m.at[cidr]
	return ok
}

func (m entryMap) len() int { return len(m.at) }

func (m entryMap) list() []Entry {
	out := make([]Entry, 0, len(m.at))
	for i, cidr := range m.order {
		if p, ok := m.at[cidr]; ok && p.index == i {
			out = append(out, p.entry)
		}
	}
	return out
}

func (m entryMap) keys() []string {
	out := make([]string, 0, len(m.at))
	for _, entry := range m.list() {
		out = append(out, entry.CIDR())
	}
	return out
}

func (m entryMap) clone() entryMap {
	out := entryMap{order: make([]string, 0, len(m.at)), at: make(map[string]placed, len(m.at))}
	for _, entry := range m.list() {
		out.put(entry)
	}
	return out
}
