package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/terrylinooo/shieldon.go/edge"
)

// fakeEdge is the edge providers' APIs as the network checks call them: a
// Cloudflare list holding items (the seed's), read in one page. No request
// leaves the test. It keeps what it was asked; fail makes every request
// fail as a network error.
type fakeEdge struct {
	items []string
	fail  error

	mu       sync.Mutex
	requests []string
}

var _ edge.Sender = (*fakeEdge)(nil)

func (f *fakeEdge) Send(_ context.Context, provider, method, url string, _ map[string]string, _ string) (edge.Response, error) {
	f.mu.Lock()
	f.requests = append(f.requests, provider+" "+method+" "+url)
	f.mu.Unlock()
	if f.fail != nil {
		return edge.Response{}, f.fail
	}
	if provider != edge.CloudflareProvider || method != http.MethodGet || !strings.Contains(url, "/items?") {
		return edge.Response{Status: http.StatusNotFound, Body: `{"success":false,"errors":[{"code":404,"message":"not faked"}]}`}, nil
	}
	result := []map[string]string{}
	for i, ip := range f.items {
		result = append(result, map[string]string{"id": fmt.Sprintf("item%d", i+1), "ip": ip})
	}
	body, _ := json.Marshal(map[string]any{"success": true, "result": result, "result_info": map[string]any{"cursors": map[string]any{}}})
	return edge.Response{Status: http.StatusOK, Body: string(body), Headers: map[string]string{"content-type": "application/json"}}, nil
}
