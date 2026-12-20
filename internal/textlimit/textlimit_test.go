package textlimit

import (
	"strings"
	"testing"
)

// PHP TruncateTest: "truncates to a number of characters, not bytes"
func TestTruncatesToANumberOfCharactersNotBytes(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"short", "short"},
		{strings.Repeat("封", 10), strings.Repeat("封", 10)},
		{strings.Repeat("封", 11), strings.Repeat("封", 9) + "…"},
		{strings.Repeat("a", 11), strings.Repeat("a", 9) + "…"},
	} {
		if got := Truncate(c.text, 10, false); got != c.want {
			t.Errorf("truncate(%q) = %q, want %q", c.text, got, c.want)
		}
	}
}

// PHP TruncateTest: "counts characters outside the BMP twice in UTF-16 mode"
func TestTruncateCountsCharactersOutsideTheBMPTwiceInUTF16Mode(t *testing.T) {
	fire := func(n int) string { return strings.Repeat("🔥", n) }
	for _, c := range []struct {
		text  string
		utf16 bool
		want  string
	}{
		{fire(10), false, fire(10)},
		{fire(5), true, fire(5)},
		{fire(6), true, fire(4) + "…"},
		{"a" + fire(5), true, "a" + fire(4) + "…"},
	} {
		if got := Truncate(c.text, 10, c.utf16); got != c.want {
			t.Errorf("truncate(%q, %v) = %q, want %q", c.text, c.utf16, got, c.want)
		}
	}
}

// PHP TruncateTest: "truncates text that is not UTF-8 by bytes"
func TestTruncatesTextThatIsNotUTF8ByBytes(t *testing.T) {
	ff := func(n int) string { return strings.Repeat("\xFF", n) }
	for _, c := range []struct {
		text  string
		limit int
		want  string
	}{
		{ff(11), 10, ff(7) + "..."},
		{ff(10), 10, ff(10)},
		{ff(5), 2, "..."},
	} {
		if got := Truncate(c.text, c.limit, false); got != c.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", c.text, c.limit, got, c.want)
		}
	}
}
