package alerts_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/alerts"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/dispatch"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/storage"
)

// banFixture is PHP SendBanAlertsTest's beforeEach.
type banFixture struct {
	clock    *clock.Frozen
	sender   *fakes.RecordingSender
	failures *failures
}

func newBanFixture() *banFixture {
	return &banFixture{clock: clock.NewFrozenAt(1_700_000_400), sender: fakes.NewRecordingSender(nil), failures: &failures{}}
}

func (f *banFixture) advance(seconds int) { f.clock.Advance(time.Duration(seconds) * time.Second) }

func (f *banFixture) test(t *testing.T) *alerts.Channels {
	t.Helper()
	return channels(t, channel("test", f.sender))
}

func unthrottled(t *testing.T, c *alerts.Channels, cfg alerts.BanAlertsConfig) *alerts.SendBanAlerts {
	t.Helper()
	return must[*alerts.SendBanAlerts](t)(alerts.Unthrottled(c, cfg))
}

func throttled(t *testing.T, c *alerts.Channels, throttle *alerts.Throttle, cfg alerts.BanAlertsConfig) *alerts.SendBanAlerts {
	t.Helper()
	return must[*alerts.SendBanAlerts](t)(alerts.Throttled(c, throttle, cfg))
}

func (f *banFixture) throttle(t *testing.T) *alerts.Throttle {
	t.Helper()
	return newThrottle(t, storage.NewInMemoryCounterStore(f.clock), f.clock, alerts.DefaultThrottleConfig())
}

func sameStrings(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got == nil {
		got = []string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

func (f *banFixture) sameFailures(t *testing.T, want ...[2]string) {
	t.Helper()
	if want == nil {
		want = [][2]string{}
	}
	got := f.failures.got
	if got == nil {
		got = [][2]string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("failures = %q, want %q", got, want)
	}
}

// PHP SendBanAlertsTest: "sends an alert for the kinds it is told to, permanent bans by default"
func TestSendsAnAlertForTheKindsItIsToldToPermanentBansByDefault(t *testing.T) {
	f := newBanFixture()
	a := unthrottled(t, f.test(t), alerts.BanAlertsConfig{})
	ctx := t.Context()

	a.Handle(ctx, escalated(t, "192.0.2.1"))
	a.Handle(ctx, manualBan(t, "192.0.2.9"))
	// PHP sends an IpUnbanned, which is not ported yet; any other event does.
	a.Handle(ctx, &events.CountersReset{IP: "192.0.2.9"})

	sameStrings(t, "subjects", f.sender.Subjects(), "Shieldon: 192.0.2.1 is now banned for good")
}

// PHP SendBanAlertsTest: "sends every alert without a throttle"
func TestSendsEveryAlertWithoutAThrottle(t *testing.T) {
	f := newBanFixture()
	a := unthrottled(t, f.test(t), alerts.BanAlertsConfig{Kinds: []enums.AlertKind{enums.AlertKindBanEscalated, enums.AlertKindManualBan}})
	ctx := t.Context()

	a.Handle(ctx, escalated(t, "192.0.2.1"))
	a.Handle(ctx, escalated(t, "192.0.2.2"))
	a.Handle(ctx, manualBan(t, "192.0.2.9"))
	a.Flush(ctx)

	equal(t, "alerts", len(f.sender.Alerts), 3)
}

// PHP SendBanAlertsTest: "holds back repeats and sends the summary with the next window's first alert"
func TestHoldsBackRepeatsAndSendsTheSummaryWithTheNextWindowsFirstAlert(t *testing.T) {
	f := newBanFixture()
	a := throttled(t, f.test(t), f.throttle(t), alerts.BanAlertsConfig{})
	ctx := t.Context()

	for i := 1; i <= 5; i++ {
		a.Handle(ctx, escalated(t, fmt.Sprintf("192.0.2.%d", i)))
	}
	f.advance(600)
	a.Handle(ctx, escalated(t, "192.0.2.99"))

	sameStrings(t, "subjects", f.sender.Subjects(),
		"Shieldon: 192.0.2.1 is now banned for good",
		"Shieldon: 4 more bans made permanent during this period",
		"Shieldon: 192.0.2.99 is now banned for good",
	)
}

// PHP SendBanAlertsTest: "sends a due summary when flushed"
func TestSendsADueSummaryWhenFlushed(t *testing.T) {
	f := newBanFixture()
	a := throttled(t, f.test(t), f.throttle(t), alerts.BanAlertsConfig{})
	ctx := t.Context()

	a.Handle(ctx, escalated(t, "192.0.2.1"))
	a.Handle(ctx, escalated(t, "192.0.2.2"))
	a.Flush(ctx)
	f.advance(600)
	a.Flush(ctx)
	a.Flush(ctx)

	sameStrings(t, "subjects", f.sender.Subjects(),
		"Shieldon: 192.0.2.1 is now banned for good",
		"Shieldon: 1 more ban made permanent during this period",
	)
}

// PHP SendBanAlertsTest: "keeps sending to the other channels when one fails, and reports the failure"
func TestKeepsSendingToTheOtherChannelsWhenOneFailsAndReportsTheFailure(t *testing.T) {
	f := newBanFixture()
	a := unthrottled(t, channels(t,
		channel("slack", fakes.NewRecordingSender(alerts.RefusedWithStatus("Slack", 500, "", ""))),
		channel("test", f.sender),
	), alerts.BanAlertsConfig{Report: f.failures.report})

	a.Handle(t.Context(), escalated(t, "192.0.2.1"))

	equal(t, "alerts", len(f.sender.Alerts), 1)
	f.sameFailures(t, [2]string{"slack", "Slack answered with HTTP 500."})
}

// PHP SendBanAlertsTest: "sends nothing and reports when the throttle's store fails"
func TestSendsNothingAndReportsWhenTheThrottlesStoreFails(t *testing.T) {
	f := newBanFixture()
	a := throttled(t, f.test(t), newThrottle(t, failingStore{}, f.clock, alerts.DefaultThrottleConfig()), alerts.BanAlertsConfig{Report: f.failures.report})
	ctx := t.Context()

	a.Handle(ctx, escalated(t, "192.0.2.1"))
	a.Flush(ctx)

	equal(t, "alerts", len(f.sender.Alerts), 0)
	f.sameFailures(t, [2]string{"@throttle", "store down"}, [2]string{"@throttle", "store down"})
}

// PHP SendBanAlertsTest: "writes failures to the PHP error log without a reporter"
func TestWritesFailuresToTheLogWithoutAReporter(t *testing.T) {
	log := errorLogOf(t, func() {
		unthrottled(t, channels(t, channel("slack", fakes.NewRecordingSender(alerts.Unreachable("Slack", "")))), alerts.BanAlertsConfig{}).
			Handle(t.Context(), escalated(t, "192.0.2.1"))
	})
	if !strings.Contains(log, "Shieldon could not send an alert through slack: Slack could not be reached.") {
		t.Error(log)
	}
}

// PHP SendBanAlertsTest: "logs a reporter that throws instead of throwing into the request"
func TestLogsAReporterThatFailsInsteadOfFailingTheRequest(t *testing.T) {
	f := newBanFixture()
	failing := func(error, string) error { return errors.New("reporter broken: secret") }
	log := errorLogOf(t, func() {
		a := throttled(t, channels(t, channel("slack", fakes.NewRecordingSender(alerts.RefusedWithStatus("Slack", 500, "", "")))), f.throttle(t),
			alerts.BanAlertsConfig{Report: failing})
		ctx := t.Context()
		a.Handle(ctx, escalated(t, "192.0.2.1"))
		a.Handle(ctx, escalated(t, "192.0.2.2"))
		f.advance(600)
		a.Flush(ctx)
	})
	equal(t, "logged", strings.Count(log, "Shieldon could not send an alert through slack, and the report closure failed too."), 2)
	if strings.Contains(log, "secret") {
		t.Error(log)
	}
}

// failingWriter fails to word a ban, but words the rest.
type failingWriter struct{}

func (failingWriter) ForBan(*events.IPBanned) (alerts.Alert, error) {
	return alerts.Alert{}, errors.New("no translation")
}

func (failingWriter) ForEscalation(*events.BanEscalated) (alerts.Alert, error) {
	return alerts.Alert{}, errors.New("no translation")
}

func (failingWriter) Summary(s alerts.Suppressed) (alerts.Alert, error) {
	return alerts.Alert{Kind: s.Kind(), Subject: fmt.Sprintf("%d more", s.Count())}, nil
}

func (failingWriter) Test(time.Time) (alerts.Alert, error) { return alerts.Alert{Subject: "test"}, nil }

// PHP SendBanAlertsTest: "reports a writer that throws and sends nothing for it"
func TestReportsAWriterThatFailsAndSendsNothingForIt(t *testing.T) {
	f := newBanFixture()
	writer := failingWriter{}
	a := unthrottled(t, f.test(t), alerts.BanAlertsConfig{Writer: writer, Report: f.failures.report,
		Kinds: []enums.AlertKind{enums.AlertKindBanEscalated, enums.AlertKindManualBan}})
	a.Handle(t.Context(), escalated(t, "192.0.2.1"))
	a.Handle(t.Context(), manualBan(t, "192.0.2.9"))

	equal(t, "alerts", len(f.sender.Alerts), 0)
	f.sameFailures(t, [2]string{"@writer", "no translation"}, [2]string{"@writer", "no translation"})
	equal(t, "summary", must[alerts.Alert](t)(writer.Summary(suppressed(t, enums.AlertKindManualBan, 2, 0, 600))).Subject, "2 more")
	equal(t, "test", must[alerts.Alert](t)(writer.Test(time.Time{})).Subject, "test")
}

// PHP SendBanAlertsTest: "uses the composer it is given"
func TestUsesTheComposerItIsGiven(t *testing.T) {
	f := newBanFixture()
	unthrottled(t, f.test(t), alerts.BanAlertsConfig{Writer: composer(t, alerts.ComposerConfig{Site: "example.com"})}).Handle(t.Context(), escalated(t, "192.0.2.1"))

	sameStrings(t, "subjects", f.sender.Subjects(), "example.com: 192.0.2.1 is now banned for good")
}

// PHP SendBanAlertsTest: "lists itself for the events it handles"
func TestListsItselfForTheEventsItHandles(t *testing.T) {
	f := newBanFixture()
	a := unthrottled(t, f.test(t), alerts.BanAlertsConfig{Kinds: []enums.AlertKind{enums.AlertKindBanEscalated, enums.AlertKindManualBan}})
	listeners := a.Listeners()
	equal(t, "listeners", len(listeners), 2)

	d := dispatch.New(listeners...)
	ctx := t.Context()
	for _, event := range []any{escalated(t, "192.0.2.1"), manualBan(t, "192.0.2.9"), &events.CountersReset{}} {
		if err := d.Dispatch(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	sameStrings(t, "subjects", f.sender.Subjects(),
		"Shieldon: 192.0.2.1 is now banned for good",
		"Shieldon: 192.0.2.9 was banned by an administrator",
	)
}

// PHP SendBanAlertsTest: "reports how each channel went"
func TestReportsHowEachChannelWent(t *testing.T) {
	f := newBanFixture()
	failure := errors.New("custom channel down")
	c := channels(t, channel("ok", f.sender), channel("broken", fakes.NewRecordingSender(failure)))

	sameStrings(t, "names", c.Names(), "ok", "broken")
	deliveries := c.Send(t.Context(), must[alerts.Alert](t)(composer(t, alerts.ComposerConfig{}).Test(clock.At(0))))
	if !reflect.DeepEqual(deliveries, []alerts.Delivery{{Channel: "ok"}, {Channel: "broken", Err: failure}}) {
		t.Errorf("deliveries = %v", deliveries)
	}
}

// PHP SendBanAlertsTest: "does nothing, and touches no store, without channels"
func TestDoesNothingAndTouchesNoStoreWithoutChannels(t *testing.T) {
	f := newBanFixture()
	counters := storage.NewInMemoryCounterStore(f.clock)
	a := throttled(t, alerts.BuildChannels(nil, nil, nil), newThrottle(t, counters, f.clock, alerts.DefaultThrottleConfig()), alerts.BanAlertsConfig{})
	ctx := t.Context()

	a.Handle(ctx, escalated(t, "192.0.2.1"))
	a.Flush(ctx)

	equal(t, "count", must[int](t)(counters.Get(ctx, fmt.Sprintf("shieldon:alert:default:ban_escalated:600:%d", 1_700_000_400/600))), 0)

	// Go only: nil channels are no channels.
	var none *alerts.Channels
	equal(t, "nil empty", none.IsEmpty(), true)
	sameStrings(t, "nil names", none.Names())
	equal(t, "nil send", len(none.Send(ctx, alerts.Alert{})), 0)
	unthrottled(t, nil, alerts.BanAlertsConfig{}).Handle(ctx, escalated(t, "192.0.2.1"))
}

// PHP SendBanAlertsTest: "sends one summary of every late window, then the alert, per ban"
func TestSendsOneSummaryOfEveryLateWindowThenTheAlertPerBan(t *testing.T) {
	f := newBanFixture()
	counters := storage.NewInMemoryCounterStore(f.clock)
	a := throttled(t, f.test(t), newThrottle(t, counters, f.clock, alerts.DefaultThrottleConfig()), alerts.BanAlertsConfig{})
	ctx := t.Context()

	a.Handle(ctx, escalated(t, "192.0.2.1"))
	a.Handle(ctx, escalated(t, "192.0.2.2"))
	f.advance(600)
	key := fmt.Sprintf("shieldon:alert:default:ban_escalated:600:%d", 1_700_000_400/600+1)
	must[int](t)(counters.Increment(ctx, key, 4200))
	must[int](t)(counters.Increment(ctx, key, 4200))
	f.advance(600)
	a.Handle(ctx, escalated(t, "192.0.2.3"))

	sameStrings(t, "subjects", f.sender.Subjects(),
		"Shieldon: 192.0.2.1 is now banned for good",
		"Shieldon: 2 more bans made permanent during this period",
		"Shieldon: 192.0.2.3 is now banned for good",
	)
}

// PHP SendBanAlertsTest: "names its throttle and its intent"
func TestNamesItsThrottleAndItsIntent(t *testing.T) {
	f := newBanFixture()
	a := unthrottled(t, f.test(t), alerts.BanAlertsConfig{Kinds: []enums.AlertKind{enums.AlertKindManualBan}})
	ctx := t.Context()

	a.Handle(ctx, manualBan(t, "192.0.2.9"))
	a.Handle(ctx, manualBan(t, "192.0.2.9"))
	a.Handle(ctx, escalated(t, "192.0.2.1"))

	sameStrings(t, "subjects", f.sender.Subjects(),
		"Shieldon: 192.0.2.9 was banned by an administrator",
		"Shieldon: 192.0.2.9 was banned by an administrator",
	)
}

// leakyError is an exported error type whose message quotes a webhook URL.
type leakyError struct{ url string }

func (e leakyError) Error() string { return "cURL error 28 for " + e.url }

// PHP SendBanAlertsTest: "logs only the class of an exception Core does not vouch for"
func TestLogsOnlyTheTypeOfAnErrorThisPackageDoesNotVouchFor(t *testing.T) {
	log := errorLogOf(t, func() {
		unthrottled(t, channels(t,
			channel("custom", fakes.NewRecordingSender(&UnexpectedValueError{"cURL error 28 for https://hooks.slack.com/services/T0/B0/secret"})),
			channel("other", fakes.NewRecordingSender(leakyError{"https://api.telegram.org/bot123:secret/sendMessage"})),
			channel("plain", fakes.NewRecordingSender(fmt.Errorf("posting to %s", "https://hooks.slack.com/secret"))),
		), alerts.BanAlertsConfig{}).Handle(t.Context(), escalated(t, "192.0.2.1"))
	})
	for _, want := range []string{
		"Shieldon could not send an alert through custom: alerts_test.UnexpectedValueError",
		"Shieldon could not send an alert through other: an error",
		"Shieldon could not send an alert through plain: an error",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q:\n%s", want, log)
		}
	}
	if strings.Contains(log, "secret") || strings.Contains(log, "hooks.slack.com") {
		t.Error(log)
	}
}

// PHP SendBanAlertsTest: "builds the channels it can and leaves out a malformed one, without throwing"
func TestBuildsTheChannelsItCanAndLeavesOutAMalformedOne(t *testing.T) {
	f := newBanFixture()
	poster := &recordingPoster{}
	factories := []alerts.ChannelFactory{
		{Name: "slack", New: func() (alerts.Sender, error) {
			return alerts.NewSlackWebhookSender(poster, "https://hooks.slack.com/services/T0/B0/secret")
		}},
		{Name: "telegram", New: func() (alerts.Sender, error) { return alerts.NewTelegramBotSender(poster, "123456secret", "-1001", "") }},
		{Name: "discord", New: func() (alerts.Sender, error) {
			return alerts.NewDiscordWebhookSender(poster, "https://discord.com/api/webhooks/1/secret")
		}},
	}

	var built *alerts.Channels
	log := errorLogOf(t, func() {
		built = alerts.BuildChannels(factories, nil, nil)
		unthrottled(t, built, alerts.BanAlertsConfig{}).Handle(t.Context(), escalated(t, "192.0.2.1"))
	})

	sameStrings(t, "names", built.Names(), "slack", "discord")
	sameStrings(t, "posted", poster.channels, "Slack", "Discord")
	if !strings.Contains(log, `Shieldon could not set up the alert channel "telegram": The Telegram bot token must look like "123456:ABC-DEF...".`) || strings.Contains(log, "secret") {
		t.Error(log)
	}

	alerts.BuildChannels(factories, f.failures.report, nil)
	f.sameFailures(t, [2]string{"telegram", `The Telegram bot token must look like "123456:ABC-DEF...".`})
}

// PHP SendBanAlertsTest: "logs a setup failure whose report closure throws"
func TestLogsASetupFailureWhoseReportFuncFails(t *testing.T) {
	log := errorLogOf(t, func() {
		alerts.BuildChannels(
			[]alerts.ChannelFactory{{Name: "custom", New: func() (alerts.Sender, error) { return nil, errors.New("secret") }}},
			func(error, string) error { return errors.New("secret") },
			nil,
		)
	})
	if !strings.Contains(log, `Shieldon could not set up the alert channel "custom", and the report closure failed too.`) || strings.Contains(log, "secret") {
		t.Error(log)
	}
}

const reservedName = `An alert channel's name must not be empty, a number or start with "@"`

// PHP SendBanAlertsTest: "refuses a channel name that is empty, a number or reserved"
func TestRefusesAChannelNameThatIsEmptyANumberOrReserved(t *testing.T) {
	for name, channelName := range map[string]string{
		"empty":          "",
		"reserved":       "@throttle",
		"a list":         "0", // PHP: a list's keys are numbers
		"a numeric name": "123",
		"a negative one": "-7",
	} {
		_, err := alerts.NewChannels(channel(channelName, fakes.NewRecordingSender(nil)))
		var invalid *alerts.InvalidSettingError
		if !errors.As(err, &invalid) || invalid.Key != "" || !strings.HasPrefix(err.Error(), reservedName) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Go only: names PHP keeps as strings, and a name given twice.
	for _, name := range []string{"0123", "1.5", "+1", "-0", "99999999999999999999", " 1"} {
		if _, err := alerts.NewChannels(channel(name, fakes.NewRecordingSender(nil))); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	_, err := alerts.NewChannels(channel("ops", fakes.NewRecordingSender(nil)), channel("ops", fakes.NewRecordingSender(nil)))
	if !errors.Is(err, alerts.ErrInvalidSetting) || err.Error() != `An alert channel's name must be unique; "ops" is given twice.` {
		t.Error(err)
	}
}

// PHP SendBanAlertsTest: "leaves out a channel with a numeric name when it builds them, and reports it"
func TestLeavesOutAChannelWithANumericNameWhenItBuildsThem(t *testing.T) {
	f := newBanFixture()
	built := alerts.BuildChannels([]alerts.ChannelFactory{{Name: "5", New: func() (alerts.Sender, error) { return fakes.NewRecordingSender(nil), nil }}}, f.failures.report, nil)

	equal(t, "empty", built.IsEmpty(), true)
	equal(t, "source", f.failures.got[0][0], "5")
	if !strings.HasPrefix(f.failures.got[0][1], reservedName) {
		t.Error(f.failures.got)
	}
}

// PHP SendBanAlertsTest: "leaves out a channel with a reserved name when it builds them, and reports it"
func TestLeavesOutAChannelWithAReservedNameWhenItBuildsThem(t *testing.T) {
	f := newBanFixture()
	built := false
	c := alerts.BuildChannels([]alerts.ChannelFactory{
		{Name: "@writer", New: func() (alerts.Sender, error) { built = true; return fakes.NewRecordingSender(nil), nil }},
		{Name: "test", New: func() (alerts.Sender, error) { return f.sender, nil }},
		// Go only: a name given twice keeps the first.
		{Name: "test", New: func() (alerts.Sender, error) { built = true; return fakes.NewRecordingSender(nil), nil }},
	}, f.failures.report, nil)

	sameStrings(t, "names", c.Names(), "test")
	equal(t, "built", built, false)
	equal(t, "source", f.failures.got[0][0], "@writer")
	if !strings.HasPrefix(f.failures.got[0][1], reservedName) || f.failures.got[1] != [2]string{"test", `An alert channel's name must be unique; "test" is given twice.`} {
		t.Error(f.failures.got)
	}
}

// PHP SendBanAlertsTest: "builds the configured channels from settings, leaving out the empty ones quietly and reporting the bad ones"
func TestBuildsTheConfiguredChannelsFromSettings(t *testing.T) {
	for name, c := range map[string]struct {
		settings map[string]string
		names    []string
		failures [][2]string
	}{
		"nothing":               {map[string]string{}, nil, nil},
		"empty and null values": {map[string]string{"slack_webhook_url": "", "telegram_bot_token": " ", "telegram_chat_id": ""}, nil, nil},
		"every channel": {map[string]string{
			"slack_webhook_url":   "https://hooks.slack.com/services/T0/B0/secret",
			"discord_webhook_url": " https://discord.com/api/webhooks/1/secret ",
			"telegram_bot_token":  "123456:secret",
			"telegram_chat_id":    "-1001",
			"mail_to":             "ignored@example.com",
		}, []string{"slack", "discord", "telegram"}, nil},
		"a malformed URL": {map[string]string{"slack_webhook_url": "http://hooks.slack.com/secret", "discord_webhook_url": "https://discord.com/api/webhooks/1/secret"},
			[]string{"discord"}, [][2]string{{"slack", "The Slack webhook URL must be an https URL."}}},
		"telegram without its chat": {map[string]string{"telegram_bot_token": "123456:secret"},
			nil, [][2]string{{"telegram", "The Telegram channel needs both telegram_bot_token and telegram_chat_id."}}},
		"telegram without its token": {map[string]string{"telegram_chat_id": "-1001", "telegram_api_base": "https://tg.example.com"},
			nil, [][2]string{{"telegram", "The Telegram channel needs both telegram_bot_token and telegram_chat_id."}}},
		"telegram with a malformed token": {map[string]string{"telegram_bot_token": "secret", "telegram_chat_id": "-1001"},
			nil, [][2]string{{"telegram", `The Telegram bot token must look like "123456:ABC-DEF...".`}}},
	} {
		f := newBanFixture()
		poster := &recordingPoster{}
		built := alerts.FromSettings(poster, c.settings, f.failures.report, nil)
		built.Send(t.Context(), must[alerts.Alert](t)(composer(t, alerts.ComposerConfig{}).Test(clock.At(0))))

		var services []string
		for _, n := range c.names {
			services = append(services, strings.ToUpper(n[:1])+n[1:])
		}
		sameStrings(t, name+" names", built.Names(), c.names...)
		sameStrings(t, name+" posted", poster.channels, services...)
		f.sameFailures(t, c.failures...)
		for _, failure := range f.failures.got {
			if strings.Contains(failure[1], "secret") {
				t.Error(name, failure)
			}
		}
	}
}

// PHP SendBanAlertsTest: "posts to the Telegram Bot API server the settings name"
func TestPostsToTheTelegramBotAPIServerTheSettingsName(t *testing.T) {
	poster := &recordingPoster{}
	alerts.FromSettings(poster, map[string]string{
		"telegram_bot_token": "123456:ABC",
		"telegram_chat_id":   "-1001",
		"telegram_api_base":  "https://tg.example.com/",
	}, nil, nil).Send(t.Context(), must[alerts.Alert](t)(composer(t, alerts.ComposerConfig{}).Test(clock.At(0))))

	sameStrings(t, "urls", poster.urls, "https://tg.example.com/bot123456:ABC/sendMessage")
}

// PHP SendBanAlertsTest: "names the missing Telegram setting"
func TestNamesTheMissingTelegramSetting(t *testing.T) {
	for name, c := range map[string]struct {
		settings map[string]string
		key      string
	}{
		"no token": {map[string]string{"telegram_chat_id": "-1001"}, "telegram_bot_token"},
		"no chat":  {map[string]string{"telegram_bot_token": "123456:secret"}, "telegram_chat_id"},
	} {
		var keys []string
		alerts.FromSettings(&recordingPoster{}, c.settings, func(err error, _ string) error {
			var invalid *alerts.InvalidSettingError
			if errors.As(err, &invalid) {
				keys = append(keys, invalid.Key)
			}
			return nil
		}, nil)
		sameStrings(t, name, keys, c.key)
	}
}

// PHP SendBanAlertsTest: "takes the kinds by their values too, once each"
func TestTakesTheKindsByTheirValuesTooOnceEach(t *testing.T) {
	f := newBanFixture()
	a := unthrottled(t, f.test(t), alerts.BanAlertsConfig{Kinds: []enums.AlertKind{"manual_ban", enums.AlertKindManualBan, "ban_escalated"}})
	ctx := t.Context()

	a.Handle(ctx, manualBan(t, "192.0.2.9"))
	a.Handle(ctx, escalated(t, "192.0.2.1"))

	sameStrings(t, "subjects", f.sender.Subjects(),
		"Shieldon: 192.0.2.9 was banned by an administrator",
		"Shieldon: 192.0.2.1 is now banned for good",
	)

	// Go only: an empty, non-nil list alerts about nothing.
	none := newBanFixture()
	unthrottled(t, none.test(t), alerts.BanAlertsConfig{Kinds: []enums.AlertKind{}}).Handle(ctx, escalated(t, "192.0.2.1"))
	equal(t, "none", len(none.sender.Alerts), 0)
}

// PHP SendBanAlertsTest: "refuses an unknown kind, so a typo never silences the alerts"
//
// PHP's "a number" case has no counterpart: Kinds is typed.
func TestRefusesAnUnknownKindSoATypoNeverSilencesTheAlerts(t *testing.T) {
	for _, build := range []func(cfg alerts.BanAlertsConfig) error{
		func(cfg alerts.BanAlertsConfig) error { _, err := alerts.Unthrottled(nil, cfg); return err },
		func(cfg alerts.BanAlertsConfig) error {
			throttle := must[*alerts.Throttle](t)(alerts.NewThrottle(failingStore{}, nil, alerts.DefaultThrottleConfig()))
			_, err := alerts.Throttled(nil, throttle, cfg)
			return err
		},
	} {
		err := build(alerts.BanAlertsConfig{Kinds: []enums.AlertKind{enums.AlertKindBanEscalated, "manual_bans"}})
		var invalid *alerts.InvalidSettingError
		if !errors.As(err, &invalid) || invalid.Key != "kinds" ||
			err.Error() != `Unknown alert kind "manual_bans"; use an AlertKind or one of ban_escalated, temporary_ban, manual_ban, honeypot_ban, probe_ban, stage_ban.` {
			t.Error(err)
		}
	}
}

// PHP SendBanAlertsTest: "names the channel next to the service in the error log, to tell two webhooks of one service apart"
func TestNamesTheChannelNextToTheServiceInTheLog(t *testing.T) {
	log := errorLogOf(t, func() {
		unthrottled(t, channels(t,
			channel("ops", fakes.NewRecordingSender(alerts.RefusedWithStatus("Slack", 404, "", ""))),
			channel("security", fakes.NewRecordingSender(alerts.RefusedWithStatus("Slack", 404, "", ""))),
		), alerts.BanAlertsConfig{}).Handle(t.Context(), escalated(t, "192.0.2.1"))
	})
	for _, want := range []string{
		"Shieldon could not send an alert through ops: Slack answered with HTTP 404.",
		"Shieldon could not send an alert through security: Slack answered with HTTP 404.",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q:\n%s", want, log)
		}
	}
}

// PHP SendBanAlertsTest: "describes a failure safely for a logger of your own"
func TestDescribesAFailureSafelyForALoggerOfYourOwn(t *testing.T) {
	equal(t, "failed", alerts.Describe(alerts.RefusedWithStatus("Slack", 404, "", "")), "Slack answered with HTTP 404.")
	equal(t, "nil", alerts.Describe(nil), "an error")
	_, invalid := alerts.NewSlackWebhookSender(nil, "http://x")
	equal(t, "invalid setting", alerts.Describe(invalid), "The Slack webhook URL must be an https URL.")
	equal(t, "other", alerts.Describe(errors.New("https://hooks.slack.com/services/T0/B0/secret")), "an error")
	equal(t, "named", alerts.Describe(&UnexpectedValueError{"secret"}), "alerts_test.UnexpectedValueError")
	equal(t, "context", alerts.Describe(context.DeadlineExceeded), "an error")
	// A wrapped failure is described by its wrapper, which may say anything.
	equal(t, "wrapped", alerts.Describe(fmt.Errorf("posting to secret: %w", alerts.Unreachable("Slack", ""))), "an error")
}
