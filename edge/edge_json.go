package edge

import (
	"encoding/json"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The JSON the edge providers speak (PHP EdgeJson), decoded as PHP's
// json_decode() would: numbers kept as written (json.Number), so that an
// integer is told from a float as PHP's is_int() does, and a body that is
// not valid UTF-8 is no JSON at all.

// decodeJSON returns the value of body, or false when body is not JSON.
func decodeJSON(body string) (any, bool) {
	if !utf8.ValidString(body) {
		return nil, false
	}
	decoder := json.NewDecoder(strings.NewReader(body))
	decoder.UseNumber()
	var v any
	if decoder.Decode(&v) != nil {
		return nil, false
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, false
	}
	return v, true
}

// isArray reports whether v decoded as a PHP array: an object or a list.
func isArray(v any) bool {
	switch v.(type) {
	case map[string]any, []any:
		return true
	}
	return false
}

// dig returns the value at keys in a decoded answer, or nil (PHP
// EdgeJson::dig).
func dig(v any, keys ...string) any {
	for _, key := range keys {
		object, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = object[key]
	}
	return v
}

// values returns the items of a decoded PHP array: a list's in order, an
// object's by key.
func values(v any) []any {
	switch v := v.(type) {
	case []any:
		return v
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		out := make([]any, len(keys))
		for i, key := range keys {
			out[i] = v[key]
		}
		return out
	}
	return nil
}

// stringList returns the strings of a JSON list, or false when v is not a
// list of strings (PHP EdgeJson::strings).
func stringList(v any) ([]string, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, len(list))
	for i, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, false
		}
		out[i] = s
	}
	return out, true
}

// jsonInt returns v as an integer when PHP's json_decode() makes it one:
// a JSON number without a fraction or an exponent, within 64 bits.
func jsonInt(v any) (int64, bool) {
	n, ok := v.(json.Number)
	if !ok || strings.ContainsAny(string(n), ".eE") {
		return 0, false
	}
	i, err := strconv.ParseInt(string(n), 10, 64)
	return i, err == nil
}

// stringOr returns v when it is a string, fallback otherwise.
func stringOr(v any, fallback string) string {
	if s, ok := v.(string); ok {
		return s
	}
	return fallback
}

// field is one member of an object, for an object written in its order.
type field struct {
	key   string
	value any
}

// object is a JSON object written in the order of its fields, as PHP
// writes an array; a map is written by key.
type object []field

// encodeJSON writes v as PHP's json_encode($v, JSON_UNESCAPED_SLASHES)
// does (PHP EdgeJson::encode): every character outside ASCII as \u
// escapes, slashes and HTML characters as they are. It takes the values
// decodeJSON returns, objects, strings, string slices, ints and bools;
// anything else is written as null.
func encodeJSON(v any) string {
	var b strings.Builder
	writeJSON(&b, v)
	return b.String()
}

func writeJSON(b *strings.Builder, v any) {
	switch v := v.(type) {
	case object:
		b.WriteByte('{')
		for i, f := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			writeString(b, f.key)
			b.WriteByte(':')
			writeJSON(b, f.value)
		}
		b.WriteByte('}')
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		fields := make(object, len(keys))
		for i, key := range keys {
			fields[i] = field{key, v[key]}
		}
		writeJSON(b, fields)
	case []any:
		b.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			writeJSON(b, item)
		}
		b.WriteByte(']')
	case []string:
		items := make([]any, len(v))
		for i, s := range v {
			items[i] = s
		}
		writeJSON(b, items)
	case string:
		writeString(b, v)
	case json.Number:
		b.WriteString(string(v))
	case int:
		b.WriteString(strconv.Itoa(v))
	case int64:
		b.WriteString(strconv.FormatInt(v, 10))
	case bool:
		b.WriteString(strconv.FormatBool(v))
	default:
		b.WriteString("null")
	}
}

const hexDigits = "0123456789abcdef"

func writeString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r > 0x7F:
			// PHP writes every character outside ASCII as \u escapes,
			// a character outside the BMP as a surrogate pair.
			if r > 0xFFFF {
				r -= 0x10000
				writeUnit(b, 0xD800+(r>>10))
				r = 0xDC00 + (r & 0x3FF)
			}
			writeUnit(b, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
}

func writeUnit(b *strings.Builder, u rune) {
	b.WriteString(`\u`)
	for shift := 12; shift >= 0; shift -= 4 {
		b.WriteByte(hexDigits[(u>>shift)&0xF])
	}
}
