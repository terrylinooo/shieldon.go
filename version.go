// Package shieldon is a Go port of Shieldon 3.x Core, a web application
// firewall: anti-scraping filters, rate limiting, IP and bot rules,
// CAPTCHA challenges, ban alerts and edge firewall sync. Start with
// package middleware; see README.md.
package shieldon

// Version is the version of this port.
const Version = "1.0.0"

// UserAgent returns the User-Agent string the library sends on outgoing
// HTTP requests (CAPTCHA checks, alert webhooks, edge firewall updates).
func UserAgent() string {
	return "shieldon.go/" + Version
}
