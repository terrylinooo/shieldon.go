package shieldon_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

// The edge firewall example of docs/3.x/without-laravel.md, as PHP
// PlainPhpEdgeTest runs it, written in Go: the *http.Client swapped for a
// contracts.HTTPClient that answers as Cloudflare, the SQLite rule store
// for the in-memory one (as in plain_go_alerts_test.go).
func runEdgeExample(t *testing.T, rules *storage.InMemoryRuleRepository, client *fakes.Cloudflare, args []string, ipAllow []string) string {
	t.Helper()
	var out strings.Builder

	http := edge.NewHTTPSender(client) // edge.NewHTTPSender(nil) in production: 10 s timeout, no redirects

	// Never pushed: your own servers and load balancers, and the list
	// IPRule allows.
	safety, err := edge.NewSafety([]string{"198.51.100.10", "2001:db8::10"}, ipAllow, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The most recent bans first; keep it within your plan's list limit.
	desired, err := edge.NewDesiredBlocklist(rules, safety, 5000)
	if err != nil {
		t.Fatal(err)
	}
	sync, err := edge.NewSync(desired, edge.FromSettings(http, map[string]any{
		"cloudflare_api_token":  os.Getenv("SHIELDON_CLOUDFLARE_API_TOKEN"),
		"cloudflare_account_id": os.Getenv("SHIELDON_CLOUDFLARE_ACCOUNT_ID"),
		"cloudflare_list_id":    os.Getenv("SHIELDON_CLOUDFLARE_LIST_ID"),
	}, nil, nil))
	if err != nil {
		t.Fatal(err)
	}

	// shieldon-edge --dry-run shows the difference and changes nothing.
	for _, result := range sync.Run(context.Background(), slices.Contains(args, "--dry-run")) {
		fmt.Fprintln(&out, result.Summary())
	}
	return out.String()
}

type plainEdge struct {
	t          *testing.T
	clock      *clock.Frozen
	rules      *storage.InMemoryRuleRepository
	cloudflare *fakes.Cloudflare
}

func newPlainEdge(t *testing.T) *plainEdge {
	p := &plainEdge{t: t, clock: clock.NewFrozenAt(1_765_000_000), cloudflare: fakes.NewCloudflare()}
	p.rules = storage.NewInMemoryRuleRepository(p.clock)
	p.cloudflare.PendingPolls = 0
	t.Setenv("SHIELDON_CLOUDFLARE_API_TOKEN", fakes.CloudflareToken)
	t.Setenv("SHIELDON_CLOUDFLARE_ACCOUNT_ID", fakes.CloudflareAccount)
	t.Setenv("SHIELDON_CLOUDFLARE_LIST_ID", fakes.CloudflareList)
	return p
}

func (p *plainEdge) save(rule rules.Rule, err error) {
	t := p.t
	t.Helper()
	if err == nil {
		err = p.rules.Save(context.Background(), rule)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// PHP PlainPhpEdgeTest: "pushes the permanent bans to Cloudflare, leaving
// out the protected ones"
func TestPlainGoEdgePushesThePermanentBansToCloudflareLeavingOutTheProtectedOnes(t *testing.T) {
	p := newPlainEdge(t)
	now := p.clock.Now()
	p.save(rules.Deny("1.1.1.1", enums.ReasonManualBan, now, time.Time{}))
	p.save(rules.Deny("8.8.8.8", enums.ReasonSecondlyLimit, now.Add(-time.Minute), time.Time{}))
	p.save(rules.Deny("198.51.100.10", enums.ReasonManualBan, now, time.Time{}))
	p.save(rules.Deny("5.5.5.5", enums.ReasonManualBan, now, time.Time{}))
	p.save(rules.TemporaryDeny("9.9.9.9", enums.ReasonSecondlyLimit, now, now.Add(time.Hour)))
	p.cloudflare.Seed("4.4.4.4")
	allow := []string{"127.0.0.1", "5.5.5.5"}

	dry := runEdgeExample(t, p.rules, p.cloudflare, []string{"shieldon-edge", "--dry-run"}, allow)
	if dry != "cloudflare (Cloudflare): dry run, would add 2 and remove 1, 0 unchanged; left out: 1 reserved, 1 allowed\n" || !slices.Equal(p.cloudflare.IPs(), []string{"4.4.4.4"}) {
		t.Errorf("dry = %q, ips %q", dry, p.cloudflare.IPs())
	}
	run := runEdgeExample(t, p.rules, p.cloudflare, []string{"shieldon-edge"}, allow)
	if run != "cloudflare (Cloudflare): 2 added, 1 removed, 0 unchanged; left out: 1 reserved, 1 allowed\n" || !slices.Equal(p.cloudflare.IPs(), []string{"1.1.1.1", "8.8.8.8"}) {
		t.Errorf("run = %q, ips %q", run, p.cloudflare.IPs())
	}
}

// PHP PlainPhpEdgeTest: "reports a failure with the token redacted, and
// pushes nothing without settings"
func TestPlainGoEdgeReportsAFailureWithTheTokenRedactedAndPushesNothingWithoutSettings(t *testing.T) {
	p := newPlainEdge(t)
	p.save(rules.Deny("1.1.1.1", enums.ReasonManualBan, p.clock.Now(), time.Time{}))
	t.Setenv("SHIELDON_CLOUDFLARE_API_TOKEN", "wrong-token")
	allow := []string{"127.0.0.1", "5.5.5.5"}

	if got := runEdgeExample(t, p.rules, p.cloudflare, []string{"shieldon-edge"}, allow); got != "cloudflare (Cloudflare): 0 added, 0 removed, 0 unchanged; failed: Cloudflare answered with HTTP 403: 10000 Authentication error\n" {
		t.Errorf("output = %q", got)
	}
	for _, name := range []string{"SHIELDON_CLOUDFLARE_API_TOKEN", "SHIELDON_CLOUDFLARE_ACCOUNT_ID", "SHIELDON_CLOUDFLARE_LIST_ID"} {
		t.Setenv(name, "")
	}
	if got := runEdgeExample(t, p.rules, p.cloudflare, []string{"shieldon-edge"}, allow); got != "" || len(p.cloudflare.Requests) != 1 {
		t.Errorf("output = %q, %d requests", got, len(p.cloudflare.Requests))
	}
}
