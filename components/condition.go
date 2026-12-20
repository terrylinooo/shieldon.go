package components

import (
	"regexp"
	"slices"
	"strings"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/glob"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/internal/requestpath"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

const (
	// MaxValue is the longest value, in bytes.
	MaxValue = 512
	// MaxStars is the most "*" a path pattern may hold.
	MaxStars = 8
)

// headerName is the name a header condition reads.
var headerName = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// Methods returns the methods a method condition may name, in capitals.
func Methods() []string {
	return []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}
}

// Condition is one condition of a component built in the panel: a part of
// the request (enums.ConditionField), how it is compared
// (enums.ConditionOperator) and with what, and whether the outcome is
// turned around (Negate).
//
// The path compared is one reading of the request's (the Visitor's
// NormalizedPath or RouterPath; Component.Matches says which), and a path
// value must be written resolved (decoded, without "//", ".", ".." or a
// trailing "/"), so "/admin" cannot be walked around as "/%61dmin" or
// "/admin/". "Starts with" stops at a segment: "/webhooks" matches
// "/webhooks" and "/webhooks/github", not "/webhooksevil". A GET condition
// also matches HEAD, which every framework answers as a GET.
//
// There is no regular expression anywhere: a path is matched exactly, by
// its start or by a pattern with "*" (a glob), and text by containing a
// fragment, so no value can make a match backtrack. Values are plain text
// of at most MaxValue bytes, without control characters.
type Condition struct {
	field    enums.ConditionField
	operator enums.ConditionOperator
	value    string
	header   string
	negate   bool
	ipRange  *ipnet.IPRange
}

// ConditionData is a condition as it is stored, in the order and under the
// names PHP's toArray() gives. Header is nil (JSON null) for a field other
// than a header.
type ConditionData struct {
	Field    string  `json:"field"`
	Operator string  `json:"operator"`
	Value    string  `json:"value"`
	Header   *string `json:"header"`
	Negate   bool    `json:"negate"`
}

// NewCondition checks a condition and parses its range once. value is
// empty for enums.ConditionOperatorPresent; header is the header's name,
// for enums.ConditionFieldHeader only ("" for any other field).
//
// It returns an *InvalidComponentError naming the field at fault when the
// condition does not fit.
func NewCondition(field enums.ConditionField, operator enums.ConditionOperator, value, header string, negate bool) (*Condition, error) {
	c, err := newCondition(field, operator, value, header, negate)
	if err != nil {
		return nil, err
	}
	return c, nil
}

// newCondition is NewCondition with the error typed, so FromValues can put
// it under its index without a type assertion.
func newCondition(field enums.ConditionField, operator enums.ConditionOperator, value, header string, negate bool) (*Condition, *InvalidComponentError) {
	if !slices.Contains(field.Operators(), operator) {
		return nil, invalid("operator", `A %s condition cannot use "%s".`, field, operator)
	}
	if field == enums.ConditionFieldHeader {
		if !headerName.MatchString(header) {
			return nil, invalid("header", `A header condition needs a header name of letters, digits and "-" (at most 64).`)
		}
	} else if header != "" {
		return nil, invalid("header", `Only a header condition takes a header name, not a %s one.`, field)
	}
	c := &Condition{field: field, operator: operator, value: value, header: header, negate: negate}
	r, err := c.check()
	if err != nil {
		return nil, err
	}
	c.ipRange = r
	return c, nil
}

// ConditionFromValues reads a condition from decoded values ({field,
// operator, value?, header?, negate?}, as json.Unmarshal into
// map[string]any gives them). A nil value counts as missing, as PHP's
// "??" does.
//
// It returns an *InvalidComponentError when the condition does not fit.
func ConditionFromValues(data map[string]any) (*Condition, error) {
	c, err := conditionFromValues(data)
	if err != nil {
		return nil, err
	}
	return c, nil
}

// conditionFromValues is ConditionFromValues with the error typed.
func conditionFromValues(data map[string]any) (*Condition, *InvalidComponentError) {
	fieldText, _ := data["field"].(string)
	field, fieldOK := enums.ParseConditionField(fieldText)
	operatorText, _ := data["operator"].(string)
	operator, operatorOK := enums.ParseConditionOperator(operatorText)
	if !fieldOK {
		return nil, invalid("field", "Choose what the condition reads: path, method, header, user_agent or ip.")
	}
	if !operatorOK {
		return nil, invalid("operator", "Choose how the condition compares.")
	}
	value, ok := orDefault(data, "value", "").(string)
	if !ok {
		return nil, invalid("value", "The value must be text.")
	}
	header, ok := orDefault(data, "header", "").(string)
	if !ok {
		return nil, invalid("header", "The header name must be text.")
	}
	negate, ok := orDefault(data, "negate", false).(bool)
	if !ok {
		return nil, invalid("negate", `"negate" must be true or false.`)
	}
	return newCondition(field, operator, value, header, negate)
}

// orDefault returns data[key], or def when it is missing or nil.
func orDefault(data map[string]any, key string, def any) any {
	if v, ok := data[key]; ok && v != nil {
		return v
	}
	return def
}

// Field returns the part of the request the condition reads.
func (c *Condition) Field() enums.ConditionField { return c.field }

// Operator returns how it compares.
func (c *Condition) Operator() enums.ConditionOperator { return c.operator }

// Value returns what the request is compared with; "" for
// enums.ConditionOperatorPresent.
func (c *Condition) Value() string { return c.value }

// Header returns the header's name, or "" for a field other than a header.
func (c *Condition) Header() string { return c.header }

// Negate reports whether the outcome is turned around.
func (c *Condition) Negate() bool { return c.negate }

// Data returns the condition as it is stored.
func (c *Condition) Data() ConditionData {
	d := ConditionData{Field: string(c.field), Operator: string(c.operator), Value: c.value, Negate: c.negate}
	if c.header != "" {
		header := c.header
		d.Header = &header
	}
	return d
}

// Matches reports whether the request meets the condition, comparing the
// resolved path (the Visitor's NormalizedPath).
func (c *Condition) Matches(visitor *inspection.Visitor) bool {
	return c.MatchesPath(visitor, visitor.NormalizedPath())
}

// MatchesPath reports whether the request meets the condition, comparing
// path as the reading of its path.
func (c *Condition) MatchesPath(visitor *inspection.Visitor, path string) bool {
	return c.holds(visitor, path) != c.negate
}

func (c *Condition) holds(visitor *inspection.Visitor, path string) bool {
	switch c.field {
	case enums.ConditionFieldPath:
		switch c.operator {
		case enums.ConditionOperatorPrefix:
			return c.startsWith(path)
		case enums.ConditionOperatorGlob:
			return glob.Matches(c.value, path)
		}
		return path == c.value
	case enums.ConditionFieldMethod:
		return c.method(phpstr.Upper(visitor.Method()))
	case enums.ConditionFieldHeader:
		value, sent := visitor.Header(c.header)
		return c.text(value, sent)
	case enums.ConditionFieldUserAgent:
		return c.text(visitor.UserAgent(), true)
	}
	// enums.ConditionFieldIP, the only field left: NewCondition refuses any
	// other, since it has no operators.
	return c.ipRange.Contains(visitor.IP())
}

// startsWith reports whether path is the value's path or below it, segment
// by segment. An empty segment right after it is not below it: to the
// router, "/webhooks/" (an encoded "/") and "/webhooks//x" are other
// routes.
func (c *Condition) startsWith(path string) bool {
	if c.value == "/" || path == c.value {
		return true
	}
	below := c.value + "/"
	return strings.HasPrefix(path, below) && len(path) > len(below) && path[len(below)] != '/'
}

func (c *Condition) method(method string) bool {
	return method == c.value || (c.value == "GET" && method == "HEAD")
}

// text compares a header or the user agent; sent is false for a header the
// request does not carry (PHP null).
func (c *Condition) text(subject string, sent bool) bool {
	if !sent {
		return false
	}
	switch c.operator {
	case enums.ConditionOperatorPresent:
		return phpstr.Trim(subject) != ""
	case enums.ConditionOperatorContains:
		return strings.Contains(phpstr.Lower(subject), phpstr.Lower(c.value))
	}
	if c.field == enums.ConditionFieldUserAgent {
		return phpstr.Lower(subject) == phpstr.Lower(c.value)
	}
	return subject == c.value
}

// check checks the value for the field and operator, and parses a range
// once.
func (c *Condition) check() (*ipnet.IPRange, *InvalidComponentError) {
	if c.operator == enums.ConditionOperatorPresent {
		if c.value != "" {
			return nil, invalid("value", `A "present" condition takes no value.`)
		}
		return nil, nil
	}
	if phpstr.Trim(c.value) == "" || len(c.value) > MaxValue || hasControl(c.value, false) {
		return nil, invalid("value", "The value must be text of 1 to %d bytes, without control characters.", MaxValue)
	}
	if c.field == enums.ConditionFieldPath {
		if !strings.HasPrefix(c.value, "/") {
			return nil, invalid("value", `A path starts with "/".`)
		}
		if route := requestpath.Normalize(c.value); route != c.value {
			return nil, invalid("value", `Write the path as the application sees it, decoded and without "//", ".", ".." or a trailing "/": %s`, route)
		}
		if strings.Count(c.value, "*") > MaxStars {
			return nil, invalid("value", `A path pattern may hold at most %d "*".`, MaxStars)
		}
	}
	if c.field == enums.ConditionFieldMethod && !slices.Contains(Methods(), c.value) {
		return nil, invalid("value", "The method must be one of %s, in capitals.", strings.Join(Methods(), ", "))
	}
	if c.field != enums.ConditionFieldIP {
		return nil, nil
	}
	r, err := ipnet.ParseRange(c.value)
	if err != nil {
		e := invalid("value", "%s", err.Error())
		e.cause = err
		return nil, e
	}
	return &r, nil
}

// hasControl reports whether s holds a control byte (0x00 to 0x1F, 0x7F),
// tab and line feed aside when tabAndLineFeed is true. Bytes, as PHP's
// patterns without /u read them.
func hasControl(s string, tabAndLineFeed bool) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b == 0x7F || (b < 0x20 && !(tabAndLineFeed && (b == '\t' || b == '\n'))) {
			return true
		}
	}
	return false
}
