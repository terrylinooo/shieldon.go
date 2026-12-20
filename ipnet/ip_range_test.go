package ipnet

import "testing"

func mustRange(t *testing.T, notation string) IPRange {
	t.Helper()
	r, err := ParseRange(notation)
	if err != nil {
		t.Fatalf("ParseRange(%q): %v", notation, err)
	}
	return r
}

func TestGivesTheCanonicalCIDRFormThePrefixAndTheFamily(t *testing.T) {
	cases := []struct {
		name, notation, cidr string
		prefix               int
		ipv4                 bool
	}{
		{"address", "192.0.2.1", "192.0.2.1/32", 32, true},
		{"range, host bits set", "192.0.2.77/24", "192.0.2.0/24", 24, true},
		{"IPv6 written long", "2001:0DB8:0000::0001", "2001:db8::1/128", 128, false},
		{"IPv6 range", "2001:db8:1:2::/48", "2001:db8:1::/48", 48, false},
		{"IPv4-mapped", "::ffff:192.0.2.1", "192.0.2.1/32", 32, true},
		{"the whole mapped block is all of IPv4", "::ffff:0:0/96", "0.0.0.0/0", 0, true},
		{"IPv6 range wider than the mapped block", "::ffff:0:0/80", "::/80", 80, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := mustRange(t, c.notation)
			if r.CIDR() != c.cidr || r.Prefix() != c.prefix || r.IsIPv4() != c.ipv4 {
				t.Errorf("got %s, %d, %v; want %s, %d, %v", r.CIDR(), r.Prefix(), r.IsIPv4(), c.cidr, c.prefix, c.ipv4)
			}
		})
	}
}

func TestSaysWhetherTwoRangesShareAnAddress(t *testing.T) {
	cases := []struct {
		name, a, b string
		overlap    bool
	}{
		{"address in range", "10.1.2.3", "10.0.0.0/8", true},
		{"same address", "8.8.8.8", "8.8.8.8/32", true},
		{"disjoint", "10.0.0.0/8", "11.0.0.0/8", false},
		{"nested IPv6", "2001:db8::/32", "2001:db8:1::/48", true},
		{"IPv4 and IPv6", "0.0.0.0/0", "::/0", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, b := mustRange(t, c.a), mustRange(t, c.b)
			if a.Overlaps(b) != c.overlap || b.Overlaps(a) != c.overlap {
				t.Errorf("Overlaps = %v / %v, want %v", a.Overlaps(b), b.Overlaps(a), c.overlap)
			}
		})
	}
}

func TestTheZeroRangeHoldsNothing(t *testing.T) {
	var r IPRange
	if r.Contains("192.0.2.1") || r.IsSingleAddress() || r.IsIPv4() || r.Notation() != "" {
		t.Error("the zero IPRange should hold nothing")
	}
}

func TestMaskClampsThePrefix(t *testing.T) {
	addr, _ := Pack("192.0.2.255")
	for prefix, want := range map[int]string{-3: "0.0.0.0", 0: "0.0.0.0", 25: "192.0.2.128", 32: "192.0.2.255", 99: "192.0.2.255"} {
		if got := Mask(addr, prefix).String(); got != want {
			t.Errorf("Mask(%d) = %s, want %s", prefix, got, want)
		}
	}
}
