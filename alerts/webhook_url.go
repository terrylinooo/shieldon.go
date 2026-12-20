package alerts

import "net/url"

// assertHTTPS checks a URL a sender is given, without quoting it (PHP
// WebhookUrl::assertHttps). what says what the URL is, for the message
// ("The Slack webhook URL"); key is the setting it comes from
// ("slack_webhook_url").
//
// It refuses a URL that is not https with a host, or that carries a user
// name or password (https://user:pass@host/), which an error would not
// redact.
func assertHTTPS(what, key, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return invalidSetting(key, "%s must be an https URL.", what)
	}
	if u.User != nil {
		return invalidSetting(key, "%s must not carry a user name or password; put the credentials in the HTTP client instead.", what)
	}
	return nil
}
