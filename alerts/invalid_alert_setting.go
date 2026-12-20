package alerts

import "fmt"

// InvalidSettingError is a malformed alert setting (PHP
// InvalidAlertSetting): a sender's webhook URL, bot token or chat id, a
// channel's name, the kinds SendBanAlerts alerts about, the Composer's time
// zone, or the Throttle's counter store, window, lookback or scope.
//
// The message says which setting is wrong and never quotes a secret, so it
// is safe to log and to show. Key names the setting at fault, so a check
// can point at it without reading the message: the key FromSettings reads
// ("slack_webhook_url", "telegram_bot_token", ...) for a sender's setting,
// the option otherwise ("counters", "window", "lookback", "scope",
// "timezone", "kinds", "throttle"), and "" for a channel's name or sender,
// which are no settings.
type InvalidSettingError struct {
	Key     string
	message string
}

func (e *InvalidSettingError) Error() string { return e.message }

// Unwrap returns ErrInvalidSetting.
func (e *InvalidSettingError) Unwrap() error { return ErrInvalidSetting }

func invalidSetting(key, format string, args ...any) *InvalidSettingError {
	return &InvalidSettingError{Key: key, message: fmt.Sprintf(format, args...)}
}
