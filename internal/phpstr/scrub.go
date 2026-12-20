package phpstr

import "strings"

// Scrub replaces each invalid UTF-8 sequence of s with U+FFFD, sequence for
// sequence as PHP's htmlspecialchars(ENT_SUBSTITUTE) does: the decoder is
// php_next_utf8_char() of ext/standard/html.c, which rejects overlong
// forms, surrogates and code points above U+10FFFF, and decides how many
// bytes one failure spans by the bytes that follow the lead byte.
func Scrub(s string) string {
	var b strings.Builder
	for pos := 0; pos < len(s); {
		width, ok := nextUTF8(s, pos)
		if ok {
			b.WriteString(s[pos : pos+width])
		} else {
			b.WriteString("\uFFFD")
		}
		pos += width
	}
	return b.String()
}

func utf8Lead(c byte) bool  { return c < 0x80 || (c >= 0xC2 && c <= 0xF4) }
func utf8Trail(c byte) bool { return c >= 0x80 && c <= 0xBF }

// nextUTF8 returns the width of the character or the failure at pos, and
// whether it is a valid character.
func nextUTF8(s string, pos int) (int, bool) {
	c := s[pos]
	avail := len(s) - pos
	switch {
	case c < 0x80:
		return 1, true
	case c < 0xC2:
		return 1, false
	case c < 0xE0:
		if avail < 2 {
			return 1, false
		}
		if !utf8Trail(s[pos+1]) {
			if utf8Lead(s[pos+1]) {
				return 1, false
			}
			return 2, false
		}
		// c >= 0xC2, so the code point is at least 0x80.
		return 2, true
	case c < 0xF0:
		if avail < 3 || !utf8Trail(s[pos+1]) || !utf8Trail(s[pos+2]) {
			return failureWidth(s, pos, 3), false
		}
		r := rune(c&0x0F)<<12 | rune(s[pos+1]&0x3F)<<6 | rune(s[pos+2]&0x3F)
		if r < 0x800 || (r >= 0xD800 && r <= 0xDFFF) {
			return 3, false
		}
		return 3, true
	case c < 0xF5:
		if avail < 4 || !utf8Trail(s[pos+1]) || !utf8Trail(s[pos+2]) || !utf8Trail(s[pos+3]) {
			return failureWidth(s, pos, 4), false
		}
		r := rune(c&0x07)<<18 | rune(s[pos+1]&0x3F)<<12 | rune(s[pos+2]&0x3F)<<6 | rune(s[pos+3]&0x3F)
		if r < 0x10000 || r > 0x10FFFF {
			return 4, false
		}
		return 4, true
	default:
		return 1, false
	}
}

// failureWidth is how far a broken n-byte sequence at pos reaches: up to
// the first byte that is missing or could start a character, at most n.
func failureWidth(s string, pos, n int) int {
	for i := 1; i < n; i++ {
		if pos+i >= len(s) || utf8Lead(s[pos+i]) {
			return i
		}
	}
	return n
}
