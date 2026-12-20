// Package ipnet compares IP addresses, ranges and DNS hostnames
// (src/Core/Net in PHP). It is named ipnet so it does not shadow the
// standard library's net.
//
// Addresses are compared in their canonical form (Pack): IPv4-mapped IPv6
// addresses (::ffff:192.0.2.1) are plain IPv4, so a dual-stack server and
// an IPv4 list agree.
package ipnet

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// trim strips what PHP's trim() strips, and nothing else.
func trim(s string) string { return phpstr.Trim(s) }

// asciiLower lower-cases ASCII letters only, as PHP's strtolower() does.
func asciiLower(s string) string { return phpstr.Lower(s) }

// debugType names the type of v the way PHP's get_debug_type() does for the
// values a decoded setting can hold.
//
// PHP's json_decode() keeps 1 an int and 1.0 a float. encoding/json loses
// that unless the decoder uses UseNumber: a json.Number is an int when its
// literal is a plain integer that fits int64 (as PHP decides), and a float64
// with an integral value is reported as an int, since that is what a JSON
// integer decodes to without UseNumber.
func debugType(v any) string {
	switch n := v.(type) {
	case nil:
		return "null"
	case bool:
		return "bool"
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return "int"
	case json.Number:
		if _, err := strconv.ParseInt(string(n), 10, 64); err == nil {
			return "int"
		}
		return "float"
	case float64:
		if n == math.Trunc(n) && !math.IsInf(n, 0) {
			return "int"
		}
		return "float"
	case float32:
		return "float"
	case string:
		return "string"
	case []any, map[string]any:
		return "array"
	}
	return fmt.Sprintf("%T", v)
}
