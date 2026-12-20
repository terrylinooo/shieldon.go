package honeypot_test

import (
	"errors"
	"io"
	"math/rand/v2"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/honeypot"
)

// seededGenerator draws from a seeded ChaCha8 stream, as PHP's test draws
// from a seeded Mt19937: the same seed makes the same set (not PHP's set).
func seededGenerator(seed byte) *honeypot.TrapGenerator {
	var key [32]byte
	key[0] = seed
	return honeypot.NewTrapGenerator(rand.NewChaCha8(key))
}

func generate(t *testing.T, g *honeypot.TrapGenerator, count int, keywords []string, allowed func(string) bool) *honeypot.TrapSet {
	t.Helper()
	set, err := g.Generate(count, keywords, allowed, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func paths(set *honeypot.TrapSet) []string {
	var list []string
	for _, trap := range set.Traps() {
		list = append(list, trap.Path)
	}
	return list
}

// PHP TrapGeneratorTest: "makes the number of traps asked, around the default keywords"
func TestTrapGeneratorMakesTheNumberOfTrapsAskedAroundTheDefaultKeywords(t *testing.T) {
	traps, err := honeypot.NewTrapGenerator(nil).Generate(32, nil, nil, generatedAt)
	if err != nil {
		t.Fatal(err)
	}
	families := map[string]int{}
	for _, trap := range traps.Traps() {
		families[trap.Family]++
	}
	want := map[string]int{}
	for _, keyword := range honeypot.DefaultKeywords() {
		want[keyword] = 2
	}
	if len(traps.Traps()) != 32 || traps.GeneratedAt().Format("2006-01-02T15:04:05-07:00") != "2026-12-13T08:00:00+00:00" || !reflect.DeepEqual(families, want) {
		t.Fatalf("%v", families)
	}
}

// PHP TrapGeneratorTest: "makes paths that look real, each with a random id or token, in lower case"
func TestTrapGeneratorMakesPathsThatLookReal(t *testing.T) {
	token := regexp.MustCompile(`/(?:[0-9a-f]{6,10}|\d{5,7})(?:/|$)`)
	trapPath := regexp.MustCompile(`^(?:/[A-Za-z0-9_][A-Za-z0-9._~-]*){2,12}$`)
	trapName := regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]{0,63}$`)
	badName := regexp.MustCompile(`\d{3}|^(?:api|v\d|internal|rest)`)
	for _, trap := range generate(t, seededGenerator(7), 100, nil, nil).Traps() {
		if !trapPath.MatchString(trap.Path) || trap.Path != strings.ToLower(trap.Path) || !token.MatchString(trap.Path) {
			t.Errorf("path %s", trap.Path)
		}
		if !trapName.MatchString(trap.Name) || badName.MatchString(trap.Name) {
			t.Errorf("name %s", trap.Name)
		}
		// A wallet's name shows in its paths.
		if slices.Contains([]string{"apple-pay", "paypal", "google-pay"}, trap.Family) && !strings.Contains(trap.Path, "/"+trap.Family+"/") {
			t.Errorf("wallet %s", trap.Path)
		}
	}
}

// PHP TrapGeneratorTest: "names a trap after what it does"
func TestTrapGeneratorNamesATrapAfterWhatItDoes(t *testing.T) {
	seen := map[string]bool{}
	for _, trap := range generate(t, seededGenerator(7), 100, []string{"apple-pay"}, nil).Traps() {
		seen[trap.Name] = true
	}
	var names []string
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	if !reflect.DeepEqual(names, []string{"checkoutApplePaySession", "paymentsApplePayValidateMerchant", "walletsApplePayMerchantSession"}) {
		t.Fatal(names)
	}
}

// PHP TrapGeneratorTest: "makes a different set each time"
func TestTrapGeneratorMakesADifferentSetEachTime(t *testing.T) {
	if reflect.DeepEqual(paths(generate(t, honeypot.NewTrapGenerator(nil), 16, nil, nil)), paths(generate(t, honeypot.NewTrapGenerator(nil), 16, nil, nil))) {
		t.Fatal("same set twice")
	}
	if !reflect.DeepEqual(paths(generate(t, seededGenerator(1), 16, nil, nil)), paths(generate(t, seededGenerator(1), 16, nil, nil))) {
		t.Fatal("a seed does not repeat")
	}
}

// PHP TrapGeneratorTest: "builds general traps around a keyword it has no templates for"
func TestTrapGeneratorBuildsGeneralTrapsAroundAKeywordItHasNoTemplatesFor(t *testing.T) {
	traps := generate(t, seededGenerator(7), 20, []string{"crypto", "paypal", "crypto", "3ds"}, nil)
	families := map[string]bool{}
	for _, trap := range traps.Traps() {
		families[trap.Family] = true
		if trap.Family == "crypto" && (!strings.Contains(trap.Path, "/crypto/") || !strings.HasPrefix(trap.Name, "crypto")) {
			t.Errorf("crypto %+v", trap)
		}
		if trap.Family == "3ds" && !strings.HasPrefix(trap.Name, "endpoint3ds") {
			t.Errorf("3ds %+v", trap)
		}
	}
	if !reflect.DeepEqual(families, map[string]bool{"crypto": true, "paypal": true, "3ds": true}) {
		t.Fatal(families)
	}
}

// PHP TrapGeneratorTest: "never uses a path the app answers"
func TestTrapGeneratorNeverUsesAPathTheAppAnswers(t *testing.T) {
	var refused []string
	traps := generate(t, seededGenerator(7), 30, []string{"paypal", "order"}, func(path string) bool {
		// The app answers every PayPal checkout path.
		if strings.HasPrefix(path, "/checkout/paypal/") {
			refused = append(refused, path)
			return false
		}
		return true
	})
	if len(refused) == 0 || len(traps.Traps()) != 30 {
		t.Fatal(len(refused), len(traps.Traps()))
	}
	for _, path := range paths(traps) {
		if strings.HasPrefix(path, "/checkout/paypal/") {
			t.Fatal(path)
		}
	}
}

// PHP TrapGeneratorTest: "gives up when every path is refused"
func TestTrapGeneratorGivesUpWhenEveryPathIsRefused(t *testing.T) {
	_, err := seededGenerator(7).Generate(3, []string{"paypal"}, func(string) bool { return false }, time.Time{})
	if !errors.Is(err, honeypot.ErrGaveUp) || !strings.Contains(err.Error(), "Gave up after 151 paths") {
		t.Fatal(err)
	}
}

// PHP TrapGeneratorTest: "refuses a count or a keyword out of bounds"
func TestTrapGeneratorRefusesACountOrAKeywordOutOfBounds(t *testing.T) {
	for name, c := range map[string]struct {
		count    int
		keywords []string
		message  string
	}{
		"none":       {0, nil, "between 1 and 100 traps, 0 asked"},
		"too many":   {101, nil, "between 1 and 100 traps, 101 asked"},
		"upper case": {3, []string{"PayPal"}, `"PayPal" is not a keyword`},
		"a path":     {3, []string{"pay/pal"}, `"pay/pal" is not a keyword`},
		"blank":      {3, []string{""}, `"" is not a keyword`},
	} {
		_, err := honeypot.NewTrapGenerator(nil).Generate(c.count, c.keywords, nil, time.Time{})
		if !errors.Is(err, honeypot.ErrInvalidArgument) || !strings.Contains(err.Error(), c.message) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

// Go: a random source that fails stops the generator with its error; a
// zero time is the current time.
func TestTrapGeneratorReturnsTheRandomSourceError(t *testing.T) {
	if _, err := honeypot.NewTrapGenerator(failingReader{}).Generate(3, nil, nil, time.Time{}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	before := time.Now().Add(-time.Second)
	set := generate(t, seededGenerator(2), 1, nil, nil)
	if set.GeneratedAt().Before(before) {
		t.Fatal(set.GeneratedAt())
	}
}

// Go: a keyword ending in "-" leaves no empty word in the name.
func TestTrapGeneratorNamesAKeywordEndingInADash(t *testing.T) {
	for _, trap := range generate(t, seededGenerator(4), 8, []string{"pay-"}, nil).Traps() {
		if !strings.Contains(trap.Name, "pay") || strings.Contains(trap.Name, "-") {
			t.Errorf("%+v", trap)
		}
	}
}

// Go: every keyword whose templates are all plain words gets a name.
func TestTrapGeneratorNamesATrapOfPlainWordsEndpoint(t *testing.T) {
	for _, trap := range generate(t, seededGenerator(3), 12, []string{"v1"}, nil).Traps() {
		if !strings.HasPrefix(trap.Name, "endpoint") && trap.Name != "export" && trap.Name != "sync" && trap.Name != "confirm" {
			t.Errorf("%+v", trap)
		}
	}
}
