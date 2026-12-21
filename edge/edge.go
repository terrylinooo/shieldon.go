// Package edge pushes Shieldon's bans to edge firewalls (PHP Edge):
// a Cloudflare IP list, AWS WAF IP sets, Google Cloud Armor address
// groups or the custom rules of an Azure WAF policy.
//
// A Sync makes each provider's list hold the site's permanent bans and
// nothing else (reconciliation, not a stream of changes): a
// DesiredBlocklist works out what the list should hold, the provider's
// Blocklist driver reads what it holds, and the difference is applied in
// batches. FromSettings builds the built-in drivers from settings, over a
// Sender (HTTPSender on any contracts.HTTPClient).
//
// Credentials are kept in secrets: they never appear in an error, a log
// line or what fmt prints of a driver. The config structs the drivers are
// built from (CloudflareConfig, AWSWAFConfig, ...) and the settings map of
// FromSettings hold them in clear until then: do not log those. Every
// failure of a provider is a *SyncFailedError whose message is safe to
// show.
//
// # Provider limits
//
// Keep NewDesiredBlocklist's maxEntries within what the provider holds
// (the full notes are in Shieldon's docs/3.x/edge-firewalls.md,
// https://github.com/terrylinooo/shieldon/blob/3.x/docs/3.x/edge-firewalls.md):
//
//   - Cloudflare: list items across all custom lists, 10,000 on the Free,
//     Pro and Business plans and 500,000 on Enterprise, less what other
//     lists hold. An IP list takes IPv4 ranges from /8 and IPv6 ranges
//     from /12.
//   - AWS WAF: 10,000 addresses per IP set, so at most 10,000 per IP
//     version; the driver refuses to write more.
//   - Google Cloud Armor: the capacity each address group was created
//     with (at most 150,000 IPv4 or 50,000 IPv6 ranges); past it Google
//     refuses the change.
//   - Azure WAF: AzureWAFConfig.MaxRules × ValuesPerRule entries (6,000 on
//     Front Door and 5,400 on Application Gateway by default); the driver
//     refuses to write more. A policy holds 100 custom rules, your own
//     included.
package edge

import "errors"

// ErrInvalidArgument is wrapped by every error the edge state stores
// return for a value that does not fit (PHP InvalidArgumentException),
// such as a provider name they cannot keep.
var ErrInvalidArgument = errors.New("edge: invalid argument")

// ErrInvalidSetting is wrapped by every *InvalidSettingError: an edge
// setting is malformed.
var ErrInvalidSetting = errors.New("edge: invalid edge setting")

// ErrSyncFailed is wrapped by every *SyncFailedError: an edge firewall
// could not be reached, refused a change or answered in a way the driver
// does not understand.
var ErrSyncFailed = errors.New("edge: the edge firewall could not be synced")
