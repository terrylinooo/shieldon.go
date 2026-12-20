package dns

import (
	"context"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// PointsBack reports whether hostname resolves to ip: the forward half of
// forward-confirmed reverse DNS (FCrDNS).
//
// A PTR record is chosen by whoever controls the address's reverse zone, so
// on its own it proves nothing. The hostname's A and AAAA records are
// chosen by the owner of the domain; when they point back to the address,
// the domain owner vouches for it. The error is the resolver's.
func PointsBack(ctx context.Context, resolver contracts.HostnameResolver, hostname, ip string) (bool, error) {
	addresses, err := resolver.Addresses(ctx, hostname)
	if err != nil {
		return false, err
	}
	for _, address := range addresses {
		if ipnet.Equal(address, ip) {
			return true, nil
		}
	}
	return false, nil
}
