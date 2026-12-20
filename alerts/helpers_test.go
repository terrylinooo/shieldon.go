package alerts_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/alerts"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/rules"
)

const (
	slackURL      = "https://hooks.slack.com/services/T000/B000/secret-slack"
	discordURL    = "https://discord.com/api/webhooks/123/secret-discord"
	telegramToken = "123456:secret-telegram_TOKEN"
)

func webhookClient(client *fakes.HTTPClient) *alerts.HTTPWebhookPoster {
	return alerts.NewHTTPWebhookPoster(client)
}

func sampleAlert() alerts.Alert {
	return alerts.Alert{
		Kind:    enums.AlertKindBanEscalated,
		Subject: "Site: 192.0.2.1 is now banned for good",
		Intro:   "A <b>visitor</b> & *friends* @everyone",
		Details: []alerts.Detail{{Label: "IP address", Value: "192.0.2.1"}},
		IP:      "192.0.2.1",
	}
}

func must[T any](t *testing.T) func(T, error) T {
	t.Helper()
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func visitorAt(t *testing.T, ip string) *inspection.Visitor {
	t.Helper()
	return must[*inspection.Visitor](t)(inspection.NewVisitor(inspection.VisitorParams{IP: ip}))
}

func escalated(t *testing.T, ip string) *events.BanEscalated {
	t.Helper()
	return &events.BanEscalated{Visitor: visitorAt(t, ip), Reason: enums.ReasonSecondlyLimit, Attempts: 10, OccurredAt: clock.At(1_700_000_000)}
}

func manualBan(t *testing.T, ip string) *events.IPBanned {
	t.Helper()
	return &events.IPBanned{Rule: must[rules.Rule](t)(rules.Deny(ip, enums.ReasonManualBan, clock.At(1_700_000_000), time.Time{})), Manual: true}
}

func composer(t *testing.T, cfg alerts.ComposerConfig) *alerts.Composer {
	t.Helper()
	return must[*alerts.Composer](t)(alerts.NewComposer(cfg))
}

func suppressed(t *testing.T, kind enums.AlertKind, count int, from, until int64) alerts.Suppressed {
	t.Helper()
	return must[alerts.Suppressed](t)(alerts.NewSuppressed(kind, count, clock.At(from), clock.At(until)))
}

func channels(t *testing.T, list ...alerts.Channel) *alerts.Channels {
	t.Helper()
	return must[*alerts.Channels](t)(alerts.NewChannels(list...))
}

func channel(name string, sender alerts.Sender) alerts.Channel {
	return alerts.Channel{Name: name, Sender: sender}
}

// failures records what a ReportFunc receives.
type failures struct {
	got [][2]string
}

func (f *failures) report(err error, source string) error {
	f.got = append(f.got, [2]string{source, err.Error()})
	return nil
}

// lineHandler writes each record's message on a line of its own, as PHP's
// error_log() would.
type lineHandler struct {
	mu *sync.Mutex
	b  *strings.Builder
}

func (h lineHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h lineHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.b.WriteString(r.Message + "\n")
	return nil
}

func (h lineHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h lineHandler) WithGroup(string) slog.Handler      { return h }

// errorLogOf runs run with slog.Default() writing to a buffer and returns
// what was written (PHP errorLogOf). Tests that use it must not run in
// parallel.
func errorLogOf(t *testing.T, run func()) string {
	t.Helper()
	var b strings.Builder
	previous := slog.Default()
	slog.SetDefault(slog.New(lineHandler{mu: &sync.Mutex{}, b: &b}))
	defer slog.SetDefault(previous)
	run()
	return b.String()
}

// recordingPoster is a WebhookPoster that keeps the channels and URLs it is
// given.
type recordingPoster struct {
	channels []string
	urls     []string
}

func (p *recordingPoster) Post(_ context.Context, channel, rawURL string, _ any) error {
	p.channels = append(p.channels, channel)
	p.urls = append(p.urls, rawURL)
	return nil
}

// failingStore is a CounterStore whose counters always fail.
type failingStore struct{}

var errStoreDown = errors.New("store down")

func (failingStore) Increment(context.Context, string, int) (int, error) { return 0, errStoreDown }
func (failingStore) Get(context.Context, string) (int, error)            { return 0, errStoreDown }
func (failingStore) Forget(context.Context, string) error                { return nil }
func (failingStore) Touch(context.Context, string, string, int) (int, error) {
	return 1, nil
}
func (failingStore) ForgetPool(context.Context, string) error { return nil }

func equal[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %#v, want %#v", what, got, want)
	}
}
