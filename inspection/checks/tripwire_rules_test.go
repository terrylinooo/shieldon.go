package checks_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/honeypot"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/probes"
)

func banFor(t *testing.T, seconds int64) inspection.BanRequest {
	t.Helper()
	return must[inspection.BanRequest](t)(inspection.BanFor(seconds))
}

func waiting(t *testing.T, ban inspection.BanRequest, after, within int) inspection.BanRequest {
	t.Helper()
	return must[inspection.BanRequest](t)(ban.WaitingFor(after, within))
}

func sameBan(t *testing.T, v *inspection.Verdict, want *inspection.BanRequest) {
	t.Helper()
	if v == nil {
		t.Fatal("no verdict")
	}
	if !reflect.DeepEqual(v.Ban(), want) {
		t.Fatalf("ban %+v, want %+v", v.Ban(), want)
	}
}

func wireVisitor(t *testing.T, headers map[string]string, userAgent string) *inspection.Visitor {
	return visitor(t, params{IP: "203.0.113.7", UserAgent: userAgent, Headers: headers, Path: "/.env"})
}

// What a browser sends for each way a page on another site can make it
// request a URL.
var crossSiteRequests = map[string]map[string]string{
	"an <img> on another site":           {"sec-fetch-site": "cross-site", "sec-fetch-dest": "image", "sec-fetch-mode": "no-cors"},
	"a link followed from another site":  {"sec-fetch-site": "cross-site", "sec-fetch-dest": "document", "sec-fetch-mode": "navigate"},
	"a prefetch from another site":       {"sec-fetch-site": "cross-site", "sec-fetch-dest": "empty", "sec-fetch-mode": "no-cors", "sec-purpose": "prefetch"},
	"fetch() from a sibling subdomain":   {"sec-fetch-site": "same-site", "sec-fetch-dest": "empty", "sec-fetch-mode": "cors"},
	"a scanner forging cross-site alone": {"sec-fetch-site": "cross-site"},
	"in another letter case":             {"sec-fetch-site": " Cross-Site "},
}

// PHP TripwireTest: "denies, without a ban, a request a browser made for another site while the toggle is off"
func TestTripwireDeniesWithoutABanARequestABrowserMadeForAnotherSite(t *testing.T) {
	wire := checks.NewTripwire(banFor(t, 3600), nil, false)
	for name, headers := range crossSiteRequests {
		v := wire.Trip(wireVisitor(t, headers, "Mozilla/5.0"), enums.ReasonScanProbe, "/.env")
		if v.Action() != enums.ActionDeny || v.Reason() != enums.ReasonScanProbe || v.Ban() != nil || !strings.HasSuffix(v.Detail(), ": a browser's request, not banned") {
			t.Errorf("%s: %+v", name, v)
		}
		if checks.Bannable(wireVisitor(t, headers, "Mozilla/5.0"), false) {
			t.Errorf("%s: bannable", name)
		}
	}
}

// PHP TripwireTest: "bans a request made for another site, whatever its other headers, while the toggle is on"
func TestTripwireBansARequestMadeForAnotherSiteWhileTheToggleIsOn(t *testing.T) {
	ban := banFor(t, 3600)
	wire := checks.NewTripwire(ban, nil, true)
	for name, headers := range crossSiteRequests {
		v := wire.Trip(wireVisitor(t, headers, "Mozilla/5.0"), enums.ReasonScanProbe, "/.env")
		if v.Detail() != "/.env" || !checks.Bannable(wireVisitor(t, headers, "Mozilla/5.0"), true) {
			t.Errorf("%s: %s", name, v.Detail())
		}
		sameBan(t, v, &ban)
	}
	if !wire.BanCrossSite() || !reflect.DeepEqual(wire.Ban(), ban) || len(wire.Crawlers()) != 0 {
		t.Fatal("accessors")
	}
}

// PHP TripwireTest: "changes nothing else with the toggle on: what the site's own pages make stays unbanned"
func TestTripwireChangesNothingElseWithTheToggleOn(t *testing.T) {
	for name, headers := range map[string]map[string]string{
		"an <img> in a comment on the site":    {"sec-fetch-site": "same-origin", "sec-fetch-dest": "image", "sec-fetch-mode": "no-cors"},
		"a link opened from a mail":            {"sec-fetch-site": "none", "sec-fetch-dest": "document", "sec-fetch-mode": "navigate"},
		"a prefetch without Sec-Fetch headers": {"sec-purpose": "prefetch"},
		"a destination alone":                  {"sec-fetch-dest": "script"},
	} {
		if checks.Bannable(wireVisitor(t, headers, "Mozilla/5.0"), true) {
			t.Errorf("%s", name)
		}
	}
}

// PHP TripwireTest: "bans a scanner and the site's own script either way"
func TestTripwireBansAScannerAndTheSitesOwnScriptEitherWay(t *testing.T) {
	for _, toggle := range []bool{false, true} {
		own := map[string]string{"sec-fetch-site": "same-origin", "sec-fetch-dest": "empty", "sec-fetch-mode": "cors"}
		if !checks.Bannable(wireVisitor(t, nil, "Mozilla/5.0"), toggle) || !checks.Bannable(wireVisitor(t, own, "Mozilla/5.0"), toggle) {
			t.Errorf("toggle %v", toggle)
		}
	}
}

// PHP TripwireTest: "keeps the wait of the ban for a claimed crawler, shortening only its length"
func TestTripwireKeepsTheWaitOfTheBanForAClaimedCrawler(t *testing.T) {
	wire := checks.NewTripwire(waiting(t, inspection.BanForGood(), 3, 600), checks.DefaultTrustedBots(), false)
	v := wire.Trip(wireVisitor(t, nil, "Mozilla/5.0 (compatible; Googlebot/2.1)"), enums.ReasonScanProbe, "/.env (dotfiles: **/.env)")
	if v.Detail() != "/.env (dotfiles: **/.env), claims google unverified" || len(wire.Crawlers()) != len(checks.DefaultTrustedBots()) {
		t.Fatal(v.Detail())
	}
	want := waiting(t, banFor(t, checks.ClaimedCrawlerSeconds), 3, 600)
	sameBan(t, v, &want)
}

// PHP TripwireTest: "refuses a crawler that is not a TrustedBot": the Go
// type allows only TrustedBot values.

const honeypotRuleTrap = "/checkout/paypal/capture/b81d04f6a2"

func trapSet(t *testing.T) *honeypot.TrapSet {
	t.Helper()
	return must[*honeypot.TrapSet](t)(honeypot.NewTrapSet([]honeypot.Trap{
		{Path: "/api/v2/payments/apple-pay/validate-merchant/7f3a9c2e", Family: "apple-pay", Name: "paymentsApplePayValidateMerchant"},
		{Path: honeypotRuleTrap, Family: "paypal", Name: "checkoutPaypalCapture"},
	}, time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)))
}

func trapVisitor(t *testing.T, userAgent string, headers map[string]string, path string) *inspection.Visitor {
	return visitor(t, params{IP: "203.0.113.7", UserAgent: userAgent, Headers: headers, Path: path})
}

func honeypotRule(t *testing.T, traps checks.TrapSource, edit func(*checks.HoneypotConfig)) *checks.HoneypotRule {
	t.Helper()
	cfg := checks.DefaultHoneypotConfig()
	if edit != nil {
		edit(&cfg)
	}
	return must[*checks.HoneypotRule](t)(checks.NewHoneypotRule(traps, cfg))
}

// PHP HoneypotRuleTest: "describes itself as a rule that denies and asks for bans, checked in memory"
func TestHoneypotRuleDescribesItself(t *testing.T) {
	stage := honeypotRule(t, trapSet(t), nil).Describe()
	if stage.ID != "honeypot" || stage.Kind != enums.StageKindRule || !reflect.DeepEqual(stage.Verdicts, []enums.Action{enums.ActionDeny}) ||
		stage.Cost != enums.StageCostMemory || !stage.Bans || !reflect.DeepEqual(stage.Settings, []string{"honeypot."}) {
		t.Fatalf("%+v", stage)
	}
}

// PHP HoneypotRuleTest: "denies a request for a trap and asks for a ban of a day"
func TestHoneypotRuleDeniesARequestForATrapAndAsksForABanOfADay(t *testing.T) {
	v := inspect(t, honeypotRule(t, trapSet(t), nil), visitor(t, params{IP: "203.0.113.7", UserAgent: "curl/8.5", Method: "POST", Path: "/Checkout/PayPal/capture/b81d04f6a2/?x=1"}))
	if v.Action() != enums.ActionDeny || v.Reason() != enums.ReasonHoneypot || v.Detail() != honeypotRuleTrap || len(v.Context()) != 0 || len(v.VisibleContext()) != 0 {
		t.Fatalf("%+v", v)
	}
	day := banFor(t, 86400)
	sameBan(t, v, &day)
}

// PHP HoneypotRuleTest: "asks for the ban it is set to, or one for good"
func TestHoneypotRuleAsksForTheBanItIsSetToOrOneForGood(t *testing.T) {
	hour := banFor(t, 3600)
	sameBan(t, inspect(t, honeypotRule(t, trapSet(t), func(c *checks.HoneypotConfig) { c.BanSeconds = ptr(int64(3600)) }), trapVisitor(t, "curl/8.5", nil, honeypotRuleTrap)), &hour)
	good := inspection.BanForGood()
	sameBan(t, inspect(t, honeypotRule(t, trapSet(t), func(c *checks.HoneypotConfig) { c.BanSeconds = nil }), trapVisitor(t, "curl/8.5", nil, honeypotRuleTrap)), &good)
}

// PHP HoneypotRuleTest: "lets every other request through"
func TestHoneypotRuleLetsEveryOtherRequestThrough(t *testing.T) {
	rule := honeypotRule(t, trapSet(t), nil)
	for _, path := range []string{"/", "/checkout/paypal/capture", "/api/v2/payments/apple-pay/validate-merchant", honeypotRuleTrap + "/more"} {
		if inspect(t, rule, trapVisitor(t, "curl/8.5", nil, path)) != nil {
			t.Errorf("%s", path)
		}
	}
}

// PHP HoneypotRuleTest: "bans a request a script of the site made, or one without Sec-Fetch headers"
func TestHoneypotRuleBansARequestAScriptOfTheSiteMade(t *testing.T) {
	day := banFor(t, 86400)
	rule := honeypotRule(t, trapSet(t), nil)
	for name, headers := range map[string]map[string]string{
		"no Sec-Fetch headers, as scanners send":    nil,
		"fetch() from the site":                     {"sec-fetch-site": "same-origin", "sec-fetch-dest": "empty", "sec-fetch-mode": "cors"},
		"fetch() with mode same-origin":             {"sec-fetch-site": "same-origin", "sec-fetch-dest": "empty", "sec-fetch-mode": "same-origin"},
		"fetch() typed in the console of a new tab": {"sec-fetch-site": "none", "sec-fetch-dest": "empty", "sec-fetch-mode": "cors"},
		"any letter case and spaces":                {"sec-fetch-site": " Same-Origin ", "sec-fetch-dest": "EMPTY", "sec-fetch-mode": "CORS"},
	} {
		t.Run(name, func(t *testing.T) {
			sameBan(t, inspect(t, rule, trapVisitor(t, "Mozilla/5.0", headers, honeypotRuleTrap)), &day)
		})
	}
}

// PHP HoneypotRuleTest: "denies without a ban what a browser fetched for another site, as a page part, a ping or a prefetch"
func TestHoneypotRuleDeniesWithoutABanWhatABrowserFetchedForAnotherSite(t *testing.T) {
	rule := honeypotRule(t, trapSet(t), nil)
	for name, c := range map[string]struct {
		headers map[string]string
		says    string
	}{
		"an <img> on another site":             {map[string]string{"sec-fetch-site": "cross-site", "sec-fetch-dest": "image", "sec-fetch-mode": "no-cors"}, "Sec-Fetch-Site cross-site, Sec-Fetch-Dest image, Sec-Fetch-Mode no-cors"},
		"a link followed from another site":    {map[string]string{"sec-fetch-site": "cross-site", "sec-fetch-dest": "document", "sec-fetch-mode": "navigate"}, "Sec-Fetch-Site cross-site, Sec-Fetch-Dest document, Sec-Fetch-Mode navigate"},
		"fetch() from a sibling subdomain":     {map[string]string{"sec-fetch-site": "same-site", "sec-fetch-dest": "empty", "sec-fetch-mode": "cors"}, "Sec-Fetch-Site same-site, Sec-Fetch-Dest empty, Sec-Fetch-Mode cors"},
		"an <img> in a comment on the site":    {map[string]string{"sec-fetch-site": "same-origin", "sec-fetch-dest": "image", "sec-fetch-mode": "no-cors"}, "Sec-Fetch-Site same-origin, Sec-Fetch-Dest image, Sec-Fetch-Mode no-cors"},
		"an <a ping> in a comment on the site": {map[string]string{"sec-fetch-site": "same-origin", "sec-fetch-dest": "empty", "sec-fetch-mode": "no-cors"}, "Sec-Fetch-Site same-origin, Sec-Fetch-Dest empty, Sec-Fetch-Mode no-cors"},
		"a <link rel=prefetch> on the site":    {map[string]string{"sec-fetch-site": "same-origin", "sec-fetch-dest": "empty", "sec-fetch-mode": "cors", "sec-purpose": "prefetch"}, "Sec-Fetch-Site same-origin, Sec-Fetch-Dest empty, Sec-Fetch-Mode cors, Sec-Purpose prefetch"},
		"a prefetch without Sec-Fetch headers": {map[string]string{"sec-purpose": "prefetch"}, "Sec-Fetch-Site -, Sec-Fetch-Dest -, Sec-Fetch-Mode -, Sec-Purpose prefetch"},
		"a link opened from a mail":            {map[string]string{"sec-fetch-site": "none", "sec-fetch-dest": "document", "sec-fetch-mode": "navigate"}, "Sec-Fetch-Site none, Sec-Fetch-Dest document, Sec-Fetch-Mode navigate"},
		"no mode":                              {map[string]string{"sec-fetch-site": "same-origin", "sec-fetch-dest": "empty"}, "Sec-Fetch-Site same-origin, Sec-Fetch-Dest empty, Sec-Fetch-Mode -"},
		"a destination alone":                  {map[string]string{"sec-fetch-dest": "script"}, "Sec-Fetch-Site -, Sec-Fetch-Dest script, Sec-Fetch-Mode -"},
		"a site alone":                         {map[string]string{"sec-fetch-site": "cross-site"}, "Sec-Fetch-Site cross-site, Sec-Fetch-Dest -, Sec-Fetch-Mode -"},
		"a mode alone":                         {map[string]string{"sec-fetch-mode": "cors"}, "Sec-Fetch-Site -, Sec-Fetch-Dest -, Sec-Fetch-Mode cors"},
		// The trade-off: a scanner saying so escapes the ban, not the denial.
		"a scanner forging cross-site": {map[string]string{"sec-fetch-site": "cross-site"}, "Sec-Fetch-Site cross-site, Sec-Fetch-Dest -, Sec-Fetch-Mode -"},
	} {
		v := inspect(t, rule, trapVisitor(t, "Mozilla/5.0", c.headers, honeypotRuleTrap))
		if v.Action() != enums.ActionDeny || v.Reason() != enums.ReasonHoneypot || v.Ban() != nil || v.Detail() != honeypotRuleTrap+", "+c.says+": a browser's request, not banned" {
			t.Errorf("%s: %q", name, v.Detail())
		}
	}
}

// PHP HoneypotRuleTest: "bans what a browser fetched for another site once set to"
func TestHoneypotRuleBansWhatABrowserFetchedForAnotherSiteOnceSetTo(t *testing.T) {
	embedded := trapVisitor(t, "Mozilla/5.0", map[string]string{"sec-fetch-site": "cross-site", "sec-fetch-dest": "image", "sec-fetch-mode": "no-cors"}, honeypotRuleTrap)
	sibling := trapVisitor(t, "Mozilla/5.0", map[string]string{"sec-fetch-site": "same-site", "sec-fetch-dest": "empty", "sec-fetch-mode": "cors"}, honeypotRuleTrap)
	comment := trapVisitor(t, "Mozilla/5.0", map[string]string{"sec-fetch-site": "same-origin", "sec-fetch-dest": "image", "sec-fetch-mode": "no-cors"}, honeypotRuleTrap)
	on := honeypotRule(t, trapSet(t), func(c *checks.HoneypotConfig) { c.BanCrossSite = true })
	day := banFor(t, 86400)
	if inspect(t, honeypotRule(t, trapSet(t), nil), embedded).Ban() != nil {
		t.Fatal("banned while off")
	}
	v := inspect(t, on, embedded)
	if v.Detail() != honeypotRuleTrap {
		t.Fatal(v.Detail())
	}
	sameBan(t, v, &day)
	sameBan(t, inspect(t, on, sibling), &day)
	// A page of the site itself is not another site's.
	if inspect(t, on, comment).Ban() != nil {
		t.Fatal("comment banned")
	}
	if !on.Tripwire().BanCrossSite() {
		t.Fatal("tripwire")
	}
}

// PHP HoneypotRuleTest: "bans a client claiming to be a trusted crawler for 10 minutes at most"
func TestHoneypotRuleBansAClientClaimingToBeATrustedCrawlerFor10MinutesAtMost(t *testing.T) {
	for name, c := range map[string]struct {
		seconds *int64
		asked   int64
	}{
		"a day set":    {ptr(int64(86400)), checks.ClaimedCrawlerSeconds},
		"for good set": {nil, checks.ClaimedCrawlerSeconds},
		"less set":     {ptr(int64(60)), 60},
	} {
		rule := honeypotRule(t, trapSet(t), func(cfg *checks.HoneypotConfig) {
			cfg.BanSeconds = c.seconds
			cfg.Crawlers = checks.DefaultTrustedBots()
		})
		v := inspect(t, rule, trapVisitor(t, googlebot, nil, honeypotRuleTrap))
		if v.Action() != enums.ActionDeny || v.Reason() != enums.ReasonHoneypot || v.Detail() != honeypotRuleTrap+", claims google unverified" {
			t.Errorf("%s: %q", name, v.Detail())
		}
		want := banFor(t, c.asked)
		sameBan(t, v, &want)
	}
}

// PHP HoneypotRuleTest: "exempts no crawler unless given: a claimed Googlebot is banned a full day"
func TestHoneypotRuleExemptsNoCrawlerUnlessGiven(t *testing.T) {
	v := inspect(t, honeypotRule(t, trapSet(t), nil), trapVisitor(t, googlebot, nil, honeypotRuleTrap))
	day := banFor(t, 86400)
	if v.Detail() != honeypotRuleTrap {
		t.Fatal(v.Detail())
	}
	sameBan(t, v, &day)
}

// PHP HoneypotRuleTest: "takes the crawlers it is given, and none spares no one"
func TestHoneypotRuleTakesTheCrawlersItIsGiven(t *testing.T) {
	uptime := must[checks.TrustedBot](t)(checks.NewTrustedBot("uptime", []string{"UptimeBot"}, []string{"uptime.example"}))
	stage := honeypotRule(t, trapSet(t), func(c *checks.HoneypotConfig) { c.Crawlers = []checks.TrustedBot{uptime} })
	short, day := banFor(t, 600), banFor(t, 86400)
	sameBan(t, inspect(t, stage, trapVisitor(t, "UptimeBot/1.0", nil, honeypotRuleTrap)), &short)
	sameBan(t, inspect(t, stage, trapVisitor(t, "Googlebot/2.1", nil, honeypotRuleTrap)), &day)
	none := honeypotRule(t, trapSet(t), func(c *checks.HoneypotConfig) { c.Crawlers = []checks.TrustedBot{} })
	sameBan(t, inspect(t, none, trapVisitor(t, "Googlebot/2.1", nil, honeypotRuleTrap)), &day)
}

// PHP HoneypotRuleTest: "reads the trap file when a request reaches it, and does nothing without one"
func TestHoneypotRuleReadsTheTrapFileWhenARequestReachesIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shieldon-honeypot.json")
	file := honeypot.NewTrapFile(path)
	stage := honeypotRule(t, file, nil)
	if inspect(t, stage, trapVisitor(t, "curl/8.5", nil, honeypotRuleTrap)) != nil {
		t.Fatal("no file")
	}
	if err := file.Write(trapSet(t)); err != nil {
		t.Fatal(err)
	}
	if v := inspect(t, stage, trapVisitor(t, "curl/8.5", nil, honeypotRuleTrap)); v == nil || v.Reason() != enums.ReasonHoneypot {
		t.Fatal("trap file")
	}
	if err := os.WriteFile(path, []byte(`{"version": 1`), 0o600); err != nil {
		t.Fatal(err)
	}
	if inspect(t, stage, trapVisitor(t, "curl/8.5", nil, honeypotRuleTrap)) != nil {
		t.Fatal("broken file")
	}
}

// PHP HoneypotRuleTest: "refuses a ban out of range or a crawler that is not one"
func TestHoneypotRuleRefusesABanOutOfRange(t *testing.T) {
	for name, c := range map[string]struct {
		seconds int64
		message string
	}{
		"no time":              {0, "between 1 and 3153600000 seconds (null for good), 0 given"},
		"over a hundred years": {3_153_600_001, "between 1 and 3153600000"},
		// PHP's "a crawler name" cannot be written in Go.
	} {
		cfg := checks.DefaultHoneypotConfig()
		cfg.BanSeconds = &c.seconds
		if _, err := checks.NewHoneypotRule(trapSet(t), cfg); !errors.Is(err, checks.ErrInvalidArgument) || !strings.Contains(err.Error(), c.message) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func catalogue(t *testing.T) *probes.ProbeCatalogue {
	t.Helper()
	return must[*probes.ProbeCatalogue](t)(probes.NewProbeCatalogue(
		[]probes.ProbeGroup{{Name: "dotfiles", Patterns: []string{"**/.env", "**/.git/"}}, {Name: "server_info", Patterns: []string{"/info.php"}}},
		[]string{"/docs/.env"},
	))
}

func probeVisitor(t *testing.T, path string, headers map[string]string, userAgent string) *inspection.Visitor {
	if userAgent == "" {
		userAgent = "curl/8.5"
	}
	return visitor(t, params{IP: "203.0.113.7", UserAgent: userAgent, Headers: headers, Path: path})
}

// countingRoutes answers the paths it lists and counts the questions.
type countingRoutes struct {
	paths []string
	asked int
}

func (r *countingRoutes) Answering(v *inspection.Visitor) (string, bool) {
	r.asked++
	for _, path := range r.paths {
		if path == v.NormalizedPath() {
			return path, true
		}
	}
	return "", false
}

func probeRule(t *testing.T, edit func(*checks.ProbeConfig)) *checks.ProbeRule {
	t.Helper()
	cfg := checks.DefaultProbeConfig()
	if edit != nil {
		edit(&cfg)
	}
	return must[*checks.ProbeRule](t)(checks.NewProbeRule(catalogue(t), cfg))
}

// PHP ProbeRuleTest: "describes itself as a rule that denies and asks for bans, checked in memory"
func TestProbeRuleDescribesItself(t *testing.T) {
	stage := probeRule(t, nil).Describe()
	if stage.ID != "probes" || stage.Name != "Scanner probes" || stage.Kind != enums.StageKindRule || !reflect.DeepEqual(stage.Verdicts, []enums.Action{enums.ActionDeny}) ||
		stage.Cost != enums.StageCostMemory || !stage.Bans || !reflect.DeepEqual(stage.Settings, []string{"probes."}) {
		t.Fatalf("%+v", stage)
	}
}

// PHP ProbeRuleTest: "denies a probe and asks for a ban of a day at the third within 10 minutes"
func TestProbeRuleDeniesAProbeAndAsksForABanOfADayAtTheThird(t *testing.T) {
	v := inspect(t, probeRule(t, nil), probeVisitor(t, "/laravel/%2eENV", nil, ""))
	if v.Action() != enums.ActionDeny || v.Reason() != enums.ReasonScanProbe || v.Detail() != "/laravel/.env (dotfiles: **/.env)" {
		t.Fatalf("%+v", v)
	}
	want := waiting(t, banFor(t, 86400), 3, 600)
	sameBan(t, v, &want)
}

// PHP ProbeRuleTest: "asks for the ban it is set to"
func TestProbeRuleAsksForTheBanItIsSetTo(t *testing.T) {
	hour := banFor(t, 3600)
	sameBan(t, inspect(t, probeRule(t, func(c *checks.ProbeConfig) { c.BanSeconds, c.BanAfter, c.BanWindow = ptr(int64(3600)), 1, 600 }), probeVisitor(t, "/.git/config", nil, "")), &hour)
	good := waiting(t, inspection.BanForGood(), 5, 60)
	sameBan(t, inspect(t, probeRule(t, func(c *checks.ProbeConfig) { c.BanSeconds, c.BanAfter, c.BanWindow = nil, 5, 60 }), probeVisitor(t, "/.git/config", nil, "")), &good)
}

// PHP ProbeRuleTest: "lets through what is no probe, or one an exception covers"
func TestProbeRuleLetsThroughWhatIsNoProbe(t *testing.T) {
	rule := probeRule(t, nil)
	for _, path := range []string{"/", "/about", "/environment", "/docs/.env", "/info.php/x"} {
		if inspect(t, rule, probeVisitor(t, path, nil, "")) != nil {
			t.Errorf("%s", path)
		}
	}
}

// PHP ProbeRuleTest: "lets the app's own route win, asking it only of a probe"
func TestProbeRuleLetsTheAppsOwnRouteWin(t *testing.T) {
	routes := &countingRoutes{paths: []string{"/info.php"}}
	stage := probeRule(t, func(c *checks.ProbeConfig) { c.Routes = routes })
	if inspect(t, stage, probeVisitor(t, "/info.php", nil, "")) != nil || inspect(t, stage, probeVisitor(t, "/about", nil, "")) != nil ||
		inspect(t, stage, probeVisitor(t, "/docs/.env", nil, "")) != nil || routes.asked != 1 {
		t.Fatal(routes.asked)
	}
	if v := inspect(t, stage, probeVisitor(t, "/.env", nil, "")); v == nil || v.Reason() != enums.ReasonScanProbe || routes.asked != 2 {
		t.Fatal(routes.asked)
	}
}

// PHP StaticAppRoutesTest: "lets the app's paths through the probes stage"
func TestProbeRuleLetsStaticAppRoutesThrough(t *testing.T) {
	routes := must[*probes.StaticAppRoutes](t)(probes.NewStaticAppRoutes([]string{"/info.php"}))
	stage := probeRule(t, func(c *checks.ProbeConfig) { c.Routes = routes })
	if inspect(t, stage, probeVisitor(t, "/info.php", nil, "")) != nil || inspect(t, stage, probeVisitor(t, "/.env", nil, "")) == nil {
		t.Fatal("static routes")
	}
}

// PHP ProbeRuleTest: "denies without a ban what a browser fetched for another site, unless set to ban it"
func TestProbeRuleDeniesWithoutABanWhatABrowserFetchedForAnotherSite(t *testing.T) {
	embedded := probeVisitor(t, "/.env", map[string]string{"sec-fetch-site": "cross-site", "sec-fetch-dest": "image", "sec-fetch-mode": "no-cors"}, "Mozilla/5.0")
	v := inspect(t, probeRule(t, nil), embedded)
	if v.Action() != enums.ActionDeny || v.Ban() != nil || v.Detail() != "/.env (dotfiles: **/.env), Sec-Fetch-Site cross-site, Sec-Fetch-Dest image, Sec-Fetch-Mode no-cors: a browser's request, not banned" {
		t.Fatalf("%q", v.Detail())
	}
	on := probeRule(t, func(c *checks.ProbeConfig) { c.BanCrossSite = true })
	want := waiting(t, banFor(t, 86400), 3, 600)
	sameBan(t, inspect(t, on, embedded), &want)
	if !on.Tripwire().BanCrossSite() {
		t.Fatal("tripwire")
	}
}

// PHP ProbeRuleTest: "bans a client claiming to be a trusted crawler for 10 minutes at most"
func TestProbeRuleBansAClientClaimingToBeATrustedCrawlerFor10MinutesAtMost(t *testing.T) {
	v := inspect(t, probeRule(t, func(c *checks.ProbeConfig) { c.Crawlers = checks.DefaultTrustedBots() }), probeVisitor(t, "/.env", nil, "Mozilla/5.0 (compatible; Googlebot/2.1)"))
	if v.Detail() != "/.env (dotfiles: **/.env), claims google unverified" {
		t.Fatal(v.Detail())
	}
	want := waiting(t, banFor(t, 600), 3, 600)
	sameBan(t, v, &want)
}

// PHP ProbeRuleTest: "refuses ban settings out of range"
func TestProbeRuleRefusesBanSettingsOutOfRange(t *testing.T) {
	for name, c := range map[string]struct {
		edit    func(*checks.ProbeConfig)
		message string
	}{
		"no time":             {func(c *checks.ProbeConfig) { c.BanSeconds = ptr(int64(0)) }, "between 1 and 3153600000 seconds (null for good), 0 given"},
		"no request":          {func(c *checks.ProbeConfig) { c.BanSeconds, c.BanAfter = ptr(int64(3600)), 0 }, "between 1 and 100 requests, 0 given"},
		"too many requests":   {func(c *checks.ProbeConfig) { c.BanSeconds, c.BanAfter = ptr(int64(3600)), 101 }, "between 1 and 100 requests, 101 given"},
		"no window":           {func(c *checks.ProbeConfig) { c.BanSeconds, c.BanAfter, c.BanWindow = ptr(int64(3600)), 3, 0 }, "A ban that waits for 3 requests needs a window of between 1 and 86400 seconds, 0 given."},
		"a window over a day": {func(c *checks.ProbeConfig) { c.BanSeconds, c.BanAfter, c.BanWindow = ptr(int64(3600)), 3, 86401 }, "between 1 and 86400 seconds, 86401 given"},
	} {
		cfg := checks.DefaultProbeConfig()
		c.edit(&cfg)
		if _, err := checks.NewProbeRule(catalogue(t), cfg); !errors.Is(err, inspection.ErrInvalidArgument) || !strings.Contains(err.Error(), c.message) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// PHP HoneypotRuleTest: "refuses a ban request out of range"
func TestHoneypotRuleRefusesABanRequestOutOfRange(t *testing.T) {
	for _, seconds := range []int64{0, -5, 3_153_600_001} {
		_, err := inspection.BanFor(seconds)
		if !errors.Is(err, inspection.ErrInvalidArgument) || err.Error() != fmt.Sprintf("A ban must last between 1 and 3153600000 seconds (null for good), %d given.", seconds) {
			t.Errorf("%d: %v", seconds, err)
		}
	}
}

// PHP HoneypotRuleTest: "makes ban requests for a while and for good"
func TestHoneypotRuleMakesBanRequestsForAWhileAndForGood(t *testing.T) {
	minute := banFor(t, 60)
	seconds, timed := minute.Seconds()
	_, forGood := inspection.BanForGood().Seconds()
	_, within := minute.Within()
	if seconds != 60 || !timed || forGood || minute.After() != 1 || within {
		t.Fatal("ban requests")
	}
}

// PHP HoneypotRuleTest: "makes a ban request that waits for several requests within a window"
func TestHoneypotRuleMakesABanRequestThatWaitsForSeveralRequests(t *testing.T) {
	ban := waiting(t, banFor(t, 60), 3, 600)
	seconds, _ := ban.Seconds()
	within, _ := ban.Within()
	if seconds != 60 || ban.After() != 3 || within != 600 {
		t.Fatalf("%+v", ban)
	}
	// A ban at the first request has no window to count in.
	if _, ok := waiting(t, banFor(t, 60), 1, 600).Within(); ok {
		t.Fatal("window kept")
	}
	most := waiting(t, inspection.BanForGood(), inspection.MaxBanAfter, inspection.MaxBanWithin)
	if within, _ := most.Within(); most.After() != 100 || within != 86400 {
		t.Fatalf("%+v", most)
	}
}

// PHP HoneypotRuleTest: "refuses a wait out of range" (PHP's "no window",
// a null window, is a 0 window in Go: "0 given", not "none given").
func TestHoneypotRuleRefusesAWaitOutOfRange(t *testing.T) {
	for name, c := range map[string]struct {
		after, within int
		message       string
	}{
		"no request":          {0, 600, "A ban may wait for between 1 and 100 requests, 0 given."},
		"too many":            {101, 600, "A ban may wait for between 1 and 100 requests, 101 given."},
		"no window":           {3, 0, "A ban that waits for 3 requests needs a window of between 1 and 86400 seconds, 0 given."},
		"a window over a day": {2, 86401, "needs a window of between 1 and 86400 seconds, 86401 given."},
	} {
		if _, err := banFor(t, 60).WaitingFor(c.after, c.within); !errors.Is(err, inspection.ErrInvalidArgument) || !strings.Contains(err.Error(), c.message) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
