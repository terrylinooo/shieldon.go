package checks_test

import (
	"context"
	"errors"
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// PHP IpRuleTest: "passes visitors on neither list to the next stage"
func TestIPRulePassesVisitorsOnNeitherListToTheNextStage(t *testing.T) {
	rule := must[*checks.IPRule](t)(checks.NewIPRule([]string{"192.0.2.1"}, []string{"198.51.100.0/24"}, false))
	if inspect(t, rule, ip(t, "203.0.113.1")) != nil {
		t.Fatal("decided")
	}
}

// PHP IpRuleTest: "allows listed addresses and ranges"
func TestIPRuleAllowsListedAddressesAndRanges(t *testing.T) {
	rule := must[*checks.IPRule](t)(checks.NewIPRule([]string{"192.0.2.1", "2001:db8::/32"}, nil, false))
	for _, address := range []string{"192.0.2.1", "2001:db8:dead:beef::1", "::ffff:192.0.2.1"} {
		if v := inspect(t, rule, ip(t, address)); v == nil || v.Action() != enums.ActionAllow || v.Reason() != enums.ReasonIPAllowed {
			t.Errorf("%s", address)
		}
	}
}

// PHP IpRuleTest: "denies listed addresses and ranges and names the entry"
func TestIPRuleDeniesListedAddressesAndRangesAndNamesTheEntry(t *testing.T) {
	rule := must[*checks.IPRule](t)(checks.NewIPRule(nil, []string{"198.51.100.0/24", "2001:db8::/48"}, false))
	v := inspect(t, rule, ip(t, "2001:db8:0:1::9"))
	if v.Action() != enums.ActionDeny || v.Reason() != enums.ReasonIPDenied || v.Detail() != "2001:db8::/48" {
		t.Fatalf("%+v", v)
	}
}

// PHP IpRuleTest: "lets the allow list win over the deny list"
func TestIPRuleLetsTheAllowListWinOverTheDenyList(t *testing.T) {
	rule := must[*checks.IPRule](t)(checks.NewIPRule([]string{"192.0.2.7"}, []string{"192.0.2.0/24"}, false))
	if v := inspect(t, rule, ip(t, "192.0.2.7")); v.Reason() != enums.ReasonIPAllowed {
		t.Fatal(v.Reason())
	}
}

// PHP IpRuleTest: "denies everyone else when denyAll is on"
func TestIPRuleDeniesEveryoneElseWhenDenyAllIsOn(t *testing.T) {
	rule := must[*checks.IPRule](t)(checks.NewIPRule([]string{"192.0.2.7"}, nil, true))
	if inspect(t, rule, ip(t, "192.0.2.7")).Action() != enums.ActionAllow {
		t.Fatal("allowed address")
	}
	if v := inspect(t, rule, ip(t, "192.0.2.8")); v.Action() != enums.ActionDeny || v.Reason() != enums.ReasonIPDenied || v.Detail() != "not on the allow list" {
		t.Fatalf("%+v", v)
	}
}

// PHP IpRuleTest: "accepts any iterable list": a Go slice is the one list.

// PHP IpRuleTest: "fails loudly on a malformed entry instead of ignoring it"
func TestIPRuleFailsLoudlyOnAMalformedEntryInsteadOfIgnoringIt(t *testing.T) {
	_, err := checks.NewIPRule(nil, []string{"192.0.2.0/24", "192.0.2.300"}, false)
	if !errors.Is(err, checks.ErrInvalidArgument) || !errors.Is(err, ipnet.ErrInvalidRange) || err.Error() != `"192.0.2.300" is not a valid IP address or CIDR range.` {
		t.Fatal(err)
	}
	if _, err := checks.NewIPRule([]string{"x"}, nil, false); !errors.Is(err, checks.ErrInvalidArgument) {
		t.Fatal(err)
	}
}

// PHP UserAgentRuleTest: "denies user agents containing a listed fragment, case-insensitively"
func TestUserAgentRuleDeniesUserAgentsContainingAListedFragment(t *testing.T) {
	rule := must[*checks.UserAgentRule](t)(checks.NewUserAgentRule([]string{"AhrefsBot", "semrush"}, false))
	v := inspect(t, rule, visitor(t, params{IP: "192.0.2.1", UserAgent: "Mozilla/5.0 (compatible; SemrushBot/7~bl)"}))
	if v.Reason() != enums.ReasonUserAgentDenied || v.Detail() != "semrush" {
		t.Fatalf("%+v", v)
	}
}

// PHP UserAgentRuleTest: "passes other user agents"
func TestUserAgentRulePassesOtherUserAgents(t *testing.T) {
	rule := must[*checks.UserAgentRule](t)(checks.NewUserAgentRule([]string{"AhrefsBot"}, false))
	if inspect(t, rule, visitor(t, params{IP: "192.0.2.1", UserAgent: "Mozilla/5.0 (X11; Linux x86_64) Firefox/133.0"})) != nil {
		t.Fatal("denied")
	}
}

// PHP UserAgentRuleTest: "treats fragments as text, not patterns"
func TestUserAgentRuleTreatsFragmentsAsTextNotPatterns(t *testing.T) {
	rule := must[*checks.UserAgentRule](t)(checks.NewUserAgentRule([]string{"bot.*(", "a|b"}, false))
	if inspect(t, rule, visitor(t, params{IP: "192.0.2.1", UserAgent: "abot-crawler"})) != nil {
		t.Fatal("pattern")
	}
	if v := inspect(t, rule, visitor(t, params{IP: "192.0.2.1", UserAgent: "xx bot.*( yy"})); v == nil || v.Detail() != "bot.*(" {
		t.Fatal("text")
	}
}

// PHP UserAgentRuleTest: "denies an empty or blank user agent only when asked to"
func TestUserAgentRuleDeniesAnEmptyOrBlankUserAgentOnlyWhenAskedTo(t *testing.T) {
	plain := must[*checks.UserAgentRule](t)(checks.NewUserAgentRule(nil, false))
	strict := must[*checks.UserAgentRule](t)(checks.NewUserAgentRule(nil, true))
	for _, userAgent := range []string{"", "  \t"} {
		v := visitor(t, params{IP: "192.0.2.1", UserAgent: userAgent})
		if inspect(t, plain, v) != nil {
			t.Errorf("%q denied", userAgent)
		}
		if got := inspect(t, strict, v); got == nil || got.Reason() != enums.ReasonUserAgentDenied || got.Detail() != "empty user agent" {
			t.Errorf("%q passed", userAgent)
		}
	}
}

// PHP UserAgentRuleTest: "rejects blank fragments, which would match everyone"
func TestUserAgentRuleRejectsBlankFragments(t *testing.T) {
	_, err := checks.NewUserAgentRule([]string{"curl", " "}, false)
	if !errors.Is(err, checks.ErrInvalidArgument) || err.Error() != "Every user agent fragment must be a non-blank string." {
		t.Fatal(err)
	}
}

func browserHeaders(extra map[string]string) map[string]string {
	headers := map[string]string{"Accept": "text/html", "Accept-Language": "en", "Accept-Encoding": "gzip"}
	for k, v := range extra {
		headers[k] = v
	}
	return headers
}

// PHP HeaderRuleTest: "denies a header containing a listed fragment"
func TestHeaderRuleDeniesAHeaderContainingAListedFragment(t *testing.T) {
	rule := must[*checks.HeaderRule](t)(checks.NewHeaderRule([]checks.HeaderFragments{
		{Name: "X-Scanner", Fragments: []string{"sqlmap", "nikto"}},
		{Name: "Via", Fragments: []string{"evil-proxy"}},
	}, nil))
	if v := inspect(t, rule, visitor(t, params{IP: "192.0.2.1", Headers: map[string]string{"x-scanner": "Nikto/2.5"}})); v == nil || v.Reason() != enums.ReasonHeaderDenied {
		t.Fatal("x-scanner")
	}
	if v := inspect(t, rule, visitor(t, params{IP: "192.0.2.1", Headers: map[string]string{"Via": "1.1 EVIL-PROXY"}})); v == nil || v.Detail() != "via" {
		t.Fatal("via")
	}
	if inspect(t, rule, visitor(t, params{IP: "192.0.2.1", Headers: map[string]string{"Via": "1.1 cdn"}})) != nil || inspect(t, rule, ip(t, "192.0.2.1")) != nil {
		t.Fatal("passed")
	}
}

// PHP HeaderRuleTest: "denies a request missing a required header"
func TestHeaderRuleDeniesARequestMissingARequiredHeader(t *testing.T) {
	rule := must[*checks.HeaderRule](t)(checks.NewHeaderRule(nil, []string{"Accept", "Accept-Language", "Accept-Encoding"}))
	if inspect(t, rule, visitor(t, params{IP: "192.0.2.1", Headers: browserHeaders(nil)})) != nil {
		t.Fatal("browser denied")
	}
	v := inspect(t, rule, visitor(t, params{IP: "192.0.2.1", Headers: map[string]string{"Accept": "text/html", "Accept-Encoding": "gzip"}}))
	if v.Reason() != enums.ReasonHeaderDenied || v.Detail() != "missing accept-language" {
		t.Fatalf("%+v", v)
	}
}

// PHP HeaderRuleTest: "treats a blank required header as missing"
func TestHeaderRuleTreatsABlankRequiredHeaderAsMissing(t *testing.T) {
	rule := must[*checks.HeaderRule](t)(checks.NewHeaderRule(nil, []string{"Accept-Language"}))
	if v := inspect(t, rule, visitor(t, params{IP: "192.0.2.1", Headers: map[string]string{"Accept-Language": "  "}})); v == nil || v.Reason() != enums.ReasonHeaderDenied {
		t.Fatal("blank passed")
	}
}

// PHP HeaderRuleTest: "does nothing without configuration"
func TestHeaderRuleDoesNothingWithoutConfiguration(t *testing.T) {
	if inspect(t, must[*checks.HeaderRule](t)(checks.NewHeaderRule(nil, nil)), ip(t, "192.0.2.1")) != nil {
		t.Fatal("decided")
	}
}

// PHP HeaderRuleTest: "rejects blank header names and fragments"
func TestHeaderRuleRejectsBlankHeaderNamesAndFragments(t *testing.T) {
	for name, c := range map[string]struct {
		deny    []checks.HeaderFragments
		require []string
	}{
		"blank deny name":     {[]checks.HeaderFragments{{Name: " ", Fragments: []string{"x"}}}, nil},
		"blank fragment":      {[]checks.HeaderFragments{{Name: "Via", Fragments: []string{""}}}, nil},
		"blank required name": {nil, []string{""}},
		// PHP's "non-string required name" cannot be written in Go.
	} {
		if _, err := checks.NewHeaderRule(c.deny, c.require); !errors.Is(err, checks.ErrInvalidArgument) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Go: a header named twice keeps its first place and its last fragments,
// as a PHP array does.
func TestHeaderRuleKeepsTheLastFragmentsOfAHeaderNamedTwice(t *testing.T) {
	rule := must[*checks.HeaderRule](t)(checks.NewHeaderRule([]checks.HeaderFragments{
		{Name: "Via", Fragments: []string{"old"}},
		{Name: "X-A", Fragments: []string{"a"}},
		{Name: "VIA ", Fragments: []string{"new"}},
	}, nil))
	if inspect(t, rule, visitor(t, params{IP: "192.0.2.1", Headers: map[string]string{"Via": "old"}})) != nil {
		t.Fatal("old fragments kept")
	}
	if v := inspect(t, rule, visitor(t, params{IP: "192.0.2.1", Headers: map[string]string{"Via": "new", "X-A": "a"}})); v == nil || v.Detail() != "via" {
		t.Fatal("first place lost")
	}
}

// PHP RdnsRuleTest: "does no lookup when nothing is configured"
func TestRDNSRuleDoesNoLookupWhenNothingIsConfigured(t *testing.T) {
	resolver := fakes.NewResolver(nil, nil)
	if inspect(t, must[*checks.RDNSRule](t)(checks.NewRDNSRule(resolver, nil, false, false)), ip(t, "192.0.2.1")) != nil || len(resolver.Lookups) != 0 {
		t.Fatal("looked up")
	}
}

// PHP RdnsRuleTest: "denies hostnames under a listed domain"
func TestRDNSRuleDeniesHostnamesUnderAListedDomain(t *testing.T) {
	resolver := fakes.NewResolver(map[string]string{"192.0.2.1": "node7.webcrawler.link", "192.0.2.2": "webcrawler.link.example.com"}, nil)
	rule := must[*checks.RDNSRule](t)(checks.NewRDNSRule(resolver, []string{".webcrawler.link"}, false, false))
	if v := inspect(t, rule, ip(t, "192.0.2.1")); v == nil || v.Reason() != enums.ReasonRDNSDenied || v.Detail() != "node7.webcrawler.link" {
		t.Fatalf("%+v", v)
	}
	if inspect(t, rule, ip(t, "192.0.2.2")) != nil || inspect(t, rule, ip(t, "192.0.2.3")) != nil {
		t.Fatal("passed")
	}
}

// PHP RdnsRuleTest: "denies addresses without a PTR record when a hostname is required"
func TestRDNSRuleDeniesAddressesWithoutAPTRRecordWhenAHostnameIsRequired(t *testing.T) {
	rule := must[*checks.RDNSRule](t)(checks.NewRDNSRule(fakes.NewResolver(nil, nil), nil, true, false))
	if v := inspect(t, rule, ip(t, "192.0.2.1")); v == nil || v.Detail() != "no reverse DNS record" {
		t.Fatalf("%+v", v)
	}
}

// PHP RdnsRuleTest: "requires forward-confirmed reverse DNS when asked to"
func TestRDNSRuleRequiresForwardConfirmedReverseDNSWhenAskedTo(t *testing.T) {
	resolver := fakes.NewResolver(
		map[string]string{"192.0.2.1": "host.example.com", "192.0.2.2": "spoofed.example.com", "2001:db8::5": "v6.example.com"},
		map[string][]string{"host.example.com": {"192.0.2.1"}, "spoofed.example.com": {"198.51.100.1"}, "v6.example.com": {"2001:db8:0:0::5"}},
	)
	rule := must[*checks.RDNSRule](t)(checks.NewRDNSRule(resolver, nil, false, true))
	if inspect(t, rule, ip(t, "192.0.2.1")) != nil || inspect(t, rule, ip(t, "2001:db8::5")) != nil {
		t.Fatal("confirmed denied")
	}
	if v := inspect(t, rule, ip(t, "192.0.2.2")); v == nil || v.Reason() != enums.ReasonRDNSDenied || v.Detail() != "spoofed.example.com does not resolve back" {
		t.Fatalf("%+v", v)
	}
	if v := inspect(t, rule, ip(t, "192.0.2.3")); v == nil || v.Reason() != enums.ReasonRDNSDenied {
		t.Fatal("no record passed")
	}
}

// Go: a failing lookup stops the rule with its error; a blank domain is
// refused.
func TestRDNSRuleReturnsTheResolverError(t *testing.T) {
	failure := errors.New("dns down")
	resolver := fakes.NewResolver(map[string]string{"192.0.2.1": "host.example.com"}, nil)
	resolver.Err = failure
	rule := must[*checks.RDNSRule](t)(checks.NewRDNSRule(resolver, nil, true, true))
	if _, err := rule.Inspect(context.Background(), ip(t, "192.0.2.1")); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	forward := &failingForward{fakes.NewResolver(map[string]string{"192.0.2.1": "host.example.com"}, nil), failure}
	rule = must[*checks.RDNSRule](t)(checks.NewRDNSRule(forward, nil, false, true))
	if _, err := rule.Inspect(context.Background(), ip(t, "192.0.2.1")); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if _, err := checks.NewRDNSRule(resolver, []string{" "}, false, false); !errors.Is(err, checks.ErrInvalidArgument) || err.Error() != "Every rDNS domain fragment must be a non-blank string." {
		t.Fatal(err)
	}
}

// failingForward answers PTR lookups and fails forward ones.
type failingForward struct {
	*fakes.Resolver
	err error
}

func (r *failingForward) Addresses(context.Context, string) ([]string, error) { return nil, r.err }
