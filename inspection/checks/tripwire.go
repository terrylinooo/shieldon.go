package checks

import (
	"fmt"
	"slices"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// ClaimedCrawlerSeconds is the longest ban of a client that claims to be a
// trusted crawler.
const ClaimedCrawlerSeconds = 600

var (
	// ownSite are the Sec-Fetch-Site values of a request a site's own
	// script, or the visitor, made.
	ownSite = []string{"same-origin", "none"}
	// scripted are the Sec-Fetch-Mode values of a script's fetch() or
	// XMLHttpRequest.
	scripted = []string{"cors", "same-origin"}
	// otherSite are the Sec-Fetch-Site values of a request made for another
	// site, or another origin of it.
	otherSite = []string{"cross-site", "same-site"}
)

// Tripwire is what a request for a URL no visitor of the site asks for
// gets: a deny, and a ban (an inspection.BanRequest) when the client made
// the request on its own. The stages that guard such URLs share it: the
// honeypot (decoy URLs hidden in the site's scripts) and the scanner
// probes (paths vulnerability scanners try, such as /.env or
// /wp-login.php). PHP Inspection\Tripwire; it lives here because it names
// TrustedBot.
//
// Such URLs are public, so a request a browser makes for another site is
// denied but not banned by default: anyone could put the URL in an <img>
// or a link on their page and have its visitors banned. A browser says
// where a request comes from (Sec-Fetch-Site), what it is for
// (Sec-Fetch-Dest), how it is made (Sec-Fetch-Mode) and whether it is a
// prefetch (Sec-Purpose). Bannable bans:
//
//   - a request without any Sec-Fetch header (scanners, scripts and
//     command-line clients), unless it is a prefetch;
//   - a script's fetch from the site itself: Site same-origin or none,
//     Dest empty, Mode cors or same-origin, and no Sec-Purpose. That leaves
//     out an <a ping> or a <link rel=prefetch> on the site's own pages
//     (Mode no-cors, or a Sec-Purpose), which a sanitizer letting users
//     post HTML might allow;
//   - with banCrossSite, also any request that says it was made for
//     another site (Site cross-site) or another origin of the same site
//     (same-site), whatever its Dest, Mode and Sec-Purpose.
//
// banCrossSite is the trade-off between the two ways the headers can be
// turned. They are the client's word: off (the default), a scanner that
// sends Sec-Fetch-Site: cross-site with every request is never banned,
// though each of its requests is still denied and logged. On, that scanner
// is banned, and so is every visitor of a page that embeds the URL (an
// <img>, a link ping, a prefetch), on any site. A browser too old to send
// the headers (before 2023 for Safari) is banned either way.
//
// The switch catches only a naive scanner that forges cross-site. One that
// sends what a typed address sends (Sec-Fetch-Site: none, Sec-Fetch-Dest:
// document, Sec-Fetch-Mode: navigate) is denied and logged but never
// banned, whatever banCrossSite says: a person typing or pasting the URL
// sends the same, and is not banned for it.
//
// A client that claims to be one of crawlers (by its user agent) but
// reached the stage unverified (the trusted crawlers' DNS lookup budget
// was spent, or the lookup failed) is banned for ClaimedCrawlerSeconds at
// most, so a real crawler is not shut out for long and a scanner borrowing
// its name still is. Pass crawlers only when the trusted crawlers' stage
// runs above the stage and denies impostors: otherwise anyone may claim a
// name.
//
// Neither the stage nor this stores anything: the Firewall stores the ban
// (rules.RequestedBans), which also keeps internal addresses and manual
// bans out of it.
type Tripwire struct {
	ban          inspection.BanRequest
	crawlers     []TrustedBot
	banCrossSite bool
}

// NewTripwire returns the tripwire: ban is the ban a bannable request asks
// for, crawlers the bots whose unverified claim gets a short ban only, and
// banCrossSite whether a request made for another site bans too.
func NewTripwire(ban inspection.BanRequest, crawlers []TrustedBot, banCrossSite bool) *Tripwire {
	return &Tripwire{ban: ban, crawlers: slices.Clone(crawlers), banCrossSite: banCrossSite}
}

// Ban returns the ban a bannable request asks for.
func (t *Tripwire) Ban() inspection.BanRequest { return t.ban }

// Crawlers returns the bots whose unverified claim gets a short ban only.
func (t *Tripwire) Crawlers() []TrustedBot { return slices.Clone(t.crawlers) }

// BanCrossSite reports whether a request made for another site bans too.
func (t *Tripwire) BanCrossSite() bool { return t.banCrossSite }

// Trip returns the verdict for a request that tripped the wire: a deny for
// reason saying detail, with the ban when the request is bannable.
func (t *Tripwire) Trip(visitor *inspection.Visitor, reason enums.Reason, detail string) *inspection.Verdict {
	if !Bannable(visitor, t.banCrossSite) {
		return inspection.Deny(reason, fmt.Sprintf("%s, %s: a browser's request, not banned", detail, secFetchHeaders(visitor)), nil, nil)
	}
	for _, bot := range t.crawlers {
		if bot.IsClaimedBy(visitor.UserAgent()) {
			seconds, ok := t.ban.Seconds()
			if !ok || seconds > ClaimedCrawlerSeconds {
				seconds = ClaimedCrawlerSeconds
			}
			// Within the limits t.ban already met: no error.
			short, _ := inspection.BanFor(seconds)
			if within, waits := t.ban.Within(); waits {
				short, _ = short.WaitingFor(t.ban.After(), within)
			}
			return inspection.Deny(reason, fmt.Sprintf("%s, claims %s unverified", detail, bot.Name()), nil, &short)
		}
	}
	ban := t.ban
	return inspection.Deny(reason, detail, nil, &ban)
}

// Bannable reports whether the request may be banned: it sends no
// Sec-Fetch header and is no prefetch, or says it is the site's own script
// fetching, not a prefetch, or (with banCrossSite) says it was made for
// another site.
func Bannable(visitor *inspection.Visitor, banCrossSite bool) bool {
	site, hasSite := visitor.Header("sec-fetch-site")
	destination, hasDestination := visitor.Header("sec-fetch-dest")
	mode, hasMode := visitor.Header("sec-fetch-mode")
	_, prefetch := visitor.Header("sec-purpose")
	if !hasSite && !hasDestination && !hasMode {
		return !prefetch
	}
	if banCrossSite && slices.Contains(otherSite, headerValue(site)) {
		return true
	}
	return slices.Contains(ownSite, headerValue(site)) &&
		headerValue(destination) == "empty" &&
		slices.Contains(scripted, headerValue(mode)) &&
		!prefetch
}

// secFetchHeaders returns the Sec-Fetch headers as the log shows them: "-"
// for one not sent.
func secFetchHeaders(visitor *inspection.Visitor) string {
	show := func(name string) string {
		if value, ok := visitor.Header(name); ok {
			return value
		}
		return "-"
	}
	purpose := ""
	if value, ok := visitor.Header("sec-purpose"); ok {
		purpose = ", Sec-Purpose " + value
	}
	return fmt.Sprintf("Sec-Fetch-Site %s, Sec-Fetch-Dest %s, Sec-Fetch-Mode %s%s",
		show("sec-fetch-site"), show("sec-fetch-dest"), show("sec-fetch-mode"), purpose)
}

func headerValue(header string) string { return phpstr.Lower(phpstr.Trim(header)) }
