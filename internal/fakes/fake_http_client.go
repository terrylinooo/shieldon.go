package fakes

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
)

// HTTPClient is a contracts.HTTPClient that keeps every request and its
// body and gives one canned answer (PHP FakeHttpClient). Do and LastJSON
// are safe for concurrent use; read Requests and Bodies once the requests
// are done.
type HTTPClient struct {
	mu       sync.Mutex
	Requests []*http.Request
	Bodies   [][]byte
	answer   func() (*http.Response, error)
}

// NewHTTPClient returns a client answering 200 with an empty body.
func NewHTTPClient() *HTTPClient { return NewHTTPClientAnswering(http.StatusOK, "") }

// NewHTTPClientAnswering returns a client answering status with body.
func NewHTTPClientAnswering(status int, body string) *HTTPClient {
	return NewHTTPClientWith(func() (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
}

// NewHTTPClientFailing returns a client failing every request with err.
func NewHTTPClientFailing(err error) *HTTPClient {
	return NewHTTPClientWith(func() (*http.Response, error) { return nil, err })
}

// NewHTTPClientWith returns a client answering each request with what
// answer returns.
func NewHTTPClientWith(answer func() (*http.Response, error)) *HTTPClient {
	return &HTTPClient{answer: answer}
}

// Do records the request and its body, then answers.
func (c *HTTPClient) Do(request *http.Request) (*http.Response, error) {
	var body []byte
	if request.Body != nil {
		body, _ = io.ReadAll(request.Body)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Requests = append(c.Requests, request)
	c.Bodies = append(c.Bodies, body)
	return c.answer()
}

// LastJSON returns the JSON object of the last request's body; an empty
// map when there is none or it is not one.
func (c *HTTPClient) LastJSON() map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	decoded := map[string]any{}
	if len(c.Bodies) > 0 {
		_ = json.Unmarshal(c.Bodies[len(c.Bodies)-1], &decoded)
	}
	return decoded
}
