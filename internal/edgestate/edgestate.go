// Package edgestate holds the checks and encodings the edge.StateRepository
// implementations share, so every store keeps the same values (PHP
// Storage\EdgeStateValues, marked @internal there).
package edgestate

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"

	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// MaxName is the longest provider name kept, in bytes.
const MaxName = 64

// Chunk is the number of rows read or written per statement.
const Chunk = 500

type nameError struct{}

func (nameError) Error() string {
	return fmt.Sprintf("An edge provider's name must be 1 to %d bytes long to be recorded.", MaxName)
}
func (nameError) Unwrap() error { return edge.ErrInvalidArgument }

// CheckName returns an error wrapping edge.ErrInvalidArgument when name is
// empty or longer than MaxName.
func CheckName(name string) error {
	if name == "" || len(name) > MaxName {
		return nameError{}
	}
	return nil
}

var searchable = regexp.MustCompile(`^[0-9a-f:./]*$`)

// Search returns search as Entries compares it: trimmed and lower case, a
// whole address in its canonical form. ok is false when it holds a
// character no canonical CIDR has, so it matches nothing (LIKE wildcards
// never get through).
func Search(search string) (string, bool) {
	search = phpstr.Lower(phpstr.Trim(search))
	if canonical, ok := ipnet.Canonical(search); ok {
		search = canonical
	}
	return search, searchable.MatchString(search)
}

// EncodeExcluded returns the exclusion counts as a JSON object sorted by
// key ("{}" for none). A reason given twice keeps its last count, as a PHP
// array key does.
func EncodeExcluded(excluded []edge.ExclusionCount) string {
	m := make(map[string]int, len(excluded))
	for _, e := range excluded {
		m[e.Why] = e.Count
	}
	// encoding/json sorts map keys by byte order, as PHP's ksort(SORT_STRING).
	data, _ := json.Marshal(m)
	return string(data)
}

// DecodeExcluded reads what EncodeExcluded wrote, sorted by key, keeping
// only integer counts under non-numeric names; anything else reads as no
// exclusions.
func DecodeExcluded(data string) []edge.ExclusionCount {
	var raw map[string]json.RawMessage
	if nesting(data) > 3 || json.Unmarshal([]byte(data), &raw) != nil {
		return []edge.ExclusionCount{}
	}
	out := []edge.ExclusionCount{}
	for why, value := range raw {
		var count int
		// PHP turns a key such as "0" into an integer key, which is_string()
		// then drops; a count must be a JSON integer.
		if isIntegerKey(why) || !isJSONInteger(value) || json.Unmarshal(value, &count) != nil {
			continue
		}
		out = append(out, edge.ExclusionCount{Why: why, Count: count})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Why < out[j].Why })
	return out
}

// nesting returns how deeply the lists and objects of JSON text nest; PHP
// decodes the exclusions with a depth of 4, which allows three.
func nesting(data string) int {
	depth, deepest, inString, escaped := 0, 0, false, false
	for i := 0; i < len(data); i++ {
		c := data[i]
		switch {
		case escaped:
			escaped = false
		case inString:
			escaped = c == '\\'
			inString = c != '"'
		case c == '"':
			inString = true
		case c == '[' || c == '{':
			depth++
			deepest = max(deepest, depth)
		case c == ']' || c == '}':
			depth--
		}
	}
	return deepest
}

var integerKey = regexp.MustCompile(`^(0|-?[1-9][0-9]*)$`)

// isIntegerKey reports whether PHP stores key as an integer array key.
func isIntegerKey(key string) bool { return integerKey.MatchString(key) }

var jsonInteger = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)

func isJSONInteger(value json.RawMessage) bool { return jsonInteger.Match(value) }

// Diff returns what to delete from stored and what to insert into it to
// make it held, each in the order of its list, without repeats.
func Diff(stored, held []string) (remove, insert []string) {
	return missing(stored, held), missing(held, stored)
}

func missing(from, in []string) []string {
	present := make(map[string]bool, len(in))
	for _, s := range in {
		present[s] = true
	}
	seen := map[string]bool{}
	out := []string{}
	for _, s := range from {
		if !present[s] && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// Sorted sorts each holder list in place, by byte order, and returns
// holders.
func Sorted(holders map[string][]string) map[string][]string {
	for _, names := range holders {
		sort.Strings(names)
	}
	return holders
}
