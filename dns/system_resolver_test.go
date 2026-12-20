package dns

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
)

var _ contracts.HostnameResolver = (*SystemResolver)(nil)

func failLookup(t *testing.T) LookupFunc {
	return func(_ context.Context, name string) ([]string, error) {
		t.Errorf("unexpected lookup of %q", name)
		return nil, nil
	}
}

func TestReturnsNothingForInputThatIsNotAnAddressOrHostnameWithoutALookup(t *testing.T) {
	r := NewSystemResolver(WithReverse(failLookup(t)), WithForward(failLookup(t)))
	ctx := context.Background()
	for _, ip := range []string{"not-an-ip", "", "192.0.2.1/24"} {
		if h, err := r.Hostname(ctx, ip); h != "" || err != nil {
			t.Errorf("Hostname(%q) = %q, %v", ip, h, err)
		}
	}
	for _, host := range []string{"", "192.0.2.1", "2001:db8::1", "bad host name", "-leading-dash.example.com"} {
		if a, err := r.Addresses(ctx, host); a == nil || len(a) != 0 || err != nil {
			t.Errorf("Addresses(%q) = %#v, %v", host, a, err)
		}
	}
}

func TestNormalizesTheHostnameAPTRLookupFinds(t *testing.T) {
	var asked []string
	r := NewSystemResolver(WithReverse(func(_ context.Context, ip string) ([]string, error) {
		asked = append(asked, ip)
		return []string{"Crawl-66-249-66-1.GoogleBot.com.", "other.example.com."}, nil
	}))
	ctx := context.Background()
	for _, ip := range []string{"66.249.66.1", "::FFFF:66.249.66.1", "2001:DB8:0::1"} {
		if h, err := r.Hostname(ctx, ip); h != "crawl-66-249-66-1.googlebot.com" || err != nil {
			t.Errorf("Hostname(%q) = %q, %v", ip, h, err)
		}
	}
	if want := []string{"66.249.66.1", "66.249.66.1", "2001:db8::1"}; !slices.Equal(asked, want) {
		t.Errorf("asked = %q, want %q", asked, want)
	}
}

func TestFindsNoHostnameWhenThePTRLookupFailsEchoesTheAddressOrAnswersGarbage(t *testing.T) {
	cases := map[string]LookupFunc{
		"failed":         func(context.Context, string) ([]string, error) { return nil, errors.New("SERVFAIL") },
		"no PTR record":  func(_ context.Context, ip string) ([]string, error) { return []string{ip}, nil },
		"an address":     func(context.Context, string) ([]string, error) { return []string{"198.51.100.7"}, nil },
		"not a hostname": func(context.Context, string) ([]string, error) { return []string{"bad host name"}, nil },
		"empty":          func(context.Context, string) ([]string, error) { return []string{""}, nil },
		"no names":       func(context.Context, string) ([]string, error) { return nil, nil },
	}
	for name, lookup := range cases {
		t.Run(name, func(t *testing.T) {
			if h, err := NewSystemResolver(WithReverse(lookup)).Hostname(context.Background(), "192.0.2.1"); h != "" || err != nil {
				t.Errorf("Hostname = %q, %v", h, err)
			}
		})
	}
}

func TestKeepsTheValidDistinctAddressesOfTheAAndAAAARecords(t *testing.T) {
	var asked []string
	r := NewSystemResolver(WithForward(func(_ context.Context, hostname string) ([]string, error) {
		asked = append(asked, hostname)
		return []string{"192.0.2.1", "192.0.2.1", "2001:db8::1", "not-an-ip", "other.example.com", "fe80::1%eth0"}, nil
	}))
	a, err := r.Addresses(context.Background(), "Host.Example.COM.")
	if !slices.Equal(a, []string{"192.0.2.1", "2001:db8::1"}) || err != nil {
		t.Errorf("Addresses = %q, %v", a, err)
	}
	if !slices.Equal(asked, []string{"host.example.com"}) {
		t.Errorf("asked = %q", asked)
	}
}

func TestFindsNoAddressesWhenTheForwardLookupFails(t *testing.T) {
	r := NewSystemResolver(WithForward(func(context.Context, string) ([]string, error) {
		return []string{"192.0.2.1"}, errors.New("timeout")
	}))
	if a, err := r.Addresses(context.Background(), "host.example.com"); len(a) != 0 || err != nil {
		t.Errorf("Addresses = %q, %v", a, err)
	}
}

// PHP: "keeps lookup warnings away from an error handler that throws, and
// restores it". Go has no error handlers: a failed lookup is "no record",
// and only a done context is reported, so nothing caches it.
func TestReportsOnlyADoneContextAsAnError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	fail := func(ctx context.Context, _ string) ([]string, error) { return nil, ctx.Err() }
	r := NewSystemResolver(WithReverse(fail), WithForward(fail))
	if _, err := r.Hostname(ctx, "192.0.2.1"); !errors.Is(err, context.Canceled) {
		t.Errorf("Hostname err = %v", err)
	}
	if _, err := r.Addresses(ctx, "host.example.com"); !errors.Is(err, context.Canceled) {
		t.Errorf("Addresses err = %v", err)
	}
}

// The default lookups go through net.DefaultResolver; localhost is answered
// from the hosts file, without the network.
// stubNetResolver answers like *net.Resolver, from fixed data.
type stubNetResolver struct {
	ptr   map[string][]string
	addrs map[string][]net.IPAddr
}

func (s stubNetResolver) LookupAddr(_ context.Context, addr string) ([]string, error) {
	if names, ok := s.ptr[addr]; ok {
		return names, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: addr, IsNotFound: true}
}

func (s stubNetResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	if addrs, ok := s.addrs[host]; ok {
		return addrs, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

func TestUsesTheSystemResolverByDefault(t *testing.T) {
	if systemResolver != netResolver(net.DefaultResolver) {
		t.Fatal("the default lookups do not use net.DefaultResolver")
	}
	saved := systemResolver
	t.Cleanup(func() { systemResolver = saved })
	systemResolver = stubNetResolver{
		ptr: map[string][]string{"192.0.2.1": {"Host.Example.com."}},
		addrs: map[string][]net.IPAddr{"host.example.com": {
			{IP: net.ParseIP("192.0.2.1")},
			{IP: net.ParseIP("2001:db8::1")},
			{IP: net.ParseIP("fe80::1"), Zone: "eth0"},
		}},
	}
	r := NewSystemResolver()
	ctx := context.Background()
	if h, err := r.Hostname(ctx, "192.0.2.1"); h != "host.example.com" || err != nil {
		t.Errorf("Hostname = %q, %v", h, err)
	}
	if h, err := r.Hostname(ctx, "192.0.2.2"); h != "" || err != nil {
		t.Errorf("Hostname(no record) = %q, %v", h, err)
	}
	a, err := r.Addresses(ctx, "Host.Example.com")
	if !slices.Equal(a, []string{"192.0.2.1", "2001:db8::1"}) || err != nil {
		t.Errorf("Addresses = %q, %v", a, err)
	}
	if a, err := r.Addresses(ctx, "missing.example.com"); len(a) != 0 || err != nil {
		t.Errorf("Addresses(missing) = %q, %v", a, err)
	}
}

func TestValidatesHostnamesAsPHPDoes(t *testing.T) {
	long := strings.Repeat("a", 63)
	cases := map[string]bool{
		"example.com":                    true,
		"example.com.":                   true,
		"localhost":                      true,
		"123":                            true,
		"1.2.3":                          true,
		"a-b.example.com":                true,
		"a-.":                            true, // PHP's quirk: a label may end in "-" before a trailing dot
		long + ".com":                    true,
		long + "a.com":                   false,
		"a_b.com":                        false,
		"-a.com":                         false,
		"a-.com":                         false,
		"a-":                             false,
		"a..com":                         false,
		"a..":                            false,
		".a.com":                         false,
		"a.-b.com":                       false,
		"é.com":                          false,
		"a b":                            false,
		"":                               false,
		strings.Repeat("a.", 126) + "ab": false,
		strings.Repeat("a.", 126) + "a.": true,
	}
	for host, want := range cases {
		if got := validHostname(host); got != want {
			t.Errorf("validHostname(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestPointsBackWhenTheHostnameResolvesToTheAddress(t *testing.T) {
	ctx := context.Background()
	inner := fakes.NewResolver(nil, map[string][]string{"host.example.com": {"2001:db8::1", "::ffff:192.0.2.1"}})
	for ip, want := range map[string]bool{"192.0.2.1": true, "2001:DB8::1": true, "192.0.2.2": false, "garbage": false} {
		if got, err := PointsBack(ctx, inner, "host.example.com", ip); got != want || err != nil {
			t.Errorf("PointsBack(%q) = %v, %v", ip, got, err)
		}
	}
	inner.Err = context.Canceled
	if ok, err := PointsBack(ctx, inner, "host.example.com", "192.0.2.1"); ok || !errors.Is(err, context.Canceled) {
		t.Errorf("PointsBack with a failing resolver = %v, %v", ok, err)
	}
}
