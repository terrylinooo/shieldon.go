package logs_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/logs"
)

func mustEntry(t *testing.T, ip string, action enums.Action, reason enums.Reason, at time.Time, opts ...logs.EntryOption) logs.Entry {
	t.Helper()
	e, err := logs.NewEntry(ip, action, reason, at, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestRecordsAVerdictWithoutTheSessionID(t *testing.T) {
	visitor, err := inspection.NewVisitor(inspection.VisitorParams{
		IP: "::ffff:192.0.2.1", UserAgent: "curl/8.0", SessionID: "secret", Method: "delete", Path: "/admin",
	})
	if err != nil {
		t.Fatal(err)
	}
	entry, err := logs.FromVerdict(visitor, inspection.Deny(enums.ReasonUserAgentDenied, "curl", nil, nil), clock.At(5))
	if err != nil {
		t.Fatal(err)
	}
	got := []any{entry.IP(), entry.Action(), entry.Reason(), entry.Detail(), entry.Method(), entry.Path(), entry.UserAgent(), entry.ID(), entry.OccurredAt()}
	want := []any{"192.0.2.1", enums.ActionDeny, enums.ReasonUserAgentDenied, "curl", "DELETE", "/admin", "curl/8.0", int64(0), clock.At(5)}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("entry = %v, want %v", got, want)
	}
	if strings.Contains(fmt.Sprintf("%#v", entry), "secret") {
		t.Error("the entry holds the session id")
	}
}

func TestCutsLongTextWithoutSplittingACharacter(t *testing.T) {
	entry := mustEntry(t, "192.0.2.1", enums.ActionDeny, "", clock.At(0), logs.WithUserAgent("a"+strings.Repeat("é", 400)))
	if len(entry.UserAgent()) != 511 || !utf8.ValidString(entry.UserAgent()) {
		t.Errorf("user agent is %d bytes, valid %v", len(entry.UserAgent()), utf8.ValidString(entry.UserAgent()))
	}
}

func TestReplacesInvalidUTF8AndKeepsTheRestOfTheText(t *testing.T) {
	entry := mustEntry(t, "192.0.2.1", enums.ActionDeny, "", clock.At(0), logs.WithPath("/a&b<\xFF>\"é'"))
	if want := "/a&b<\uFFFD>\"é'"; entry.Path() != want {
		t.Errorf("path = %q, want %q", entry.Path(), want)
	}
}

// Each invalid sequence becomes one U+FFFD, spanning the bytes PHP's
// htmlspecialchars(ENT_SUBSTITUTE) spans (checked against PHP 8.4).
func TestReplacesEachInvalidSequenceAsPHPDoes(t *testing.T) {
	cases := map[string]string{
		"\xC3\x28":             "\uFFFD(",
		"\xC3":                 "\uFFFD",
		"\xC3\xC0":             "\uFFFD",
		"\xC3\xC3\xA9":         "\uFFFDé",
		"\xC1\xBF":             "\uFFFD\uFFFD",
		"\xFF\xFE":             "\uFFFD\uFFFD",
		"\xE2\x82":             "\uFFFD",
		"\xE2\x82A":            "\uFFFDA",
		"\xE2A":                "\uFFFDA",
		"\xE2\xC0\x80":         "\uFFFD",
		"\xE0\x80\x80":         "\uFFFD",
		"\xED\xA0\x80":         "\uFFFD",
		"\xE2\x82\xAC\xFF":     "€\uFFFD",
		"\xF0\x9F\x98":         "\uFFFD",
		"\xF0\x9F\x98A":        "\uFFFDA",
		"\xF0\x9FA":            "\uFFFDA",
		"\xF0A":                "\uFFFDA",
		"\xF0\x9F\xC0\x80":     "\uFFFD",
		"\xF0\x80\x80\x80":     "\uFFFD",
		"\xF4\x90\x80\x80":     "\uFFFD",
		"\xF0\x9F\x98\x80\xFF": "😀\uFFFD",
		"ok\xF5":               "ok\uFFFD",
	}
	for in, want := range cases {
		entry := mustEntry(t, "192.0.2.1", enums.ActionDeny, "", clock.At(0), logs.WithUserAgent(in))
		if entry.UserAgent() != want {
			t.Errorf("%q -> %q, want %q", in, entry.UserAgent(), want)
		}
	}
}

func TestKeepsTextThatFitsAndCutsOnACharacterBoundary(t *testing.T) {
	exact := strings.Repeat("d", logs.MaxDetail)
	entry := mustEntry(t, "192.0.2.1", enums.ActionDeny, "", clock.At(0),
		logs.WithDetail(exact+"x"), logs.WithMethod("verylongmethodnameindeed"), logs.WithPath("/"+strings.Repeat("p", 3000)))
	if entry.Detail() != exact || entry.Method() != "VERYLONGMETHODNA" || len(entry.Path()) != logs.MaxPath {
		t.Errorf("detail %d bytes, method %q, path %d bytes", len(entry.Detail()), entry.Method(), len(entry.Path()))
	}
	// The cut keeps the lead byte and one continuation byte of a "€".
	euro := mustEntry(t, "192.0.2.1", enums.ActionDeny, "", clock.At(0), logs.WithPath("/ab"+strings.Repeat("€", 1000)))
	if len(euro.Path()) != 2046 || !utf8.ValidString(euro.Path()) {
		t.Errorf("path is %d bytes, valid %v", len(euro.Path()), utf8.ValidString(euro.Path()))
	}
}

func TestDefaultsAndID(t *testing.T) {
	entry := mustEntry(t, "2001:DB8::1", enums.ActionAllow, "", time.Unix(7, 900_000_000))
	if entry.Method() != "GET" || entry.Path() != "/" || entry.UserAgent() != "" || entry.Detail() != "" || entry.Reason() != "" {
		t.Errorf("defaults: %q %q %q %q %q", entry.Method(), entry.Path(), entry.UserAgent(), entry.Detail(), entry.Reason())
	}
	if !entry.OccurredAt().Equal(clock.At(7)) || entry.IP() != "2001:db8::1" {
		t.Errorf("occurredAt %v, ip %q", entry.OccurredAt(), entry.IP())
	}
	if entry.WithID(9).ID() != 9 || entry.ID() != 0 {
		t.Error("WithID changed the original or did not set the id")
	}
	withOption := mustEntry(t, "192.0.2.1", enums.ActionAllow, "", clock.At(0), logs.WithEntryID(4))
	if withOption.ID() != 4 {
		t.Errorf("id = %d", withOption.ID())
	}
}

func TestRejectsAnInvalidAddress(t *testing.T) {
	_, err := logs.NewEntry("nope", enums.ActionDeny, "", clock.At(0))
	if !errors.Is(err, logs.ErrInvalidArgument) || err.Error() != `"nope" is not a valid IP address.` {
		t.Errorf("err = %v", err)
	}
	visitor, _ := inspection.NewVisitor(inspection.VisitorParams{IP: "192.0.2.1"})
	if _, err := logs.FromVerdict(visitor, inspection.Allow("", ""), clock.At(0)); err != nil {
		t.Errorf("FromVerdict: %v", err)
	}
}

// Go can spell an enum value PHP's enum types cannot hold: NewEntry
// refuses it, so no store ever holds a row it cannot read back.
func TestRejectsAnUnknownActionOrReason(t *testing.T) {
	cases := []struct {
		action enums.Action
		reason enums.Reason
		want   string
	}{
		{"", "", `"" is not a valid action.`},
		{"bogus", "", `"bogus" is not a valid action.`},
		{enums.ActionDeny, "bogus", `"bogus" is not a valid reason.`},
	}
	for _, c := range cases {
		_, err := logs.NewEntry("192.0.2.1", c.action, c.reason, clock.At(0))
		if !errors.Is(err, logs.ErrInvalidArgument) || err.Error() != c.want {
			t.Errorf("err = %v, want %q", err, c.want)
		}
	}
	if !(logs.Entry{}).IsZero() || mustEntry(t, "192.0.2.1", enums.ActionDeny, enums.ReasonIPDenied, clock.At(0)).IsZero() {
		t.Error("IsZero is wrong")
	}
}

func TestValidatesAQuery(t *testing.T) {
	cases := []struct {
		opt  logs.QueryOption
		want string
	}{
		{logs.ForIP("nope"), `"nope" is not a valid IP address.`},
		{logs.Limit(0), "The limit must be between 1 and 1000, 0 given."},
		{logs.Limit(1001), "The limit must be between 1 and 1000, 1001 given."},
		{logs.Offset(-1), "The offset cannot be negative, -1 given."},
		{logs.ForAction("bogus"), `"bogus" is not a valid action.`},
		{logs.ForReason("bogus"), `"bogus" is not a valid reason.`},
	}
	for _, c := range cases {
		_, err := logs.NewQuery(c.opt)
		if !errors.Is(err, logs.ErrInvalidArgument) || err.Error() != c.want {
			t.Errorf("err = %v, want %q", err, c.want)
		}
	}
}

func TestKeepsQueryTimesToTheSecond(t *testing.T) {
	q, err := logs.NewQuery(logs.ForIP("2001:DB8::1"), logs.Since(time.Unix(10, 900_000_000)), logs.Until(time.Unix(20, 5)))
	if err != nil {
		t.Fatal(err)
	}
	if q.IP() != "2001:db8::1" || q.Since().Unix() != 10 || q.Until().Unix() != 20 || q.Since().Nanosecond() != 0 {
		t.Errorf("ip %q, since %v, until %v", q.IP(), q.Since(), q.Until())
	}
	if q.Limit() != 50 || q.Offset() != 0 || q.Action() != "" || q.Reason() != "" {
		t.Errorf("defaults: %d %d %q %q", q.Limit(), q.Offset(), q.Action(), q.Reason())
	}
}

func TestQueryMatchesEachFilter(t *testing.T) {
	entry := mustEntry(t, "192.0.2.1", enums.ActionDeny, enums.ReasonIPDenied, clock.At(100))
	cases := []struct {
		opts []logs.QueryOption
		want bool
	}{
		{nil, true},
		{[]logs.QueryOption{logs.ForIP("192.0.2.1")}, true},
		{[]logs.QueryOption{logs.ForIP("192.0.2.2")}, false},
		{[]logs.QueryOption{logs.ForAction(enums.ActionDeny), logs.ForReason(enums.ReasonIPDenied)}, true},
		{[]logs.QueryOption{logs.ForAction(enums.ActionAllow)}, false},
		{[]logs.QueryOption{logs.ForReason(enums.ReasonManualBan)}, false},
		{[]logs.QueryOption{logs.Since(clock.At(100)), logs.Until(clock.At(101))}, true},
		{[]logs.QueryOption{logs.Since(clock.At(101))}, false},
		{[]logs.QueryOption{logs.Until(clock.At(100))}, false},
	}
	for i, c := range cases {
		q, err := logs.NewQuery(c.opts...)
		if err != nil {
			t.Fatal(err)
		}
		if got := q.Matches(entry); got != c.want {
			t.Errorf("case %d: Matches = %v, want %v", i, got, c.want)
		}
	}
}
