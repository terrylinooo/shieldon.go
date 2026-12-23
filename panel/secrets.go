package panel

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"

	"github.com/terrylinooo/shieldon.go/auth"
)

// derive returns a key of its own for purpose from the panel's
// SecretKey (HMAC-SHA256), so that the session ids' hashes and the
// sealed TOTP secrets never share a key.
func derive(secret []byte, purpose string) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("shieldon panel: " + purpose))
	return mac.Sum(nil)
}

// digest returns the SHA-256 hex of s: a counter's key holds it rather
// than an address or a username.
func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// sealedPrefix marks a TOTP secret sealed by sealer, and the format's
// version.
const sealedPrefix = "panel-aesgcm1:"

// sealer seals the accounts' TOTP secrets with AES-256-GCM under a key
// derived from Options.SecretKey (PHP seals them with APP_KEY through its
// SecretBox): an account store, or a copy of it, holds no secret an
// authenticator app's codes could be made from.
type sealer struct{ aead cipher.AEAD }

func newSealer(key []byte) sealer {
	// A 32-byte key and the standard nonce size: neither can fail.
	block, _ := aes.NewCipher(key)
	aead, _ := cipher.NewGCM(block)
	return sealer{aead: aead}
}

// seal returns secret encrypted and authenticated, with a random nonce.
func (s sealer) seal(secret string) string {
	nonce := make([]byte, s.aead.NonceSize())
	// crypto/rand.Read never returns an error.
	_, _ = rand.Read(nonce)
	return sealedPrefix + base64.RawURLEncoding.EncodeToString(s.aead.Seal(nonce, nonce, []byte(secret), []byte(sealedPrefix)))
}

// open returns the TOTP secret seal sealed, and false for anything else:
// nothing stored, a value sealed under another key or altered, or one
// that is not a base32 secret (PHP TwoFactor::open: such an account's
// second factor is reset by the admin command).
func (s sealer) open(sealed string) (string, bool) {
	encoded, ok := strings.CutPrefix(sealed, sealedPrefix)
	if !ok {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(raw) < s.aead.NonceSize() {
		return "", false
	}
	plain, err := s.aead.Open(nil, raw[:s.aead.NonceSize()], raw[s.aead.NonceSize():], []byte(sealedPrefix))
	if err != nil {
		return "", false
	}
	if _, err := auth.TOTPCode(string(plain), 0); err != nil {
		return "", false
	}
	return string(plain), true
}
