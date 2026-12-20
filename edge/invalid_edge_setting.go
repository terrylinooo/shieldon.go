package edge

import "fmt"

// InvalidSettingError is a malformed edge setting (PHP
// InvalidEdgeSetting): a provider's credentials or ids, an address that
// must never be blocked, the cap, or a provider's name.
//
// The message says which setting is wrong and never quotes a secret, so it
// is safe to log and to show. Key names the setting at fault, so a check
// can point at it without reading the message: the key FromSettings reads
// ("cloudflare_api_token", ...) for a provider's setting, the option
// otherwise ("max_entries", "never_block", ...), and "" for a provider's
// name (PHP null).
type InvalidSettingError struct {
	Key     string
	message string
}

func (e *InvalidSettingError) Error() string { return e.message }

// Unwrap returns ErrInvalidSetting.
func (e *InvalidSettingError) Unwrap() error { return ErrInvalidSetting }

// NewInvalidSetting returns the error for the setting key (may be ""),
// with message, which must not quote a secret. A driver of your own uses
// it so that Describe quotes its message.
func NewInvalidSetting(message, key string) *InvalidSettingError {
	return &InvalidSettingError{Key: key, message: message}
}

func invalidSetting(key, format string, args ...any) *InvalidSettingError {
	return &InvalidSettingError{Key: key, message: fmt.Sprintf(format, args...)}
}
