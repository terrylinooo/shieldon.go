// Package phpstr holds the byte-level string helpers that reproduce PHP's
// trim(), strtolower() and strtoupper(), shared by the packages that parse
// settings, and the invalid UTF-8 handling of htmlspecialchars()
// (ENT_SUBSTITUTE), shared by the logs and the CAPTCHA markup.
// Go's strings.TrimSpace, strings.ToLower and strings.ToUpper follow Unicode, which accepts
// input PHP rejects (U+00A0, U+0085, \f, the Kelvin sign) and rejects
// input PHP accepts (a trailing NUL).
package phpstr

import "strings"

// TrimSet is the set of characters PHP's trim() strips by default.
const TrimSet = " \t\n\r\x00\x0b"

// Trim strips what PHP's trim() strips, and nothing else.
func Trim(s string) string { return strings.Trim(s, TrimSet) }

// Lower lower-cases ASCII letters only, as PHP's strtolower() does.
func Lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// Upper upper-cases ASCII letters only, as PHP's strtoupper() does.
func Upper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'a' <= c && c <= 'z' {
			b[i] = c - ('a' - 'A')
		}
	}
	return string(b)
}
