package alerts

import (
	"fmt"
	"log/slog"
	"reflect"
	"unicode"
	"unicode/utf8"
)

// ReportFunc receives a failure of the alerts and where it happened: the
// name of the channel, or "@throttle" or "@writer" (PHP's $report
// closure). An error it returns is logged, without what either error
// says.
type ReportFunc func(err error, source string) error

// reportFailure hands a failure to fn, or logs it to logger without one,
// and never fails (PHP AlertLog::report). what says what failed, for the
// log: "send an alert through slack". A nil logger means slog.Default().
// The message is PHP's sentence; the record also carries the source and,
// without fn, the safe description of err as attributes.
func reportFailure(logger *slog.Logger, fn ReportFunc, err error, source, what string) {
	if logger == nil {
		logger = slog.Default()
	}
	if fn == nil {
		described := Describe(err)
		logger.Error(fmt.Sprintf("Shieldon could not %s: %s", what, described),
			slog.String("source", source), slog.String("error", described))
		return
	}
	if fn(err, source) != nil {
		// What either error says may be anything; the source's name is safe.
		logger.Error(fmt.Sprintf("Shieldon could not %s, and the report closure failed too.", what),
			slog.String("source", source))
	}
}

// Describe returns what err says, safe to log (PHP AlertLog::describe):
// the message of this package's own errors (*FailedError,
// *InvalidSettingError), and only the type of any other, whose message may
// quote a webhook URL or a bot token: its package-qualified name
// ("url.Error"), or "an error" for an unexported type (errors.New,
// fmt.Errorf). Use it in a ReportFunc of your own, so it logs the same
// safe text.
func Describe(err error) string {
	switch err.(type) {
	case *FailedError, *InvalidSettingError:
		return err.Error()
	}
	if name := typeName(err); name != "" {
		return name
	}
	return "an error"
}

// typeName returns the package-qualified name of err's type ("url.Error"),
// or "" when the type is unnamed or unexported (PHP: an anonymous class).
func typeName(err error) string {
	t := reflect.TypeOf(err)
	if t == nil {
		return ""
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	first, _ := utf8.DecodeRuneInString(t.Name())
	if !unicode.IsUpper(first) {
		return ""
	}
	return t.String()
}
