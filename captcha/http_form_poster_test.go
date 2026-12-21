package captcha

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

// formClient answers every request with a fixed response or error and
// keeps the request.
type formClient struct {
	response *http.Response
	err      error
	request  *http.Request
	body     string
}

func (c *formClient) Do(request *http.Request) (*http.Response, error) {
	c.request = request
	body, _ := io.ReadAll(request.Body)
	c.body = string(body)
	return c.response, c.err
}

func respond(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
}

// failingBody fails when read.
type failingBody struct{}

func (failingBody) Read([]byte) (int, error) { return 0, errors.New("connection reset") }
func (failingBody) Close() error             { return nil }

// PHP Psr18FormPosterTest: "posts the fields form-encoded and decodes the
// JSON answer"
func TestPostsTheFieldsFormEncodedAndDecodesTheJSONAnswer(t *testing.T) {
	client := &formClient{response: respond(200, `{"success":true,"score":0.9}`)}

	answer, err := NewHTTPFormPoster(client).Post(ctx, "https://example.com/verify", map[string]string{"secret": "s&t", "response": "a b~"})

	if err != nil || !reflect.DeepEqual(answer, map[string]any{"success": true, "score": 0.9}) {
		t.Fatalf("answer %v, %v", answer, err)
	}
	if client.request.Method != "POST" || client.request.URL.String() != "https://example.com/verify" ||
		client.request.Header.Get("Content-Type") != "application/x-www-form-urlencoded" ||
		client.request.Header.Get("Accept") != "application/json" {
		t.Errorf("request %v %v %v", client.request.Method, client.request.URL, client.request.Header)
	}
	// Go: the names in sorted order, since a map has none.
	if client.body != "response=a+b%7E&secret=s%26t" {
		t.Errorf("body %q", client.body)
	}
	if client.request.Context() != ctx {
		t.Error("the request does not carry the context")
	}
}

// PHP Psr18FormPosterTest: "returns null for errors, other statuses and
// bodies that are not JSON objects"
func TestReturnsAnErrorForErrorsOtherStatusesAndBodiesThatAreNotJSONObjects(t *testing.T) {
	for name, client := range map[string]*formClient{
		"server error":  {response: respond(500, `{"success":true}`)},
		"redirect":      {response: respond(302, `{"success":true}`)},
		"informational": {response: respond(199, `{"success":true}`)},
		"not JSON":      {response: respond(200, `<html>`)},
		"JSON scalar":   {response: respond(200, `true`)},
		"JSON null":     {response: respond(200, `null`)},
		"JSON list":     {response: respond(200, `[1]`)},
		"broken body":   {response: &http.Response{StatusCode: 200, Body: failingBody{}}},
		"network error": {err: errors.New("timed out")},
	} {
		t.Run(name, func(t *testing.T) {
			answer, err := NewHTTPFormPoster(client).Post(ctx, "https://example.com/verify", nil)
			if answer != nil || !errors.Is(err, ErrFormPost) {
				t.Fatalf("answer %v, error %v", answer, err)
			}
		})
	}
}

// Go: a URL the request cannot be made for is an error too.
func TestHTTPFormPosterRefusesABadURL(t *testing.T) {
	if _, err := NewHTTPFormPoster(&formClient{}).Post(ctx, "https://exa mple.com/\x7f", nil); !errors.Is(err, ErrFormPost) {
		t.Fatalf("error %v", err)
	}
}

// Go only: the default client follows no redirects and has a timeout, as
// the alerts' and the edge drivers' do: a redirect fails as its status,
// without a second request.
func TestTheDefaultFormClientFollowsNoRedirects(t *testing.T) {
	poster := NewHTTPFormPoster(nil)
	if c, ok := poster.client.(*http.Client); !ok || c.Timeout != DefaultTimeout {
		t.Fatalf("client = %#v", poster.client)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	defer server.Close()
	_, err := poster.Post(t.Context(), server.URL+"/verify", map[string]string{"secret": "s"})
	if !errors.Is(err, ErrFormPost) || !strings.Contains(err.Error(), "status 302") || requests.Load() != 1 {
		t.Errorf("err = %v after %d requests", err, requests.Load())
	}
}
