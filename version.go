// Package shieldon is a Go port of Shieldon 3.x Core, a web application
// firewall. The port is a work in progress; see PORTING.md for its status.
package shieldon

// Version is the version of this port.
const Version = "0.0.0-dev"

// UserAgent returns the User-Agent string the library sends on outgoing
// HTTP requests (CAPTCHA checks, alert webhooks, edge firewall updates).
func UserAgent() string {
	return "shieldon.go/" + Version
}
