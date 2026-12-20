package settings

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"strings"

	"github.com/terrylinooo/shieldon.go/internal/vault"
)

// Secret holds a credential read from the settings (Settings.Secret). It
// never shows its value when printed, logged or encoded; Reveal returns
// it. It is the same type as alerts.Secret.
type Secret = vault.Secret

// SecretBox seals the credentials stored as settings
// (enums.SettingTypeSecret), so the settings store and its cache hold them
// encrypted, and opens them again for the code that needs them (PHP
// Contracts\SecretBox). Laravel seals with its encrypter, keyed by
// APP_KEY; AESGCMBox is the module's own.
type SecretBox interface {
	// Seal returns the secret, encrypted and authenticated, as a string a
	// settings store keeps.
	Seal(ctx context.Context, secret string) (string, error)
	// Open returns the secret Seal sealed. It returns an
	// *UnreadableSecretError when the value was sealed with another key
	// or altered; no error holds the value.
	Open(ctx context.Context, sealed string) (string, error)
}

// aesGCMPrefix marks a value AESGCMBox sealed, and the format's version.
const aesGCMPrefix = "aesgcm1:"

// AESGCMBox is a SecretBox that seals with AES-256-GCM under a key of
// yours: each value gets a random nonce (crypto/rand), and the stored form
// is "aesgcm1:" and the base64url of the nonce and the ciphertext. Keep
// the key out of the settings store, as Laravel keeps APP_KEY in the
// environment. It is safe for concurrent use. (Go only: PHP leaves the
// box to the framework.)
type AESGCMBox struct {
	aead cipher.AEAD
}

var _ SecretBox = (*AESGCMBox)(nil)

// NewAESGCMBox returns a box keyed by a 32-byte key, such as 32 bytes read
// from crypto/rand once and kept in your configuration. It returns an
// error wrapping ErrInvalidArgument for a key of another length. The key
// is not quoted in it.
func NewAESGCMBox(key []byte) (*AESGCMBox, error) {
	if len(key) != 32 {
		return nil, &argumentError{"An AES-GCM secret box needs a key of 32 bytes."}
	}
	// A 32-byte key and the standard nonce size: neither can fail.
	block, _ := aes.NewCipher(key)
	aead, _ := cipher.NewGCM(block)
	return &AESGCMBox{aead: aead}, nil
}

// Seal encrypts the secret. It never fails.
func (b *AESGCMBox) Seal(_ context.Context, secret string) (string, error) {
	nonce := make([]byte, b.aead.NonceSize())
	// crypto/rand.Read never returns an error (it crashes the program
	// when the system's generator fails, from Go 1.24 on).
	_, _ = rand.Read(nonce)
	sealed := b.aead.Seal(nonce, nonce, []byte(secret), []byte(aesGCMPrefix))
	return aesGCMPrefix + base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Open decrypts a value Seal sealed. Anything else, a value sealed under
// another key included, is an *UnreadableSecretError.
func (b *AESGCMBox) Open(_ context.Context, sealed string) (string, error) {
	encoded, ok := strings.CutPrefix(sealed, aesGCMPrefix)
	if !ok {
		return "", SealedElsewhere("", nil)
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", SealedElsewhere("", nil)
	}
	nonce, ciphertext := raw[:b.aead.NonceSize()], raw[b.aead.NonceSize():]
	plain, err := b.aead.Open(nil, nonce, ciphertext, []byte(aesGCMPrefix))
	if err != nil {
		return "", SealedElsewhere("", nil)
	}
	return string(plain), nil
}
