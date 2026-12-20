package alerts

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/internal/errname"
)

// MaxErrorBodyBytes is the most of an error answer read, for the
// service's explanation; a successful answer is drained up to as much, so
// its connection can be reused.
const MaxErrorBodyBytes = 4096

// DefaultTimeout bounds a post through the default HTTP client of
// HTTPWebhookPoster.
const DefaultTimeout = 5 * time.Second

// HTTPWebhookPoster is a WebhookPoster on any contracts.HTTPClient, such
// as an *http.Client (PHP Psr18WebhookPoster).
//
// Configure the client with a short timeout (a few seconds): the request
// that caused the alert waits for the answer. Turn off redirects too
// (CheckRedirect returning http.ErrUseLastResponse): a webhook never
// redirects, and a client that follows one would post the alert to
// another host. A redirect then fails as its 3xx status. NewHTTPWebhookPoster
// with a nil client builds one so.
//
// Whatever goes wrong becomes a *FailedError without the URL in it; the
// client's own error is dropped, because clients quote the URL they failed
// to reach (*url.Error does). Only its kind is kept: a network error, a
// refused request, or its type's name.
type HTTPWebhookPoster struct {
	client contracts.HTTPClient
}

var _ WebhookPoster = (*HTTPWebhookPoster)(nil)

// NewHTTPWebhookPoster returns a poster on client. A nil client means an
// *http.Client with a DefaultTimeout timeout that follows no redirects.
func NewHTTPWebhookPoster(client contracts.HTTPClient) *HTTPWebhookPoster {
	if client == nil {
		client = &http.Client{
			Timeout: DefaultTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return &HTTPWebhookPoster{client: client}
}

// Post encodes payload as JSON (slashes and Unicode unescaped, invalid
// UTF-8 replaced, as PHP's flags have it) and posts it to rawURL, with ctx
// on the request.
func (p *HTTPWebhookPoster) Post(ctx context.Context, channel, rawURL string, payload any) error {
	body, err := encodeJSON(payload)
	if err != nil {
		return InvalidRequest(channel)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(body))
	if err != nil {
		return InvalidRequest(channel)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")

	response, err := p.client.Do(request)
	if err != nil {
		return Unreachable(channel, cause(err))
	}
	if response.Body != nil {
		defer response.Body.Close()
	}

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return RefusedWithStatus(channel, response.StatusCode, errorBody(response.Body), rawURL)
	}
	if response.Body != nil {
		// Drained (a little), the keep-alive connection can be reused.
		_, _ = io.CopyN(io.Discard, response.Body, MaxErrorBodyBytes)
	}
	return nil
}

func encodeJSON(payload any) ([]byte, error) {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(payload); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// cause says what went wrong, without the client's message, which may
// quote the URL (errname.HTTPCause).
func cause(err error) string { return errname.HTTPCause(err) }

// errorBody returns the start of an error answer, or "" when it cannot be
// read: an error page may be large, and the request that caused the alert
// is waiting. A body that is not buffered may hand out a few bytes per
// read; an empty read ends it, as the end of the body does.
func errorBody(body io.Reader) string {
	if body == nil {
		return ""
	}
	read := []byte{}
	chunk := make([]byte, MaxErrorBodyBytes)
	for len(read) < MaxErrorBodyBytes {
		n, err := body.Read(chunk[:MaxErrorBodyBytes-len(read)])
		read = append(read, chunk[:n]...)
		if err == io.EOF || (err == nil && n == 0) {
			break
		}
		if err != nil {
			return ""
		}
	}
	return string(read)
}
