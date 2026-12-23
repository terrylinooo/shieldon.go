package setup

import (
	"net/http/httptest"
	"os"
	"slices"
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/panel"
)

func memoryConfig() Config {
	return Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}, Panel: PanelConfig{SecretKey: secret}}
}

// clientIP is the address s's visitor factory reads for a request from
// remote with header: value.
func clientIP(t *testing.T, s *Shieldon, remote, header, value string) string {
	t.Helper()
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = remote + ":51234"
	r.Header.Set(header, value)
	v, err := s.Visitors.FromRequest(r, "")
	if err != nil {
		t.Fatal(err)
	}
	return v.IP()
}

// trusted_proxies is the one source of the client's address: the visitor
// factory the middleware takes (Shieldon.Visitors) and the panel's, whose
// Edge firewalls page shows its preset and ranges.
func TestTheTrustedProxiesBuildOneVisitorFactory(t *testing.T) {
	cloudflare := httpx.ShippedEdgeRanges(enums.TrustedEdgeCloudflare, "").Ranges[0]
	edgeIP, _, _ := cutSlash(cloudflare)
	t.Run("none", func(t *testing.T) {
		s := build(t, memoryConfig())
		if s.Visitors.Edge() != "" || clientIP(t, s, "10.0.0.2", "X-Forwarded-For", "8.8.8.8") != "10.0.0.2" {
			t.Fatal(s.Visitors.Edge())
		}
	})
	t.Run("the site's own proxies", func(t *testing.T) {
		c := memoryConfig()
		c.TrustedProxies.Proxies = []string{"10.0.0.0/8"}
		s := build(t, c)
		if got := clientIP(t, s, "10.0.0.2", "X-Forwarded-For", "8.8.8.8"); got != "8.8.8.8" {
			t.Fatal(got)
		}
	})
	t.Run("a preset", func(t *testing.T) {
		c := memoryConfig()
		c.TrustedProxies.Preset = "Cloudflare"
		s := build(t, c)
		if s.Visitors.Edge() != enums.TrustedEdgeCloudflare || clientIP(t, s, edgeIP, "CF-Connecting-IP", "8.8.8.8") != "8.8.8.8" {
			t.Fatal(s.Visitors.Edge())
		}
		opts, err := s.PanelOptions()
		if err != nil || opts.Visitors != s.Visitors || opts.Firewall.EdgeRanges != nil {
			t.Fatalf("%+v %v", opts, err)
		}
		if _, err := panel.New(opts); err != nil {
			t.Fatal(err)
		}
		if variable(environment(t, s), EnvTrustedProxyPreset) != "cloudflare" {
			t.Fatal(environment(t, s).Variables)
		}
	})
	t.Run("from the environment", func(t *testing.T) {
		c, err := memoryConfig().WithEnv(env(map[string]string{EnvTrustedProxyPreset: "gcp"}))
		if err != nil {
			t.Fatal(err)
		}
		if s := build(t, c); s.Visitors.Edge() != enums.TrustedEdgeGoogle {
			t.Fatal(s.Visitors.Edge())
		}
		c, _ = memoryConfig().WithEnv(env(map[string]string{EnvTrustedProxyPreset: "fastly"}))
		_, err = Build(c)
		refused(t, err, keyTrustedPreset, `SHIELDON_TRUSTED_PROXY_PRESET (trusted_proxies.preset) must be`)
		// The code's preset wins.
		c = memoryConfig()
		c.TrustedProxies.Preset = enums.TrustedEdgeGoogle
		if c, _ = c.WithEnv(env(map[string]string{EnvTrustedProxyPreset: "aws"})); c.TrustedProxies.Preset != enums.TrustedEdgeGoogle {
			t.Fatal(c.TrustedProxies)
		}
	})
	t.Run("ranges refreshed into a directory", func(t *testing.T) {
		dir := t.TempDir()
		if _, err := httpx.WriteEdgeRanges(enums.TrustedEdgeCloudflare, []string{"173.245.48.0/20"}, "2026-12-20", "test", dir); err != nil {
			t.Fatal(err)
		}
		c := memoryConfig()
		c.TrustedProxies = TrustedProxiesConfig{Preset: enums.TrustedEdgeCloudflare, RangesDir: dir}
		s := build(t, c)
		ranges, _ := s.Visitors.EdgeRanges()
		opts, _ := s.PanelOptions()
		listed := opts.Firewall.EdgeRanges(t.Context(), enums.TrustedEdgeCloudflare)
		if !slices.Equal(ranges.Ranges, []string{"173.245.48.0/20"}) || !listed.Refreshed || !slices.Equal(listed.Ranges, ranges.Ranges) {
			t.Fatalf("%+v %+v", ranges, listed)
		}
		if err := os.WriteFile(httpx.EdgeRangesFile(enums.TrustedEdgeCloudflare, dir), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if again := opts.Firewall.EdgeRanges(t.Context(), enums.TrustedEdgeCloudflare); again.Refreshed {
			t.Fatalf("%+v", again)
		}
	})
	t.Run("the app's own factory", func(t *testing.T) {
		own, _ := httpx.ForEdge(enums.TrustedEdgeAzure, nil, nil)
		c := memoryConfig()
		c.Panel.Visitors = own
		c.Panel.Firewall.TrustedEdge = enums.TrustedEdgeAzure
		if s := build(t, c); s.Visitors != own {
			t.Fatal(s.Visitors)
		}
		// A preset from the environment is left out beside it.
		c, _ = c.WithEnv(env(map[string]string{EnvTrustedProxyPreset: "aws"}))
		if s := build(t, c); s.Visitors != own {
			t.Fatal(s.Visitors)
		}
	})
}

func TestRefusesTwoSourcesOfTheClientsAddress(t *testing.T) {
	own, _ := httpx.NewVisitorFactory(nil)
	for _, c := range []struct {
		name   string
		change func(*Config)
		key    string
		want   string
	}{
		{"an unknown preset", func(c *Config) { c.TrustedProxies.Preset = "fastly" }, keyTrustedPreset,
			`trusted_proxies.preset must be cloudflare, aws, google (or gcp) or azure, or empty for none, "fastly" given.`},
		{"a proxy that is no address", func(c *Config) { c.TrustedProxies.Proxies = []string{"lb"} }, keyTrustedProxies, "trusted_proxies.proxies: "},
		{"a preset's proxy that is no address", func(c *Config) {
			c.TrustedProxies = TrustedProxiesConfig{Preset: enums.TrustedEdgeAWS, Proxies: []string{"lb"}}
		}, keyTrustedProxies, "trusted_proxies.proxies: "},
		{"the app's factory and a preset", func(c *Config) {
			c.Panel.Visitors, c.TrustedProxies.Preset = own, enums.TrustedEdgeAWS
		}, keyPanelVisitors, "two sources of the client's address"},
		{"the app's factory and proxies", func(c *Config) {
			c.Panel.Visitors, c.TrustedProxies.Proxies = own, []string{"10.0.0.1"}
		}, keyPanelVisitors, "two sources"},
		{"the app's factory and a ranges directory", func(c *Config) {
			c.Panel.Visitors, c.TrustedProxies.RangesDir = own, "/tmp"
		}, keyPanelVisitors, "two sources"},
		{"a trusted edge the factory does not read behind", func(c *Config) {
			c.Panel.Firewall.TrustedEdge = enums.TrustedEdgeAWS
		}, keyPanelFirewall, "read behind no edge network: set trusted_proxies.preset (SHIELDON_TRUSTED_PROXY_PRESET) instead"},
		{"another trusted edge", func(c *Config) {
			c.TrustedProxies.Preset, c.Panel.Firewall.TrustedEdge = enums.TrustedEdgeGoogle, enums.TrustedEdgeAWS
		}, keyPanelFirewall, "read behind google"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := memoryConfig()
			c.change(&cfg)
			_, err := Build(cfg)
			refused(t, err, c.key, c.want)
		})
	}
}

func cutSlash(cidr string) (string, string, bool) {
	for i := range cidr {
		if cidr[i] == '/' {
			return cidr[:i], cidr[i+1:], true
		}
	}
	return cidr, "", false
}
