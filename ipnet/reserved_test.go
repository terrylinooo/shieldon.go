package ipnet

import "testing"

func TestReservedRangesParse(t *testing.T) {
	ranges := ReservedRanges()
	if len(ranges) != 26 {
		t.Fatalf("got %d reserved ranges, want 26", len(ranges))
	}
	for _, r := range ranges {
		parsed, err := ParseRange(r)
		if err != nil {
			t.Fatalf("ParseRange(%q): %v", r, err)
		}
		if parsed.CIDR() != r {
			t.Errorf("%q is not canonical: %q", r, parsed.CIDR())
		}
	}
	ranges[0] = "changed"
	if ReservedRanges()[0] != "0.0.0.0/8" {
		t.Error("ReservedRanges shares its slice")
	}
}
