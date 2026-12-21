package edge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/terrylinooo/shieldon.go/internal/errname"
)

// ReportFunc receives a failure of a provider's setup and the provider's
// name ("cloudflare") (PHP's $report closure). An error it returns is
// logged, without what either error says.
type ReportFunc func(err error, source string) error

// report hands a failure to fn, or logs it to logger without one, and
// never fails (PHP EdgeLog::report). what says what failed, for the log:
// `set up the edge provider "cloudflare"`. A nil logger means
// slog.Default(). The message is PHP's sentence; the record also carries
// the source and, without fn, the safe description of err as attributes.
func edgeReport(logger *slog.Logger, fn ReportFunc, err error, source, what string) {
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

// Describe returns what err says, safe to log (PHP EdgeLog::describe): the
// message of this package's own errors (*SyncFailedError,
// *InvalidSettingError), and only the type of any other, such as an HTTP
// client's error from a Sender of your own or a store's error from the rule
// repository, which may quote a URL, a header or a DSN: its
// package-qualified name ("url.Error"), or "an error" for an unexported
// type (errors.New, fmt.Errorf). A cancelled context or a passed deadline
// is named as the context package words it.
func Describe(err error) string {
	switch err.(type) {
	case *SyncFailedError, *InvalidSettingError:
		return err.Error()
	}
	for _, done := range []error{context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, done) {
			return done.Error()
		}
	}
	if name := errname.TypeName(err); name != "" {
		return name
	}
	return "an error"
}
