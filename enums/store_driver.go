package enums

// StoreDriver is where a configuration keeps the counters or the admin
// panel's sessions (package setup, the "counters.driver" and
// "panel.sessions.driver" keys).
type StoreDriver string

const (
	// StoreDriverDatabase keeps them beside the tables (the configured
	// database.driver): its counters or sessions table, or for the file
	// driver its file cache.
	StoreDriverDatabase StoreDriver = "database"
	// StoreDriverCache keeps them in a contracts.Cache of the app's (a
	// Redis adapter, storage/filecache).
	StoreDriverCache StoreDriver = "cache"
	// StoreDriverMemory keeps them in the process.
	StoreDriverMemory StoreDriver = "memory"
)

// StoreDrivers returns every StoreDriver in declaration order.
func StoreDrivers() []StoreDriver {
	return []StoreDriver{StoreDriverDatabase, StoreDriverCache, StoreDriverMemory}
}

// ParseStoreDriver returns the StoreDriver whose value is s.
func ParseStoreDriver(s string) (StoreDriver, bool) { return parse(s, StoreDrivers()) }
