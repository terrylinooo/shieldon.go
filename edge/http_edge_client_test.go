package edge_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
)

const edgeToken = "Bearer edge-secret-token-0123456789"

func edgeFailure(t *testing.T, err error) *edge.SyncFailedError {
	t.Helper()
	failed := failure(t, err)
	if strings.Contains(failed.Error(), "edge-secret-token") {
		t.Errorf("token in %q", failed.Error())
	}
	return failed
}

func answering(status int, header http.Header, body io.Reader) *fakes.HTTPClient {
	return fakes.NewHTTPClientWith(func() (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(body)}, nil
	})
}

// PHP Psr18EdgeHttpTest: "sends the method, headers and body, and returns
// the answer whatever its status"
func TestSendsTheMethodHeadersAndBodyAndReturnsTheAnswerWhateverItsStatus(t *testing.T) {
	client := answering(409, http.Header{"Etag": {`W/"7"`}, "X-Multi": {"a", "b"}}, strings.NewReader(`{"error":"conflict"}`))
	r, err := edge.NewClientHTTP(client).Send(context.Background(), "Azure", "PUT", "https://management.azure.com/x?api-version=1",
		map[string]string{"Authorization": edgeToken, "If-Match": `W/"6"`}, `{"a":1}`)
	request := client.Requests[0]
	if err != nil || request.Method != "PUT" || request.URL.String() != "https://management.azure.com/x?api-version=1" ||
		request.Header.Get("Authorization") != edgeToken || request.Header.Get("If-Match") != `W/"6"` || string(client.Bodies[0]) != `{"a":1}` {
		t.Errorf("request = %v %v", request, err)
	}
	if etag, _ := r.Header("etag"); r.Status != 409 || r.Body != `{"error":"conflict"}` || etag != `W/"7"` || r.Headers["x-multi"] != "a, b" {
		t.Errorf("response = %+v", r)
	}
}

// PHP Psr18EdgeHttpTest: "sends no body when there is none"
func TestSendsNoBodyWhenThereIsNone(t *testing.T) {
	client := fakes.NewHTTPClientAnswering(200, "ok")
	if r, err := edge.NewClientHTTP(client).Send(context.Background(), "Cloudflare", "GET", "https://api.cloudflare.com/client/v4/x", nil, ""); err != nil || r.Body != "ok" || len(client.Bodies[0]) != 0 {
		t.Errorf("body %q, %v", client.Bodies[0], err)
	}
}

type networkFailure struct{}

func (networkFailure) Error() string   { return "dial tcp with " + edgeToken }
func (networkFailure) Timeout() bool   { return false }
func (networkFailure) Temporary() bool { return false }

var _ net.Error = networkFailure{}

type unexportedFailure struct{}

func (unexportedFailure) Error() string { return edgeToken }

// PHP Psr18EdgeHttpTest: "reports what kind of client error it was, never
// its message"
func TestReportsWhatKindOfClientErrorItWasNeverItsMessage(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{&url.Error{Op: "Get", URL: "https://api.cloudflare.com/", Err: networkFailure{}}, "Cloudflare could not be reached (network error)."},
		{&url.Error{Op: "Get", URL: "https://api.cloudflare.com/", Err: errors.New("Invalid " + edgeToken)}, "Cloudflare could not be reached (request refused by the HTTP client)."},
		{unexportedFailure{}, "Cloudflare could not be reached."},
		{&RuntimeException{edgeToken}, "Cloudflare could not be reached (edge_test.RuntimeException)."},
	} {
		_, err := edge.NewClientHTTP(fakes.NewHTTPClientFailing(c.err)).Send(context.Background(), "Cloudflare", "GET", "https://api.cloudflare.com/", map[string]string{"Authorization": edgeToken}, "")
		if got := edgeFailure(t, err).Error(); got != c.want {
			t.Errorf("%T: %q", c.err, got)
		}
	}
}

// PHP Psr18EdgeHttpTest: "reports a request it cannot build" (a URL or a
// header Go refuses)
func TestReportsARequestItCannotBuild(t *testing.T) {
	client := fakes.NewHTTPClient()
	for _, c := range []struct {
		method, url string
		headers     map[string]string
	}{
		{"GET", "https://x/\x7f" + edgeToken, nil},
		{"BAD METHOD", "https://x/", nil},
		{"GET", "https://x/", map[string]string{"": "a"}},
		{"GET", "https://x/", map[string]string{"Bad Name": "a"}},
		{"GET", "https://x/", map[string]string{"X-Ok": "line\r\nbreak " + edgeToken}},
		{"GET", "https://x/", map[string]string{"X-Ok": "del\x7f"}},
	} {
		_, err := edge.NewClientHTTP(client).Send(context.Background(), "Cloudflare", c.method, c.url, c.headers, "")
		if got := edgeFailure(t, err).Error(); got != "Cloudflare: the request could not be built; check the settings." {
			t.Errorf("%q %q: %q", c.method, c.url, got)
		}
	}
	if len(client.Requests) != 0 {
		t.Error("sent")
	}
	if _, err := edge.NewClientHTTP(client).Send(context.Background(), "Cloudflare", "GET", "https://x/", map[string]string{"X-Tab": "a\tb", "Weird!#$%&'*+-.^_`|~9": "v"}, ""); err != nil {
		t.Errorf("valid headers refused: %v", err)
	}
}

// trickle hands out a few bytes per read, then empty reads.
type trickle struct {
	parts []string
	sizes []int
}

func (s *trickle) Read(p []byte) (int, error) {
	s.sizes = append(s.sizes, len(p))
	if len(s.parts) == 0 {
		return 0, nil
	}
	n := copy(p, s.parts[0])
	s.parts = s.parts[1:]
	return n, nil
}

// PHP Psr18EdgeHttpTest: "reads a stream that hands out a few bytes at a
// time"
func TestReadsAStreamThatHandsOutAFewBytesAtATime(t *testing.T) {
	stream := &trickle{parts: []string{`{"a"`, `:1}`}}
	r, err := edge.NewClientHTTP(answering(200, http.Header{}, stream)).Send(context.Background(), "Cloudflare", "GET", "https://x/", nil, "")
	if err != nil || r.Body != `{"a":1}` || len(stream.sizes) != 3 {
		t.Errorf("body %q, reads %v, %v", r.Body, stream.sizes, err)
	}
	// A response without a body reads as empty.
	client := fakes.NewHTTPClientWith(func() (*http.Response, error) { return &http.Response{StatusCode: 204}, nil })
	if r, err := edge.NewClientHTTP(client).Send(context.Background(), "Cloudflare", "GET", "https://x/", nil, ""); err != nil || r.Body != "" || r.Status != 204 {
		t.Errorf("%+v %v", r, err)
	}
}

// PHP Psr18EdgeHttpTest: "refuses an answer longer than it reads"
func TestRefusesAnAnswerLongerThanItReads(t *testing.T) {
	_, err := edge.NewClientHTTP(answering(200, http.Header{}, strings.NewReader(strings.Repeat("a", edge.MaxBody+10)))).
		Send(context.Background(), "Cloudflare", "GET", "https://x/", nil, "")
	if got := edgeFailure(t, err).Error(); got != fmt.Sprintf("Cloudflare gave an unexpected answer: an answer longer than %d bytes.", edge.MaxBody) {
		t.Error(got)
	}
}

type brokenStream struct{}

func (brokenStream) Read([]byte) (int, error) { return 0, errors.New("socket closed") }

// PHP Psr18EdgeHttpTest: "reports an answer it cannot read"
func TestReportsAnAnswerItCannotRead(t *testing.T) {
	_, err := edge.NewClientHTTP(answering(200, http.Header{}, brokenStream{})).Send(context.Background(), "Cloudflare", "GET", "https://x/", nil, "")
	if got := edgeFailure(t, err).Error(); got != "Cloudflare gave an unexpected answer: the answer could not be read." {
		t.Error(got)
	}
}

// Go only: the default client follows no redirect and gives up with the
// context.
func TestTheDefaultClientFollowsNoRedirect(t *testing.T) {
	server := newLocalServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://elsewhere.example/", http.StatusFound)
	})
	r, err := edge.NewClientHTTP(nil).Send(context.Background(), "Cloudflare", "GET", server, map[string]string{"Authorization": edgeToken}, "")
	if location, _ := r.Header("Location"); err != nil || r.Status != 302 || location != "https://elsewhere.example/" {
		t.Errorf("%+v %v", r, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = edge.NewClientHTTP(nil).Send(ctx, "Cloudflare", "GET", server, nil, "")
	if got := edgeFailure(t, err).Error(); got != "Cloudflare could not be reached (context canceled)." {
		t.Error(got)
	}
}
