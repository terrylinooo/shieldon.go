package edgestate_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/internal/edgestate"
)

func TestEncodesTheExclusionsSortedAndReadsBackOnlyCountsByName(t *testing.T) {
	if got := edgestate.EncodeExcluded([]edge.ExclusionCount{{Why: "reserved", Count: 1}, {Why: "allowed", Count: 2}}); got != `{"allowed":2,"reserved":1}` {
		t.Errorf("encode = %s", got)
	}
	if got := edgestate.EncodeExcluded(nil); got != "{}" {
		t.Errorf("encode empty = %s", got)
	}
	if got := edgestate.EncodeExcluded([]edge.ExclusionCount{{Why: "allowed", Count: 1}, {Why: "allowed", Count: 3}}); got != `{"allowed":3}` {
		t.Errorf("encode twice = %s", got)
	}
	cases := map[string][]edge.ExclusionCount{
		`{"allowed":2,"0":3,"odd":"x","float":2.0,"neg":-1,"-0":4}`: {{Why: "-0", Count: 4}, {Why: "allowed", Count: 2}, {Why: "neg", Count: -1}},
		`{"cut off`:                     {},
		`7`:                             {},
		`{"huge":99999999999999999999}`: {},
		`{"a":2,"b":[[1]]}`:             {{Why: "a", Count: 2}},
		`{"a":2,"b":[[[1]]]}`:           {},
		`{"[[[\"{{":1}`:                 {{Why: `[[["{{`, Count: 1}},
	}
	for in, want := range cases {
		if got := edgestate.DecodeExcluded(in); !reflect.DeepEqual(got, want) {
			t.Errorf("decode %s = %v, want %v", in, got, want)
		}
	}
}

func TestTrimsAndLowersASearchWritesAWholeAddressTheCanonicalWayAndRefusesOtherCharacters(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{" 198.51 ", "198.51", true},
		{"2001:0DB8::1", "2001:db8::1", true},
		{"::ffff:198.51.100.7", "198.51.100.7", true},
		{"2001:DB8", "2001:db8", true},
		{"", "", true},
		{"1%", "1%", false},
		{"_", "_", false},
	}
	for _, c := range cases {
		got, ok := edgestate.Search(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("Search(%q) = %q, %v", c.in, got, ok)
		}
	}
}

func TestWorksOutWhatToDeleteAndInsert(t *testing.T) {
	remove, insert := edgestate.Diff([]string{"a", "b", "a"}, []string{"b", "c", "c"})
	if !reflect.DeepEqual(remove, []string{"a"}) || !reflect.DeepEqual(insert, []string{"c"}) {
		t.Errorf("Diff = %v, %v", remove, insert)
	}
}

func TestChecksTheName(t *testing.T) {
	for _, name := range []string{"", strings.Repeat("n", 65)} {
		err := edgestate.CheckName(name)
		if !errors.Is(err, edge.ErrInvalidArgument) || err.Error() != "An edge provider's name must be 1 to 64 bytes long to be recorded." {
			t.Errorf("CheckName(%q) = %v", name, err)
		}
	}
	if err := edgestate.CheckName(strings.Repeat("n", 64)); err != nil {
		t.Error(err)
	}
}

func TestSortsTheHolders(t *testing.T) {
	got := edgestate.Sorted(map[string][]string{"x": {"b", "a"}})
	if !reflect.DeepEqual(got, map[string][]string{"x": {"a", "b"}}) {
		t.Errorf("Sorted = %v", got)
	}
}
