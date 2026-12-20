package fakes

import "context"

// Resolver is a contracts.HostnameResolver answering from fixed maps and
// recording every lookup ("ptr <ip>", "addr <hostname>").
type Resolver struct {
	PTR     map[string]string   // IP => hostname
	Addrs   map[string][]string // hostname => IPs
	Lookups []string
	Err     error // returned by every lookup when set
}

// NewResolver returns a resolver with the given answers; either map may be
// nil.
func NewResolver(ptr map[string]string, addrs map[string][]string) *Resolver {
	return &Resolver{PTR: ptr, Addrs: addrs}
}

// Hostname returns the PTR answer for ip, or "".
func (r *Resolver) Hostname(_ context.Context, ip string) (string, error) {
	r.Lookups = append(r.Lookups, "ptr "+ip)
	if r.Err != nil {
		return "", r.Err
	}
	return r.PTR[ip], nil
}

// Addresses returns the addresses of hostname, or none.
func (r *Resolver) Addresses(_ context.Context, hostname string) ([]string, error) {
	r.Lookups = append(r.Lookups, "addr "+hostname)
	if r.Err != nil {
		return []string{}, r.Err
	}
	if addrs, ok := r.Addrs[hostname]; ok {
		return addrs, nil
	}
	return []string{}, nil
}
