package glob

import "testing"

func TestMatches(t *testing.T) {
	cases := []struct {
		pattern, subject string
		want             bool
	}{
		{"abc", "abc", true},
		{"abc", "abd", false},
		{"*", "", true},
		{"*", "anything", true},
		{"a*", "abc", true},
		{"a*", "bac", false},
		{"*c", "abc", true},
		{"*c", "abd", false},
		{"a*c", "ac", true},
		{"a*c", "abbbc", true},
		{"ab*bc", "abc", false},
		{"a*b*c", "axbyc", true},
		{"a*b*c", "axyc", false},
		{"a**c", "abc", true},
		{"*.sql", "dump.sql", true},
		{"*.sql", "dump.sql.gz", false},
		{"phpmyadmin*", "phpmyadmin-5.2", true},
		{"*x*", "abc", false},
		{"a*b*b", "ab", false},
	}
	for _, c := range cases {
		if got := Matches(c.pattern, c.subject); got != c.want {
			t.Errorf("Matches(%q, %q) = %v, want %v", c.pattern, c.subject, got, c.want)
		}
	}
}
