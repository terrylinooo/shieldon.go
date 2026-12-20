package alerts

import "context"

// Sender delivers an alert to administrators through one channel: a Slack
// or Discord webhook, a Telegram chat, or anything of your own (PHP
// Contracts\AlertSender).
//
// This package ships senders for Slack, Discord and Telegram on any
// WebhookPoster. A sender runs while the request that caused the alert
// waits, so it bounds its work with a short timeout. Channel secrets
// (webhook URLs, bot tokens) never appear in the errors it returns.
type Sender interface {
	// Send delivers alert. The built-in senders return a *FailedError
	// when the channel could not be reached or refused the alert.
	Send(ctx context.Context, alert Alert) error
}
