package probes

import (
	"regexp"
	"strings"

	"github.com/terrylinooo/shieldon.go/internal/glob"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

const (
	// MaxPatternLength is the longest pattern, in bytes.
	MaxPatternLength = 200
	// MinLiteral is the fewest characters besides "*" and "/" a pattern
	// needs.
	MinLiteral = 3
	// MaxStars is the most stars a pattern may hold, the leading "**"
	// apart.
	MaxStars = 8
)

// patternSyntax is what a pattern may look like: "/" or "**/", then
// segments of letters, digits and the characters a URL path takes besides
// "%", an optional trailing "/". PHP's look-ahead (?=.{2,200}\z) is the
// length check in ParsePattern.
var patternSyntax = regexp.MustCompile(`^(?:/|\*\*/)[A-Za-z0-9._~!$&'()*+,;=:@-]+(?:/[A-Za-z0-9._~!$&'()*+,;=:@-]+)*/?$`)

// ProbePattern is one path vulnerability scanners try, as an administrator
// writes it:
//
//   - "/wp-login.php": that path, from the root.
//   - "/wp-admin/": a trailing "/" takes the path and everything below it.
//   - "**/.env": "**/" at the start matches at any depth.
//   - "/*.sql", "**/phpmyadmin*/": "*" stands for any run of characters
//     within one segment, none included; it never spans a "/".
//
// Letter case is ignored. A pattern needs at least MinLiteral characters
// besides "*" and "/", and at most MaxStars stars. No regular expression is
// built from it: a segment with a star is matched by a glob that never
// backtracks, the others by comparing strings.
type ProbePattern struct {
	pattern   string
	anywhere  bool
	directory bool
	segments  []string
	literal   string
}

// ParsePattern parses a pattern. It returns an *InvalidProbePatternError
// when the pattern does not fit the syntax above.
func ParsePattern(pattern string) (ProbePattern, error) {
	lower := phpstr.Lower(phpstr.Trim(pattern))
	if len(lower) < 2 || len(lower) > MaxPatternLength || !patternSyntax.MatchString(lower) {
		return ProbePattern{}, invalidPattern(
			`Probe pattern "%s" must start with "/" or "**/" and hold at most %d characters: letters, digits, "/", "*" and . _ ~ ! $ & ' ( ) + , ; = : @ -.`,
			quote(pattern), MaxPatternLength,
		)
	}
	anywhere := strings.HasPrefix(lower, "**/")
	directory := strings.HasSuffix(lower, "/")
	rest := lower[1:]
	if anywhere {
		rest = lower[3:]
	}
	segments := strings.Split(strings.Trim(rest, "/"), "/")
	for _, segment := range segments {
		if segment == "." || segment == ".." || strings.Contains(segment, "**") {
			return ProbePattern{}, invalidPattern(`Probe pattern "%s" may not hold a "." or ".." segment, nor "**" but at its start.`, lower)
		}
		if strings.HasSuffix(segment, ".") {
			return ProbePattern{}, invalidPattern(`Probe pattern "%s" may not end a segment with a dot: paths are compared without their trailing dots, so it would never match.`, lower)
		}
	}
	if len(strings.NewReplacer("*", "", "/", "").Replace(lower)) < MinLiteral {
		return ProbePattern{}, invalidPattern(`Probe pattern "%s" needs at least %d characters besides "*" and "/", or it would take almost every path.`, lower, MinLiteral)
	}
	stars := strings.Count(lower, "*")
	if anywhere {
		stars -= 2
	}
	if stars > MaxStars {
		return ProbePattern{}, invalidPattern(`Probe pattern "%s" may hold at most %d stars.`, lower, MaxStars)
	}
	p := ProbePattern{pattern: lower, anywhere: anywhere, directory: directory, segments: segments}
	for _, segment := range segments {
		if !strings.Contains(segment, "*") {
			p.literal = segment
			break
		}
	}
	return p, nil
}

// Pattern returns the pattern as written, in lower case.
func (p ProbePattern) Pattern() string { return p.pattern }

// Anywhere reports whether it matches at any depth ("**/" at its start).
func (p ProbePattern) Anywhere() bool { return p.anywhere }

// Directory reports whether it takes everything below its path too (a
// trailing "/").
func (p ProbePattern) Directory() bool { return p.directory }

// Segments returns its segments.
func (p ProbePattern) Segments() []string { return append([]string(nil), p.segments...) }

// Literal returns its first segment without a star, which every path it
// matches has among its segments, and false when each has one.
func (p ProbePattern) Literal() (string, bool) { return p.literal, p.literal != "" }

// Matches reports whether the path of segments (Segments: lower case,
// resolved) is this pattern's.
func (p ProbePattern) Matches(segments []string) bool {
	size := len(p.segments)
	count := len(segments)
	if count < size || (!p.directory && !p.anywhere && count != size) {
		return false
	}
	// Where the pattern's first segment may sit: the root, the one place
	// that ends the path, or (a directory at any depth) anywhere.
	last := count - size
	from, to := 0, 0
	switch {
	case !p.anywhere:
	case !p.directory:
		from, to = last, last
	default:
		to = last
	}
	for start := from; start <= to; start++ {
		if p.matchesAt(segments, start) {
			return true
		}
	}
	return false
}

func (p ProbePattern) matchesAt(segments []string, start int) bool {
	for offset, segment := range p.segments {
		subject := segments[start+offset]
		if strings.Contains(segment, "*") {
			if !glob.Matches(segment, subject) {
				return false
			}
		} else if segment != subject {
			return false
		}
	}
	return true
}

// quote returns the pattern as given, cut short and without control
// characters, to quote in a message.
func quote(pattern string) string {
	clean := []byte(pattern)
	for i, c := range clean {
		if c < 0x20 || c == 0x7f {
			clean[i] = '?'
		}
	}
	if len(clean) > 80 {
		return string(clean[:77]) + "..."
	}
	return string(clean)
}

// IsPatternSyntax reports whether pattern fits the syntax ParsePattern
// takes (PHP ProbePattern::SYNTAX), its length included. It does not
// check the stars and literal characters ParsePattern also counts.
func IsPatternSyntax(pattern string) bool {
	return len(pattern) >= 2 && len(pattern) <= MaxPatternLength && patternSyntax.MatchString(pattern)
}
