package ipnet

import (
	"errors"
	"fmt"
	"net/netip"
	"strconv"
)

// DefaultIPv6Prefix is the IPv6 network ClientKey groups clients by when
// the caller has no setting of its own: one subscriber usually owns a /64.
const DefaultIPv6Prefix = 64

// ErrInvalidIPv6Prefix is wrapped by the error ValidateIPv6Prefix returns.
var ErrInvalidIPv6Prefix = errors.New("ipnet: invalid IPv6 prefix")

type ipv6PrefixError struct{ prefix int }

func (e *ipv6PrefixError) Error() string {
	return fmt.Sprintf("An IPv6 prefix must be between 1 and 128, %d given.", e.prefix)
}

func (e *ipv6PrefixError) Unwrap() error { return ErrInvalidIPv6Prefix }

// parseAddr accepts what PHP's filter_var(FILTER_VALIDATE_IP) accepts: a
// plain IPv4 or IPv6 address, with no zone, prefix or surrounding space.
func parseAddr(s string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(s)
	if err != nil || addr.Zone() != "" {
		return netip.Addr{}, false
	}
	return addr, true
}

// Pack returns the canonical form of an IP address, the one every
// comparison uses, and false when ip is not an address. IPv4-mapped IPv6
// addresses collapse to their IPv4 form.
func Pack(ip string) (netip.Addr, bool) {
	addr, ok := parseAddr(ip)
	if !ok {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

// Canonical returns the canonical text form of an IP address, and false
// when ip is not one: lower case, IPv6 compressed, IPv4-mapped addresses as
// plain IPv4.
func Canonical(ip string) (string, bool) {
	addr, ok := Pack(ip)
	if !ok {
		return "", false
	}
	return addr.String(), true
}

// Equal reports whether a and b are the same address. Something that is not
// an address equals nothing.
func Equal(a, b string) bool {
	pa, ok := Pack(a)
	if !ok {
		return false
	}
	pb, ok := Pack(b)
	return ok && pa == pb
}

// ValidateIPv6Prefix returns an error wrapping ErrInvalidIPv6Prefix when
// prefix is not between 1 and 128.
func ValidateIPv6Prefix(prefix int) error {
	if prefix < 1 || prefix > 128 {
		return &ipv6PrefixError{prefix: prefix}
	}
	return nil
}

// ClientKey returns a stable key for per-client counters.
//
// IPv4 addresses are kept whole. IPv6 addresses are cut to their first
// ipv6Prefix bits (DefaultIPv6Prefix is 64), because one subscriber usually
// owns a whole /64 and could otherwise rotate addresses to dodge every
// limit. Something that is not an address is returned as given.
func ClientKey(ip string, ipv6Prefix int) string {
	addr, ok := Pack(ip)
	if !ok {
		return ip
	}
	if addr.Is4() {
		return addr.String()
	}
	key := Mask(addr, ipv6Prefix).String()
	if ipv6Prefix < 128 {
		key += "/" + strconv.Itoa(ipv6Prefix)
	}
	return key
}
