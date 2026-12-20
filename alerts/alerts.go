// Package alerts tells administrators about the firewall's bans through
// chat channels (src/Core/Alerts in PHP): Slack and Discord webhooks, a
// Telegram bot, or a Sender of your own.
//
// A Composer words the alerts, a Throttle holds back a flood of them
// (one alert per kind and window, then a summary), and SendBanAlerts ties
// them to the firewall's events (events.IPBanned and events.BanEscalated):
// register its Listeners with a dispatch.EventDispatcher. DeferredAlerts
// keeps the events of a request (see Begin) and sends their alerts when
// Send is called, after the response is out.
//
// Webhook URLs and bot tokens are secrets: they are kept in a Secret, and
// never appear in an error or a log line this package writes.
package alerts

import "errors"

// ErrInvalidSetting is wrapped by every *InvalidSettingError: an alert
// setting is malformed.
var ErrInvalidSetting = errors.New("alerts: invalid alert setting")

// ErrFailed is wrapped by every *FailedError: an alert channel could not be
// reached or refused the alert.
var ErrFailed = errors.New("alerts: the alert could not be delivered")

// ErrInvalidArgument is wrapped by the error NewSuppressed returns for a
// count below one (a plain InvalidArgumentException in PHP).
var ErrInvalidArgument = errors.New("alerts: invalid argument")

// ErrNotSerialized is returned by every encoding method of Secret: a
// secret is never written out (PHP throws a LogicException from
// __serialize).
var ErrNotSerialized = errors.New("A secret (a webhook URL, bot token or API token) is not serialized; build its owner again from the configuration.")
