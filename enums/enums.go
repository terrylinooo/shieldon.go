// Package enums holds the enumerations of Shieldon (src/Core/Enums in PHP)
// as typed string constants whose values are the PHP backing values.
//
// Each enum has a function listing its cases in declaration order (PHP
// cases()) and a Parse function (PHP tryFrom()). Behaviour that refers to
// other packages lives with those packages, so this package stays a leaf:
// Role presets are in access, AlertKind for an event is in alerts, and the
// Dialect of a database handle is in storage/sqlstore.
package enums

// parse returns the case whose value is s, as PHP tryFrom() does.
func parse[T ~string](s string, cases []T) (T, bool) {
	for _, c := range cases {
		if string(c) == s {
			return c, true
		}
	}
	var zero T
	return zero, false
}
