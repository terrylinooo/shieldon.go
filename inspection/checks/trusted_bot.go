package checks

import (
	"fmt"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// TrustedBot is a crawler identified by its user agent and verified by its
// DNS domains.
type TrustedBot struct {
	name       string
	userAgents []string
	domains    []string
}

// NewTrustedBot returns a crawler: userAgents are case-insensitive
// fragments of its User-Agent, domains those its crawler hostnames belong
// to. It returns an error wrapping ErrInvalidArgument when the name is
// blank, an entry is blank or a list is empty.
func NewTrustedBot(name string, userAgents, domains []string) (TrustedBot, error) {
	if phpstr.Trim(name) == "" {
		return TrustedBot{}, invalid("A trusted bot needs a name.")
	}
	agents, err := fragmentsFrom(userAgents, fmt.Sprintf(`trusted bot "%s" user agent`, name))
	if err != nil {
		return TrustedBot{}, err
	}
	owned, err := fragmentsFrom(domains, fmt.Sprintf(`trusted bot "%s" domain`, name))
	if err != nil {
		return TrustedBot{}, err
	}
	if len(agents) == 0 || len(owned) == 0 {
		return TrustedBot{}, invalid(`Trusted bot "%s" needs at least one user agent and one domain.`, name)
	}
	return TrustedBot{name: name, userAgents: agents, domains: owned}, nil
}

// Name returns the bot's name.
func (b TrustedBot) Name() string { return b.name }

// UserAgents returns its User-Agent fragments.
func (b TrustedBot) UserAgents() []string { return append([]string(nil), b.userAgents...) }

// Domains returns the domains its crawler hostnames belong to.
func (b TrustedBot) Domains() []string { return append([]string(nil), b.domains...) }

// IsClaimedBy reports whether a User-Agent claims to be this bot.
func (b TrustedBot) IsClaimedBy(userAgent string) bool {
	_, ok := findFragment(userAgent, b.userAgents)
	return ok
}

// Owns reports whether hostname is one of its domains or under one.
func (b TrustedBot) Owns(hostname string) bool {
	for _, domain := range b.domains {
		if ipnet.HostnameWithin(hostname, domain) {
			return true
		}
	}
	return false
}

// DefaultTrustedBots returns the search engines and social networks 2.x
// trusted, with their documented crawler user agents and reverse DNS
// domains (PHP TrustedBot::defaults).
//
// Domains that anyone can get a PTR record under (googleusercontent.com,
// cloud hosting) are left out on purpose.
func DefaultTrustedBots() []TrustedBot {
	bot := func(name string, userAgents, domains []string) TrustedBot {
		return TrustedBot{name: name, userAgents: userAgents, domains: domains}
	}
	return []TrustedBot{
		bot("google", []string{
			"Googlebot", "AdsBot-Google", "Mediapartners-Google", "APIs-Google",
			"Google-InspectionTool", "GoogleOther", "Storebot-Google", "FeedFetcher-Google",
		}, []string{"googlebot.com", "google.com"}),
		bot("bing", []string{"bingbot", "msnbot", "BingPreview", "adidxbot"}, []string{"search.msn.com"}),
		bot("yahoo", []string{"Yahoo! Slurp"}, []string{"crawl.yahoo.net", "yahoo.com", "yahoo.net"}),
		bot("yandex", []string{"YandexBot", "yandex.com/bots"}, []string{"yandex.com", "yandex.net", "yandex.ru"}),
		bot("facebook", []string{"facebookexternalhit", "facebookcatalog", "meta-externalagent"}, []string{"fbsv.net"}),
		bot("twitter", []string{"Twitterbot"}, []string{"twttr.com"}),
	}
}
