package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
)

// Passwords of the admin panel's accounts, kept as PBKDF2-HMAC-SHA256 in a
// PHC string, the format the three ports of the panel share:
//
//	$pbkdf2-sha256$i=<iterations>$<salt>$<key>
//
// salt (16 random bytes) and key (32 bytes) in standard base64 without
// padding. The PHP package uses Laravel's own hasher instead; no account
// moves between the two.
const (
	// PasswordIterations is the iteration count new hashes get (OWASP's
	// 2023 figure for PBKDF2-HMAC-SHA256).
	PasswordIterations = 600000
	// MaxPasswordIterations bounds the count a stored hash may ask for,
	// so that an edited store cannot make one check run for minutes.
	MaxPasswordIterations = 100_000_000

	passwordScheme    = "pbkdf2-sha256" // NOSONAR: the name of the hash format
	passwordSaltBytes = 16
	passwordKeyBytes  = 32
)

// ErrPasswordHash is returned when a password cannot be hashed (the
// system's PBKDF2 refuses the parameters, as a FIPS 140-only mode may).
var ErrPasswordHash = errors.New("auth: the password cannot be hashed")

var passwordEncoding = base64.StdEncoding.WithPadding(base64.NoPadding)

// deriveKey is PBKDF2-HMAC-SHA256; a variable so the tests can make it
// fail.
var deriveKey = func(password string, salt []byte, iterations int) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, iterations, passwordKeyBytes)
}

// PasswordHasher hashes and checks passwords. The zero value uses
// PasswordIterations.
type PasswordHasher struct {
	// Iterations is the count new hashes get, and below which NeedsRehash
	// says a stored hash should be made again. 0: PasswordIterations.
	Iterations int
}

func (h PasswordHasher) iterations() int {
	if h.Iterations <= 0 {
		return PasswordIterations
	}
	return min(h.Iterations, MaxPasswordIterations)
}

// Hash returns the PHC string of password, with a new salt from
// crypto/rand.
func (h PasswordHasher) Hash(password string) (string, error) {
	salt := make([]byte, passwordSaltBytes)
	// crypto/rand.Read never returns an error.
	_, _ = rand.Read(salt)
	return h.hashWith(password, salt, h.iterations())
}

func (h PasswordHasher) hashWith(password string, salt []byte, iterations int) (string, error) {
	key, err := deriveKey(password, salt, iterations)
	if err != nil {
		return "", errors.Join(ErrPasswordHash, err)
	}
	return "$" + passwordScheme + "$i=" + strconv.Itoa(iterations) + "$" +
		passwordEncoding.EncodeToString(salt) + "$" + passwordEncoding.EncodeToString(key), nil
}

// Verify reports whether password is the one encoded hashes, comparing in
// constant time. The iteration count is read from encoded, so hashes made
// with an older count keep working. A string that is not such a hash is
// false.
func (h PasswordHasher) Verify(password, encoded string) bool {
	iterations, salt, key, ok := parsePasswordHash(encoded)
	if !ok {
		return false
	}
	got, err := deriveKey(password, salt, iterations)
	return err == nil && subtle.ConstantTimeCompare(got, key) == 1
}

// NeedsRehash reports whether encoded should be made again once the
// password is known (at sign-in): it has fewer iterations than h gives,
// or is not a hash h reads.
func (h PasswordHasher) NeedsRehash(encoded string) bool {
	iterations, _, _, ok := parsePasswordHash(encoded)
	return !ok || iterations < h.iterations()
}

// parsePasswordHash reads a PHC string as Hash writes it. Anything else,
// a count out of range or a key of another length included, is not one.
func parsePasswordHash(encoded string) (int, []byte, []byte, bool) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 5 || parts[0] != "" || parts[1] != passwordScheme {
		return 0, nil, nil, false
	}
	count, found := strings.CutPrefix(parts[2], "i=")
	if !found || count == "" || count[0] == '0' || strings.Trim(count, "0123456789") != "" || len(count) > 9 {
		return 0, nil, nil, false
	}
	// At most nine digits, so it fits an int everywhere.
	iterations, _ := strconv.Atoi(count)
	salt, err := passwordEncoding.Strict().DecodeString(parts[3])
	if err != nil || len(salt) == 0 || iterations > MaxPasswordIterations {
		return 0, nil, nil, false
	}
	key, err := passwordEncoding.Strict().DecodeString(parts[4])
	if err != nil || len(key) != passwordKeyBytes {
		return 0, nil, nil, false
	}
	return iterations, salt, key, true
}
