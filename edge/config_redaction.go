package edge

import (
	"fmt"
	"log/slog"

	"github.com/terrylinooo/shieldon.go/internal/vault"
)

// redact returns vault.Redacted for a credential that is set, "" for one
// that is not.
func redact(credential string) string {
	if credential == "" {
		return ""
	}
	return vault.Redacted
}

// String returns the configuration as %+v would print it, the API token
// redacted.
func (c CloudflareConfig) String() string {
	type plain CloudflareConfig
	c.APIToken = redact(c.APIToken)
	return fmt.Sprintf("%+v", plain(c))
}

// GoString returns String, for %#v.
func (c CloudflareConfig) GoString() string { return c.String() }

// LogValue returns String, for log/slog.
func (c CloudflareConfig) LogValue() slog.Value { return slog.StringValue(c.String()) }

// String returns the configuration as %+v would print it, the secret
// access key and the session token redacted.
func (c AWSWAFConfig) String() string {
	type plain AWSWAFConfig
	c.SecretAccessKey, c.SessionToken = redact(c.SecretAccessKey), redact(c.SessionToken)
	return fmt.Sprintf("%+v", plain(c))
}

// GoString returns String, for %#v.
func (c AWSWAFConfig) GoString() string { return c.String() }

// LogValue returns String, for log/slog.
func (c AWSWAFConfig) LogValue() slog.Value { return slog.StringValue(c.String()) }
