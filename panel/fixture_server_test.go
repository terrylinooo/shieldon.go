package panel

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/enums"
)

// TestFixtureServer serves the panel on the seed, as the contract's
// screenshots are taken of a port (README "A port's screenshots"): the
// seed freshly loaded, the clock frozen at its now, CSRF checks on, at
// /shieldon, on the loopback address. It runs only when
// SHIELDON_PANEL_FIXTURE names the address, and until it is interrupted;
// scripts/panel-screenshots.sh starts it:
//
//	SHIELDON_PANEL_FIXTURE=127.0.0.1:8765 go test ./panel -run '^TestFixtureServer$' -count=1 -timeout 0
//
// Development only: it is a test, so nothing of it is in the package.
//
// The harness checks the sign-in it makes from the newest entry of GET
// /api/audit, which the panel answers from the seed's audit log and what
// it recorded since.
func TestFixtureServer(t *testing.T) {
	address := os.Getenv("SHIELDON_PANEL_FIXTURE")
	if address == "" {
		t.Skip("set SHIELDON_PANEL_FIXTURE=127.0.0.1:<port> to serve the panel on the seed")
	}
	f := seeded(t, readSeed(t), func(o *Options) { o.Firewall.Environment = fixtureEnvironment() })
	mux := http.NewServeMux()
	mux.Handle("/", f.panel)
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		_ = server.Close()
	}()
	t.Logf("the panel on the seed: http://%s/shieldon (sign in as ada)", listener.Addr())
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		t.Fatal(err)
	}
}

// fixtureEnvironment is the System page's environment as setup describes
// driver memory (setup.Shieldon's, which this package's tests cannot
// import): the SHIELDON_* variables, the stores in this process.
func fixtureEnvironment() Environment {
	variable := func(name, key string, value any, kind string) SystemRow {
		return SystemRow{ID: name, Value: value, Kind: kind, Config: &key, Env: &name}
	}
	memory := func(id, kind, config string) StorageEntry {
		return StorageEntry{ID: id, Type: kind, Store: text("memory"), Driver: text("memory"), Status: enums.StorageStatusSingleServer, Config: config}
	}
	return Environment{
		Sources: map[string]Source{
			"panel_path":      {Config: "panel.path", Env: "SHIELDON_PANEL_PATH"},
			"session_minutes": {Config: "panel.session_minutes", Env: "SHIELDON_PANEL_SESSION_MINUTES"},
			"secret_key":      {Config: "panel.secret_key", Env: "SHIELDON_PANEL_SECRET_KEY"},
			"secure_cookie":   {Config: "panel.secure_cookie"},
			"database":        {Config: "database.driver", Env: "SHIELDON_DB_DRIVER"},
			"trusted_proxy":   {Config: "trusted_proxies.preset", Env: "SHIELDON_TRUSTED_PROXY_PRESET"},
		},
		Variables: []SystemRow{
			variable("SHIELDON_DB_DRIVER", "database.driver", "memory", "text"),
			variable("SHIELDON_DB_PATH", "database.path", nil, "text"),
			variable("SHIELDON_DB_PREFIX", "database.prefix", "shieldon_", "text"),
			variable("SHIELDON_COUNTERS_DRIVER", "counters.driver", "memory", "text"),
			variable("SHIELDON_PANEL_SESSIONS_DRIVER", "panel.sessions.driver", "memory", "text"),
			variable("SHIELDON_PANEL_PATH", "panel.path", nil, "text"),
			variable("SHIELDON_PANEL_SECRET_KEY", "panel.secret_key", true, "secret"),
			variable("SHIELDON_PANEL_SESSION_MINUTES", "panel.session_minutes", nil, "text"),
			variable("SHIELDON_TRUSTED_PROXY_PRESET", "trusted_proxies.preset", nil, "text"),
		},
		Storage: []StorageEntry{
			memory("counters", "cache", "counters.driver"),
			memory("rules", "database", "database.driver"),
			memory("logs", "database", "database.driver"),
			memory("settings", "database", "database.driver"),
		},
		ConfigFile: "setup.ConfigFromEnv",
		Database:   "memory",
	}
}
