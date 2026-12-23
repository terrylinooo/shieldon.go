package panel

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// schemaDoc checks values against the schemas of openapi.json with the
// subset of JSON Schema 2020-12 the contract uses (README "Schemas"; PHP
// tests/Laravel/Fixtures/JsonSchemaSubset.php): $ref, anyOf, type, enum,
// format date-time, properties, required, additionalProperties, items,
// minimum, maximum, minItems, maxItems, maxLength and pattern. Values are
// decoded with json.Number, so an integer is told from a number with a
// fraction.
type schemaDoc struct{ root map[string]any }

func (d schemaDoc) resolve(schema map[string]any) map[string]any {
	for seen := 0; ; seen++ {
		ref, ok := schema["$ref"].(string)
		if !ok || seen > 20 {
			return schema
		}
		var node any = d.root
		for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
			node = node.(map[string]any)[part]
		}
		schema = node.(map[string]any)
	}
}

func asSchema(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func (d schemaDoc) errors(value any, schema map[string]any, at string) []string {
	schema = d.resolve(schema)
	if anyOf, ok := schema["anyOf"].([]any); ok {
		fits := slices.ContainsFunc(anyOf, func(s any) bool { return len(d.errors(value, asSchema(s), at)) == 0 })
		if !fits {
			return []string{fmt.Sprintf("%s: %s fits none of anyOf", at, show(value))}
		}
	}
	if types, ok := schema["type"]; ok {
		var list []string
		switch t := types.(type) {
		case string:
			list = []string{t}
		case []any:
			for _, item := range t {
				list = append(list, item.(string))
			}
		}
		kind := jsonKind(value)
		if !slices.Contains(list, kind) && !(kind == "integer" && slices.Contains(list, "number")) {
			return []string{fmt.Sprintf("%s: %s is not %s", at, kind, strings.Join(list, "|"))}
		}
	}
	var errs []string
	if enum, ok := schema["enum"].([]any); ok && !slices.ContainsFunc(enum, func(e any) bool { return match(value, e, "") == "" && jsonKind(e) == jsonKind(value) }) {
		errs = append(errs, fmt.Sprintf("%s: %s is not one of the enum", at, show(value)))
	}
	if s, ok := value.(string); ok {
		if schema["format"] == "date-time" {
			if parsed, err := time.Parse("2006-01-02T15:04:05-07:00", s); err != nil || parsed.UTC().Format("2006-01-02T15:04:05+00:00") != s {
				errs = append(errs, fmt.Sprintf("%s: %q is not the contract's date-time", at, s))
			}
		}
		if limit, ok := schema["maxLength"].(json.Number); ok {
			if n, _ := limit.Int64(); int64(utf8.RuneCountInString(s)) > n {
				errs = append(errs, fmt.Sprintf("%s: longer than %d", at, n))
			}
		}
		if pattern, ok := schema["pattern"].(string); ok && !regexp.MustCompile(pattern).MatchString(s) {
			errs = append(errs, fmt.Sprintf("%s: %q does not match %s", at, s, pattern))
		}
	}
	if n, ok := value.(json.Number); ok {
		f, _ := n.Float64()
		if limit, ok := schema["minimum"].(json.Number); ok {
			if l, _ := limit.Float64(); f < l {
				errs = append(errs, fmt.Sprintf("%s: %s is below %s", at, n, limit))
			}
		}
		if limit, ok := schema["maximum"].(json.Number); ok {
			if l, _ := limit.Float64(); f > l {
				errs = append(errs, fmt.Sprintf("%s: %s is above %s", at, n, limit))
			}
		}
	}
	switch v := value.(type) {
	case []any:
		if limit, ok := schema["minItems"].(json.Number); ok {
			if l, _ := limit.Int64(); int64(len(v)) < l {
				errs = append(errs, fmt.Sprintf("%s: fewer than %d items", at, l))
			}
		}
		if limit, ok := schema["maxItems"].(json.Number); ok {
			if l, _ := limit.Int64(); int64(len(v)) > l {
				errs = append(errs, fmt.Sprintf("%s: more than %d items", at, l))
			}
		}
		for i, item := range v {
			errs = append(errs, d.errors(item, asSchema(schema["items"]), fmt.Sprintf("%s[%d]", at, i))...)
		}
	case map[string]any:
		for _, name := range asList(schema["required"]) {
			if _, found := v[name]; !found {
				errs = append(errs, fmt.Sprintf("%s: %q is required", at, name))
			}
		}
		properties, named := schema["properties"].(map[string]any)
		additional, hasAdditional := schema["additionalProperties"]
		for name, item := range v {
			where := at + "." + name
			switch extra, isSchema := additional.(map[string]any); {
			case named && properties[name] != nil:
				errs = append(errs, d.errors(item, asSchema(properties[name]), where)...)
			case isSchema:
				errs = append(errs, d.errors(item, extra, where)...)
			case additional != true && (named || (hasAdditional && additional == false)):
				errs = append(errs, where+": not in the schema")
			}
		}
	}
	return errs
}

func asList(v any) []string {
	var out []string
	if list, ok := v.([]any); ok {
		for _, item := range list {
			out = append(out, item.(string))
		}
	}
	return out
}

func show(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func decodeNumbers(t testing.TB, data []byte) any {
	t.Helper()
	var v any
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	if err := decoder.Decode(&v); err != nil {
		t.Fatalf("%v in %s", err, data)
	}
	return v
}

func TestTheSchemaCheckerHoldsTheSubset(t *testing.T) {
	doc := schemaDoc{root: map[string]any{"components": map[string]any{"schemas": map[string]any{
		"Thing": map[string]any{
			"type":                 "object",
			"properties":           map[string]any{"n": map[string]any{"type": "integer", "minimum": json.Number("1"), "maximum": json.Number("3")}, "s": map[string]any{"type": []any{"string", "null"}, "maxLength": json.Number("3"), "pattern": "^a"}, "at": map[string]any{"type": "string", "format": "date-time"}, "e": map[string]any{"enum": []any{"x", json.Number("1")}}, "l": map[string]any{"type": "array", "items": map[string]any{"type": "number"}, "minItems": json.Number("1"), "maxItems": json.Number("2")}, "m": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "boolean"}}, "free": map[string]any{"type": "object"}, "u": map[string]any{"anyOf": []any{map[string]any{"type": "null"}, map[string]any{"type": "boolean"}}}},
			"required":             []any{"n"},
			"additionalProperties": false,
		},
	}}}}
	thing := map[string]any{"$ref": "#/components/schemas/Thing"}
	for _, c := range []struct {
		value string
		ok    bool
	}{
		{`{"n":2,"s":"ab","at":"2026-12-01T08:30:00+00:00","e":"x","l":[1,1.5],"m":{"a":true},"free":{"z":1},"u":null}`, true},
		{`{"n":2,"s":null,"e":1}`, true},
		{`{"n":2.5}`, false},
		{`{"n":0}`, false},
		{`{"n":4}`, false},
		{`{"s":"ab"}`, false},
		{`{"n":1,"s":"abcd"}`, false},
		{`{"n":1,"s":"b"}`, false},
		{`{"n":1,"at":"2026-12-01T08:30:00Z"}`, false},
		{`{"n":1,"e":"y"}`, false},
		{`{"n":1,"l":[]}`, false},
		{`{"n":1,"l":[1,2,3]}`, false},
		{`{"n":1,"l":["a"]}`, false},
		{`{"n":1,"m":{"a":1}}`, false},
		{`{"n":1,"u":1}`, false},
		{`{"n":1,"x":1}`, false},
		{`[]`, false},
	} {
		if errs := doc.errors(decodeNumbers(t, []byte(c.value)), thing, "$"); (len(errs) == 0) != c.ok {
			t.Errorf("%s: %v", c.value, errs)
		}
	}
}
