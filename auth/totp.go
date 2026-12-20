package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

// Time-based one-time passwords (RFC 6238 over RFC 4226 HOTP): 30-second
// steps, 6 digits, HMAC-SHA-1, which every authenticator app reads.
const (
	TOTPPeriod = 30
	TOTPDigits = 6
	// TOTPWindow is the steps accepted on either side of the current one.
	TOTPWindow = 1
	// TOTPSecretBytes is 160 bits, the length RFC 4226 recommends for
	// SHA-1.
	TOTPSecretBytes = 20
)

// TOTPSecret returns a new secret from crypto/rand, in base32 as
// authenticator apps take it.
func TOTPSecret() string {
	key := make([]byte, TOTPSecretBytes)
	// crypto/rand.Read never returns an error (it crashes the program
	// instead when the system's source fails).
	_, _ = rand.Read(key)
	return EncodeBase32(key)
}

// TOTPStep returns the step a Unix time falls in.
// Like PHP's intdiv(), it rounds towards zero.
func TOTPStep(unix int64) int64 { return unix / TOTPPeriod }

// TOTPAt returns the code for step from the raw key (RFC 4226 section 5.3),
// zero-padded to digits.
func TOTPAt(key []byte, step int64, digits int) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	hash := mac.Sum(nil)
	offset := hash[19] & 0x0F
	value := uint64(binary.BigEndian.Uint32(hash[offset:offset+4]) & 0x7FFFFFFF)
	modulus := uint64(1)
	for range digits {
		modulus *= 10
	}
	return fmt.Sprintf("%0*d", digits, value%modulus)
}

// TOTPCode returns the code for a base32 secret at a Unix time. A secret
// that is not base32 is ErrNotBase32.
func TOTPCode(secret string, unix int64) (string, error) {
	key, err := DecodeBase32(secret)
	if err != nil {
		return "", err
	}
	return TOTPAt(key, TOTPStep(unix), TOTPDigits), nil
}

// VerifyTOTP returns the step code belongs to, within the window around the
// Unix time and later than lastStep (nil when no code was used yet), and
// false when it matches none. Spaces in the code are ignored. Store the
// step it returns: a code cannot be replayed. A secret that is not base32
// is ErrNotBase32.
func VerifyTOTP(secret, code string, unix int64, lastStep *int64) (int64, bool, error) {
	code = strings.ReplaceAll(code, " ", "")
	if !isDigits(code, TOTPDigits) {
		return 0, false, nil
	}
	key, err := DecodeBase32(secret)
	if err != nil {
		return 0, false, err
	}
	current := TOTPStep(unix)
	var found int64
	ok := false
	// Every step in the window is compared, in constant time, so the time
	// taken does not say which one matched.
	for step := current - TOTPWindow; step <= current+TOTPWindow; step++ {
		match := subtle.ConstantTimeCompare([]byte(TOTPAt(key, step, TOTPDigits)), []byte(code)) == 1
		if match && (lastStep == nil || step > *lastStep) && !ok {
			found, ok = step, true
		}
	}
	return found, ok, nil
}

func isDigits(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// TOTPURI returns the otpauth:// URI an authenticator app reads from a QR
// code. It holds the secret: show it on the setup screen only, never log
// it.
func TOTPURI(secret, issuer, account string) string {
	return "otpauth://totp/" + rawURLEncode(issuer) + ":" + rawURLEncode(account) +
		"?secret=" + rawURLEncode(secret) +
		"&issuer=" + rawURLEncode(issuer) +
		"&algorithm=SHA1" +
		"&digits=" + strconv.Itoa(TOTPDigits) +
		"&period=" + strconv.Itoa(TOTPPeriod)
}

// rawURLEncode is PHP's rawurlencode(): every byte but the RFC 3986
// unreserved characters is percent-encoded, in upper-case hex.
func rawURLEncode(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&0x0F])
	}
	return b.String()
}
