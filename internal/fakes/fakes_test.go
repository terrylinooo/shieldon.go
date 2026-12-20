package fakes

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/contracts"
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
