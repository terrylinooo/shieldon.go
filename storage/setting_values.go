package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The SettingsRepository implementations share these checks and this
// encoding (PHP SettingValues). Values are stored as JSON the way PHP's
// json_encode(JSON_PRESERVE_ZERO_FRACTION | JSON_UNESCAPED_SLASHES |
// JSON_UNESCAPED_UNICODE) writes them, so a store shared with the PHP
// version reads the same. Zero fractions are kept, so 1.0 reads back as a
// float64, and an integer reads back as an int. Public API for store
// implementations.

var settingKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,190}$`)

// MaxSettingDepth is how deeply a setting's lists and maps may nest.
const MaxSettingDepth = 32

// CheckSettingKey returns an error wrapping ErrInvalidArgument when key is
// not a letter followed by up to 190 of [A-Za-z0-9_.-].
func CheckSettingKey(key string) error {
	if !settingKey.MatchString(key) {
		return invalid(`A setting key must be a letter followed by up to 190 of [A-Za-z0-9_.-], "%s" given.`, key)
	}
	return nil
}

// EncodedSetting is one setting of a Put call, its value as JSON.
type EncodedSetting struct {
	Key  string
	JSON string
}

// EncodeSettings checks every key and value of a Put call and returns
// their JSON, sorted by key. It returns an error wrapping
// ErrInvalidArgument for the first key (in byte order) whose key or value
// is not valid. Values are nil, booleans, integers, floats, strings, and
// slices, arrays and string-keyed maps of those.
func EncodeSettings(values map[string]any) ([]EncodedSetting, error) {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	encoded := make([]EncodedSetting, 0, len(keys))
	for _, key := range keys {
		if err := CheckSettingKey(key); err != nil {
			return nil, err
		}
		var buf strings.Builder
		if err := encodeSetting(&buf, key, reflect.ValueOf(values[key]), 0); err != nil {
			return nil, err
		}
		encoded = append(encoded, EncodedSetting{Key: key, JSON: buf.String()})
	}
	return encoded, nil
}

func encodeSetting(buf *strings.Builder, key string, v reflect.Value, depth int) error {
	if depth > MaxSettingDepth {
		return invalid(`Setting "%s" is nested too deeply.`, key)
	}
	if !v.IsValid() {
		buf.WriteString("null")
		return nil
	}
	switch v.Kind() {
	case reflect.Bool:
		buf.WriteString(strconv.FormatBool(v.Bool()))
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		buf.WriteString(strconv.FormatInt(v.Int(), 10))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		buf.WriteString(strconv.FormatUint(v.Uint(), 10))
	case reflect.Float32, reflect.Float64:
		f := v.Float()
		if math.IsInf(f, 0) || math.IsNaN(f) {
			return invalid(`Setting "%s" must be a finite number.`, key)
		}
		buf.WriteString(phpFloat(f))
	case reflect.String:
		s := v.String()
		if !utf8.ValidString(s) {
			return invalid(`Setting "%s" cannot be stored: Malformed UTF-8 characters, possibly incorrectly encoded.`, key)
		}
		writeJSONString(buf, s)
	case reflect.Slice, reflect.Array:
		buf.WriteByte('[')
		for i := range v.Len() {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := encodeSetting(buf, key, v.Index(i), depth+1); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case reflect.Map:
		if v.Type().Key().Kind() != reflect.String {
			return notStorable(key, v)
		}
		names := make([]string, 0, v.Len())
		for _, k := range v.MapKeys() {
			names = append(names, k.String())
		}
		sort.Strings(names)
		buf.WriteByte('{')
		for i, name := range names {
			if i > 0 {
				buf.WriteByte(',')
			}
			if !utf8.ValidString(name) {
				return invalid(`Setting "%s" cannot be stored: Malformed UTF-8 characters, possibly incorrectly encoded.`, key)
			}
			writeJSONString(buf, name)
			buf.WriteByte(':')
			if err := encodeSetting(buf, key, v.MapIndex(reflect.ValueOf(name).Convert(v.Type().Key())), depth+1); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	case reflect.Interface:
		return encodeSetting(buf, key, v.Elem(), depth)
	default:
		return notStorable(key, v)
	}
	return nil
}

func notStorable(key string, v reflect.Value) error {
	return invalid(`Setting "%s" must be null, a scalar or an array, %s given.`, key, v.Type())
}

// writeJSONString writes s as PHP's json_encode with JSON_UNESCAPED_SLASHES
// and JSON_UNESCAPED_UNICODE does: only the quote, the backslash, control
// characters and U+2028 / U+2029 are escaped.
func writeJSONString(buf *strings.Builder, s string) {
	buf.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			buf.WriteString(`\"`)
		case '\\':
			buf.WriteString(`\\`)
		case '\b':
			buf.WriteString(`\b`)
		case '\f':
			buf.WriteString(`\f`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		case '\u2028', '\u2029':
			fmt.Fprintf(buf, `\u%04x`, r)
		default:
			if r < 0x20 {
				fmt.Fprintf(buf, `\u%04x`, r)
			} else {
				buf.WriteRune(r)
			}
		}
	}
	buf.WriteByte('"')
}

// phpFloat writes f as PHP's json_encode does with serialize_precision -1
// and JSON_PRESERVE_ZERO_FRACTION: the shortest digits that read back as
// f, in fixed notation unless the decimal exponent is below -4 or above
// 16 ("1.0e-5", "1.0e+17"), and always with a fraction.
func phpFloat(f float64) string {
	sign := ""
	if math.Signbit(f) {
		sign = "-"
		f = -f
	}
	mantissa, exp, _ := strings.Cut(strconv.FormatFloat(f, 'e', -1, 64), "e")
	digits := strings.Replace(mantissa, ".", "", 1)
	e, _ := strconv.Atoi(exp)
	decpt := e + 1
	if decpt < -3 || decpt > 17 {
		frac := digits[1:]
		if frac == "" {
			frac = "0"
		}
		expSign := "+"
		if e < 0 {
			expSign = "-"
			e = -e
		}
		return fmt.Sprintf("%s%s.%se%s%d", sign, digits[:1], frac, expSign, e)
	}
	switch {
	case decpt <= 0:
		return sign + "0." + strings.Repeat("0", -decpt) + digits
	case len(digits) <= decpt:
		return sign + digits + strings.Repeat("0", decpt-len(digits)) + ".0"
	default:
		return sign + digits[:decpt] + "." + digits[decpt:]
	}
}

// DecodeSetting reads a stored value: integers as int, other numbers as
// float64, lists as []any, objects as map[string]any. A value that is not
// valid JSON, or nests more than MaxSettingDepth lists or maps, reads as
// nil, as PHP's json_decode(depth: MaxSettingDepth + 1) returns null for
// it. (A value nested exactly one level deeper is still written, as PHP
// writes it, and reads back as nil.)
func DecodeSetting(data string) any {
	if !json.Valid([]byte(data)) {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(data)))
	dec.UseNumber()
	var v any
	// The data is valid JSON, so it decodes.
	_ = dec.Decode(&v)
	value, ok := settingValue(v, 0)
	if !ok {
		return nil
	}
	return value
}

func settingValue(v any, depth int) (any, bool) {
	switch t := v.(type) {
	case json.Number:
		if i, err := strconv.ParseInt(string(t), 10, 0); err == nil {
			return int(i), true
		}
		f, _ := strconv.ParseFloat(string(t), 64)
		return f, true
	case []any:
		if depth >= MaxSettingDepth {
			return nil, false
		}
		for i, item := range t {
			value, ok := settingValue(item, depth+1)
			if !ok {
				return nil, false
			}
			t[i] = value
		}
		return t, true
	case map[string]any:
		if depth >= MaxSettingDepth {
			return nil, false
		}
		for k, item := range t {
			value, ok := settingValue(item, depth+1)
			if !ok {
				return nil, false
			}
			t[k] = value
		}
		return t, true
	default:
		return v, true
	}
}
