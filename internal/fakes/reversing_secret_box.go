package fakes

import (
	"context"
	"strings"

	"github.com/terrylinooo/shieldon.go/settings"
)

// ReversingSecretBox is a settings.SecretBox for tests (PHP
// ReversingSecretBox): "sealed:" and the secret reversed. Anything else
// cannot be opened.
type ReversingSecretBox struct{}

var _ settings.SecretBox = ReversingSecretBox{}

// Seal returns "sealed:" and the secret reversed, byte by byte (PHP
// strrev).
func (ReversingSecretBox) Seal(_ context.Context, secret string) (string, error) {
	return "sealed:" + reverse(secret), nil
}

// Open undoes Seal, or returns settings.SealedElsewhere.
func (ReversingSecretBox) Open(_ context.Context, sealed string) (string, error) {
	rest, ok := strings.CutPrefix(sealed, "sealed:")
	if !ok {
		return "", settings.SealedElsewhere("", nil)
	}
	return reverse(rest), nil
}

func reverse(s string) string {
	b := []byte(s)
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return string(b)
}
