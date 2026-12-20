package enums

// AlertKind is which kind of ban an alert to administrators is about. A test
// alert, or a message of your own, has no kind.
//
// The values double as the event names the framework integrations use in
// their configuration. Choosing the kind for a ban event (PHP
// AlertKind::fromEvent) lives in package alerts, next to the events.
type AlertKind string

const (
	// AlertKindBanEscalated: a temporarily banned visitor kept sending
	// requests; the ban became permanent.
	AlertKindBanEscalated AlertKind = "ban_escalated"
	// AlertKindTemporaryBan: a visitor tripped a filter and is banned for a
	// while.
	AlertKindTemporaryBan AlertKind = "temporary_ban"
	// AlertKindManualBan: an administrator banned an address.
	AlertKindManualBan AlertKind = "manual_ban"
	// AlertKindHoneypotBan: a client requested a decoy URL of the honeypot
	// and is banned.
	AlertKindHoneypotBan AlertKind = "honeypot_ban"
	// AlertKindProbeBan: a client kept requesting paths vulnerability
	// scanners try and is banned.
	AlertKindProbeBan AlertKind = "probe_ban"
	// AlertKindStageBan: another stage (an app's) asked for a ban with its
	// deny.
	AlertKindStageBan AlertKind = "stage_ban"
)

// AlertKinds returns every AlertKind in declaration order.
func AlertKinds() []AlertKind {
	return []AlertKind{
		AlertKindBanEscalated, AlertKindTemporaryBan, AlertKindManualBan,
		AlertKindHoneypotBan, AlertKindProbeBan, AlertKindStageBan,
	}
}

// ParseAlertKind returns the AlertKind whose value is s.
func ParseAlertKind(s string) (AlertKind, bool) { return parse(s, AlertKinds()) }
