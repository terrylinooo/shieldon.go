package alerts

import "context"

// WebhookPoster posts a JSON body to a chat service's webhook or bot API,
// for the Slack, Discord and Telegram senders (PHP
// Contracts\WebhookPoster).
//
// This package ships HTTPWebhookPoster for any contracts.HTTPClient; a
// framework layer may post through its own HTTP client and reuse the
// senders as they are. An implementation bounds the request with a short
// timeout (the request that caused the alert waits for it) and never lets
// the URL, which holds the secret, into the error it returns: build
// failures with InvalidRequest, Unreachable and RefusedWithStatus, which
// leave it out.
type WebhookPoster interface {
	// Post encodes payload as JSON and posts it to rawURL. channel names
	// the service, for error messages ("Slack"); Channels adds the
	// channel's own name ("ops") when it reports. rawURL is the webhook
	// or bot API URL, a secret. It returns a *FailedError when the
	// request cannot be built or sent, or the answer is not 2xx.
	Post(ctx context.Context, channel, rawURL string, payload any) error
}
