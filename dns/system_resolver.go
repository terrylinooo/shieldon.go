package dns

import (
	"context"
	"net"

	"github.com/terrylinooo/shieldon.go/ipnet"
)

// LookupFunc is one DNS lookup: an IP address to its PTR hostnames, or a
// hostname to its A and AAAA addresses.
type LookupFunc func(ctx context.Context, name string) ([]string, error)

// SystemResolver resolves through the operating system's resolver
// (net.DefaultResolver).
//
// Lookups block for up to the resolver's timeout, so wrap it in a
// CachedResolver on any real site. A failed lookup is "no record"; only a
// done ctx is an error.
type SystemResolver struct {
	reverse LookupFunc
	forward LookupFunc
}

// SystemResolverOption replaces one of the lookups, for tests or for a
// resolver library of your own.
type SystemResolverOption func(*SystemResolver)

// WithReverse replaces the PTR lookup (by default net.DefaultResolver's
// LookupAddr). It is given the canonical address.
func WithReverse(lookup LookupFunc) SystemResolverOption {
	return func(r *SystemResolver) { r.reverse = lookup }
}

// WithForward replaces the A and AAAA lookup (by default
// net.DefaultResolver's LookupIPAddr). It is given the normalized hostname.
func WithForward(lookup LookupFunc) SystemResolverOption {
	return func(r *SystemResolver) { r.forward = lookup }
}

// NewSystemResolver returns a resolver using the system's lookups, or those
// the options give.
func NewSystemResolver(opts ...SystemResolverOption) *SystemResolver {
	return newSystemResolverOn(net.DefaultResolver, opts...)
}

// newSystemResolverOn is NewSystemResolver with the default lookups on
// system, which the tests stand in for so they do not depend on the
// host's resolver (a parameter, not a package variable they would swap).
func newSystemResolverOn(system netResolver, opts ...SystemResolverOption) *SystemResolver {
	r := &SystemResolver{reverse: system.LookupAddr, forward: lookupIPAddr(system)}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// netResolver is the part of *net.Resolver the default lookups use.
type netResolver interface {
	LookupAddr(ctx context.Context, addr string) ([]string, error)
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// lookupIPAddr is the default A and AAAA lookup on system, as strings.
func lookupIPAddr(system netResolver) LookupFunc {
	return func(ctx context.Context, hostname string) ([]string, error) {
		addrs, err := system.LookupIPAddr(ctx, hostname)
		out := make([]string, 0, len(addrs))
		for _, a := range addrs {
			out = append(out, a.String())
		}
		return out, err
	}
}

// Hostname returns the PTR hostname of ip, normalized, or "" when ip is not
// an address, there is no record, the lookup fails or its answer is not a
// hostname.
func (r *SystemResolver) Hostname(ctx context.Context, ip string) (string, error) {
	// ::ffff:192.0.2.1 is queried as 192.0.2.1.
	ip, ok := ipnet.Canonical(ip)
	if !ok {
		return "", nil
	}
	names, err := r.reverse(ctx, ip)
	if err != nil || len(names) == 0 {
		return "", ctx.Err()
	}
	hostname := names[0]
	// Some resolvers answer with the address itself when there is no PTR
	// record.
	if hostname == ip || !isHostname(hostname) {
		return "", nil
	}
	return ipnet.NormalizeHostname(hostname), nil
}

// Addresses returns the distinct valid addresses of the A and AAAA records
// of hostname, in the order found; none when hostname is not a hostname or
// the lookup fails.
func (r *SystemResolver) Addresses(ctx context.Context, hostname string) ([]string, error) {
	hostname = ipnet.NormalizeHostname(hostname)
	if !isHostname(hostname) {
		return []string{}, nil
	}
	records, err := r.forward(ctx, hostname)
	if err != nil {
		return []string{}, ctx.Err()
	}
	addresses := []string{}
	seen := map[string]bool{}
	for _, address := range records {
		if _, ok := ipnet.Pack(address); ok && !seen[address] {
			seen[address] = true
			addresses = append(addresses, address)
		}
	}
	return addresses, nil
}

// isHostname is PHP's check: not empty, not an IP address, and a valid
// hostname to filter_var(FILTER_VALIDATE_DOMAIN, FILTER_FLAG_HOSTNAME).
func isHostname(hostname string) bool {
	if hostname == "" {
		return false
	}
	if _, ok := ipnet.Pack(hostname); ok {
		return false
	}
	return validHostname(hostname)
}

// validHostname ports PHP's _php_filter_validate_domain() with
// FILTER_FLAG_HOSTNAME byte for byte, quirks included (a label may end in
// "-" right before a trailing dot).
func validHostname(domain string) bool {
	// at reads like the C string PHP checks: a NUL past the end.
	at := func(i int) byte {
		if i >= len(domain) {
			return 0
		}
		return domain[i]
	}
	end := len(domain)
	if end > 0 && domain[end-1] == '.' {
		end--
	}
	if end > 253 {
		return false
	}
	if at(0) == '.' || !isAlnum(at(0)) {
		return false
	}
	label := 1
	for s := 0; s < end; s++ {
		if domain[s] == '.' {
			if at(s+1) == '.' || !isAlnum(at(s-1)) || !isAlnum(at(s+1)) {
				return false
			}
			label = 1
			continue
		}
		if label > 63 || ((domain[s] != '-' || at(s+1) == 0) && !isAlnum(domain[s])) {
			return false
		}
		label++
	}
	return true
}

func isAlnum(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}
