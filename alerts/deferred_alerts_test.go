package alerts_test

import (
	"testing"

	"github.com/terrylinooo/shieldon.go/alerts"
	"github.com/terrylinooo/shieldon.go/dispatch"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
)

// PHP DeferredAlertsTest: "sends nothing until send(), then each held ban once, in order"
func TestDeferredAlertsSendNothingUntilSendThenEachHeldBanOnceInOrder(t *testing.T) {
	sender := fakes.NewRecordingSender(nil)
	deferred := alerts.NewDeferredAlerts(unthrottled(t, channels(t, channel("test", sender)),
		alerts.BanAlertsConfig{Kinds: []enums.AlertKind{enums.AlertKindBanEscalated, enums.AlertKindManualBan}}))
	d := dispatch.New(deferred.Listeners()...)
	ctx := t.Context()

	for _, event := range []any{escalated(t, "192.0.2.1"), manualBan(t, "192.0.2.9")} {
		if err := d.Dispatch(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	equal(t, "before send", len(sender.Alerts), 0)

	deferred.Send(ctx)
	deferred.Send(ctx)

	sameStrings(t, "subjects", sender.Subjects(),
		"Shieldon: 192.0.2.1 is now banned for good",
		"Shieldon: 192.0.2.9 was banned by an administrator",
	)
}

// PHP DeferredAlertsTest: "lists itself for the events SendBanAlerts handles"
func TestDeferredAlertsListItselfForTheEventsSendBanAlertsHandles(t *testing.T) {
	sender := fakes.NewRecordingSender(nil)
	deferred := alerts.NewDeferredAlerts(unthrottled(t, channels(t, channel("test", sender)), alerts.BanAlertsConfig{}))
	listeners := deferred.Listeners()
	equal(t, "listeners", len(listeners), 2)

	d := dispatch.New(listeners...)
	ctx := t.Context()
	for _, event := range []any{escalated(t, "192.0.2.1"), &events.CountersReset{}} {
		if err := d.Dispatch(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	deferred.Send(ctx)
	sameStrings(t, "subjects", sender.Subjects(), "Shieldon: 192.0.2.1 is now banned for good")
}

// Go only: events may be held from several goroutines at once.
func TestDeferredAlertsHoldEventsFromSeveralGoroutines(t *testing.T) {
	sender := fakes.NewRecordingSender(nil)
	deferred := alerts.NewDeferredAlerts(unthrottled(t, channels(t, channel("test", sender)), alerts.BanAlertsConfig{}))
	ctx := t.Context()
	done := make(chan struct{})
	for range 8 {
		go func() {
			deferred.Hold(ctx, escalated(t, "192.0.2.1"))
			done <- struct{}{}
		}()
	}
	for range 8 {
		<-done
	}
	deferred.Send(ctx)
	equal(t, "alerts", len(sender.Alerts), 8)
}

// Go only: Pending counts what Send would send, per request.
func TestDeferredAlertsCountWhatIsPending(t *testing.T) {
	sender := fakes.NewRecordingSender(nil)
	deferred := alerts.NewDeferredAlerts(unthrottled(t, channels(t, channel("test", sender)), alerts.BanAlertsConfig{}))
	request, other := deferred.Begin(t.Context()), deferred.Begin(t.Context())
	deferred.Hold(request, escalated(t, "192.0.2.1"))
	equal(t, "request", deferred.Pending(request), 1)
	equal(t, "other request", deferred.Pending(other), 0)
	deferred.Send(request)
	equal(t, "after send", deferred.Pending(request), 0)
}
