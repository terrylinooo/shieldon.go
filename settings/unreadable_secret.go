package settings

import (
	"errors"
	"fmt"
)

// ErrUnreadableSecret is wrapped by every *UnreadableSecretError.
var ErrUnreadableSecret = errors.New("settings: unreadable secret")

// UnreadableSecretError is a stored secret that cannot be opened (PHP
// UnreadableSecret): it was sealed with another key (the key was rotated,
// say) or altered, and must be entered again; or there is no SecretBox to
// open it with. The message names the setting, never the value.
//
// Key is the setting ("" when the SecretBox did not know it). It wraps
// ErrUnreadableSecret and the cause, if any.
type UnreadableSecretError struct {
	Key   string
	noBox bool
	cause error
}

// SealedElsewhere returns the error a SecretBox gives when it cannot open
// a value: another key sealed it, or it was altered. key may be "" and
// cause nil.
func SealedElsewhere(key string, cause error) *UnreadableSecretError {
	return &UnreadableSecretError{Key: key, cause: cause}
}

func noBox(key string) *UnreadableSecretError {
	return &UnreadableSecretError{Key: key, noBox: true}
}

// ForKey returns the same failure, naming the setting.
func (e *UnreadableSecretError) ForKey(key string) *UnreadableSecretError {
	return SealedElsewhere(key, e.cause)
}

func (e *UnreadableSecretError) Error() string {
	name := "A stored secret"
	if e.Key != "" {
		name = fmt.Sprintf(`Setting "%s"`, e.Key)
	}
	if e.noBox {
		return name + " is stored sealed and needs a SecretBox to be opened."
	}
	return name + " was stored encrypted with another key (was the encryption key, APP_KEY in Laravel, changed?) or altered: enter it again."
}

// Unwrap returns ErrUnreadableSecret and the cause.
func (e *UnreadableSecretError) Unwrap() []error {
	if e.cause == nil {
		return []error{ErrUnreadableSecret}
	}
	return []error{ErrUnreadableSecret, e.cause}
}
