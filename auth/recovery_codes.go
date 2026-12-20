package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// RecoveryCodeCount is how many recovery codes GenerateRecoveryCodes makes
// by default.
const RecoveryCodeCount = 10

// recoveryAlphabet has no look-alikes (no i, l, o, 0, 1).
const recoveryAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

// GenerateRecoveryCodes returns count single-use codes that stand in for a
// lost authenticator: shown once, kept only as SHA-256 hashes. Each is 10
// characters from an alphabet without look-alikes (about 49 bits), drawn
// from crypto/rand and written "abcde-fghjk"; a slow hash adds nothing at
// that length.
func GenerateRecoveryCodes(count int) []string {
	codes := make([]string, 0, max(count, 0))
	for len(codes) < count {
		code := make([]byte, 0, 11)
		for len(code) < 11 {
			if len(code) == 5 {
				code = append(code, '-')
			}
			code = append(code, recoveryAlphabet[randomIndex(len(recoveryAlphabet))])
		}
		codes = append(codes, string(code))
	}
	return codes
}

// randomIndex returns a uniform random integer in [0, n), n <= 256, by
// rejection sampling over crypto/rand bytes.
func randomIndex(n int) int {
	limit := 256 - 256%n
	var b [1]byte
	for {
		// crypto/rand.Read never returns an error.
		_, _ = rand.Read(b[:])
		if int(b[0]) < limit {
			return int(b[0]) % n
		}
	}
}

// HashRecoveryCode returns the hash to store: the SHA-256 hex of the code
// without case, spaces or dashes.
func HashRecoveryCode(code string) string {
	normalized := phpstr.Lower(strings.NewReplacer(" ", "", "-", "").Replace(code))
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// HashRecoveryCodes hashes every code.
func HashRecoveryCodes(codes []string) []string {
	hashes := make([]string, len(codes))
	for i, code := range codes {
		hashes[i] = HashRecoveryCode(code)
	}
	return hashes
}

// RedeemRecoveryCode returns the hashes left once code is used, and false
// when code is not one of them. Hashes are compared in constant time.
func RedeemRecoveryCode(hashes []string, code string) ([]string, bool) {
	given := []byte(HashRecoveryCode(code))
	left := []string{}
	found := false
	for _, hash := range hashes {
		if !found && subtle.ConstantTimeCompare([]byte(hash), given) == 1 {
			found = true
			continue
		}
		left = append(left, hash)
	}
	if !found {
		return nil, false
	}
	return left, true
}
