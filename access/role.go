package access

import "github.com/terrylinooo/shieldon.go/enums"

// Preset returns the permissions role's preset ticks (PHP Role::preset()).
// An unknown role ticks none.
func Preset(role enums.Role) Permissions {
	view := func(resources ...enums.AccessResource) []string {
		out := make([]string, len(resources))
		for i, r := range resources {
			out[i] = r.Permission(enums.AccessActionView)
		}
		return out
	}
	var list []string
	switch role {
	case enums.RoleOwner:
		return All()
	case enums.RoleAdmin:
		return All().Without(enums.AccessResourceUsers)
	case enums.RoleOperator:
		list = append(view(
			enums.AccessResourceDashboard, enums.AccessResourceLogs, enums.AccessResourceEdgeCredentials,
			enums.AccessResourceSettings, enums.AccessResourceComponents, enums.AccessResourceAPIKeys,
		),
			"rules:create", "rules:update", "rules:delete", "rules:view",
			"logs:export",
			"edge:view", "edge:create", "edge:update", "edge:delete", "edge:sync", "edge:test",
			"api_keys:create", "api_keys:delete",
			"approvals:view", "approvals:update",
		)
	case enums.RoleViewer:
		list = view(
			enums.AccessResourceDashboard, enums.AccessResourceRules, enums.AccessResourceLogs,
			enums.AccessResourceEdge, enums.AccessResourceEdgeCredentials, enums.AccessResourceSettings,
			enums.AccessResourceComponents, enums.AccessResourceApprovals,
		)
	}
	// The presets list only permissions of the matrix.
	return Lenient(list...)
}

// Grant returns what an account of role holds when chosen is ticked (PHP
// Role::grant()): every permission for an Owner, chosen (the preset when
// nil) without the Owners' own users:* for the others.
func Grant(role enums.Role, chosen *Permissions) Permissions {
	if role == enums.RoleOwner {
		return All()
	}
	if chosen == nil {
		preset := Preset(role)
		chosen = &preset
	}
	return chosen.Without(enums.AccessResourceUsers)
}
