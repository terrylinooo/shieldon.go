package panel

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"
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
// /api/audit, which the audit log's stage (P3) serves. Until then this
// server answers that request itself, from the entries the panel gave its
// Options.Audit hook (the sign-in, as the panel recorded it: address and
// User-Agent), numbered after the seed's 27; every other request is the
// panel's.
func TestFixtureServer(t *testing.T) {
	address := os.Getenv("SHIELDON_PANEL_FIXTURE")
	if address == "" {
		t.Skip("set SHIELDON_PANEL_FIXTURE=127.0.0.1:<port> to serve the panel on the seed")
	}
	log := &auditRecorder{}
	f := seeded(t, readSeed(t), func(o *Options) { o.Audit = log })
	mux := http.NewServeMux()
	mux.Handle("/", f.panel)
	mux.HandleFunc("GET /shieldon/api/audit", log.serve)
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

// auditRecorder keeps the panel's audit entries, for the fixture server.
type auditRecorder struct {
	mu      sync.Mutex
	entries []AuditEntry
}

func (a *auditRecorder) Record(_ context.Context, entry AuditEntry) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, entry)
	return nil
}

// serve answers GET /api/audit with the recorded entries, newest first,
// in the contract's AuditEntry form.
func (a *auditRecorder) serve(w http.ResponseWriter, _ *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	data := []map[string]any{}
	for i, e := range a.entries {
		var id any
		if e.ActorID != "" {
			id = e.ActorID
		}
		data = append(data, map[string]any{
			"id": 28 + i, "actor": map[string]any{"type": e.ActorType, "id": id, "name": e.ActorName},
			"event": e.Event, "resource": e.Resource, "target": e.Target, "before": nil, "after": e.After,
			"ip": e.IP, "user_agent": e.UserAgent, "created_at": timeText(e.At),
		})
	}
	slices.Reverse(data)
	writeJSON(w, http.StatusOK, map[string]any{"data": data, "meta": map[string]any{"total": len(data), "page": 1, "per_page": 25, "last_page": 1}})
}
