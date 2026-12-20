package ipnet

import "strings"

// NormalizeHostname lower-cases a hostname and drops the trailing dot of a
// fully qualified name.
func NormalizeHostname(hostname string) string {
	return asciiLower(strings.TrimRight(trim(hostname), "."))
}

// HostnameWithin reports whether hostname is domain or one of its
// subdomains.
//
// "crawl-66-249-66-1.googlebot.com" is within "googlebot.com" (a leading dot
// is allowed, ".googlebot.com"), but "evilgooglebot.com" is not.
func HostnameWithin(hostname, domain string) bool {
	hostname = NormalizeHostname(hostname)
	domain = NormalizeHostname(strings.TrimLeft(trim(domain), "."))
	if hostname == "" || domain == "" {
		return false
	}
	return hostname == domain || strings.HasSuffix(hostname, "."+domain)
}
