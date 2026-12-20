package ipnet

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
)

func TestMatchesIPv4AddressesAndRanges(t *testing.T) {
	cases := []struct {
		name, entry, ip string
		want            bool
	}{
		{"exact match", "192.0.2.1", "192.0.2.1", true},
		{"exact mismatch", "192.0.2.1", "192.0.2.2", false},
		{"/24 inside", "192.0.2.0/24", "192.0.2.255", true},
		{"/24 outside", "192.0.2.0/24", "192.0.3.0", false},
		{"host bits in notation", "192.0.2.77/24", "192.0.2.1", true},
		{"/31 odd boundary", "10.0.0.6/31", "10.0.0.7", true},
		{"/31 outside", "10.0.0.6/31", "10.0.0.8", false},
		{"/1 upper half", "128.0.0.0/1", "255.255.255.255", true},
		{"/1 lower half", "128.0.0.0/1", "127.255.255.255", false},
		{"/0 matches everything", "0.0.0.0/0", "203.0.113.9", true},
		{"/32", "203.0.113.9/32", "203.0.113.9", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := mustRange(t, c.entry).Contains(c.ip); got != c.want {
				t.Errorf("%s contains %s = %v, want %v", c.entry, c.ip, got, c.want)
			}
		})
	}
}

func TestMatchesIPv6AddressesAndRanges(t *testing.T) {
	cases := []struct {
		name, entry, ip string
		want            bool
	}{
		{"compressed and expanded forms", "2001:db8::1", "2001:0db8:0000:0000:0000:0000:0000:0001", true},
		{"upper case", "2001:DB8::/32", "2001:db8:ffff::1", true},
		{"/32 outside", "2001:db8::/32", "2001:db9::1", false},
		{"/64 inside", "2001:db8:1:2::/64", "2001:db8:1:2:ffff:ffff:ffff:ffff", true},
		{"/64 outside", "2001:db8:1:2::/64", "2001:db8:1:3::", false},
		{"/127", "2001:db8::/127", "2001:db8::1", true},
		{"/128 mismatch", "2001:db8::1/128", "2001:db8::2", false},
		{"/0", "::/0", "fe80::1", true},
		{"loopback", "::1", "::1", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := mustRange(t, c.entry).Contains(c.ip); got != c.want {
				t.Errorf("%s contains %s = %v, want %v", c.entry, c.ip, got, c.want)
			}
		})
	}
}

func TestNeverMatchesAcrossAddressFamilies(t *testing.T) {
	if mustRange(t, "0.0.0.0/0").Contains("2001:db8::1") || mustRange(t, "::/0").Contains("192.0.2.1") {
		t.Error("matched across families")
	}
	// A wide IPv6 range that covers the mapped block never matches a mapped
	// address, which is IPv4 in canonical form.
	if mustRange(t, "::ffff:0:0/80").Contains("::ffff:192.0.2.1") {
		t.Error("an IPv6 range matched a mapped address")
	}
}

func TestTreatsIPv4MappedIPv6AddressesAsIPv4(t *testing.T) {
	set, err := NewIPSet([]string{"192.0.2.10"})
	if err != nil {
		t.Fatal(err)
	}
	if !mustRange(t, "192.0.2.0/24").Contains("::ffff:192.0.2.10") ||
		!mustRange(t, "::ffff:192.0.2.0/120").Contains("192.0.2.10") ||
		!set.Contains("::ffff:192.0.2.10") ||
		!Equal("::ffff:192.0.2.10", "192.0.2.10") {
		t.Error("a mapped address was not treated as IPv4")
	}
}

func TestRejectsMalformedEntries(t *testing.T) {
	for _, entry := range []string{
		"", "not-an-ip", "192.0.2.1/33", "192.0.2.1/", "192.0.2.1/-1", "192.0.2.1/08",
		"192.0.2.1/2a", "2001:db8::/129", "256.0.0.1", "192.0.2", "2001:db8::g", "192.0.2.1/24/8",
		"fe80::1%eth0", "192.0.2.1/1000",
	} {
		t.Run(entry, func(t *testing.T) {
			_, err := ParseRange(entry)
			if !errors.Is(err, ErrInvalidRange) {
				t.Fatalf("ParseRange(%q) = %v, want ErrInvalidRange", entry, err)
			}
			if _, err := NewIPSet([]string{"192.0.2.1", entry}); !errors.Is(err, ErrInvalidRange) {
				t.Errorf("NewIPSet with %q = %v, want ErrInvalidRange", entry, err)
			}
		})
	}
	_, err := ParseRange(" 192.0.2.1/33 ")
	if got, want := err.Error(), `"192.0.2.1/33" is not a valid IP address or CIDR range.`; got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
}

func TestRejectsNonStringListEntries(t *testing.T) {
	_, err := IPSetFromValues([]any{123})
	if !errors.Is(err, ErrInvalidListEntry) || err.Error() != "IP lists must contain strings, int given." {
		t.Fatalf("err = %v", err)
	}
	for v, want := range map[any]string{nil: "null", true: "bool", 1.5: "float", struct{}{}: "struct {}"} {
		if _, err := IPSetFromValues([]any{v}); err == nil || err.Error() != "IP lists must contain strings, "+want+" given." {
			t.Errorf("IPSetFromValues(%#v) = %v", v, err)
		}
	}
	if _, err := IPSetFromValues([]any{[]any{}}); err == nil || err.Error() != "IP lists must contain strings, array given." {
		t.Errorf("IPSetFromValues(list) = %v", err)
	}
	if _, err := IPSetFromValues([]any{"192.0.2.1", "nope"}); !errors.Is(err, ErrInvalidRange) {
		t.Errorf("an invalid string entry = %v", err)
	}
	set, err := IPSetFromValues([]any{"192.0.2.1", "198.51.100.0/24"})
	if err != nil || !set.Contains("198.51.100.9") {
		t.Errorf("IPSetFromValues = %v, %v", set, err)
	}
	if got := debugType(float32(2)); got != "float" {
		t.Errorf("debugType(float32) = %q", got)
	}
	if got := debugType("x"); got != "string" {
		t.Errorf("debugType(string) = %q", got)
	}
}

// IpSet::from checks and parses each entry in turn, so an invalid string
// before a non-string is the error.
func TestChecksAndParsesEntriesInListOrder(t *testing.T) {
	for _, values := range [][]any{{"bad", 5}, {"bad", 1.0}} {
		_, err := IPSetFromValues(values)
		if !errors.Is(err, ErrInvalidRange) || err.Error() != `"bad" is not a valid IP address or CIDR range.` {
			t.Errorf("IPSetFromValues(%#v) = %v; want the range error", values, err)
		}
	}
	if _, err := IPSetFromValues([]any{"192.0.2.1", 5, "bad"}); !errors.Is(err, ErrInvalidListEntry) {
		t.Errorf("a non-string before an invalid string = %v", err)
	}
}

// Numbers decoded from JSON read as PHP's json_decode() would name them.
func TestNamesDecodedJSONNumbersLikePHP(t *testing.T) {
	var plain []any
	if err := json.Unmarshal([]byte(`[123]`), &plain); err != nil {
		t.Fatal(err)
	}
	if _, err := IPSetFromValues(plain); err == nil || err.Error() != "IP lists must contain strings, int given." {
		t.Errorf("plain decode = %v", err)
	}
	cases := map[string]string{`[123]`: "int", `[1.0]`: "float", `[1e2]`: "float", `[1.5]`: "float", `[99999999999999999999]`: "float"}
	for in, want := range cases {
		dec := json.NewDecoder(strings.NewReader(in))
		dec.UseNumber()
		var values []any
		if err := dec.Decode(&values); err != nil {
			t.Fatal(err)
		}
		if _, err := IPSetFromValues(values); err == nil || err.Error() != "IP lists must contain strings, "+want+" given." {
			t.Errorf("UseNumber %s = %v; want %s", in, err, want)
		}
	}
	if got := debugType(math.Inf(1)); got != "float" {
		t.Errorf("debugType(+Inf) = %q", got)
	}
}

func TestReportsWhichEntryMatchedAsWritten(t *testing.T) {
	set, err := NewIPSet([]string{"192.0.2.1", " 198.51.100.0/24 ", "2001:db8::/32"})
	if err != nil {
		t.Fatal(err)
	}
	expect := func(ip, want string, ok bool) {
		t.Helper()
		got, found := set.Match(ip)
		if got != want || found != ok {
			t.Errorf("Match(%q) = %q, %v; want %q, %v", ip, got, found, want, ok)
		}
	}
	expect("192.0.2.1", "192.0.2.1", true)
	expect("198.51.100.20", "198.51.100.0/24", true)
	expect("2001:db8::abcd", "2001:db8::/32", true)
	expect("203.0.113.1", "", false)
	expect("garbage", "", false)
	empty, _ := NewIPSet(nil)
	if set.IsEmpty() || !empty.IsEmpty() || !(IPSet{}).IsEmpty() {
		t.Error("unexpected IsEmpty")
	}
	if (IPSet{}).Contains("192.0.2.1") {
		t.Error("the zero IPSet matched")
	}
}

func TestBuildsPerClientKeysThatGroupAnIPv6Subscriber(t *testing.T) {
	cases := []struct {
		ip     string
		prefix int
		want   string
	}{
		{"192.0.2.1", DefaultIPv6Prefix, "192.0.2.1"},
		{"::ffff:192.0.2.1", DefaultIPv6Prefix, "192.0.2.1"},
		{"2001:db8:1:2:aaaa::1", DefaultIPv6Prefix, "2001:db8:1:2::/64"},
		{"2001:db8:1:2:bbbb::9", DefaultIPv6Prefix, "2001:db8:1:2::/64"},
		{"2001:db8:1:2:aaaa::1", 128, "2001:db8:1:2:aaaa::1"},
		{"2001:db8:1:2:aaaa::1", 48, "2001:db8:1::/48"},
	}
	for _, c := range cases {
		if got := ClientKey(c.ip, c.prefix); got != c.want {
			t.Errorf("ClientKey(%q, %d) = %q, want %q", c.ip, c.prefix, got, c.want)
		}
	}
}

func TestSingleAddressesWrittenAsRangesAreKeyedByAddress(t *testing.T) {
	set, err := NewIPSet([]string{"192.0.2.1/32", "::ffff:198.51.100.7/128", "2001:db8::1/128"})
	if err != nil {
		t.Fatal(err)
	}
	for ip, want := range map[string]string{"192.0.2.1": "192.0.2.1/32", "198.51.100.7": "::ffff:198.51.100.7/128", "2001:db8::1": "2001:db8::1/128"} {
		if got, _ := set.Match(ip); got != want {
			t.Errorf("Match(%q) = %q, want %q", ip, got, want)
		}
	}
}
