package filters_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/storage"
)

func newCookieFilter(t *testing.T) (*filters.CookieFilter, *clock.Frozen) {
	c := clock.NewFrozenAt(1_728_000_000)
	cfg := filters.DefaultCookieConfig()
	cfg.Limit, cfg.Window = 2, 60
	filter, err := filters.NewCookieFilter(storage.NewInMemoryCounterStore(c), c, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return filter, c
}

func withCookie(t *testing.T, header string) *inspection.Visitor {
	return visitor(t, inspection.VisitorParams{IP: "192.0.2.1", Headers: map[string]string{"Cookie": header}})
}

// PHP CookieFilterTest: "passes visitors that carry the cookie, without counting them"
func TestCookieFilterPassesVisitorsThatCarryTheCookieWithoutCountingThem(t *testing.T) {
	filter, _ := newCookieFilter(t)
	for range 10 {
		if inspect(t, filter, withCookie(t, "a=b; ssjd=1; c=d")) != nil {
			t.Fatal("challenged with the cookie")
		}
	}
	if inspect(t, filter, ip(t, "192.0.2.1")) != nil {
		t.Fatal("counted")
	}
}

// PHP CookieFilterTest: "challenges a client that keeps coming without the cookie"
func TestCookieFilterChallengesAClientThatKeepsComingWithoutTheCookie(t *testing.T) {
	filter, _ := newCookieFilter(t)
	if inspect(t, filter, ip(t, "192.0.2.1")) != nil || inspect(t, filter, withCookie(t, "ssjd=0")) != nil {
		t.Fatal("early")
	}
	verdict := inspect(t, filter, withCookie(t, "other=1"))
	if verdict.Action() != enums.ActionChallenge || verdict.Reason() != enums.ReasonMissingJSCookie ||
		!reflect.DeepEqual(verdict.Context(), map[string]any{"limit": 2, "period": 60, "retry_after": 60}) {
		t.Fatalf("%v", verdict.Context())
	}
}

// PHP CookieFilterTest: "forgives after the window"
func TestCookieFilterForgivesAfterTheWindow(t *testing.T) {
	filter, c := newCookieFilter(t)
	for range 3 {
		inspect(t, filter, ip(t, "192.0.2.1"))
	}
	c.Advance(60 * time.Second)
	if inspect(t, filter, ip(t, "192.0.2.1")) != nil {
		t.Fatal("not forgiven")
	}
}

// PHP CookieFilterTest: "ignores malformed cookie headers instead of failing"
func TestCookieFilterIgnoresMalformedCookieHeadersInsteadOfFailing(t *testing.T) {
	for _, header := range []string{"", ";;;", "ssjd", "=1", "ssjd1"} {
		filter, _ := newCookieFilter(t)
		if inspect(t, filter, withCookie(t, header)) != nil {
			t.Fatalf("%q", header)
		}
	}
}

// PHP CookieFilterTest: "renders the script that sets the cookie"
func TestCookieFilterRendersTheScriptThatSetsTheCookie(t *testing.T) {
	cfg := filters.DefaultCookieConfig()
	cfg.Name, cfg.Value = "js_ok", "yes-1"
	filter, err := filters.NewCookieFilter(storage.NewInMemoryCounterStore(nil), clock.System{}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := `<script>document.cookie="js_ok=yes-1; path=/; max-age=2592000; SameSite=Lax"+(location.protocol==="https:"?"; Secure":"");</script>`
	if got := filter.Script(""); got != want {
		t.Fatal(got)
	}
	if got := filter.Script(`a"b`); !strings.HasPrefix(got, `<script nonce="a&quot;b">`) {
		t.Fatal(got)
	}
	// Go: htmlspecialchars() with ENT_QUOTES | ENT_SUBSTITUTE, byte for byte.
	if got := filter.Script("<'&>\xff"); !strings.HasPrefix(got, `<script nonce="&lt;&#039;&amp;&gt;`+"�"+`">`) {
		t.Fatal(got)
	}
}

// PHP CookieFilterTest: "only accepts plain tokens as the cookie name and value"
func TestCookieFilterOnlyAcceptsPlainTokensAsTheCookieNameAndValue(t *testing.T) {
	for _, c := range [][2]string{
		{"", "1"}, {"a b", "1"}, {"ssjd", `";alert(1);"`}, {"ssjd", ""}, {"a=b", "1"}, {"ssjd", strings.Repeat("x", 65)}, {"ssjd\n", "1"}, {"ssjd", "1\n"},
	} {
		cfg := filters.DefaultCookieConfig()
		cfg.Name, cfg.Value = c[0], c[1]
		_, err := filters.NewCookieFilter(storage.NewInMemoryCounterStore(nil), clock.System{}, cfg)
		if !errors.Is(err, filters.ErrInvalidArgument) || err.Error() != `The cookie name and value may only contain letters, digits, "_" and "-" (at most 64).` {
			t.Errorf("%q: %v", c, err)
		}
	}
}

// PHP CookieFilterTest: "rejects a limit or window below one"
func TestCookieFilterRejectsALimitOrWindowBelowOne(t *testing.T) {
	for _, c := range [][2]int{{0, 60}, {5, 0}} {
		cfg := filters.DefaultCookieConfig()
		cfg.Limit, cfg.Window = c[0], c[1]
		if _, err := filters.NewCookieFilter(storage.NewInMemoryCounterStore(nil), clock.System{}, cfg); !errors.Is(err, filters.ErrInvalidArgument) {
			t.Errorf("%v: %v", c, err)
		}
	}
	cfg := filters.DefaultCookieConfig()
	cfg.IPv6Prefix = 0
	if _, err := filters.NewCookieFilter(storage.NewInMemoryCounterStore(nil), clock.System{}, cfg); !errors.Is(err, filters.ErrInvalidArgument) {
		t.Error(err)
	}
}

// PHP CookieFilterTest: "starts the count of the client over when reset"
func TestCookieFilterStartsTheCountOfTheClientOverWhenReset(t *testing.T) {
	filter, _ := newCookieFilter(t)
	for range 3 {
		inspect(t, filter, ip(t, "192.0.2.1"))
	}
	reset(t, filter, ip(t, "192.0.2.1"))
	for range 2 {
		if inspect(t, filter, ip(t, "192.0.2.1")) != nil {
			t.Fatal("after reset")
		}
	}
	if got := inspect(t, filter, ip(t, "192.0.2.1")); got == nil || got.Action() != enums.ActionChallenge {
		t.Fatal("third")
	}
}

// Go: a failing counter store stops the filter with its error.
func TestCookieFilterReturnsTheStoreError(t *testing.T) {
	c := clock.NewFrozenAt(0)
	filter, _ := filters.NewCookieFilter(&fakes.FlakyCounters{Inner: storage.NewInMemoryCounterStore(c), FailAt: 1}, c, filters.DefaultCookieConfig())
	if verdict, err := filter.Inspect(context.Background(), ip(t, "192.0.2.1")); verdict != nil || !errors.Is(err, fakes.ErrFlaky) {
		t.Fatal(err)
	}
}
