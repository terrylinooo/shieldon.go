package enums

// Reason is why the firewall reached a verdict. The 2.x reason codes each
// case replaces are noted on it, so logs and settings can be migrated.
type Reason string

const (
	// ReasonIPAllowed: the IP matches the allow list. 2.x: 42.
	ReasonIPAllowed Reason = "ip_allowed"
	// ReasonTrustedBot: a search engine or social network crawler verified
	// by DNS. 2.x: 100-103, 110-112.
	ReasonTrustedBot Reason = "trusted_bot"
	// ReasonIPDenied: the IP matches the deny list, or the rule denies every
	// unlisted IP. 2.x: 41, 81.
	ReasonIPDenied Reason = "ip_denied"
	// ReasonUserAgentDenied: the user agent matches the deny list or is
	// empty. 2.x: 84.
	ReasonUserAgentDenied Reason = "user_agent_denied"
	// ReasonHeaderDenied: a header matches the deny list or a required
	// header is missing. 2.x: 83.
	ReasonHeaderDenied Reason = "header_denied"
	// ReasonRDNSDenied: the reverse DNS hostname is denied, missing or not
	// forward-confirmed. 2.x: 82.
	ReasonRDNSDenied Reason = "rdns_denied"
	// ReasonFakeTrustedBot: the user agent claims a trusted bot, but DNS
	// does not confirm it. 2.x: 85.
	ReasonFakeTrustedBot Reason = "fake_trusted_bot"
	// ReasonManualBan: an administrator banned the IP. 2.x: 99.
	ReasonManualBan Reason = "manual_ban"
	// ReasonHoneypot: the visitor asked for a decoy URL that only the site's
	// scripts mention; the IP is banned. New in 3.x.
	ReasonHoneypot Reason = "honeypot"
	// ReasonScanProbe: the visitor asked for a path vulnerability scanners
	// try, which no route of the app answers; the IP is banned once it keeps
	// doing so. New in 3.x.
	ReasonScanProbe Reason = "scan_probe"
	// ReasonSecondlyLimit: too many requests in one second. 2.x: 14.
	ReasonSecondlyLimit Reason = "secondly_limit"
	// ReasonMinutelyLimit: too many requests in one minute. 2.x: 13.
	ReasonMinutelyLimit Reason = "minutely_limit"
	// ReasonHourlyLimit: too many requests in one hour. 2.x: 12.
	ReasonHourlyLimit Reason = "hourly_limit"
	// ReasonDailyLimit: too many requests in one day. 2.x: 11.
	ReasonDailyLimit Reason = "daily_limit"
	// ReasonMissingJSCookie: too many requests without the cookie set by
	// the JavaScript snippet. 2.x: 3.
	ReasonMissingJSCookie Reason = "missing_js_cookie"
	// ReasonMissingReferer: too many requests without a Referer header.
	// 2.x: 4.
	ReasonMissingReferer Reason = "missing_referer"
	// ReasonTooManySessions: too many different sessions from one IP.
	// 2.x: 1.
	ReasonTooManySessions Reason = "too_many_sessions"
	// ReasonOnlineLimitReached: the online visitor cap is reached; the
	// visitor waits in a queue. 2.x: session limit.
	ReasonOnlineLimitReached Reason = "online_limit_reached"
	// ReasonCustomRule: a stage of your own reached the verdict; its detail
	// says which rule matched. New in 3.x.
	ReasonCustomRule Reason = "custom_rule"
)

// Reasons returns every Reason in declaration order.
func Reasons() []Reason {
	return []Reason{
		ReasonIPAllowed, ReasonTrustedBot, ReasonIPDenied, ReasonUserAgentDenied, ReasonHeaderDenied,
		ReasonRDNSDenied, ReasonFakeTrustedBot, ReasonManualBan, ReasonHoneypot, ReasonScanProbe,
		ReasonSecondlyLimit, ReasonMinutelyLimit, ReasonHourlyLimit, ReasonDailyLimit,
		ReasonMissingJSCookie, ReasonMissingReferer, ReasonTooManySessions, ReasonOnlineLimitReached,
		ReasonCustomRule,
	}
}

// ParseReason returns the Reason whose value is s.
func ParseReason(s string) (Reason, bool) { return parse(s, Reasons()) }
