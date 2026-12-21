package alerts

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/internal/phpurl"
)

// FailedErrorMaxDetail is the longest explanation from the service's
// answer a FailedError keeps.
const FailedErrorMaxDetail = 200

// FailedError is an alert channel that could not be reached or refused the
// alert (PHP AlertFailed). Build one with InvalidRequest, Unreachable or
// RefusedWithStatus.
//
// The message names the channel and, when there is one, the HTTP status
// and the service's own explanation ("Bad Request: chat not found"). It
// never holds the webhook URL, the bot token or the HTTP client's own
// error, which may quote them, so it is safe to log and to show.
type FailedError struct {
	// Channel is the service ("Slack"), not the name the channel has in
	// Channels ("ops"), which the report function and the log give
	// alongside.
	Channel string
	message string
}

func (e *FailedError) Error() string { return e.message }

// Unwrap returns ErrFailed.
func (e *FailedError) Unwrap() error { return ErrFailed }

// InvalidRequest is the failure of a request that could not be built.
func InvalidRequest(channel string) *FailedError {
	return &FailedError{Channel: channel, message: fmt.Sprintf("%s: the request could not be built; check the webhook URL or token.", channel)}
}

// Unreachable is the failure of a service that could not be reached.
// cause says what went wrong in a few words free of secrets ("network
// error"); "" if unknown.
func Unreachable(channel, cause string) *FailedError {
	if cause != "" {
		cause = " (" + cause + ")"
	}
	return &FailedError{Channel: channel, message: fmt.Sprintf("%s could not be reached%s.", channel, cause)}
}

// RefusedWithStatus is the failure of a service that answered with status
// (PHP AlertFailed::status). Its explanation is taken from body:
// Telegram's "description" or Discord's "message" in JSON, or Slack's
// one-line plain text. Anything in it that looks like a part of rawURL
// (the token, the webhook's secret path), the URL the alert was posted
// to, is redacted.
func RefusedWithStatus(channel string, status int, body, rawURL string) *FailedError {
	detail := failureDetail(body, rawURL)
	if detail == "" {
		detail = "."
	} else {
		detail = ": " + detail
	}
	return &FailedError{Channel: channel, message: fmt.Sprintf("%s answered with HTTP %d%s", channel, status, detail)}
}

var controlRun = regexp.MustCompile(`[\x00-\x1F\x7F]+`)

func failureDetail(body, rawURL string) string {
	var text string
	var decoded any
	if json.Unmarshal([]byte(body), &decoded) == nil && isJSONArray(decoded) {
		if object, ok := decoded.(map[string]any); ok {
			if s, ok := object["description"].(string); ok {
				text = s
			} else if s, ok := object["message"].(string); ok {
				text = s
			}
		}
	} else if !strings.Contains(body, "<") && !strings.Contains(phpstr.Trim(body), "\n") {
		// Plain text, as Slack answers ("invalid_token"); not an HTML error page.
		text = body
	}
	text = phpstr.Trim(controlRun.ReplaceAllString(text, " "))
	if text == "" {
		return ""
	}
	for _, secret := range urlSecrets(rawURL) {
		text = strings.ReplaceAll(text, secret, redacted)
	}
	return truncate(text, FailedErrorMaxDetail, false)
}

// isJSONArray reports whether a decoded JSON value is what PHP's
// json_decode($body, true) makes an array: an object or a list.
func isJSONArray(v any) bool {
	switch v.(type) {
	case map[string]any, []any:
		return true
	}
	return false
}

var urlPieces = regexp.MustCompile(`[/?&=:#]+`)
var letters = regexp.MustCompile(`^[A-Za-z]+$`)

// urlSecrets returns the URL and the parts of it that may be secret,
// longest first: every piece of its path and query that is not a plain
// word, or is long.
func urlSecrets(rawURL string) []string {
	if rawURL == "" {
		return nil
	}
	// As PHP reads it (parse_url(), "" when it fails): the path and query
	// as written, not re-escaped as net/url's EscapedPath would, so every
	// piece is found in an error that quotes the URL.
	u, _ := phpurl.Parse(rawURL)
	rest := u.Path + "?" + u.Query
	secrets := []string{rawURL}
	for _, piece := range urlPieces.Split(rest, -1) {
		if len(piece) >= 20 || (len(piece) >= 6 && !letters.MatchString(piece)) {
			secrets = append(secrets, piece)
		}
	}
	sort.SliceStable(secrets, func(i, j int) bool { return len(secrets[i]) > len(secrets[j]) })
	return secrets
}
