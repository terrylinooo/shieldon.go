package alerts

import "log/slog"

// redacted is what a Secret shows instead of its value.
const redacted = "[redacted]"

// Secret is a webhook URL, bot token or API token, kept out of what Go
// would print, log or encode (PHP Secret). The alert senders keep theirs
// in one.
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

// NewSecret keeps value in a Secret.
func NewSecret(value string) Secret { return Secret{value: &value} }

// Reveal returns the secret itself, for the request that needs it; never
// log it.
func (s Secret) Reveal() string {
	if s.value == nil {
		return ""
	}
	return *s.value
}

// String returns "[redacted]".
func (Secret) String() string { return redacted }

// GoString returns "[redacted]", for %#v.
func (Secret) GoString() string { return redacted }

// LogValue returns "[redacted]", for log/slog.
func (Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

// MarshalJSON refuses to encode the secret: it returns ErrNotSerialized.
func (Secret) MarshalJSON() ([]byte, error) { return nil, ErrNotSerialized }

// MarshalText refuses to encode the secret: it returns ErrNotSerialized.
func (Secret) MarshalText() ([]byte, error) { return nil, ErrNotSerialized }

// GobEncode refuses to encode the secret: it returns ErrNotSerialized.
func (Secret) GobEncode() ([]byte, error) { return nil, ErrNotSerialized }
