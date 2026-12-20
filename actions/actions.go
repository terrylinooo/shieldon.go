// Package actions holds what administrators and the challenge flow do to
// the firewall's state (src/Core/Actions in PHP): ban, unban, allow and
// revoke an address, start its counts over, resolve a CAPTCHA challenge,
// prune expired rules and logs, change the run-time settings, arrange the
// pipeline, keep addresses off the edge and sync the edge firewalls.
//
// Each action is a small value built once with its stores and called per
// use. Every call takes a context.Context first and returns an error for a
// store that fails or an argument that is refused (wrapping
// ErrInvalidArgument); the event, when there is a dispatcher, is
// dispatched by pointer after the change is stored, and a listener's
// error is returned.
package actions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

// ErrInvalidArgument is wrapped by every error an action returns for an
// argument it refuses (PHP InvalidArgumentException), such as an address
// that is not valid or a duration out of range.
var ErrInvalidArgument = errors.New("actions: invalid argument")

// MaxSeconds is the longest ban or allow that may be given, a hundred
// years: longer is a permanent one (PHP BanIp::MAX_SECONDS,
// AllowIp::MAX_SECONDS).
const MaxSeconds = inspection.MaxBanSeconds

type argumentError struct {
	msg   string
	cause error
}

func (e *argumentError) Error() string { return e.msg }

func (e *argumentError) Unwrap() []error {
	if e.cause == nil {
		return []error{ErrInvalidArgument}
	}
	return []error{ErrInvalidArgument, e.cause}
}

func invalid(format string, args ...any) error {
	return &argumentError{msg: fmt.Sprintf(format, args...)}
}

// refused wraps an error of a lower layer that refused an argument (an IP
// a rule does not take), so it wraps ErrInvalidArgument too.
func refused(err error) error {
	return &argumentError{msg: err.Error(), cause: err}
}

// canonicalIP returns the canonical form of ip, or the error PHP gives.
func canonicalIP(ip string) (string, error) {
	canonical, ok := ipnet.Canonical(ip)
	if !ok {
		return "", invalid(`"%s" is not a valid IP address.`, ip)
	}
	return canonical, nil
}

// after returns now plus seconds, to the second (PHP setTimestamp).
func after(now time.Time, seconds int64) time.Time {
	return time.Unix(now.Unix()+seconds, 0).UTC()
}

func dispatch(ctx context.Context, events contracts.EventDispatcher, event any) error {
	if events == nil {
		return nil
	}
	return events.Dispatch(ctx, event)
}
