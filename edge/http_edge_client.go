package edge

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/internal/errname"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// MaxBody is the most of an answer HTTPSender reads. A page of a
// provider's list is far smaller; anything longer is refused rather than
// kept in memory.
const MaxBody = 16 * 1024 * 1024

// DefaultTimeout bounds a request through the default HTTP client of
// HTTPSender; a sync runs off the request path.
const DefaultTimeout = 10 * time.Second

// HTTPSender is a Sender on any contracts.HTTPClient, such as an
// *http.Client (PHP Psr18EdgeHttp).
//
// Configure the client with a timeout (ten seconds or so; a sync runs off
// the request path) and without redirects (CheckRedirect returning
// http.ErrUseLastResponse), so the credentials never follow one to
// another host. NewHTTPSender with a nil client builds one so. Whatever
// goes wrong becomes a *SyncFailedError without the headers in it; the
// client's own error is dropped, because clients may quote the request.
// Only its kind is kept, or, when ctx is done, ctx's own error
// ("... could not be reached (context canceled).").
type HTTPSender struct {
	client contracts.HTTPClient
}

var _ Sender = (*HTTPSender)(nil)

// NewHTTPSender returns a Sender on client. A nil client means an
// *http.Client with a DefaultTimeout timeout that follows no redirects.
func NewHTTPSender(client contracts.HTTPClient) *HTTPSender {
	if client == nil {
		client = &http.Client{
			Timeout: DefaultTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return &HTTPSender{client: client}
}

// httpOrDefault returns http, or NewHTTPSender(nil) when it is nil.
func httpOrDefault(http Sender) Sender {
	if http == nil {
		return NewHTTPSender(nil)
	}
	return http
}

// Send sends the request with ctx and returns the answer, whatever its
// status.
func (c *HTTPSender) Send(ctx context.Context, provider, method, url string, headers map[string]string, body string) (Response, error) {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return Response{}, InvalidRequest(provider)
	}
	for name, value := range headers {
		if !validHeader(name, value) {
			return Response{}, InvalidRequest(provider)
		}
		request.Header.Set(name, value)
	}

	response, err := c.client.Do(request)
	if err != nil {
		if done := ctx.Err(); done != nil {
			// The sync was cancelled or ran out of time: say so
			// ("context canceled") rather than "network error".
			return Response{}, Unreachable(provider, done.Error())
		}
		return Response{}, Unreachable(provider, errname.HTTPCause(err))
	}
	if response.Body != nil {
		defer response.Body.Close()
	}
	read, err := readBody(provider, response.Body)
	if err != nil {
		return Response{}, err
	}
	answer := Response{Status: response.StatusCode, Body: read, Headers: map[string]string{}}
	for name, values := range response.Header {
		answer.Headers[phpstr.Lower(name)] = strings.Join(values, ", ")
	}
	return answer, nil
}

// validHeader reports whether a header can be sent as it is (PSR-7
// refuses the others): a name of token characters, a value without
// control characters but the tab.
func validHeader(name, value string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		if !strings.ContainsRune("!#$%&'*+-.^_`|~", rune(name[i])) && !isAlnum(name[i]) {
			return false
		}
	}
	for i := 0; i < len(value); i++ {
		if (value[i] < 0x20 && value[i] != '\t') || value[i] == 0x7F {
			return false
		}
	}
	return true
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// readBody reads at most MaxBody bytes of body. A body that is not
// buffered may hand out a few bytes per read; an empty read ends it, as
// the end of the body does. It returns a *SyncFailedError when the answer
// cannot be read or is longer than MaxBody.
func readBody(provider string, body io.Reader) (string, error) {
	if body == nil {
		return "", nil
	}
	var read []byte
	chunk := make([]byte, 64*1024)
	for len(read) <= MaxBody {
		n, err := body.Read(chunk[:min(len(chunk), MaxBody+1-len(read))])
		read = append(read, chunk[:n]...)
		if err == io.EOF || (err == nil && n == 0) {
			break
		}
		if err != nil {
			return "", Unexpected(provider, "the answer could not be read")
		}
	}
	if len(read) > MaxBody {
		return "", Unexpected(provider, fmt.Sprintf("an answer longer than %d bytes", MaxBody))
	}
	return string(read), nil
}
