package ipnet

// ReservedRanges returns the ranges that are not globally reachable, from
// the IANA special-purpose registries
// (https://www.iana.org/assignments/iana-ipv4-special-registry/,
// https://www.iana.org/assignments/iana-ipv6-special-registry/), plus
// multicast and the IPv4 reserved block. 2001::/23 is refused whole, though
// a few addresses in it are reachable: refusing too much only leaves a ban
// to the firewall.
//
// PHP keeps the list as Edge\EdgeSafety::RESERVED; it lives here so that
// both httpx (manual edge ranges) and edge (stage 7) can use it without a
// cycle. A fresh slice is returned on each call.
func ReservedRanges() []string {
	return []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
		"172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
		"::/128", "::1/128", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32",
		"3fff::/20", "5f00::/16", "fc00::/7", "fe80::/10", "ff00::/8",
	}
}
