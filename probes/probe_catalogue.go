package probes

import (
	"regexp"
	"sort"
	"strings"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

const (
	// CustomGroup is the group of the administrator's own patterns.
	CustomGroup = "custom"
	// MaxPatterns is the most patterns a catalogue holds, its exceptions
	// apart.
	MaxPatterns = 5000
	// MaxPath is the longest path compared, in bytes.
	MaxPath = 8192
)

// groupName is what a group's name may look like.
var groupName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// ProbeGroup is one named group of patterns.
type ProbeGroup struct {
	Name     string
	Patterns []string
}

type patternIndex struct {
	byLiteral map[string][]int
	wild      []int
}

// ProbeCatalogue is the paths vulnerability scanners try, in named groups,
// and the exceptions an administrator made, compiled once for
// checks.ProbeRule.
//
// A path is a probe when a pattern of a group matches it and no exception
// does. Paths are compared as Segments reads them: decoded once and
// resolved, a "\" read as "/" (as IIS does) and resolved again, each
// segment cut at a NUL byte, without trailing dots and spaces (as Windows
// does), in lower case. So "/%2eenv", "//.env", "/x/../.env", "/.ENV",
// "/.env." and "/.env%00.txt" are all "/.env".
//
// Each pattern is indexed by a segment of it without a star: a path is
// compared only with the patterns whose segment it has, and with those
// that have none. A path longer than MaxPath bytes is not compared.
type ProbeCatalogue struct {
	patterns       []ProbePattern
	groups         []string
	index          patternIndex
	exceptions     []ProbePattern
	exceptionIndex patternIndex
}

// NewProbeCatalogue compiles groups, tried in their order, and exceptions,
// the patterns of the paths that are never probes. It returns an
// *InvalidProbePatternError when a group's name or a pattern does not fit,
// or there are more than MaxPatterns (InExceptions for an exception's).
func NewProbeCatalogue(groups []ProbeGroup, exceptions []string) (*ProbeCatalogue, error) {
	var patterns []ProbePattern
	var names []string
	for _, group := range groups {
		if !groupName.MatchString(group.Name) {
			return nil, invalidPattern(`"%s" is not a probe group name: use lower case letters, digits and "_", starting with a letter.`, group.Name)
		}
		for _, pattern := range group.Patterns {
			parsed, err := ParsePattern(pattern)
			if err != nil {
				return nil, err
			}
			patterns = append(patterns, parsed)
			names = append(names, group.Name)
		}
	}
	if len(patterns) > MaxPatterns {
		return nil, invalidPattern("A probe catalogue holds at most %d patterns, %d given.", MaxPatterns, len(patterns))
	}
	var excepted []ProbePattern
	for _, pattern := range exceptions {
		parsed, err := ParsePattern(pattern)
		if err != nil {
			e := err.(*InvalidProbePatternError)
			e.InExceptions = true
			return nil, e
		}
		excepted = append(excepted, parsed)
	}
	if len(excepted) > MaxPatterns {
		e := invalidPattern("A probe catalogue holds at most %d exceptions, %d given.", MaxPatterns, len(excepted))
		e.InExceptions = true
		return nil, e
	}
	return &ProbeCatalogue{
		patterns:       patterns,
		groups:         names,
		index:          indexOf(patterns),
		exceptions:     excepted,
		exceptionIndex: indexOf(excepted),
	}, nil
}

// Find returns what the catalogue says of a path (decoded and resolved, as
// Visitor.NormalizedPath holds it): false when no pattern matches it, else
// the first pattern that does (in the order of the groups), with the
// exception that lets it through, if any.
func (c *ProbeCatalogue) Find(path string) (ProbeMatch, bool) {
	segments, ok := Segments(path)
	if !ok || len(segments) == 0 {
		return ProbeMatch{}, false
	}
	found, ok := first(c.patterns, c.index, segments)
	if !ok {
		return ProbeMatch{}, false
	}
	match := ProbeMatch{
		Path:    "/" + strings.Join(segments, "/"),
		Group:   c.groups[found],
		Pattern: c.patterns[found].pattern,
	}
	if exception, ok := first(c.exceptions, c.exceptionIndex, segments); ok {
		match.Exception = c.exceptions[exception].pattern
	}
	return match, true
}

// IsProbe reports whether a request for path is a probe: a pattern matches
// it, and no exception does.
func (c *ProbeCatalogue) IsProbe(path string) bool {
	match, ok := c.Find(path)
	return ok && match.IsProbe()
}

// Count returns the number of patterns, the exceptions apart.
func (c *ProbeCatalogue) Count() int { return len(c.patterns) }

// Segments returns a decoded, resolved path as the patterns read it (see
// ProbeCatalogue), by segment; false when it is longer than MaxPath bytes.
func Segments(path string) ([]string, bool) {
	if len(path) > MaxPath {
		return nil, false
	}
	segments := []string{}
	for _, segment := range strings.Split(strings.ReplaceAll(path, `\`, "/"), "/") {
		if nul := strings.IndexByte(segment, 0); nul >= 0 {
			segment = segment[:nul]
		}
		if segment == ".." {
			if len(segments) > 0 {
				segments = segments[:len(segments)-1]
			}
			continue
		}
		segment = strings.TrimRight(phpstr.Lower(segment), ". ")
		if segment != "" {
			segments = append(segments, segment)
		}
	}
	return segments, true
}

// indexOf returns the patterns by their literal segment, and those without
// one.
func indexOf(patterns []ProbePattern) patternIndex {
	index := patternIndex{byLiteral: map[string][]int{}}
	for number, pattern := range patterns {
		if literal, ok := pattern.Literal(); ok {
			index.byLiteral[literal] = append(index.byLiteral[literal], number)
		} else {
			index.wild = append(index.wild, number)
		}
	}
	return index
}

// first returns the index of the first pattern that matches segments.
func first(patterns []ProbePattern, index patternIndex, segments []string) (int, bool) {
	candidates := append([]int(nil), index.wild...)
	seen := map[string]bool{}
	for _, segment := range segments {
		if seen[segment] {
			continue
		}
		seen[segment] = true
		candidates = append(candidates, index.byLiteral[segment]...)
	}
	sort.Ints(candidates)
	for _, number := range candidates {
		if patterns[number].Matches(segments) {
			return number, true
		}
	}
	return 0, false
}

// IsGroupName reports whether name may name a group of patterns (PHP
// ProbeCatalogue::GROUP_NAME): lower case letters, digits and "_",
// starting with a letter, at most 32 characters.
func IsGroupName(name string) bool { return groupName.MatchString(name) }
