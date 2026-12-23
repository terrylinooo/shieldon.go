package enums

import "strings"

// AuditEvent is what an entry of the admin panel's audit log records (PHP
// Shieldon\Laravel\Enums\AuditEvent; the contract's AuditEvent): the
// resource, a dot, then what happened to it.
type AuditEvent string

const (
	AuditEventSessionLogin           AuditEvent = "session.login"
	AuditEventSessionLoginFailed     AuditEvent = "session.login_failed"
	AuditEventSessionTwoFactorFailed AuditEvent = "session.two_factor_failed"
	AuditEventSessionConfirm         AuditEvent = "session.confirm"
	AuditEventSessionConfirmFailed   AuditEvent = "session.confirm_failed"
	AuditEventSessionLogout          AuditEvent = "session.logout"

	AuditEventAccountPassword           AuditEvent = "account.password"
	AuditEventAccountTwoFactorEnabled   AuditEvent = "account.two_factor_enabled"
	AuditEventAccountTwoFactorSetupFail AuditEvent = "account.two_factor_setup_failed"
	AuditEventAccountTwoFactorDisabled  AuditEvent = "account.two_factor_disabled"
	AuditEventAccountRecoveryCodes      AuditEvent = "account.recovery_codes"
	AuditEventUsersCreate               AuditEvent = "users.create"
	AuditEventUsersUpdate               AuditEvent = "users.update"
	AuditEventUsersPassword             AuditEvent = "users.password"
	AuditEventUsersTwoFactorReset       AuditEvent = "users.two_factor_reset"
	AuditEventUsersDelete               AuditEvent = "users.delete"
	AuditEventUsersTwoFactorPolicy      AuditEvent = "users.two_factor_policy"
	AuditEventAPIKeysCreate             AuditEvent = "api_keys.create"
	AuditEventAPIKeysDelete             AuditEvent = "api_keys.delete"
	AuditEventAPIKeysRefused            AuditEvent = "api_keys.refused"
	AuditEventApprovalsRequest          AuditEvent = "approvals.request"
	AuditEventApprovalsApprove          AuditEvent = "approvals.approve"
	AuditEventApprovalsReject           AuditEvent = "approvals.reject"
	AuditEventApprovalsApproveFailed    AuditEvent = "approvals.approve_failed"
	AuditEventRulesCreate               AuditEvent = "rules.create"
	AuditEventRulesUpdate               AuditEvent = "rules.update"
	AuditEventRulesDelete               AuditEvent = "rules.delete"
	AuditEventRulesBanRefused           AuditEvent = "rules.ban_refused"
	AuditEventComponentsCreate          AuditEvent = "components.create"
	AuditEventComponentsUpdate          AuditEvent = "components.update"
	AuditEventComponentsDelete          AuditEvent = "components.delete"
	AuditEventComponentsArrange         AuditEvent = "components.arrange"
	AuditEventComponentsReset           AuditEvent = "components.reset"
	AuditEventSettingsUpdate            AuditEvent = "settings.update"
	AuditEventSettingsLogoUpdate        AuditEvent = "settings.logo_update"
	AuditEventSettingsLogoDelete        AuditEvent = "settings.logo_delete"
	AuditEventEdgeCredentialsUpdate     AuditEvent = "edge_credentials.update"
	AuditEventEdgeSync                  AuditEvent = "edge.sync"
	AuditEventEdgeBlocklistAdd          AuditEvent = "edge.blocklist_add"
	AuditEventEdgeBlocklistRemove       AuditEvent = "edge.blocklist_remove"
	AuditEventEdgeRangesAdd             AuditEvent = "edge.ranges_add"
	AuditEventEdgeRangesRemove          AuditEvent = "edge.ranges_remove"
	AuditEventEdgeRangesReset           AuditEvent = "edge.ranges_reset"
	AuditEventEdgeRangesRefresh         AuditEvent = "edge.ranges_refresh"
)

// AuditEvents returns every AuditEvent in declaration order.
func AuditEvents() []AuditEvent {
	return []AuditEvent{
		AuditEventSessionLogin, AuditEventSessionLoginFailed, AuditEventSessionTwoFactorFailed,
		AuditEventSessionConfirm, AuditEventSessionConfirmFailed, AuditEventSessionLogout,
		AuditEventAccountPassword, AuditEventAccountTwoFactorEnabled, AuditEventAccountTwoFactorSetupFail,
		AuditEventAccountTwoFactorDisabled, AuditEventAccountRecoveryCodes,
		AuditEventUsersCreate, AuditEventUsersUpdate, AuditEventUsersPassword, AuditEventUsersTwoFactorReset,
		AuditEventUsersDelete, AuditEventUsersTwoFactorPolicy,
		AuditEventAPIKeysCreate, AuditEventAPIKeysDelete, AuditEventAPIKeysRefused,
		AuditEventApprovalsRequest, AuditEventApprovalsApprove, AuditEventApprovalsReject, AuditEventApprovalsApproveFailed,
		AuditEventRulesCreate, AuditEventRulesUpdate, AuditEventRulesDelete, AuditEventRulesBanRefused,
		AuditEventComponentsCreate, AuditEventComponentsUpdate, AuditEventComponentsDelete,
		AuditEventComponentsArrange, AuditEventComponentsReset,
		AuditEventSettingsUpdate, AuditEventSettingsLogoUpdate, AuditEventSettingsLogoDelete,
		AuditEventEdgeCredentialsUpdate,
		AuditEventEdgeSync, AuditEventEdgeBlocklistAdd, AuditEventEdgeBlocklistRemove,
		AuditEventEdgeRangesAdd, AuditEventEdgeRangesRemove, AuditEventEdgeRangesReset, AuditEventEdgeRangesRefresh,
	}
}

// ParseAuditEvent returns the AuditEvent whose value is s.
func ParseAuditEvent(s string) (AuditEvent, bool) { return parse(s, AuditEvents()) }

// Resource returns the part of the event before the dot: "session",
// "rules"...
func (e AuditEvent) Resource() string {
	resource, _, _ := strings.Cut(string(e), ".")
	return resource
}

// AuditResources returns the resources of AuditEvents, each once, in the
// order they first come (PHP AuditEvent::resources()).
func AuditResources() []string {
	var resources []string
	for _, e := range AuditEvents() {
		if r := e.Resource(); len(resources) == 0 || resources[len(resources)-1] != r {
			resources = append(resources, r)
		}
	}
	return resources
}
