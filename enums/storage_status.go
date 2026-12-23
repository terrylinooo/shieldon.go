package enums

// StorageStatus is what the admin panel's System page says of where a
// kind of data is kept (the contract's StorageEntry.status; PHP
// Shieldon\Laravel\Enums\StorageStatus).
type StorageStatus string

const (
	// StorageStatusShared: every server sees the same data.
	StorageStatusShared StorageStatus = "shared"
	// StorageStatusSingleServer: kept on this server (or in this process)
	// only.
	StorageStatusSingleServer StorageStatus = "single_server"
	// StorageStatusPerRequest: forgotten after each request.
	StorageStatusPerRequest StorageStatus = "per_request"
	// StorageStatusUncached: read from the database on every request.
	StorageStatusUncached StorageStatus = "uncached"
	// StorageStatusDatabase: in a database every server shares.
	StorageStatusDatabase StorageStatus = "database"
	// StorageStatusCustom: a store of the app's own.
	StorageStatusCustom StorageStatus = "custom"
	// StorageStatusUnknown: a driver Shieldon does not know.
	StorageStatusUnknown StorageStatus = "unknown"
	// StorageStatusUndefined: the store is not configured.
	StorageStatusUndefined StorageStatus = "undefined"
)

// StorageStatuses returns every StorageStatus in declaration order.
func StorageStatuses() []StorageStatus {
	return []StorageStatus{
		StorageStatusShared, StorageStatusSingleServer, StorageStatusPerRequest, StorageStatusUncached,
		StorageStatusDatabase, StorageStatusCustom, StorageStatusUnknown, StorageStatusUndefined,
	}
}

// ParseStorageStatus returns the StorageStatus whose value is s.
func ParseStorageStatus(s string) (StorageStatus, bool) { return parse(s, StorageStatuses()) }
