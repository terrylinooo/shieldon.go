// Package glob matches strings against patterns where "*" stands for any
// run of characters (PHP Components\Glob, which is @internal there too).
package glob

import "strings"

// Matches reports whether subject matches pattern, where "*" stands for any
// run of characters (none included) and every other byte for itself.
//
// No regular expression is involved, so nothing backtracks: the first and
// last pieces are compared in place, and each piece between the stars is
// looked for once, leftmost first, which is correct for "*" alone. A match
// is at worst O(n·p) for a subject of n bytes and a pattern of p.
func Matches(pattern, subject string) bool {
	pieces := strings.Split(pattern, "*")
	if len(pieces) == 1 {
		return pattern == subject
	}
	first := pieces[0]
	last := pieces[len(pieces)-1]
	end := len(subject) - len(last)
	if end < len(first) || !strings.HasPrefix(subject, first) || !strings.HasSuffix(subject, last) {
		return false
	}
	// The middle pieces must fit between the first piece and the last.
	haystack := subject[:end]
	position := len(first)
	for _, piece := range pieces[1 : len(pieces)-1] {
		if piece == "" {
			continue
		}
		found := strings.Index(haystack[position:], piece)
		if found < 0 {
			return false
		}
		position += found + len(piece)
	}
	return true
}
