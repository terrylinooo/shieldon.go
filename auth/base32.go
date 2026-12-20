// Package auth holds the second factor of the admin panel (src/Core/Auth in
// PHP): TOTP codes, the base32 their secrets are written in, and single-use
// recovery codes.
package auth

import (
	"encoding/base32"
	"errors"
	"strings"
)

// ErrNotBase32 is wrapped by the error DecodeBase32 returns for text that
// is not base32.
var ErrNotBase32 = errors.New("auth: not base32")

// notBase32Error carries PHP's message.
type notBase32Error struct{}

func (notBase32Error) Error() string { return "Not a base32 string." }

func (notBase32Error) Unwrap() error { return ErrNotBase32 }

const base32Alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"

var rawBase32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// EncodeBase32 writes bytes in RFC 4648 base32, the alphabet authenticator
// apps read TOTP secrets in, without padding.
func EncodeBase32(data []byte) string { return rawBase32.EncodeToString(data) }

// DecodeBase32 reads base32 with or without padding, in any case, ignoring
// spaces (as a secret typed by hand comes). Trailing bits that do not make a
// whole byte are dropped, as PHP does. Anything else is an error wrapping
// ErrNotBase32.
func DecodeBase32(text string) ([]byte, error) {
	text = strings.TrimRight(asciiUpper(strings.ReplaceAll(text, " ", "")), "=")
	if text == "" || strings.Trim(text, base32Alphabet) != "" {
		return nil, notBase32Error{}
	}
	var out []byte
	var buffer uint32
	bits := 0
	for i := 0; i < len(text); i++ {
		buffer = buffer<<5 | uint32(strings.IndexByte(base32Alphabet, text[i]))
		bits += 5
		if bits >= 8 {
			bits -= 8
			out = append(out, byte(buffer>>bits))
		}
	}
	return out, nil
}

// asciiUpper upper-cases ASCII letters only, as PHP's strtoupper() does
// (strings.ToUpper would turn the dotless "ı" into "I").
func asciiUpper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'a' <= c && c <= 'z' {
			b[i] = c - ('a' - 'A')
		}
	}
	return string(b)
}
