package ipnet

import (
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// ErrInvalidRange is wrapped by the error ParseRange returns for a notation
// that is not an IP address or CIDR range.
var ErrInvalidRange = errors.New("ipnet: invalid IP address or CIDR range")

type rangeError struct{ notation string }

func (e *rangeError) Error() string {
	return fmt.Sprintf(`"%s" is not a valid IP address or CIDR range.`, e.notation)
}

func (e *rangeError) Unwrap() error { return ErrInvalidRange }

// IPRange is one IP address or CIDR range, IPv4 or IPv6. Its zero value
// contains nothing.
type IPRange struct {
	notation string
	network  netip.Prefix // masked; IPv4 for IPv4 and mapped ranges of /96 or longer
}

// ParseRange parses "192.0.2.1", "192.0.2.0/24", "2001:db8::1" or
// "2001:db8::/32", after trimming surrounding whitespace.
//
// Addresses are compared in Pack form, where IPv4-mapped addresses are plain
// IPv4. A mapped range of /96 or longer (::ffff:192.0.2.0/120) is therefore
// stored as IPv4, but a wider IPv6 range that merely covers the mapped block
// (::/0, ::ffff:0:0/80) never matches a mapped address: list IPv4 ranges
// for IPv4 clients.
//
// A notation that is not valid is an error wrapping ErrInvalidRange.
func ParseRange(notation string) (IPRange, error) {
	notation = trim(notation)
	address, length, hasLength := strings.Cut(notation, "/")
	addr, ok := parseAddr(address)
	if !ok {
		return IPRange{}, &rangeError{notation: notation}
	}
	bits := addr.BitLen()
	prefix := bits
	if hasLength {
		n, ok := parsePrefixLength(length)
		if !ok || n > bits {
			return IPRange{}, &rangeError{notation: notation}
		}
		prefix = n
	}
	// ::ffff:192.0.2.0/120 describes IPv4 addresses; store it as IPv4 so it
	// matches the canonical form Pack returns.
	if bits == 128 && prefix >= 96 && addr.Is4In6() {
		addr = addr.Unmap()
		prefix -= 96
	}
	return IPRange{notation: notation, network: netip.PrefixFrom(Mask(addr, prefix), prefix)}, nil
}

// parsePrefixLength accepts what the PHP pattern /^(0|[1-9][0-9]{0,2})\z/
// accepts: 0, or one to three digits without a leading zero.
func parsePrefixLength(s string) (int, bool) {
	if s == "" || len(s) > 3 || (len(s) > 1 && s[0] == '0') {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, _ := strconv.Atoi(s)
	return n, true
}

// Notation returns the range as it was written, trimmed.
func (r IPRange) Notation() string { return r.notation }

// Contains reports whether ip is an address inside the range.
func (r IPRange) Contains(ip string) bool {
	addr, ok := Pack(ip)
	return ok && r.ContainsAddr(addr)
}

// ContainsAddr reports whether an address in Pack form is inside the range.
// An IPv4 address is never inside an IPv6 range, nor the reverse.
func (r IPRange) ContainsAddr(addr netip.Addr) bool {
	return r.network.IsValid() && r.network.Contains(addr)
}

// IsSingleAddress reports whether the range is one address.
func (r IPRange) IsSingleAddress() bool {
	return r.network.IsValid() && r.network.IsSingleIP()
}

// IsIPv4 reports whether the range holds IPv4 addresses.
func (r IPRange) IsIPv4() bool { return r.network.Addr().Is4() }

// Prefix returns the length of the network part, in bits.
func (r IPRange) Prefix() int { return r.network.Bits() }

// CIDR returns the canonical CIDR form, the network address and its prefix
// ("192.0.2.0/24", "2001:db8::/32", "192.0.2.1/32"), the same however the
// range was written.
func (r IPRange) CIDR() string {
	return r.network.Addr().String() + "/" + strconv.Itoa(r.network.Bits())
}

// Overlaps reports whether the two ranges share at least one address: one
// of them holds the other, since CIDR ranges never partly overlap. An IPv4
// and an IPv6 range never do.
func (r IPRange) Overlaps(other IPRange) bool {
	return r.network.Overlaps(other.network)
}

// Mask returns the network part of an address: its first prefix bits, the
// rest zeroed. The prefix is clamped to the address's length.
func Mask(addr netip.Addr, prefix int) netip.Addr {
	prefix = max(0, min(prefix, addr.BitLen()))
	masked, _ := addr.Prefix(prefix)
	return masked.Addr()
}
