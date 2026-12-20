package captcha

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
)

// randomBytes returns n bytes from crypto/rand (PHP random_bytes). Since
// Go 1.24, crypto/rand.Read never returns an error: it crashes the program
// when the system's generator fails.
func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

// randomHex returns n random bytes in lower-case hex (PHP
// bin2hex(random_bytes(n))).
func randomHex(n int) string {
	return hex.EncodeToString(randomBytes(n))
}

// randomInt returns a uniformly distributed integer from min to max, both
// included, from crypto/rand (PHP random_int). max must not be below min.
// It rejects the top of the 64-bit range that would bias the result.
func randomInt(min, max int) int {
	span := uint64(max-min) + 1
	limit := ^uint64(0) - ^uint64(0)%span
	var b [8]byte
	for {
		_, _ = rand.Read(b[:])
		if v := binary.LittleEndian.Uint64(b[:]); v < limit {
			return min + int(v%span)
		}
	}
}
