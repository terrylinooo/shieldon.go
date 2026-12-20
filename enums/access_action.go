package enums

// AccessAction is what may be done to an AccessResource: the columns of the
// permission matrix. Export, Sync and Test exist only where the resource has
// them (logs:export, edge:sync, edge:test).
type AccessAction string

const (
	AccessActionView   AccessAction = "view"
	AccessActionCreate AccessAction = "create"
	AccessActionUpdate AccessAction = "update"
	AccessActionDelete AccessAction = "delete"
	AccessActionExport AccessAction = "export"
	AccessActionSync   AccessAction = "sync"
	AccessActionTest   AccessAction = "test"
)

// AccessActions returns every AccessAction in declaration order.
func AccessActions() []AccessAction {
	return []AccessAction{
		AccessActionView, AccessActionCreate, AccessActionUpdate, AccessActionDelete,
		AccessActionExport, AccessActionSync, AccessActionTest,
	}
}

// ParseAccessAction returns the AccessAction whose value is s.
func ParseAccessAction(s string) (AccessAction, bool) { return parse(s, AccessActions()) }
