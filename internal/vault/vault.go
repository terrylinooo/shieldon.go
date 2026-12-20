// Package vault keeps a credential (a webhook URL, a bot token, an API
// token, a client secret) out of what Go would print, log or encode (PHP
// Alerts\Secret). The alerts and the edge drivers keep theirs in one;
// alerts.Secret is this type.
package vault

import (
	"errors"
	"log/slog"
)

// Redacted is what a Secret shows instead of its value, and what replaces
// a secret in an error message.
const Redacted = "[redacted]"

// ErrNotSerialized is returned by every encoding method of Secret: a
// secret is never written out (PHP throws a LogicException from
// __serialize).
var ErrNotSerialized = errors.New("A secret (a webhook URL, bot token or API token) is not serialized; build its owner again from the configuration.")

// Secret holds one credential.
//
// fmt (%v, %+v, %#v, %s, %q, %x), slog and the struct printing of an
// owner show "[redacted]" or a pointer, never the value; encoding/json,
// encoding (text) and encoding/gob are refused with ErrNotSerialized,
// since the encoded value would hold the secret in clear, for a cache or
// a debugging tool to keep: build the owner again from the configuration
// instead. The zero Secret reveals "".
type Secret struct {
	// A pointer, so that printing a struct holding a Secret in an
	// unexported field (which fmt cannot ask for its String method) shows
	// an address rather than the value.
	value *string
}

// New keeps value in a Secret.
func New(value string) Secret { return Secret{value: &value} }

// Reveal returns the secret itself, for the request that needs it; never
// log it.
func (s Secret) Reveal() string {
	if s.value == nil {
		return ""
	}
	return *s.value
}

// IsZero reports whether s is the zero Secret, which holds nothing (not
// even "").
func (s Secret) IsZero() bool { return s.value == nil }

// String returns "[redacted]".
func (Secret) String() string { return Redacted }

// GoString returns "[redacted]", for %#v.
func (Secret) GoString() string { return Redacted }

// LogValue returns "[redacted]", for log/slog.
func (Secret) LogValue() slog.Value { return slog.StringValue(Redacted) }

// MarshalJSON refuses to encode the secret: it returns ErrNotSerialized.
func (Secret) MarshalJSON() ([]byte, error) { return nil, ErrNotSerialized }

// MarshalText refuses to encode the secret: it returns ErrNotSerialized.
func (Secret) MarshalText() ([]byte, error) { return nil, ErrNotSerialized }

// GobEncode refuses to encode the secret: it returns ErrNotSerialized.
func (Secret) GobEncode() ([]byte, error) { return nil, ErrNotSerialized }
