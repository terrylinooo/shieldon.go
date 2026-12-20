package checks_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/ipnet"
	"github.com/terrylinooo/shieldon.go/storage"
)

const googlebot = "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"

func googleResolver() *fakes.Resolver {
	return fakes.NewResolver(
		map[string]string{
			"66.249.66.1":         "crawl-66-249-66-1.googlebot.com",
			"2001:4860:4801:1::1": "crawl-v6.googlebot.com",
			"203.0.113.5":         "crawl-66-249-66-1.googlebot.com",
			"203.0.113.6":         "crawl.evilgooglebot.com",
		},
		map[string][]string{
			"crawl-66-249-66-1.googlebot.com": {"66.249.66.1"},
			"crawl-v6.googlebot.com":          {"2001:4860:4801:1:0:0:0:1"},
			"crawl.evilgooglebot.com":         {"203.0.113.6"},
		},
	)
}

// botRule returns a rule with a fresh in-memory store; edit changes PHP's
// defaults.
func botRule(t *testing.T, resolver contracts.HostnameResolver, c *clock.Frozen, edit func(*checks.TrustedBotConfig)) *checks.TrustedBotRule {
	t.Helper()
	if c == nil {
		c = clock.NewFrozenAt(1_728_000_000)
	}
	cfg := checks.DefaultTrustedBotConfig()
	if edit != nil {
		edit(&cfg)
	}
	rule, err := checks.NewTrustedBotRule(resolver, storage.NewInMemoryCounterStore(c), c, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return rule
}

func claimant(t *testing.T, address, userAgent string) *inspection.Visitor {
	t.Helper()
	return visitor(t, params{IP: address, UserAgent: userAgent})
}

// PHP TrustedBotRuleTest: "allows a crawler verified by reverse and forward DNS"
func TestTrustedBotRuleAllowsACrawlerVerifiedByReverseAndForwardDNS(t *testing.T) {
	for _, address := range []string{"66.249.66.1", "2001:4860:4801:1::1"} {
		v := inspect(t, botRule(t, googleResolver(), nil, nil), claimant(t, address, googlebot))
		if v == nil || v.Action() != enums.ActionAllow || v.Reason() != enums.ReasonTrustedBot || v.Detail() != "google" {
			t.Errorf("%s: %+v", address, v)
		}
	}
}

// PHP TrustedBotRuleTest: "denies an impostor whose PTR record is forged"
func TestTrustedBotRuleDeniesAnImpostorWhosePTRRecordIsForged(t *testing.T) {
	// 203.0.113.5 claims a googlebot.com PTR, but that name does not resolve back.
	v := inspect(t, botRule(t, googleResolver(), nil, nil), claimant(t, "203.0.113.5", googlebot))
	if v == nil || v.Action() != enums.ActionDeny || v.Reason() != enums.ReasonFakeTrustedBot || v.Detail() != "claims google, rDNS crawl-66-249-66-1.googlebot.com" {
		t.Fatalf("%+v", v)
	}
}

// PHP TrustedBotRuleTest: "denies an impostor under a look-alike domain or without PTR"
func TestTrustedBotRuleDeniesAnImpostorUnderALookAlikeDomainOrWithoutPTR(t *testing.T) {
	for address, detail := range map[string]string{"203.0.113.6": "claims google, rDNS crawl.evilgooglebot.com", "203.0.113.7": "claims google, rDNS none"} {
		if v := inspect(t, botRule(t, googleResolver(), nil, nil), claimant(t, address, googlebot)); v == nil || v.Reason() != enums.ReasonFakeTrustedBot || v.Detail() != detail {
			t.Errorf("%s: %+v", address, v)
		}
	}
}

// PHP TrustedBotRuleTest: "lets impostors continue when asked not to deny them"
func TestTrustedBotRuleLetsImpostorsContinueWhenAskedNotToDenyThem(t *testing.T) {
	rule := botRule(t, googleResolver(), nil, func(c *checks.TrustedBotConfig) { c.DenyImpostors = false })
	for range 2 {
		if inspect(t, rule, claimant(t, "203.0.113.7", googlebot)) != nil {
			t.Fatal("denied")
		}
	}
}

// PHP TrustedBotRuleTest: "does no DNS lookup for visitors that do not claim to be a bot"
func TestTrustedBotRuleDoesNoDNSLookupForVisitorsThatDoNotClaimToBeABot(t *testing.T) {
	resolver := googleResolver()
	if inspect(t, botRule(t, resolver, nil, nil), claimant(t, "66.249.66.1", "Mozilla/5.0 Firefox/133.0")) != nil || len(resolver.Lookups) != 0 {
		t.Fatal("looked up")
	}
}

// PHP TrustedBotRuleTest: "only accepts the domains of the bot the user agent claims"
func TestTrustedBotRuleOnlyAcceptsTheDomainsOfTheBotTheUserAgentClaims(t *testing.T) {
	resolver := fakes.NewResolver(map[string]string{"192.0.2.1": "msnbot-1.search.msn.com"}, map[string][]string{"msnbot-1.search.msn.com": {"192.0.2.1"}})
	if v := inspect(t, botRule(t, resolver, nil, nil), claimant(t, "192.0.2.1", googlebot)); v == nil || v.Reason() != enums.ReasonFakeTrustedBot {
		t.Fatal("google accepted")
	}
	if v := inspect(t, botRule(t, resolver, nil, nil), claimant(t, "192.0.2.1", "Mozilla/5.0 (compatible; bingbot/2.0)")); v == nil || v.Detail() != "bing" {
		t.Fatal("bing refused")
	}
}

// PHP TrustedBotRuleTest: "accepts custom bots"
func TestTrustedBotRuleAcceptsCustomBots(t *testing.T) {
	resolver := fakes.NewResolver(map[string]string{"192.0.2.9": "a.crawler.example.org"}, map[string][]string{"a.crawler.example.org": {"192.0.2.9"}})
	bot := must[checks.TrustedBot](t)(checks.NewTrustedBot("example", []string{"ExampleBot"}, []string{"crawler.example.org"}))
	rule := botRule(t, resolver, nil, func(c *checks.TrustedBotConfig) { c.Bots = []checks.TrustedBot{bot} })
	if v := inspect(t, rule, claimant(t, "192.0.2.9", "ExampleBot/1.0")); v == nil || v.Detail() != "example" {
		t.Fatal("custom bot")
	}
	if inspect(t, rule, claimant(t, "192.0.2.9", googlebot)) != nil {
		t.Fatal("default bot kept")
	}
	if bot.Name() != "example" || !reflect.DeepEqual(bot.UserAgents(), []string{"ExampleBot"}) || !reflect.DeepEqual(bot.Domains(), []string{"crawler.example.org"}) {
		t.Fatal("accessors")
	}
}

// PHP TrustedBotRuleTest: "ships defaults for the search engines and social networks 2.x trusted"
func TestTrustedBotRuleShipsDefaultsForTheSearchEnginesAndSocialNetworks(t *testing.T) {
	var names []string
	for _, bot := range checks.DefaultTrustedBots() {
		names = append(names, bot.Name())
	}
	if !reflect.DeepEqual(names, []string{"google", "bing", "yahoo", "yandex", "facebook", "twitter"}) {
		t.Fatal(names)
	}
}

// PHP TrustedBotRuleTest: "validates bot definitions"
func TestTrustedBotRuleValidatesBotDefinitions(t *testing.T) {
	c := clock.NewFrozenAt(1_728_000_000)
	config := func(edit func(*checks.TrustedBotConfig)) error {
		cfg := checks.DefaultTrustedBotConfig()
		edit(&cfg)
		_, err := checks.NewTrustedBotRule(fakes.NewResolver(nil, nil), storage.NewInMemoryCounterStore(c), c, cfg)
		return err
	}
	bot := func(name string, userAgents, domains []string) func() error {
		return func() error { _, err := checks.NewTrustedBot(name, userAgents, domains); return err }
	}
	for name, make := range map[string]func() error{
		"blank name":     bot(" ", []string{"x"}, []string{"x.com"}),
		"no user agents": bot("x", nil, []string{"x.com"}),
		"no domains":     bot("x", []string{"x"}, nil),
		"blank domain":   bot("x", []string{"x"}, []string{" "}),
		"blank agent":    bot("x", []string{""}, []string{"x.com"}),
		// PHP's "not a bot" cannot be written in Go.
		"zero lookups per client": func() error { return config(func(c *checks.TrustedBotConfig) { c.LookupsPerClient = 0 }) },
		"zero lookups in total":   func() error { return config(func(c *checks.TrustedBotConfig) { c.LookupsTotal = ptr(0) }) },
		"zero memory":             func() error { return config(func(c *checks.TrustedBotConfig) { c.RememberImpostors = 0 }) },
		"zero verified memory":    func() error { return config(func(c *checks.TrustedBotConfig) { c.RememberVerified = 0 }) },
		"IPv6 prefix":             func() error { return config(func(c *checks.TrustedBotConfig) { c.IPv6Prefix = 129 }) },
	} {
		if err := make(); !errors.Is(err, checks.ErrInvalidArgument) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := config(func(c *checks.TrustedBotConfig) { c.IPv6Prefix = 129 }); !errors.Is(err, ipnet.ErrInvalidIPv6Prefix) {
		t.Fatal(err)
	}
}

// PHP TrustedBotRuleTest: "remembers a verified crawler instead of looking it up again"
func TestTrustedBotRuleRemembersAVerifiedCrawlerInsteadOfLookingItUpAgain(t *testing.T) {
	c := clock.NewFrozenAt(1_728_000_000)
	resolver := googleResolver()
	rule := botRule(t, resolver, c, func(cfg *checks.TrustedBotConfig) { cfg.LookupsPerClient = 1 })
	for range 20 {
		if inspect(t, rule, claimant(t, "66.249.66.1", googlebot)).Action() != enums.ActionAllow {
			t.Fatal("not allowed")
		}
	}
	if !reflect.DeepEqual(resolver.Lookups, []string{"ptr 66.249.66.1", "addr crawl-66-249-66-1.googlebot.com"}) {
		t.Fatal(resolver.Lookups)
	}
	// The memory expires, and the crawler is verified afresh.
	c.Advance(3601 * time.Second)
	inspect(t, rule, claimant(t, "66.249.66.1", googlebot))
	if len(resolver.Lookups) != 4 {
		t.Fatal(resolver.Lookups)
	}
}

// PHP TrustedBotRuleTest: "remembers an impostor for a shorter time"
func TestTrustedBotRuleRemembersAnImpostorForAShorterTime(t *testing.T) {
	c := clock.NewFrozenAt(1_728_000_000)
	resolver := googleResolver()
	rule := botRule(t, resolver, c, func(cfg *checks.TrustedBotConfig) { cfg.RememberImpostors = 60 })
	for i := range 20 {
		v := inspect(t, rule, claimant(t, "203.0.113.7", googlebot))
		if v.Reason() != enums.ReasonFakeTrustedBot || (i > 0 && v.Detail() != "claims google, not verified recently") {
			t.Fatal(v.Detail())
		}
	}
	if !reflect.DeepEqual(resolver.Lookups, []string{"ptr 203.0.113.7"}) {
		t.Fatal(resolver.Lookups)
	}
	c.Advance(61 * time.Second)
	inspect(t, rule, claimant(t, "203.0.113.7", googlebot))
	if len(resolver.Lookups) != 2 {
		t.Fatal(resolver.Lookups)
	}
}

// PHP TrustedBotRuleTest: "remembers each spelling of an address as one"
func TestTrustedBotRuleRemembersEachSpellingOfAnAddressAsOne(t *testing.T) {
	resolver := googleResolver()
	rule := botRule(t, resolver, nil, nil)
	inspect(t, rule, claimant(t, "66.249.66.1", googlebot))
	if inspect(t, rule, claimant(t, "::ffff:66.249.66.1", googlebot)).Action() != enums.ActionAllow || len(resolver.Lookups) != 2 {
		t.Fatal(resolver.Lookups)
	}
}

// PHP TrustedBotRuleTest: "does not let a verification for one bot vouch for another"
func TestTrustedBotRuleDoesNotLetAVerificationForOneBotVouchForAnother(t *testing.T) {
	rule := botRule(t, googleResolver(), nil, nil)
	inspect(t, rule, claimant(t, "66.249.66.1", googlebot))
	if v := inspect(t, rule, claimant(t, "66.249.66.1", "Mozilla/5.0 (compatible; bingbot/2.0)")); v.Reason() != enums.ReasonFakeTrustedBot {
		t.Fatal(v.Reason())
	}
}

// PHP TrustedBotRuleTest: "caps fresh lookups per IPv6 network, so rotating addresses cannot tie up workers"
func TestTrustedBotRuleCapsFreshLookupsPerIPv6Network(t *testing.T) {
	c := clock.NewFrozenAt(1_728_000_000)
	resolver := fakes.NewResolver(nil, nil)
	rule := botRule(t, resolver, c, func(cfg *checks.TrustedBotConfig) { cfg.LookupsPerClient = 3; cfg.LookupsTotal = nil })
	var verdicts []*inspection.Verdict
	// Every request comes from a new address in the same /64.
	for i := 1; i <= 50; i++ {
		verdicts = append(verdicts, inspect(t, rule, claimant(t, fmt.Sprintf("2001:db8:1:2::%x", i), googlebot)))
	}
	if len(resolver.Lookups) != 3 || verdicts[0].Reason() != enums.ReasonFakeTrustedBot {
		t.Fatal(resolver.Lookups)
	}
	// Over budget, a claim is neither verified nor denied: it goes on to the filters.
	for _, v := range verdicts[3:] {
		if v != nil {
			t.Fatal(v)
		}
	}
	// Another network has its own budget.
	inspect(t, rule, claimant(t, "2001:db8:1:3::1", googlebot))
	if len(resolver.Lookups) != 4 {
		t.Fatal(resolver.Lookups)
	}
	// The budget is per minute.
	c.Advance(60 * time.Second)
	inspect(t, rule, claimant(t, "2001:db8:1:2::ffff", googlebot))
	if len(resolver.Lookups) != 5 {
		t.Fatal(resolver.Lookups)
	}
}

// PHP TrustedBotRuleTest: "keeps the budget in the store, so rules built per request share it"
func TestTrustedBotRuleKeepsTheBudgetInTheStore(t *testing.T) {
	c := clock.NewFrozenAt(1_728_000_000)
	resolver := fakes.NewResolver(nil, nil)
	store := storage.NewInMemoryCounterStore(c)
	cfg := checks.DefaultTrustedBotConfig()
	cfg.LookupsPerClient, cfg.LookupsTotal = 3, nil
	for i := 1; i <= 10; i++ {
		rule := must[*checks.TrustedBotRule](t)(checks.NewTrustedBotRule(resolver, store, c, cfg))
		inspect(t, rule, claimant(t, fmt.Sprintf("2001:db8:1:2::%x", i), googlebot))
	}
	if len(resolver.Lookups) != 3 {
		t.Fatal(resolver.Lookups)
	}
}

// PHP TrustedBotRuleTest: "caps fresh lookups across all clients"
func TestTrustedBotRuleCapsFreshLookupsAcrossAllClients(t *testing.T) {
	resolver := fakes.NewResolver(nil, nil)
	rule := botRule(t, resolver, nil, func(cfg *checks.TrustedBotConfig) { cfg.LookupsPerClient = 10; cfg.LookupsTotal = ptr(5) })
	// A /48 holds 65536 /64 networks; the total cap still holds.
	for i := 1; i <= 50; i++ {
		inspect(t, rule, claimant(t, fmt.Sprintf("2001:db8:1:%x::1", i), googlebot))
	}
	if len(resolver.Lookups) != 5 {
		t.Fatal(resolver.Lookups)
	}
}

// PHP TrustedBotRuleTest: "still serves remembered crawlers when the budget is spent"
func TestTrustedBotRuleStillServesRememberedCrawlersWhenTheBudgetIsSpent(t *testing.T) {
	resolver := googleResolver()
	rule := botRule(t, resolver, nil, func(cfg *checks.TrustedBotConfig) { cfg.LookupsTotal = ptr(1) })
	inspect(t, rule, claimant(t, "66.249.66.1", googlebot))
	inspect(t, rule, claimant(t, "203.0.113.9", googlebot))
	if inspect(t, rule, claimant(t, "66.249.66.1", googlebot)).Action() != enums.ActionAllow || len(resolver.Lookups) != 2 {
		t.Fatal(resolver.Lookups)
	}
}

// PHP TrustedBotRuleTest: "says which addresses it verified recently, without a lookup"
func TestTrustedBotRuleSaysWhichAddressesItVerifiedRecently(t *testing.T) {
	c := clock.NewFrozenAt(1_728_000_000)
	resolver := googleResolver()
	rule := botRule(t, resolver, c, func(cfg *checks.TrustedBotConfig) { cfg.RememberVerified = 60 })
	ctx := context.Background()
	verified := func(address string) bool {
		t.Helper()
		ok, err := rule.IsVerified(ctx, address)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if verified("66.249.66.1") {
		t.Fatal("verified before a visit")
	}
	inspect(t, rule, claimant(t, "66.249.66.1", googlebot))
	inspect(t, rule, claimant(t, "2001:4860:4801:1::1", googlebot))
	inspect(t, rule, claimant(t, "203.0.113.6", googlebot))
	lookups := append([]string(nil), resolver.Lookups...)
	if !verified("66.249.66.1") || !verified("2001:4860:4801:0001:0:0:0:1") || verified("203.0.113.6") || verified("not an ip") || !reflect.DeepEqual(resolver.Lookups, lookups) {
		t.Fatal("verified")
	}
	c.Advance(61 * time.Second)
	if verified("66.249.66.1") {
		t.Fatal("remembered too long")
	}
}

// Go: every counter or DNS failure stops the rule with its error.
func TestTrustedBotRuleReturnsTheStoreAndResolverErrors(t *testing.T) {
	ctx := context.Background()
	c := clock.NewFrozenAt(1_728_000_000)
	newRule := func(resolver contracts.HostnameResolver, failAt int) *checks.TrustedBotRule {
		counters := &fakes.FlakyCounters{Inner: storage.NewInMemoryCounterStore(c), FailAt: failAt}
		return must[*checks.TrustedBotRule](t)(checks.NewTrustedBotRule(resolver, counters, c, checks.DefaultTrustedBotConfig()))
	}
	// Calls for a fresh Googlebot: the verified get, the impostor get, the
	// client hit, the total hit, then the verified increment.
	for failAt := 1; failAt <= 5; failAt++ {
		if _, err := newRule(googleResolver(), failAt).Inspect(ctx, claimant(t, "66.249.66.1", googlebot)); !errors.Is(err, fakes.ErrFlaky) {
			t.Errorf("call %d: %v", failAt, err)
		}
	}
	// ... and the impostor increment.
	if _, err := newRule(googleResolver(), 5).Inspect(ctx, claimant(t, "203.0.113.7", googlebot)); !errors.Is(err, fakes.ErrFlaky) {
		t.Fatal(err)
	}
	if _, err := newRule(googleResolver(), 1).IsVerified(ctx, "66.249.66.1"); !errors.Is(err, fakes.ErrFlaky) {
		t.Fatal(err)
	}
	failure := errors.New("dns down")
	resolver := googleResolver()
	resolver.Err = failure
	if _, err := newRule(resolver, 0).Inspect(ctx, claimant(t, "66.249.66.1", googlebot)); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	forward := &failingForward{googleResolver(), failure}
	if _, err := newRule(forward, 0).Inspect(ctx, claimant(t, "66.249.66.1", googlebot)); !errors.Is(err, failure) {
		t.Fatal(err)
	}
}
