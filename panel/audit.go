package panel

import (
	"context"
	"strconv"
	"strings"
	"time"
)

// The audit events of signing in and of the account's own changes (PHP
// AuditEvent).
const (
	EventLogin                    = "session.login"
	EventLoginFailed              = "session.login_failed"
	EventTwoFactorFailed          = "session.two_factor_failed"
	EventConfirmed                = "session.confirm"
	EventConfirmFailed            = "session.confirm_failed"
	EventLogout                   = "session.logout"
	EventPasswordChanged          = "account.password"
	EventTwoFactorEnabled         = "account.two_factor_enabled"
	EventTwoFactorSetupFailed     = "account.two_factor_setup_failed"
	EventTwoFactorDisabled        = "account.two_factor_disabled"
	EventRecoveryCodesRegenerated = "account.recovery_codes"
)

// AuditEntry is one event for the audit log: who did what to what, from
// where. It holds no secret: never a password, a code, a TOTP secret or a
// recovery code (After says which kind of second factor was used, and how
// many recovery codes are left).
type AuditEntry struct {
	// ActorType is "account" or "guest" (a failed sign-in).
	ActorType string
	// ActorID is the account's id, "" for a guest.
	ActorID string
	// ActorName is the account's username, "guest" for a guest.
	ActorName string
	// Event is one of the Event constants; Resource is its part before
	// the dot ("session", "account").
	Event    string
	Resource string
	// Target is what the event is about (the username), "" for nothing.
	Target string
	// After is the event's details, nil for none.
	After map[string]any
	// IP and UserAgent are the request's, as the throttle sees the
	// address.
	IP        string
	UserAgent string
	At        time.Time
}

// AuditLog keeps the audit entries (Options.Audit). The audit log's store
// and its page (GET /api/audit) come in a later stage; until then an app
// may keep the entries itself. Record must be safe for concurrent use. An
// error is logged; the request goes on.
type AuditLog interface {
	Record(ctx context.Context, entry AuditEntry) error
}

// noAudit keeps nothing.
type noAudit struct{}

func (noAudit) Record(context.Context, AuditEntry) error { return nil }

// record writes an event of account's (nil: a guest's) to the audit log.
func (p *Panel) record(c *call, account *Account, event, target string, after map[string]any) {
	entry := AuditEntry{
		ActorType: "guest",
		ActorName: "guest",
		Event:     event,
		Resource:  strings.SplitN(event, ".", 2)[0],
		Target:    target,
		After:     after,
		IP:        p.clientIP(c.r),
		UserAgent: c.r.UserAgent(),
		At:        p.clock.Now().UTC().Truncate(time.Second),
	}
	if account != nil {
		entry.ActorType, entry.ActorID, entry.ActorName = "account", strconv.FormatInt(account.ID, 10), account.Username
	}
	if err := p.audit.Record(c.ctx(), entry); err != nil {
		p.logger.ErrorContext(c.ctx(), "shieldon panel: the audit log failed", "event", event, "error", err)
	}
}
