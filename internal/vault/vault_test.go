package vault_test

import (
	"bytes"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/internal/vault"
)

const credential = "aws-secret-access-key-0123456789"

// PHP SendersTest: "keeps a secret out of print_r and serialize, and hands
// it over when asked" (the alerts and the edge drivers share the type).
func TestKeepsASecretOutOfPrintingAndEncodingAndHandsItOverWhenAsked(t *testing.T) {
	secret := vault.New(credential)
	if secret.Reveal() != credential || secret.IsZero() {
		t.Errorf("reveal %q, zero %v", secret.Reveal(), secret.IsZero())
	}
	if zero := (vault.Secret{}); zero.Reveal() != "" || !zero.IsZero() || vault.New("").IsZero() {
		t.Error("the zero Secret holds nothing, New(\"\") holds \"\"")
	}

	var logged bytes.Buffer
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("x", "secret", secret)
	owner := struct{ hidden vault.Secret }{secret}
	dump := fmt.Sprintf("%v %+v %#v %s %q %x %+v", secret, secret, secret, secret, secret, secret, owner) + logged.String()
	if strings.Contains(dump, credential) || !strings.Contains(dump, vault.Redacted) {
		t.Error(dump)
	}
	if _, err := json.Marshal(secret); !errors.Is(err, vault.ErrNotSerialized) {
		t.Errorf("json: %v", err)
	}
	if _, err := secret.MarshalText(); !errors.Is(err, vault.ErrNotSerialized) {
		t.Errorf("text: %v", err)
	}
	if err := gob.NewEncoder(io.Discard).Encode(secret); err == nil || !strings.Contains(err.Error(), vault.ErrNotSerialized.Error()) {
		t.Errorf("gob: %v", err)
	}
	// PHP's message, verbatim (PHP's edge drivers throw it too).
	if got := vault.ErrNotSerialized.Error(); got != "A secret (a webhook URL, bot token or API token) is not serialized; build its owner again from the configuration." {
		t.Error(got)
	}
}
