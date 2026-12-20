package enums

import (
	"fmt"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// TrustedEdge is an edge network the site sits behind, for reading the real
// client IP: its published ranges are the trusted proxies, and its header
// carries the client's address.
//
//   - Cloudflare sends CF-Connecting-IP.
//   - Amazon CloudFront appends the viewer to X-Forwarded-For.
//   - Google's external Application Load Balancer appends "client, load
//     balancer" to X-Forwarded-For, so one entry after the client is
//     skipped.
//   - Azure Front Door sends X-Azure-SocketIP, the address that connected
//     to it.
type TrustedEdge string

const (
	TrustedEdgeCloudflare TrustedEdge = "cloudflare"
	TrustedEdgeAWS        TrustedEdge = "aws"
	TrustedEdgeGoogle     TrustedEdge = "google"
	TrustedEdgeAzure      TrustedEdge = "azure"
)

// TrustedEdges returns every TrustedEdge in declaration order.
func TrustedEdges() []TrustedEdge {
	return []TrustedEdge{TrustedEdgeCloudflare, TrustedEdgeAWS, TrustedEdgeGoogle, TrustedEdgeAzure}
}

// ParseTrustedEdge returns the TrustedEdge whose value is s.
func ParseTrustedEdge(s string) (TrustedEdge, bool) { return parse(s, TrustedEdges()) }

// UnknownTrustedEdgeError is returned by TrustedEdgeFromName for a name that
// is not a trusted edge.
type UnknownTrustedEdgeError struct {
	// Name is the name given, trimmed and lower-cased as PHP does (ASCII
	// only).
	Name string
}

func (e *UnknownTrustedEdgeError) Error() string {
	return fmt.Sprintf(`The trusted proxy preset must be cloudflare, aws, google (or gcp) or azure, "%s" given.`, e.Name)
}

// TrustedEdgeFromName returns the edge named name, case-insensitive; "gcp"
// is Google. Like PHP, it strips only " \t\n\r\0\x0B" around the name and
// folds ASCII letters only. Any other name is an *UnknownTrustedEdgeError.
func TrustedEdgeFromName(name string) (TrustedEdge, error) {
	name = phpstr.Lower(phpstr.Trim(name))
	lookup := name
	if lookup == "gcp" {
		lookup = string(TrustedEdgeGoogle)
	}
	if edge, ok := ParseTrustedEdge(lookup); ok {
		return edge, nil
	}
	return "", &UnknownTrustedEdgeError{Name: name}
}

// Header returns the header that carries the client's address.
func (e TrustedEdge) Header() string {
	switch e {
	case TrustedEdgeCloudflare:
		return "CF-Connecting-IP"
	case TrustedEdgeAzure:
		return "X-Azure-SocketIP"
	}
	return "X-Forwarded-For"
}

// TrailingHops returns the entries the edge appends to X-Forwarded-For after
// the client's address: Google's load balancer adds its own.
func (e TrustedEdge) TrailingHops() int {
	if e == TrustedEdgeGoogle {
		return 1
	}
	return 0
}

// Label returns the network's name, for messages.
func (e TrustedEdge) Label() string {
	switch e {
	case TrustedEdgeCloudflare:
		return "Cloudflare"
	case TrustedEdgeAWS:
		return "Amazon CloudFront"
	case TrustedEdgeGoogle:
		return "Google Cloud Load Balancing"
	case TrustedEdgeAzure:
		return "Azure Front Door"
	}
	return string(e)
}
