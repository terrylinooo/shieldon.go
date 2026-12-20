package alerts

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/terrylinooo/shieldon.go/contracts"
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
// quote the URL: "network error" for a failure of the connection (a
// net.Error, a timeout, a cancelled context, a cut answer, a TLS
// certificate that does not verify, as Guzzle's ConnectException), "request
// refused by the HTTP client" for any other error *http.Client reports (a
// *url.Error), otherwise the error type's name, or "" for an unexported
// type.
func cause(err error) string {
	var refused *url.Error
	if errors.As(err, &refused) {
		if isNetworkError(refused.Err) {
			return "network error"
		}
		return "request refused by the HTTP client"
	}
	if isNetworkError(err) {
		return "network error"
	}
	return typeName(err)
}

func isNetworkError(err error) bool {
	var network net.Error
	return errors.As(err, &network) ||
		errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		isCertificateError(err)
}

func isCertificateError(err error) bool {
	var verification *tls.CertificateVerificationError
	var authority x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	return errors.As(err, &verification) || errors.As(err, &authority) ||
		errors.As(err, &hostname) || errors.As(err, &invalid)
}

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
