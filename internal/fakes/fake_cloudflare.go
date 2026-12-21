package fakes

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/terrylinooo/shieldon.go/edge"
)

// Cloudflare's fake credentials and ids.
const (
	CloudflareToken   = "cf-token-AbC123_secret-value-xyz0987654321"
	CloudflareAccount = "0123456789abcdef0123456789abcdef"
	CloudflareList    = "fedcba9876543210fedcba9876543210"
)

// CloudflareItem is an item of the fake list.
type CloudflareItem struct {
	ID      string `json:"id"`
	IP      string `json:"ip"`
	Comment string `json:"comment"`
}

// EdgeRequest is a request an edge fake was sent.
type EdgeRequest struct {
	Method  string
	URL     string
	Headers map[string]string
	Body    string
}

// Cloudflare is the parts of Cloudflare's Lists API that
// edge.CloudflareIPList uses, kept in memory, with answers shaped as the
// API reference documents them (PHP FakeCloudflare). It is an edge.Sender
// and, for edge.HTTPSender, a contracts.HTTPClient; both are safe for
// concurrent use.
//
// Items keep their order of arrival; the cursor is the offset of the next
// page. Each bulk operation answers "pending" PendingPolls times, then
// "completed", or "failed" with FailWith.
type Cloudflare struct {
	mu           sync.Mutex
	Items        []CloudflareItem
	Requests     []EdgeRequest
	PendingPolls int
	FailWith     string
	operations   map[string]int
	next         int
}

// NewCloudflare returns an empty list whose operations are pending once.
func NewCloudflare() *Cloudflare {
	return &Cloudflare{PendingPolls: 1, operations: map[string]int{}, next: 1}
}

// MD5 returns the hexadecimal MD5 of s: the fake's id of an item.
func MD5(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

// Seed adds items added by hand.
func (c *Cloudflare) Seed(ips ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, ip := range ips {
		c.put(CloudflareItem{ID: MD5(ip), IP: ip, Comment: "added by hand"})
	}
}

func (c *Cloudflare) put(item CloudflareItem) {
	for i := range c.Items {
		if c.Items[i].ID == item.ID {
			c.Items[i] = item
			return
		}
	}
	c.Items = append(c.Items, item)
}

// IPs returns the items' addresses, in order.
func (c *Cloudflare) IPs() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	ips := []string{}
	for _, item := range c.Items {
		ips = append(ips, item.IP)
	}
	return ips
}

// Calls returns "METHOD path" of every request, the path after
// /client/v4.
func (c *Cloudflare) Calls() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	calls := []string{}
	for _, r := range c.Requests {
		u, _ := url.Parse(r.URL)
		calls = append(calls, r.Method+" "+strings.TrimPrefix(u.Path, "/client/v4"))
	}
	return calls
}

// Do answers an *http.Request as Send does.
func (c *Cloudflare) Do(request *http.Request) (*http.Response, error) {
	headers := map[string]string{}
	for name, values := range request.Header {
		headers[name] = strings.Join(values, ", ")
	}
	var body []byte
	if request.Body != nil {
		body, _ = io.ReadAll(request.Body)
	}
	answer, _ := c.Send(request.Context(), "Cloudflare", request.Method, request.URL.String(), headers, string(body))
	response := &http.Response{StatusCode: answer.Status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(answer.Body))}
	for name, value := range answer.Headers {
		response.Header.Set(name, value)
	}
	return response, nil
}

// Send answers one request of the Lists API.
func (c *Cloudflare) Send(_ context.Context, _, method, rawURL string, headers map[string]string, body string) (edge.Response, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Requests = append(c.Requests, EdgeRequest{Method: method, URL: rawURL, Headers: headers, Body: body})
	if headers["Authorization"] != "Bearer "+CloudflareToken {
		return CloudflareError(403, 10000, "Authentication error"), nil
	}
	u, _ := url.Parse(rawURL)
	list := "/client/v4/accounts/" + CloudflareAccount + "/rules/lists/" + CloudflareList + "/items"
	operations := "/client/v4/accounts/" + CloudflareAccount + "/rules/lists/bulk_operations/"
	switch {
	case u.Path == list && method == "GET":
		return c.page(u.Query()), nil
	case u.Path == list && method == "POST":
		var items []CloudflareItem
		_ = json.Unmarshal([]byte(body), &items)
		for _, item := range items {
			c.put(CloudflareItem{ID: MD5(item.IP), IP: item.IP, Comment: item.Comment})
		}
		return c.started(), nil
	case u.Path == list && method == "DELETE":
		var removal struct{ Items []CloudflareItem }
		_ = json.Unmarshal([]byte(body), &removal)
		for _, gone := range removal.Items {
			for i, item := range c.Items {
				if item.ID == gone.ID {
					c.Items = append(c.Items[:i], c.Items[i+1:]...)
					break
				}
			}
		}
		return c.started(), nil
	case strings.HasPrefix(u.Path, operations) && method == "GET":
		return c.operation(strings.TrimPrefix(u.Path, operations)), nil
	}
	return CloudflareError(404, 7003, "No route for the URI"), nil
}

func (c *Cloudflare) page(query url.Values) edge.Response {
	perPage, _ := strconv.Atoi(query.Get("per_page"))
	offset, _ := strconv.Atoi(query.Get("cursor"))
	items := []any{}
	for _, item := range c.Items[min(offset, len(c.Items)):min(offset+perPage, len(c.Items))] {
		items = append(items, map[string]any{"id": item.ID, "ip": item.IP, "comment": item.Comment, "created_on": "2026-12-01T00:00:00Z", "modified_on": "2026-12-01T00:00:00Z"})
	}
	cursors := map[string]any{"before": strconv.Itoa(offset)}
	if offset+perPage < len(c.Items) {
		cursors["after"] = strconv.Itoa(offset + perPage)
	}
	return CloudflareOK(items, map[string]any{"cursors": cursors})
}

func (c *Cloudflare) started() edge.Response {
	id := fmt.Sprintf("%032x", c.next)
	c.next++
	c.operations[id] = c.PendingPolls
	return CloudflareOK(map[string]any{"operation_id": id}, nil)
}

func (c *Cloudflare) operation(id string) edge.Response {
	left, ok := c.operations[id]
	switch {
	case !ok:
		return CloudflareError(404, 10001, "operation not found")
	case left > 0:
		c.operations[id]--
		return CloudflareOK(map[string]any{"id": id, "status": "pending"}, nil)
	case c.FailWith != "":
		return CloudflareOK(map[string]any{"id": id, "status": "failed", "error": c.FailWith, "completed": "2026-12-01T00:00:01Z"}, nil)
	}
	return CloudflareOK(map[string]any{"id": id, "status": "completed", "completed": "2026-12-01T00:00:01Z"}, nil)
}

// CloudflareOK returns a successful answer with result and, when not nil,
// info as its result_info.
func CloudflareOK(result any, info map[string]any) edge.Response {
	body := map[string]any{"result": result, "success": true, "errors": []any{}, "messages": []any{}}
	if info != nil {
		body["result_info"] = info
	}
	encoded, _ := json.Marshal(body)
	return edge.Response{Status: 200, Body: string(encoded), Headers: map[string]string{"content-type": "application/json"}}
}

// CloudflareError returns an error answer.
func CloudflareError(status, code int, message string) edge.Response {
	encoded, _ := json.Marshal(map[string]any{
		"result": nil, "success": false, "errors": []any{map[string]any{"code": code, "message": message}}, "messages": []any{},
	})
	return edge.Response{Status: status, Body: string(encoded)}
}
