package enums

// AccessResource is a part of Shieldon a person or a key may be allowed to
// use: the rows of the permission matrix. Each takes the actions Actions
// lists; "resource:action" (rules:create) is the permission string.
type AccessResource string

const (
	AccessResourceDashboard AccessResource = "dashboard"
	AccessResourceRules     AccessResource = "rules"
	AccessResourceLogs      AccessResource = "logs"
	// AccessResourceEdge is the edge status, blocklists and ranges.
	AccessResourceEdge AccessResource = "edge"
	// AccessResourceEdgeCredentials is the edge firewalls' credentials:
	// written, never read back ("set" or "not set").
	AccessResourceEdgeCredentials AccessResource = "edge_credentials"
	AccessResourceSettings        AccessResource = "settings"
	// AccessResourceComponents is the inspection pipeline: the order and
	// switches of its stages (update), and the components built in the panel
	// (create, update, delete). A stage's options stay settings:update.
	AccessResourceComponents AccessResource = "components"
	// AccessResourceUsers is the panel's own accounts; only Owners ever
	// manage them.
	AccessResourceUsers   AccessResource = "users"
	AccessResourceAPIKeys AccessResource = "api_keys"
	AccessResourceAudit   AccessResource = "audit"
	// AccessResourceApprovals is what an AI agent's key asked to change and a
	// person must approve first (approve and reject are updates).
	AccessResourceApprovals AccessResource = "approvals"
	// AccessResourceSystem is how the install is set up and whether it is
	// healthy (read only; secrets only "set").
	AccessResourceSystem AccessResource = "system"
)

// AccessResources returns every AccessResource in declaration order, the row
// order of the permission matrix.
func AccessResources() []AccessResource {
	return []AccessResource{
		AccessResourceDashboard, AccessResourceRules, AccessResourceLogs, AccessResourceEdge,
		AccessResourceEdgeCredentials, AccessResourceSettings, AccessResourceComponents,
		AccessResourceUsers, AccessResourceAPIKeys, AccessResourceAudit, AccessResourceApprovals,
		AccessResourceSystem,
	}
}

// ParseAccessResource returns the AccessResource whose value is s.
func ParseAccessResource(s string) (AccessResource, bool) { return parse(s, AccessResources()) }

// Actions returns the actions the resource takes, in matrix column order.
// An unknown resource takes none.
func (r AccessResource) Actions() []AccessAction {
	switch r {
	case AccessResourceDashboard, AccessResourceAudit, AccessResourceSystem:
		return []AccessAction{AccessActionView}
	case AccessResourceRules, AccessResourceComponents, AccessResourceUsers, AccessResourceAPIKeys:
		return []AccessAction{AccessActionView, AccessActionCreate, AccessActionUpdate, AccessActionDelete}
	case AccessResourceLogs:
		return []AccessAction{AccessActionView, AccessActionExport}
	case AccessResourceEdge:
		return []AccessAction{AccessActionView, AccessActionCreate, AccessActionUpdate, AccessActionDelete, AccessActionSync, AccessActionTest}
	case AccessResourceEdgeCredentials, AccessResourceSettings, AccessResourceApprovals:
		return []AccessAction{AccessActionView, AccessActionUpdate}
	}
	return nil
}

// Permission returns the permission string "resource:action".
func (r AccessResource) Permission(action AccessAction) string {
	return string(r) + ":" + string(action)
}
