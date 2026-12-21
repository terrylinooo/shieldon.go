package captcha

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/contracts"
)

// maxAnswerBytes bounds the provider's answer that is read: a siteverify
// answer is a few hundred bytes.
const maxAnswerBytes = 1 << 20

// ErrFormPost is wrapped by every error HTTPFormPoster.Post returns: the
// request failed, the status was not 2xx or the body was not a JSON object
// (PHP Psr18FormPoster returns null for all three).
var ErrFormPost = errors.New("captcha: the verification request failed")

// DefaultTimeout bounds a verification request through the default HTTP
// client of HTTPFormPoster.
const DefaultTimeout = 5 * time.Second

// HTTPFormPoster is a contracts.FormPoster on any contracts.HTTPClient,
// such as an *http.Client (PHP Psr18FormPoster). Give the client a short
// timeout (a few seconds): the visitor waits for the answer.
//
// Redirects are the client's: an *http.Client follows them by default,
// and a 301, 302 or 303 turns the POST into a GET without the form, which
// the provider answers with an error, so the answer is refused either way.
// Turn them off (CheckRedirect returning http.ErrUseLastResponse), as
// some PSR-18 clients do, and a redirect fails as its 3xx status, with no
// second request. NewHTTPFormPoster with a nil client builds one so.
type HTTPFormPoster struct {
	client contracts.HTTPClient
}

var _ contracts.FormPoster = (*HTTPFormPoster)(nil)

// NewHTTPFormPoster returns a form poster on client. A nil client means an
// *http.Client with a DefaultTimeout timeout that follows no redirects.
func NewHTTPFormPoster(client contracts.HTTPClient) *HTTPFormPoster {
	if client == nil {
		client = &http.Client{
			Timeout: DefaultTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return &HTTPFormPoster{client: client}
}

// Post sends fields form-encoded to url, with ctx on the request, and
// returns the JSON object of the answer.
func (p *HTTPFormPoster) Post(ctx context.Context, url string, fields map[string]string) (map[string]any, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(buildQuery(fields)))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFormPost, err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")

	response, err := p.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFormPost, err)
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("%w: status %d", ErrFormPost, response.StatusCode)
	}
	var answer map[string]any
	body, err := io.ReadAll(io.LimitReader(response.Body, maxAnswerBytes))
	if err == nil {
		err = json.Unmarshal(body, &answer)
	}
	if err != nil || answer == nil {
		return nil, fmt.Errorf("%w: the answer is not a JSON object", ErrFormPost)
	}
	return answer, nil
}

// buildQuery encodes fields as PHP's http_build_query() with
// PHP_QUERY_RFC1738 does (spaces as "+", every byte but letters, digits
// and "-_." percent-encoded), with the names in sorted order, since a Go
// map has none.
func buildQuery(fields map[string]string) string {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	pairs := make([]string, len(names))
	for i, name := range names {
		pairs[i] = urlEncode(name) + "=" + urlEncode(fields[name])
	}
	return strings.Join(pairs, "&")
}

// urlEncode is PHP's urlencode().
func urlEncode(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch {
		case 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-' || c == '_' || c == '.':
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
