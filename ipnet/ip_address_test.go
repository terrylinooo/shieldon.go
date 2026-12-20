package ipnet

import (
	"errors"
	"testing"
)

func TestWritesAddressesInCanonicalForm(t *testing.T) {
	cases := []struct {
		name, ip, want string
		ok             bool
	}{
		{"IPv4", "192.0.2.1", "192.0.2.1", true},
		{"IPv6 upper case, uncompressed", "2001:DB8:0:0:0:0:0:1", "2001:db8::1", true},
		{"IPv4-mapped", "::ffff:192.0.2.1", "192.0.2.1", true},
		{"IPv4-mapped in hex", "::FFFF:C000:0201", "192.0.2.1", true},
		{"not an address", "192.0.2.300", "", false},
		{"a range", "192.0.2.0/24", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := Canonical(c.ip)
			if got != c.want || ok != c.ok {
				t.Errorf("Canonical(%q) = %q, %v; want %q, %v", c.ip, got, ok, c.want, c.ok)
			}
		})
	}
}

func TestKeysClientsByIPv4AddressOrIPv6Network(t *testing.T) {
	cases := []struct {
		name, ip string
		prefix   int
		want     string
	}{
		{"IPv4", "192.0.2.1", 64, "192.0.2.1"},
		{"IPv4-mapped", "::ffff:192.0.2.1", 64, "192.0.2.1"},
		{"IPv6 /64", "2001:db8:1:2:3:4:5:6", 64, "2001:db8:1:2::/64"},
		{"IPv6 /48", "2001:db8:1:2:3:4:5:6", 48, "2001:db8:1::/48"},
		{"IPv6 whole", "2001:DB8::1", 128, "2001:db8::1"},
		{"not an address, kept as given", "unknown", 64, "unknown"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ClientKey(c.ip, c.prefix); got != c.want {
				t.Errorf("ClientKey(%q, %d) = %q, want %q", c.ip, c.prefix, got, c.want)
			}
		})
	}
}

func TestEqualComparesCanonicalForms(t *testing.T) {
	if !Equal("2001:DB8::1", "2001:db8:0::1") || Equal("192.0.2.1", "192.0.2.2") ||
		Equal("garbage", "garbage") || Equal("192.0.2.1", "garbage") {
		t.Error("unexpected Equal result")
	}
}

func TestValidatesIPv6Prefixes(t *testing.T) {
	for _, ok := range []int{1, 64, 128} {
		if err := ValidateIPv6Prefix(ok); err != nil {
			t.Errorf("ValidateIPv6Prefix(%d) = %v", ok, err)
		}
	}
	for _, bad := range []int{0, 129, -1} {
		err := ValidateIPv6Prefix(bad)
		if !errors.Is(err, ErrInvalidIPv6Prefix) {
			t.Errorf("ValidateIPv6Prefix(%d) = %v, want ErrInvalidIPv6Prefix", bad, err)
		}
	}
	if got, want := ValidateIPv6Prefix(0).Error(), "An IPv6 prefix must be between 1 and 128, 0 given."; got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
}
