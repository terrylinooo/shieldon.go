package ipnet

import "testing"

func TestMatchesADomainAndItsSubdomainsOnly(t *testing.T) {
	cases := []struct {
		name, hostname, domain string
		want                   bool
	}{
		{"subdomain", "crawl-66-249-66-1.googlebot.com", "googlebot.com", true},
		{"leading dot in domain", "crawl.googlebot.com", ".googlebot.com", true},
		{"the domain itself", "googlebot.com", "googlebot.com", true},
		{"case and trailing dot", "Crawl.GoogleBot.COM.", "googlebot.com", true},
		{"look-alike suffix", "evilgooglebot.com", "googlebot.com", false},
		{"domain as a label inside", "googlebot.com.evil.example", "googlebot.com", false},
		{"empty hostname", "", "googlebot.com", false},
		{"empty domain", "googlebot.com", ".", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := HostnameWithin(c.hostname, c.domain); got != c.want {
				t.Errorf("HostnameWithin(%q, %q) = %v, want %v", c.hostname, c.domain, got, c.want)
			}
		})
	}
}

func TestNormalizeHostnameLowersASCIIOnly(t *testing.T) {
	// PHP's strtolower() leaves non-ASCII bytes alone.
	if got := NormalizeHostname(" \tÄ.Example.COM..\n"); got != "Ä.example.com" {
		t.Errorf("NormalizeHostname = %q", got)
	}
}
