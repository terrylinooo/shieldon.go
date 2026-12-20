package honeypot

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"time"

	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

const (
	// TrapFileVersion is the version of the trap file format.
	TrapFileVersion = 1
	// MaxTraps is the most traps a file holds.
	MaxTraps = 500
	// MaxDepth is how deep the JSON may nest, as PHP's json_decode() counts
	// arrays and objects: the file needs 3.
	MaxDepth = 8
)

// generatedAt is an ISO 8601 date and time with its offset, as ToJSON writes
// it. Relative words ("now") are refused, as the Vite plugin refuses them.
var generatedAt = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$`)

// atom is PHP's DATE_ATOM.
const atom = "2006-01-02T15:04:05-07:00"

// TrapSet is the decoy URLs of one site, as the trap file holds them:
//
//	{
//	    "version": 1,
//	    "generated_at": "2026-12-13T08:00:00+00:00",
//	    "traps": [
//	        {"path": "/api/v2/payments/apple-pay/validate-merchant/7f3a9c2e", "family": "apple-pay", "name": "paymentsApplePayValidateMerchant"}
//	    ]
//	}
//
// A request matches a trap when either reading of its path (the router's
// or the resolved one) is the trap's path, without regard to letter case,
// whatever the method. Each request costs two map lookups.
type TrapSet struct {
	traps       []Trap
	byKey       map[string]Trap
	generatedAt time.Time
}

// NewTrapSet returns the set of traps, made at generatedAt. It returns an
// *InvalidTrapFileError when a trap does not fit (NewTrap), there is no
// trap, too many, or two with the same path.
func NewTrapSet(traps []Trap, generatedAt time.Time) (*TrapSet, error) {
	byKey := make(map[string]Trap, len(traps))
	list := make([]Trap, 0, len(traps))
	for _, trap := range traps {
		if _, err := NewTrap(trap.Path, trap.Family, trap.Name); err != nil {
			return nil, err
		}
		if _, ok := byKey[trap.Key()]; ok {
			return nil, invalidTrapFile(`The trap "%s" is listed twice.`, trap.Path)
		}
		byKey[trap.Key()] = trap
		list = append(list, trap)
	}
	if len(list) == 0 || len(list) > MaxTraps {
		return nil, invalidTrapFile("A trap file holds from 1 to %d traps, %d given.", MaxTraps, len(list))
	}
	return &TrapSet{traps: list, byKey: byKey, generatedAt: generatedAt}, nil
}

// Traps returns the traps, in their order.
func (s *TrapSet) Traps() []Trap { return append([]Trap(nil), s.traps...) }

// GeneratedAt returns when the traps were made, in the offset they were
// written with.
func (s *TrapSet) GeneratedAt() time.Time { return s.generatedAt }

// Match returns the trap the visitor asked for.
func (s *TrapSet) Match(visitor *inspection.Visitor) (Trap, bool) {
	if trap, ok := s.byKey[phpstr.Lower(visitor.RouterPath())]; ok {
		return trap, true
	}
	trap, ok := s.byKey[phpstr.Lower(visitor.NormalizedPath())]
	return trap, ok
}

// Has reports whether path is one of the traps, without regard to letter
// case.
func (s *TrapSet) Has(path string) bool {
	_, ok := s.byKey[phpstr.Lower(path)]
	return ok
}

// TrapSetFromJSON reads a trap file. It returns an *InvalidTrapFileError
// when the JSON is not a trap file of this version.
func TrapSetFromJSON(data []byte) (*TrapSet, error) {
	decoded, err := decodeJSON(data)
	if err != nil {
		return nil, invalidTrapFile("The trap file is not valid JSON: %s", err.Error())
	}
	object, _ := decoded.(map[string]any)
	// 1.0 is 1 to JavaScript, so the Vite plugin reads it: read it too.
	version, _ := object["version"].(json.Number)
	if f, err := version.Float64(); object == nil || err != nil || f != TrapFileVersion {
		return nil, invalidTrapFile(`The trap file must be an object with "version": %d.`, TrapFileVersion)
	}
	text, _ := object["generated_at"].(string)
	var at time.Time
	if generatedAt.MatchString(text) {
		at, err = time.Parse(time.RFC3339Nano, text)
	}
	if at.IsZero() || err != nil {
		return nil, invalidTrapFile(`The trap file needs "generated_at", a date and time such as "2026-12-13T08:00:00+00:00".`)
	}
	list, ok := object["traps"].([]any)
	if empty, isObject := object["traps"].(map[string]any); isObject && len(empty) == 0 {
		// PHP decodes {} as an empty array, which is a list.
		list, ok = []any{}, true
	}
	if !ok {
		return nil, invalidTrapFile(`The trap file needs "traps", a list.`)
	}
	traps := make([]Trap, 0, len(list))
	for index, entry := range list {
		fields, _ := entry.(map[string]any)
		path, ok1 := fields["path"].(string)
		family, ok2 := fields["family"].(string)
		name, ok3 := fields["name"].(string)
		if !ok1 || !ok2 || !ok3 {
			return nil, invalidTrapFile(`Trap %d needs a "path", a "family" and a "name", each a string.`, index+1)
		}
		trap, err := NewTrap(path, family, name)
		if err != nil {
			return nil, err
		}
		traps = append(traps, trap)
	}
	return NewTrapSet(traps, at)
}

// ToJSON returns the trap file: indented with four spaces, slashes not
// escaped, a newline at the end (PHP JSON_PRETTY_PRINT |
// JSON_UNESCAPED_SLASHES).
func (s *TrapSet) ToJSON() []byte {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "    ")
	_ = encoder.Encode(struct {
		Version     int    `json:"version"`
		GeneratedAt string `json:"generated_at"`
		Traps       []Trap `json:"traps"`
	}{TrapFileVersion, s.generatedAt.Format(atom), s.traps})
	return b.Bytes()
}

// decodeJSON decodes one JSON document as PHP's json_decode() with a depth
// of MaxDepth would: numbers kept as json.Number, nothing but white space
// after the value, at most MaxDepth nested arrays and objects. Its errors
// are PHP's json_last_error_msg() for the two cases.
func decodeJSON(data []byte) (any, error) {
	if depth(data) > MaxDepth {
		return nil, errors.New("Maximum stack depth exceeded")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	err := decoder.Decode(&value)
	if _, trailing := decoder.Token(); err != nil || trailing != io.EOF {
		return nil, errors.New("Syntax error")
	}
	return value, nil
}

// depth returns the deepest nesting of arrays and objects, outside strings.
func depth(data []byte) int {
	deepest, current := 0, 0
	inString, escaped := false, false
	for _, c := range data {
		switch {
		case inString:
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
		case c == '"':
			inString = true
		case c == '[' || c == '{':
			current++
			deepest = max(deepest, current)
		case c == ']' || c == '}':
			current--
		}
	}
	return deepest
}

// Load returns the set itself, so a TrapSet serves wherever a TrapFile
// does (checks.TrapSource).
func (s *TrapSet) Load() *TrapSet { return s }
