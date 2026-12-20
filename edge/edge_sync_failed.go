package edge

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/internal/textlimit"
	"github.com/terrylinooo/shieldon.go/internal/vault"
)

// SyncFailedMaxDetail is the longest explanation a SyncFailedError keeps
// from the provider's answer.
const SyncFailedMaxDetail = 300

// SyncFailedError is an edge firewall that could not be reached, refused
// a change, or answered in a way the driver does not understand (PHP
// EdgeSyncFailed). Build one with InvalidRequest, Unreachable, Refused,
// SignInRefused, TooMany, Unexpected, OperationFailed or StillPending.
//
// The message names the provider and, when there is one, the HTTP status
// and the provider's own explanation, with the credentials the driver
// passed redacted. It never holds the HTTP client's own error, which may
// quote a URL or a header, so it is safe to log and to show.
type SyncFailedError struct {
	// Provider is the service ("Cloudflare").
	Provider string
	message  string
}

func (e *SyncFailedError) Error() string { return e.message }

// Unwrap returns ErrSyncFailed.
func (e *SyncFailedError) Unwrap() error { return ErrSyncFailed }

func syncFailed(provider, format string, args ...any) *SyncFailedError {
	return &SyncFailedError{Provider: provider, message: fmt.Sprintf(format, args...)}
}

// InvalidRequest is the failure of a request that could not be built.
func InvalidRequest(provider string) *SyncFailedError {
	return syncFailed(provider, "%s: the request could not be built; check the settings.", provider)
}

// Unreachable is the failure of a provider that could not be reached.
// cause says what went wrong in a few words free of secrets ("network
// error"); "" if unknown.
func Unreachable(provider, cause string) *SyncFailedError {
	if cause != "" {
		cause = " (" + cause + ")"
	}
	return syncFailed(provider, "%s could not be reached%s.", provider, cause)
}

// Refused is a provider that refused the request with HTTP status and,
// in detail, its own explanation. Every non-empty string of secrets (the
// API token, say) is redacted from it.
func Refused(provider string, status int, detail string, secrets ...string) *SyncFailedError {
	return syncFailed(provider, "%s answered with HTTP %d%s", provider, status, withDetail(detail, secrets))
}

// SignInRefused is a provider's sign-in (an OAuth token endpoint) that
// refused the credentials, with HTTP status and, in detail, its
// explanation, every non-empty string of secrets redacted.
func SignInRefused(provider string, status int, detail string, secrets ...string) *SyncFailedError {
	return syncFailed(provider, "%s could not sign in (HTTP %d)%s", provider, status, withDetail(detail, secrets))
}

// TooMany is more entries than the provider's list can hold: count
// wanted, at most capacity.
func TooMany(provider string, count, capacity int, hint string) *SyncFailedError {
	return syncFailed(provider, "%s can hold %d entries here and %d are wanted; %s", provider, capacity, count, hint)
}

// Unexpected is an answer that is not what the provider's API documents:
// what says how.
func Unexpected(provider, what string) *SyncFailedError {
	return syncFailed(provider, "%s gave an unexpected answer: %s.", provider, what)
}

// OperationFailed is a change the provider accepted that failed while it
// was being applied, every non-empty string of secrets redacted from
// detail.
func OperationFailed(provider, detail string, secrets ...string) *SyncFailedError {
	return syncFailed(provider, "%s could not apply the change%s", provider, withDetail(detail, secrets))
}

// StillPending is a change the provider accepted that was still being
// applied after seconds.
func StillPending(provider string, seconds int) *SyncFailedError {
	return syncFailed(provider, "%s was still applying the change after about %d seconds; the next run picks up where it stands.", provider, seconds)
}

func withDetail(detail string, secrets []string) string {
	detail = clean(detail, secrets)
	if detail == "" {
		return "."
	}
	return ": " + detail
}

var controlRun = regexp.MustCompile(`[\x00-\x1F\x7F]+`)

// clean puts every run of control characters as one space, trims, redacts
// the secrets, longest first, and keeps SyncFailedMaxDetail characters.
func clean(text string, secrets []string) string {
	text = phpstr.Trim(controlRun.ReplaceAllString(text, " "))
	kept := make([]string, 0, len(secrets))
	for _, s := range secrets {
		if s != "" {
			kept = append(kept, s)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool { return len(kept[i]) > len(kept[j]) })
	// One after the other, as PHP's str_replace() with arrays does.
	for _, s := range kept {
		text = strings.ReplaceAll(text, s, vault.Redacted)
	}
	return textlimit.Truncate(text, SyncFailedMaxDetail, false)
}
