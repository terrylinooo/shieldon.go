package alerts

import "github.com/terrylinooo/shieldon.go/internal/vault"

// redacted is what a Secret shows instead of its value.
const redacted = vault.Redacted

// Secret is a webhook URL, bot token or API token, kept out of what Go
// would print, log or encode (PHP Secret). The alert senders keep theirs
// in one.
//
// fmt (%v, %+v, %#v, %s, %q, %x), slog and the struct printing of an
// owner show "[redacted]" or a pointer, never the value; encoding/json,
// encoding (text) and encoding/gob are refused with ErrNotSerialized,
// since the encoded value would hold the secret in clear, for a cache or
// a debugging tool to keep: build the owner again from the configuration
// instead. The zero Secret reveals "". The edge drivers keep their
// credentials in the same type.
type Secret = vault.Secret

// NewSecret keeps value in a Secret.
func NewSecret(value string) Secret { return vault.New(value) }
