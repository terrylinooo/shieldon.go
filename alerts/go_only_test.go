package alerts_test

// Go only: cases with no PHP counterpart, for what Go's types and net/http
// let through where PHP's do not (nil values, a cancelled request context,
// one DeferredAlerts shared by many requests, an injected logger).

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/terrylinooo/shieldon.go/alerts"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/dispatch"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/storage"
)

// ctxSender fails, as a real HTTP client does, once its ctx is cancelled.
type ctxSender struct{ sent int }

func (s *ctxSender) Send(ctx context.Context, _ alerts.Alert) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.sent++
	return nil
}

// ctxStore fails, as a database store does, once its ctx is cancelled.
type ctxStore struct{ contracts.CounterStore }

func (s ctxStore) Increment(ctx context.Context, key string, ttl int) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return s.CounterStore.Increment(ctx, key, ttl)
}

func (s ctxStore) Get(ctx context.Context, key string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return s.CounterStore.Get(ctx, key)
}

func cancelled(t *testing.T) context.Context {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

type ctxKey struct{}

// A client that trips a ban and hangs up cancels the request's context;
// its alerts must still go out, or an attacker could silence them.
func TestSendsTheAlertsOfABanWhoseClientHungUp(t *testing.T) {
	f := newBanFixture()
	sender := &ctxSender{}
	store := ctxStore{storage.NewInMemoryCounterStore(f.clock)}
	a := throttled(t, channels(t, channel("test", sender)), newThrottle(t, store, f.clock, alerts.DefaultThrottleConfig()),
		alerts.BanAlertsConfig{Report: f.failures.report})

	a.Handle(cancelled(t), escalated(t, "192.0.2.1"))
	a.Handle(cancelled(t), escalated(t, "192.0.2.2"))
	f.advance(alerts.DefaultWindow)
	a.Flush(cancelled(t))

	equal(t, "sent", sender.sent, 2)
	equal(t, "failures", len(f.failures.got), 0)
}

func TestSendsTheDeferredAlertsOfARequestWhoseClientHungUp(t *testing.T) {
	sender := &ctxSender{}
	deferred := alerts.NewDeferredAlerts(unthrottled(t, channels(t, channel("test", sender)), alerts.BanAlertsConfig{}))
	ctx := deferred.Begin(cancelled(t))
	if err := dispatch.New(deferred.Listeners()...).Dispatch(ctx, escalated(t, "192.0.2.1")); err != nil {
		t.Fatal(err)
	}
	deferred.Send(ctx)
	equal(t, "sent", sender.sent, 1)
}

func TestPostsWithTheRequestsValuesButNotItsCancellation(t *testing.T) {
	client := fakes.NewHTTPClient()
	slack := must[*alerts.SlackWebhookSender](t)(alerts.NewSlackWebhookSender(webhookClient(client), slackURL))
	a := unthrottled(t, channels(t, channel("slack", slack)), alerts.BanAlertsConfig{})

	a.Handle(context.WithValue(cancelled(t), ctxKey{}, "trace"), escalated(t, "192.0.2.1"))

	equal(t, "requests", len(client.Requests), 1)
	posted := client.Requests[0].Context()
	equal(t, "ctx error", posted.Err(), nil)
	equal(t, "value", posted.Value(ctxKey{}), any("trace"))
}

// One DeferredAlerts serves every request: each request's Send sends its
// own events only.
func TestDeferredAlertsKeepEachRequestsEventsApart(t *testing.T) {
	sender := fakes.NewRecordingSender(nil)
	deferred := alerts.NewDeferredAlerts(unthrottled(t, channels(t, channel("test", sender)), alerts.BanAlertsConfig{}))
	d := dispatch.New(deferred.Listeners()...)
	first := deferred.Begin(t.Context())
	second := deferred.Begin(t.Context())
	other := alerts.NewDeferredAlerts(unthrottled(t, channels(t, channel("test", sender)), alerts.BanAlertsConfig{}))

	for ctx, ip := range map[context.Context]string{first: "192.0.2.1", second: "192.0.2.2", t.Context(): "192.0.2.3"} {
		if err := d.Dispatch(ctx, escalated(t, ip)); err != nil {
			t.Fatal(err)
		}
	}

	other.Send(first) // another holder's bucket is not its own
	equal(t, "other", len(sender.Alerts), 0)
	deferred.Send(context.WithValue(second, ctxKey{}, "derived"))
	sameStrings(t, "second", sender.Subjects(), "Shieldon: 192.0.2.2 is now banned for good")
	deferred.Send(t.Context()) // the shared bucket, for events held without Begin
	deferred.Send(first)
	sameStrings(t, "all", sender.Subjects(),
		"Shieldon: 192.0.2.2 is now banned for good",
		"Shieldon: 192.0.2.3 is now banned for good",
		"Shieldon: 192.0.2.1 is now banned for good",
	)
}

func TestRefusesAChannelWithoutASender(t *testing.T) {
	_, err := alerts.NewChannels(alerts.Channel{Name: "ops"})
	var invalid *alerts.InvalidSettingError
	if !errors.As(err, &invalid) || invalid.Key != "" || err.Error() != `The alert channel "ops" has no sender.` {
		t.Error(err)
	}
}

func TestLeavesOutAChannelWhoseFactoryBuildsNoSender(t *testing.T) {
	f := newBanFixture()
	built := alerts.BuildChannels([]alerts.ChannelFactory{
		{Name: "no-new"},
		{Name: "nil-sender", New: func() (alerts.Sender, error) { return nil, nil }},
		{Name: "test", New: func() (alerts.Sender, error) { return f.sender, nil }},
	}, f.failures.report, nil)

	sameStrings(t, "names", built.Names(), "test")
	if len(f.failures.got) != 2 ||
		f.failures.got[0] != [2]string{"no-new", `The alert channel "no-new" has no sender.`} ||
		f.failures.got[1] != [2]string{"nil-sender", `The alert channel "nil-sender" has no sender.`} {
		t.Error(f.failures.got)
	}
}

func TestRefusesAThrottleWithoutAStoreAndTakesANilClockAsTheSystemClock(t *testing.T) {
	_, err := alerts.NewThrottle(nil, clock.System{}, alerts.DefaultThrottleConfig())
	var invalid *alerts.InvalidSettingError
	if !errors.As(err, &invalid) || invalid.Key != "counters" || err.Error() != "The alert throttle needs a counter store." {
		t.Error(err)
	}

	throttle := must[*alerts.Throttle](t)(alerts.NewThrottle(storage.NewInMemoryCounterStore(nil), nil, alerts.DefaultThrottleConfig()))
	decision := must[alerts.ThrottleDecision](t)(throttle.Hit(t.Context(), enums.AlertKindBanEscalated))
	equal(t, "send", decision.Send, true)
}

func TestRefusesThrottledAlertsWithoutAThrottle(t *testing.T) {
	_, err := alerts.Throttled(nil, nil, alerts.BanAlertsConfig{})
	var invalid *alerts.InvalidSettingError
	if !errors.As(err, &invalid) || invalid.Key != "throttle" {
		t.Error(err)
	}
}

// recordHandler keeps every record, with its attributes.
type recordHandler struct {
	mu      *sync.Mutex
	records *[]slog.Record
}

func (h recordHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h recordHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	*h.records = append(*h.records, r)
	return nil
}

func (h recordHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h recordHandler) WithGroup(string) slog.Handler      { return h }

func attrs(r slog.Record) map[string]string {
	got := map[string]string{}
	r.Attrs(func(a slog.Attr) bool {
		got[a.Key] = a.Value.String()
		return true
	})
	return got
}

func TestLogsToTheInjectedLoggerWithAttributes(t *testing.T) {
	var records []slog.Record
	logger := slog.New(recordHandler{mu: &sync.Mutex{}, records: &records})

	log := errorLogOf(t, func() {
		unthrottled(t, channels(t, channel("ops", fakes.NewRecordingSender(alerts.RefusedWithStatus("Slack", 404, "", "")))),
			alerts.BanAlertsConfig{Logger: logger}).Handle(t.Context(), escalated(t, "192.0.2.1"))
		alerts.BuildChannels([]alerts.ChannelFactory{{Name: "@bad"}}, nil, logger)
		alerts.FromSettings(&recordingPoster{}, map[string]string{"telegram_chat_id": "-1"}, func(error, string) error {
			return errors.New("secret")
		}, logger)
	})
	equal(t, "default log", log, "")

	if len(records) != 3 {
		t.Fatalf("records = %v", records)
	}
	equal(t, "message", records[0].Message, "Shieldon could not send an alert through ops: Slack answered with HTTP 404.")
	equal(t, "attrs", attrs(records[0])["source"], "ops")
	equal(t, "error", attrs(records[0])["error"], "Slack answered with HTTP 404.")
	equal(t, "setup source", attrs(records[1])["source"], "@bad")
	equal(t, "report failed", records[2].Message, `Shieldon could not set up the alert channel "telegram", and the report closure failed too.`)
	equal(t, "report source", attrs(records[2])["source"], "telegram")
	if _, ok := attrs(records[2])["error"]; ok {
		t.Error("a failed report must not log the error")
	}
}

// drainReader counts what is read from a successful answer.
type drainReader struct{ read int }

func (r *drainReader) Read(p []byte) (int, error) {
	r.read += len(p)
	return len(p), nil
}

func TestDrainsASuccessfulAnswerSoItsConnectionCanBeReused(t *testing.T) {
	body := &drainReader{}
	if err := webhookClient(answering(200, body)).Post(t.Context(), "Slack", slackURL, map[string]string{}); err != nil {
		t.Fatal(err)
	}
	equal(t, "drained", body.read, alerts.MaxErrorBodyBytes)
}

func TestReportsACertificateThatDoesNotVerifyAsANetworkError(t *testing.T) {
	for name, err := range map[string]error{
		"verification": &tls.CertificateVerificationError{Err: errors.New(slackURL)},
		"authority":    x509.UnknownAuthorityError{},
		"hostname":     x509.HostnameError{Host: "hooks.slack.com"},
		"invalid":      x509.CertificateInvalidError{Reason: x509.Expired},
	} {
		message := postFailure(t, fakes.NewHTTPClientFailing(&url.Error{Op: "Post", URL: slackURL, Err: err}), "Slack", slackURL, nil)
		equal(t, name, message, "Slack could not be reached (network error).")
		if strings.Contains(message, "secret") {
			t.Error(message)
		}
	}
}
