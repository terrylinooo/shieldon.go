package enums

// IPFamily is the IP version of an address or range. Some edge firewalls
// keep the two apart (AWS WAF has one IP set per version).
type IPFamily string

const (
	IPFamilyV4 IPFamily = "ipv4"
	IPFamilyV6 IPFamily = "ipv6"
)

// IPFamilies returns every IPFamily in declaration order.
func IPFamilies() []IPFamily { return []IPFamily{IPFamilyV4, IPFamilyV6} }

// ParseIPFamily returns the IPFamily whose value is s.
func ParseIPFamily(s string) (IPFamily, bool) { return parse(s, IPFamilies()) }
