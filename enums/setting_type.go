package enums

// SettingType is the kind of value an editable setting holds.
type SettingType string

const (
	// SettingTypeBool: true or false; "true", "false", "1", "0", "on",
	// "off" are read as such.
	SettingTypeBool SettingType = "bool"
	// SettingTypeInt: an integer; a string of digits is read as one.
	SettingTypeInt SettingType = "int"
	// SettingTypeNullableInt: an integer or null (null turns the option
	// off).
	SettingTypeNullableInt SettingType = "nullable_int"
	// SettingTypeString: a string.
	SettingTypeString SettingType = "string"
	// SettingTypeNullableString: a string or null; an empty string is read
	// as null.
	SettingTypeNullableString SettingType = "nullable_string"
	// SettingTypeStrings: a list of strings.
	SettingTypeStrings SettingType = "strings"
	// SettingTypeIPRanges: a list of IPv4 or IPv6 addresses or CIDR ranges.
	SettingTypeIPRanges SettingType = "ip_ranges"
	// SettingTypeNames: a list of names, trimmed and lowercased; one string
	// of names separated by commas is read as such, and null as none.
	SettingTypeNames SettingType = "names"
	// SettingTypeSecret: a credential, a string or null, an empty string
	// read as null. It is stored sealed by a SecretBox and never shown.
	SettingTypeSecret SettingType = "secret"
)

// SettingTypes returns every SettingType in declaration order.
func SettingTypes() []SettingType {
	return []SettingType{
		SettingTypeBool, SettingTypeInt, SettingTypeNullableInt, SettingTypeString,
		SettingTypeNullableString, SettingTypeStrings, SettingTypeIPRanges, SettingTypeNames,
		SettingTypeSecret,
	}
}

// ParseSettingType returns the SettingType whose value is s.
func ParseSettingType(s string) (SettingType, bool) { return parse(s, SettingTypes()) }
