package alerts

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/dispatch"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
)

// BanAlertsConfig configures SendBanAlerts. The zero value writes in
// English and alerts about permanent bans only, as in 2.x.
type BanAlertsConfig struct {
	// Writer words the alerts; nil means a Composer in English, in UTC.
	Writer Writer
	// Kinds are the kinds to alert about. nil means
	// enums.AlertKindBanEscalated only; an empty, non-nil slice means
	// none. A kind given twice counts once.
	Kinds []enums.AlertKind
	// Report receives each failure and the name of the channel, or
	// "@throttle" or "@writer"; nil writes them to Logger.
	Report ReportFunc
	// Logger receives the failures when there is no Report, and a Report
	// that fails; nil means slog.Default().
	Logger *slog.Logger
}

// SendBanAlerts turns the firewall's bans (events.IPBanned and
// events.BanEscalated) into alerts (PHP SendBanAlerts, a PSR-14
// listener).
//
// Register its Listeners with a dispatch.EventDispatcher. It runs inside
// the request that caused the ban and never fails it: a channel, the
// throttle's store or the writer that fails is passed to Report, or written
// to the Logger without it, and a Report that fails is logged as well.
//
// The work is detached from the cancellation of the ctx it is given
// (context.WithoutCancel; its values are kept): the firewall dispatches the
// ban with the request's context, which net/http cancels as soon as the
// client hangs up, and a client that trips a ban and drops the connection
// must not keep the administrators from being alerted (PHP keeps running
// after the client aborts, too). The wait is bounded by the HTTP client's
// timeout (see HTTPWebhookPoster) and the store's own.
//
// A panic is not recovered: PHP catches every Throwable around the senders,
// the writer and Report; in Go a panic in a Sender, Writer or ReportFunc of
// your own is a bug to fix, and the constructors refuse the nil values that
// would cause one (a nil Sender, a nil throttle, a nil store).
//
// With a Throttle, one alert of each kind is sent per window and the rest
// are summed up once the window is over (see Throttle). A ban then sends
// at most two messages per channel, the summary of earlier windows and its
// own alert, so the request waits at worst about 2 x channels x the HTTP
// client's timeout. When the throttle's store fails, nothing is sent (the
// failure is reported): without the count, a flood of bans would flood the
// channels. Call Flush from a scheduled job, at least once per window, so
// the summary of a window also goes out when no ban follows it.
//
// Nothing is retried. The throttle counts an alert before it is sent, so
// when the first alert of a window fails, the window's summary still says
// "N more", and a summary that fails is not sent again; the failure is
// reported, and the firewall's logs list every ban.
//
// With no channels, it does nothing, and touches no store.
type SendBanAlerts struct {
	channels *Channels
	throttle *Throttle
	writer   Writer
	kinds    []enums.AlertKind
	report   ReportFunc
	logger   *slog.Logger
}

// Throttled returns alerts held back by throttle: one per kind and window,
// then a summary. It returns an *InvalidSettingError (key "kinds") when a
// kind is unknown, so a typo never silences the alerts, and one with key
// "throttle" when throttle is nil, which would send an alert per ban; use
// Unthrottled for that.
func Throttled(channels *Channels, throttle *Throttle, cfg BanAlertsConfig) (*SendBanAlerts, error) {
	if throttle == nil {
		return nil, invalidSetting("throttle", "Throttled alerts need a throttle; use Unthrottled to send an alert per ban.")
	}
	return newSendBanAlerts(channels, throttle, cfg)
}

// Unthrottled returns an alert for every ban, for kinds a flood cannot
// cause, such as enums.AlertKindManualBan alone: without a throttle, every
// ban sends its alert while the request waits. It returns an
// *InvalidSettingError (key "kinds") when a kind is unknown.
func Unthrottled(channels *Channels, cfg BanAlertsConfig) (*SendBanAlerts, error) {
	return newSendBanAlerts(channels, nil, cfg)
}

func newSendBanAlerts(channels *Channels, throttle *Throttle, cfg BanAlertsConfig) (*SendBanAlerts, error) {
	kinds := cfg.Kinds
	if kinds == nil {
		kinds = []enums.AlertKind{enums.AlertKindBanEscalated}
	}
	known := []enums.AlertKind{}
	for _, kind := range kinds {
		if _, ok := enums.ParseAlertKind(string(kind)); !ok {
			values := make([]string, 0, len(enums.AlertKinds()))
			for _, k := range enums.AlertKinds() {
				values = append(values, string(k))
			}
			return nil, invalidSetting("kinds", `Unknown alert kind "%s"; use an AlertKind or one of %s.`, kind, strings.Join(values, ", "))
		}
		if !slices.Contains(known, kind) {
			known = append(known, kind)
		}
	}
	writer := cfg.Writer
	if writer == nil {
		writer = &Composer{location: time.UTC}
	}
	return &SendBanAlerts{channels: channels, throttle: throttle, writer: writer, kinds: known, report: cfg.Report, logger: cfg.Logger}, nil
}

// Handle sends the alert of event, if it is a ban of a kind to alert about
// (PHP __invoke). Any other event is ignored. ctx's cancellation is
// ignored, its values kept (see SendBanAlerts).
func (s *SendBanAlerts) Handle(ctx context.Context, event any) {
	if s.channels.IsEmpty() {
		return
	}
	ctx = context.WithoutCancel(ctx)
	kind, ok := KindOf(event)
	if !ok || !slices.Contains(s.kinds, kind) {
		return
	}

	decision := ThrottleDecision{Send: true}
	if s.throttle != nil {
		var err error
		if decision, err = s.throttle.Hit(ctx, kind); err != nil {
			// Without the throttle's count, sending could flood the channels.
			s.reportFailure(err, "@throttle")
			return
		}
	}
	if decision.Summary != nil {
		summary := *decision.Summary
		s.deliver(ctx, func() (Alert, error) { return s.writer.Summary(summary) })
	}
	if decision.Send {
		s.deliver(ctx, func() (Alert, error) {
			if escalated, ok := event.(*events.BanEscalated); ok {
				return s.writer.ForEscalation(escalated)
			}
			return s.writer.ForBan(event.(*events.IPBanned))
		})
	}
}

// Flush sends the summaries of past windows that are still due, one per
// kind.
//
// Call it from a scheduled job built like the requests' listener: the same
// contracts.CounterStore, and a Throttle with the same window and scope,
// with the same kinds. The counts are keyed by scope and window, so a job
// built otherwise finds nothing, and the summaries are dropped unreported
// once their lookback is over. Without a throttle it does nothing. ctx's
// cancellation is ignored, as in Handle.
func (s *SendBanAlerts) Flush(ctx context.Context) {
	if s.channels.IsEmpty() || s.throttle == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	due, err := s.throttle.Due(ctx, s.kinds)
	if err != nil {
		s.reportFailure(err, "@throttle")
		return
	}
	for _, summary := range due {
		s.deliver(ctx, func() (Alert, error) { return s.writer.Summary(summary) })
	}
}

// Listeners returns this listener for the events it handles, for
// dispatch.New. A listener never returns an error.
func (s *SendBanAlerts) Listeners() []dispatch.Listener {
	return banListeners(s.Handle)
}

func banListeners(handle func(ctx context.Context, event any)) []dispatch.Listener {
	return []dispatch.Listener{
		dispatch.On(func(ctx context.Context, e *events.IPBanned) error { handle(ctx, e); return nil }),
		dispatch.On(func(ctx context.Context, e *events.BanEscalated) error { handle(ctx, e); return nil }),
	}
}

func (s *SendBanAlerts) deliver(ctx context.Context, write func() (Alert, error)) {
	alert, err := write()
	if err != nil {
		s.reportFailure(err, "@writer")
		return
	}
	for _, delivery := range s.channels.Send(ctx, alert) {
		if delivery.Err != nil {
			s.reportFailure(delivery.Err, delivery.Channel)
		}
	}
}

func (s *SendBanAlerts) reportFailure(err error, source string) {
	reportFailure(s.logger, s.report, err, source, fmt.Sprintf("send an alert through %s", source))
}
