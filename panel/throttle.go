package panel

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// The sign-in throttle (contract README, "Rate limits"; PHP
// LoginThrottle). It counts failures only: wrong passwords per username
// and address, and per address; wrong codes (and the password given again
// for sudo mode or a new password) per account and address, and per
// account from every address together, so that someone who knows the
// password cannot spread code guesses over many addresses.
const (
	perUsername       = 5
	perAddress        = 20
	codesPerAddress   = 5
	codesPerAccount   = 15
	throttleSeconds   = 60
	accountWindowSecs = 900
)

// limiter counts in a contracts.CounterStore, in fixed windows of the
// clock (the window's start is in the key, as the store asks): a count
// lasts until the end of the window it began in, and Retry-After is the
// time left to it. Laravel's RateLimiter starts a window at the first
// hit instead; the limits are the same, a burst at a window's edge aside.
type limiter struct {
	counters contracts.CounterStore
	clock    contracts.Clock
}

// window returns the key of the current window of seconds and the
// seconds left in it (at least 1).
func (l *limiter) window(key string, seconds int64) (string, int64) {
	now := l.clock.Now().Unix()
	start := now - now%seconds
	return key + ":" + strconv.FormatInt(start, 10), max(1, start+seconds-now)
}

// hit adds one to key's count and returns it, with the seconds left.
func (l *limiter) hit(ctx context.Context, key string, seconds int64) (int, int64, error) {
	k, left := l.window(key, seconds)
	count, err := l.counters.Increment(ctx, k, int(seconds))
	return count, left, err
}

// counter is one count of the sign-in throttle.
type counter struct {
	key     string
	max     int
	seconds int64
}

// wait returns the seconds before the next attempt, 0 when none of
// counters is full.
func (l *limiter) wait(ctx context.Context, counters ...counter) (int64, error) {
	for _, c := range counters {
		k, left := l.window(c.key, c.seconds)
		count, err := l.counters.Get(ctx, k)
		if err != nil {
			return 0, err
		}
		if count >= c.max {
			return left, nil
		}
	}
	return 0, nil
}

func (l *limiter) fail(ctx context.Context, counters ...counter) error {
	for _, c := range counters {
		if _, _, err := l.hit(ctx, c.key, c.seconds); err != nil {
			return err
		}
	}
	return nil
}

func (l *limiter) clear(ctx context.Context, counters ...counter) error {
	for _, c := range counters {
		k, _ := l.window(c.key, c.seconds)
		if err := l.counters.Forget(ctx, k); err != nil {
			return err
		}
	}
	return nil
}

// usernameCounter counts wrong passwords for a username (trimmed, in
// lower case, known or not) from an address.
func usernameCounter(username, ip string) counter {
	return counter{"shieldon-panel-login:" + digest(phpstr.Lower(phpstr.Trim(username))+"|"+ip), perUsername, throttleSeconds}
}

// addressCounter counts wrong passwords from an address, every username
// together.
func addressCounter(ip string) counter {
	return counter{"shieldon-panel-login-ip:" + digest(ip), perAddress, throttleSeconds}
}

// codeCounters count an account's wrong codes: the account alone (checked
// first) and the account from an address.
func codeCounters(account Account, ip string) []counter {
	id := strconv.FormatInt(account.ID, 10)
	return []counter{
		{"shieldon-panel-login-account:" + id, codesPerAccount, accountWindowSecs},
		{"shieldon-panel-login-code:" + digest(id+"|"+ip), codesPerAddress, throttleSeconds},
	}
}

// tooMany is the sign-in throttle's 429.
func tooMany(seconds int64) reply {
	return func(w http.ResponseWriter) {
		w.Header().Set("Retry-After", strconv.FormatInt(seconds, 10))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"message":     "Too many attempts. Try again in " + strconv.FormatInt(seconds, 10) + " seconds.",
			"reason":      "throttled",
			"retry_after": seconds,
		})
	}
}

// clientIP returns the address the request comes from: the remote
// address, or with Options.Visitors the client behind the trusted proxies,
// as the firewall reads it.
func (p *Panel) clientIP(r *http.Request) string {
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if p.visitors == nil {
		return host
	}
	headers := map[string]string{}
	for name, values := range r.Header {
		headers[phpstr.Lower(name)] = strings.Join(values, ", ")
	}
	return p.visitors.ClientIPFrom(host, headers)
}
