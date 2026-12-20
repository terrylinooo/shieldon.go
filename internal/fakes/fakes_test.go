package fakes

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/alerts"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/settings"
)

var (
	_ contracts.Cache            = (*ArrayCache)(nil)
	_ contracts.HostnameResolver = (*Resolver)(nil)
	_ contracts.EventDispatcher  = (*RecordingDispatcher)(nil)
)

func TestArrayCacheKeepsValuesTTLsAndKeyOrder(t *testing.T) {
	ctx := context.Background()
	c := NewArrayCache()
	_ = c.Set(ctx, "a", []byte("1"), time.Minute)
	_ = c.Set(ctx, "b", []byte("2"), time.Second)
	_ = c.Set(ctx, "a", []byte("3"), time.Hour)
	if v, ok, err := c.Get(ctx, "a"); string(v) != "3" || !ok || err != nil {
		t.Errorf("Get(a) = %q, %v, %v", v, ok, err)
	}
	if got := c.TTLList(); !slices.Equal(got, []time.Duration{time.Hour, time.Second}) {
		t.Errorf("TTLList() = %v", got)
	}
	_ = c.Delete(ctx, "a")
	_ = c.Delete(ctx, "missing")
	if _, ok, _ := c.Get(ctx, "a"); ok || !slices.Equal(c.Keys, []string{"b"}) {
		t.Errorf("after Delete: found %v, keys %q", ok, c.Keys)
	}
}

func TestResolverAnswersFromItsMapsAndRecordsLookups(t *testing.T) {
	ctx := context.Background()
	r := NewResolver(map[string]string{"192.0.2.1": "host.example.com"}, map[string][]string{"host.example.com": {"192.0.2.1"}})
	h, _ := r.Hostname(ctx, "192.0.2.1")
	a, _ := r.Addresses(ctx, "host.example.com")
	none, _ := r.Addresses(ctx, "nowhere.example.com")
	if h != "host.example.com" || !slices.Equal(a, []string{"192.0.2.1"}) || none == nil || len(none) != 0 {
		t.Errorf("answers = %q, %q, %q", h, a, none)
	}
	r.Err = errors.New("boom")
	if _, err := r.Hostname(ctx, "192.0.2.1"); err == nil {
		t.Error("Hostname ignored Err")
	}
	if _, err := r.Addresses(ctx, "host.example.com"); err == nil {
		t.Error("Addresses ignored Err")
	}
	want := []string{"ptr 192.0.2.1", "addr host.example.com", "addr nowhere.example.com", "ptr 192.0.2.1", "addr host.example.com"}
	if !slices.Equal(r.Lookups, want) {
		t.Errorf("Lookups = %q", r.Lookups)
	}
}

func TestRecordingDispatcherKeepsEveryEvent(t *testing.T) {
	d := &RecordingDispatcher{}
	_ = d.Dispatch(context.Background(), "a")
	_ = d.Dispatch(context.Background(), 2)
	if len(d.Events) != 2 || d.Events[0] != "a" || d.Events[1] != 2 {
		t.Errorf("Events = %v", d.Events)
	}
}

type zeroCounters struct{}

func (zeroCounters) Increment(context.Context, string, int) (int, error)     { return 1, nil }
func (zeroCounters) Get(context.Context, string) (int, error)                { return 2, nil }
func (zeroCounters) Forget(context.Context, string) error                    { return nil }
func (zeroCounters) Touch(context.Context, string, string, int) (int, error) { return 3, nil }
func (zeroCounters) ForgetPool(context.Context, string) error                { return nil }

func TestFlakyCountersFailsTheChosenCallOnly(t *testing.T) {
	ctx := context.Background()
	for fail := 1; fail <= 5; fail++ {
		s := &FlakyCounters{Inner: zeroCounters{}, FailAt: fail}
		_, e1 := s.Increment(ctx, "k", 1)
		_, e2 := s.Get(ctx, "k")
		e3 := s.Forget(ctx, "k")
		_, e4 := s.Touch(ctx, "p", "m", 1)
		e5 := s.ForgetPool(ctx, "p")
		for i, err := range []error{e1, e2, e3, e4, e5} {
			if (i+1 == fail) != errors.Is(err, ErrFlaky) {
				t.Fatalf("fail at %d: call %d gave %v", fail, i+1, err)
			}
		}
	}
	s := &FlakyCounters{Inner: zeroCounters{}}
	if n, _ := s.Increment(ctx, "k", 1); n != 1 || s.Calls != 1 {
		t.Fatal("passes calls on")
	}
	if n, _ := s.Get(ctx, "k"); n != 2 {
		t.Fatal("Get")
	}
	if n, _ := s.Touch(ctx, "p", "m", 1); n != 3 {
		t.Fatal("Touch")
	}
}

var (
	_ contracts.HTTPClient = (*HTTPClient)(nil)
	_ alerts.Sender        = (*RecordingSender)(nil)
)

func TestHTTPClientRecordsRequestsAndAnswers(t *testing.T) {
	c := NewHTTPClient()
	if got := c.LastJSON(); len(got) != 0 {
		t.Errorf("LastJSON() before a request = %v", got)
	}
	bodyless, _ := http.NewRequest(http.MethodGet, "https://example.com/", nil)
	response, err := c.Do(bodyless)
	if err != nil || response.StatusCode != http.StatusOK || len(c.Bodies[0]) != 0 {
		t.Fatalf("Do() = %v, %v", response, err)
	}
	posted, _ := http.NewRequest(http.MethodPost, "https://example.com/", strings.NewReader(`{"a":1}`))
	_, _ = c.Do(posted)
	if got := c.LastJSON(); got["a"] != float64(1) || len(c.Requests) != 2 {
		t.Errorf("LastJSON() = %v", got)
	}
	failing := NewHTTPClientFailing(errors.New("down"))
	if _, err := failing.Do(bodyless); err == nil || err.Error() != "down" {
		t.Errorf("Do() = %v", err)
	}
}

func TestRecordingSenderRecordsOrFails(t *testing.T) {
	ctx := context.Background()
	s := NewRecordingSender(nil)
	_ = s.Send(ctx, alerts.Alert{Subject: "one"})
	if got := s.Subjects(); !slices.Equal(got, []string{"one"}) {
		t.Errorf("Subjects() = %q", got)
	}
	failure := errors.New("down")
	f := NewRecordingSender(failure)
	if err := f.Send(ctx, alerts.Alert{}); err != failure || len(f.Subjects()) != 0 {
		t.Errorf("Send() = %v", err)
	}
}

func TestCloudflareKeepsItemsAndAnswersAsTheListsAPI(t *testing.T) {
	ctx := context.Background()
	c := NewCloudflare()
	c.Seed("1.1.1.1", "1.1.1.1")
	if got := c.IPs(); !slices.Equal(got, []string{"1.1.1.1"}) || c.Items[0].ID != MD5("1.1.1.1") {
		t.Errorf("IPs() = %q", got)
	}
	auth := map[string]string{"Authorization": "Bearer " + CloudflareToken}
	base := "https://api.cloudflare.com/client/v4/accounts/" + CloudflareAccount + "/rules/lists/"
	if r, _ := c.Send(ctx, "Cloudflare", "PATCH", base+CloudflareList+"/items", auth, ""); r.Status != 404 {
		t.Errorf("unknown route: %d", r.Status)
	}
	if r, _ := c.Send(ctx, "Cloudflare", "GET", base+"bulk_operations/missing", auth, ""); r.Status != 404 {
		t.Errorf("unknown operation: %d", r.Status)
	}
	c.PendingPolls, c.FailWith = 0, "quota exceeded"
	started, _ := c.Send(ctx, "Cloudflare", "POST", base+CloudflareList+"/items", auth, `[{"ip":"2.2.2.2","comment":"x"}]`)
	var answer struct {
		Result struct {
			OperationID string `json:"operation_id"`
		}
	}
	_ = json.Unmarshal([]byte(started.Body), &answer)
	if r, _ := c.Send(ctx, "Cloudflare", "GET", base+"bulk_operations/"+answer.Result.OperationID, auth, ""); !strings.Contains(r.Body, `"status":"failed"`) {
		t.Errorf("failed operation: %s", r.Body)
	}
	if got := c.Calls(); len(got) != 4 || got[0] != "PATCH /accounts/"+CloudflareAccount+"/rules/lists/"+CloudflareList+"/items" {
		t.Errorf("Calls() = %q", got)
	}
	// As a contracts.HTTPClient, with and without a body.
	request, _ := http.NewRequest("GET", base+CloudflareList+"/items?per_page=500", nil)
	request.Header.Set("Authorization", "Bearer "+CloudflareToken)
	response, err := c.Do(request)
	if err != nil || response.StatusCode != 200 || response.Header.Get("Content-Type") != "application/json" {
		t.Errorf("Do = %v, %v", response, err)
	}
}

func TestReversingSecretBoxSealsReversedAndOpensOnlyItsOwn(t *testing.T) {
	box := ReversingSecretBox{}
	sealed, _ := box.Seal(t.Context(), "token")
	if sealed != "sealed:nekot" {
		t.Fatalf("Seal() = %q", sealed)
	}
	if opened, err := box.Open(t.Context(), sealed); opened != "token" || err != nil {
		t.Errorf("Open() = %q, %v", opened, err)
	}
	if _, err := box.Open(t.Context(), "plain"); !errors.Is(err, settings.ErrUnreadableSecret) {
		t.Errorf("Open(plain) error = %v", err)
	}
}
