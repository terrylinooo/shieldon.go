package enums

// AuditActorType is who an audit log entry was recorded for (PHP
// Shieldon\Laravel\Enums\AuditActorType; the contract's AuditActor.type).
type AuditActorType string

const (
	// AuditActorTypeAccount: a panel account.
	AuditActorTypeAccount AuditActorType = "account"
	// AuditActorTypeAppUser: a user of the host app (the PHP package's
	// gate mode; this port records none).
	AuditActorTypeAppUser AuditActorType = "app_user"
	// AuditActorTypeAPIKey: a REST API or MCP key.
	AuditActorTypeAPIKey AuditActorType = "api_key"
	// AuditActorTypeConsole: the command line.
	AuditActorTypeConsole AuditActorType = "console"
	// AuditActorTypeGuest: nobody signed in (a failed sign-in).
	AuditActorTypeGuest AuditActorType = "guest"
)

// AuditActorTypes returns every AuditActorType in declaration order.
func AuditActorTypes() []AuditActorType {
	return []AuditActorType{AuditActorTypeAccount, AuditActorTypeAppUser, AuditActorTypeAPIKey, AuditActorTypeConsole, AuditActorTypeGuest}
}

// ParseAuditActorType returns the AuditActorType whose value is s.
func ParseAuditActorType(s string) (AuditActorType, bool) { return parse(s, AuditActorTypes()) }
