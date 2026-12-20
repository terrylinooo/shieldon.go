// Package settings holds the run-time settings (src/Core/Settings in
// PHP): which settings may be edited while the site runs (Schema), what
// each accepts (Setting), and the settings in force, the static
// configuration with the stored ones layered over it (Settings).
//
// Credentials stored as settings (enums.SettingTypeSecret) are sealed by a
// SecretBox; AESGCMBox is one keyed by a secret of your own.
package settings

import (
	"errors"
	"fmt"
)

// ErrInvalidArgument is wrapped by every error this package returns for a
// value that does not fit (PHP InvalidArgumentException), the
// *InvalidSettingError ones included.
var ErrInvalidArgument = errors.New("settings: invalid argument")

// ErrInvalidSetting is wrapped by every *InvalidSettingError.
var ErrInvalidSetting = errors.New("settings: invalid setting")

// InvalidSettingError is a setting value, or a change of settings, that is
// refused (PHP InvalidSetting).
//
// Key names the setting at fault when there is one ("" otherwise), so a
// form can show the message next to its field without reading the
// message. It wraps ErrInvalidSetting, ErrInvalidArgument and, when there
// is one, the error that caused it.
type InvalidSettingError struct {
	Message string
	Key     string
	cause   error
}

// NewInvalidSetting returns an *InvalidSettingError keyed by key ("" for
// none), for a check of your own (actions.UpdateSettings' Check) that
// refuses a change.
func NewInvalidSetting(message, key string) *InvalidSettingError {
	return &InvalidSettingError{Message: message, Key: key}
}

func invalidSetting(key string, cause error, format string, args ...any) *InvalidSettingError {
	return &InvalidSettingError{Message: fmt.Sprintf(format, args...), Key: key, cause: cause}
}

func (e *InvalidSettingError) Error() string { return e.Message }

// Unwrap returns ErrInvalidSetting, ErrInvalidArgument and the cause.
func (e *InvalidSettingError) Unwrap() []error {
	errs := []error{ErrInvalidSetting, ErrInvalidArgument}
	if e.cause != nil {
		errs = append(errs, e.cause)
	}
	return errs
}

type argumentError struct{ msg string }

func (e *argumentError) Error() string { return e.msg }
func (e *argumentError) Unwrap() error { return ErrInvalidArgument }
