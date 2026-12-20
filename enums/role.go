package enums

// Role is a preset that ticks the permission matrix. Every box stays
// editable per account, except that an Owner holds every permission and
// only an Owner holds the users:* ones. The presets themselves (PHP
// Role::preset() and grant()) are access.Preset and access.Grant.
type Role string

const (
	RoleOwner    Role = "owner"
	RoleAdmin    Role = "admin"
	RoleOperator Role = "operator"
	RoleViewer   Role = "viewer"
)

// Roles returns every Role in declaration order.
func Roles() []Role { return []Role{RoleOwner, RoleAdmin, RoleOperator, RoleViewer} }

// ParseRole returns the Role whose value is s.
func ParseRole(s string) (Role, bool) { return parse(s, Roles()) }
