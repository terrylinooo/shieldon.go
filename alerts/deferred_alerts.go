package alerts

import (
	"context"
	"sync"

	"github.com/terrylinooo/shieldon.go/dispatch"
)

// DeferredAlerts holds the ban events of a request and sends their alerts
// when Send is called, so the visitor does not wait for the channels (PHP
// DeferredAlerts).
//
// Build one per process and register its Listeners, instead of
// SendBanAlerts', on the dispatcher the firewall uses. PHP builds one per
// request; in Go the listeners are registered once, so the events are kept
// per request through the context instead:
//
//	ctx := deferred.Begin(r.Context()) // before the firewall runs
//	next.ServeHTTP(w, r.WithContext(ctx))
//	deferred.Send(ctx) // once the response is out
//
// Hold keeps an event in the request's own bucket, which Begin put on ctx,
// and Send(ctx) sends that bucket only, so one request never waits for the
// alerts of another. An event dispatched with a ctx that carries no bucket
// (Begin was not called) goes to a bucket shared by the whole process,
// which Send with such a ctx sends: every such request's pending events
// then go out together. That bucket lives as long as the process, so code
// that holds events in it (a command, a job) must Send them; serving HTTP,
// always Begin, as the middleware does for every request it inspects.
//
// The middleware (package middleware) calls Begin and Send around each
// request, and flushes the response before a Send with alerts pending;
// without it, call them yourself around the handler, after the response
// reached the client (http.NewResponseController(w).Flush()). Send ignores ctx's cancellation (see
// SendBanAlerts), so r.Context() is fine even after the client hung up.
// Events not sent are lost when their bucket is dropped. Like
// SendBanAlerts, it never fails. It is safe for concurrent use.
type DeferredAlerts struct {
	alerts *SendBanAlerts
	shared bucket
}

// bucket is a list of held events.
type bucket struct {
	mu      sync.Mutex
	pending []any
}

func (b *bucket) add(event any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pending = append(b.pending, event)
}

func (b *bucket) take() []any {
	b.mu.Lock()
	defer b.mu.Unlock()
	pending := b.pending
	b.pending = nil
	return pending
}

// bucketKey keys a request's bucket on its context, per DeferredAlerts.
type bucketKey struct{ owner *DeferredAlerts }

// NewDeferredAlerts returns a holder sending through alerts.
func NewDeferredAlerts(alerts *SendBanAlerts) *DeferredAlerts {
	return &DeferredAlerts{alerts: alerts}
}

// Begin returns ctx carrying a bucket of its own for the events of one
// request. Dispatch the request's events with it (or a context derived
// from it), then call Send with it.
func (d *DeferredAlerts) Begin(ctx context.Context) context.Context {
	return context.WithValue(ctx, bucketKey{d}, &bucket{})
}

func (d *DeferredAlerts) bucketOf(ctx context.Context) *bucket {
	if b, ok := ctx.Value(bucketKey{d}).(*bucket); ok {
		return b
	}
	return &d.shared
}

// Hold keeps event for Send (PHP __invoke), in ctx's bucket.
func (d *DeferredAlerts) Hold(ctx context.Context, event any) {
	d.bucketOf(ctx).add(event)
}

// Pending reports how many events ctx's bucket holds for Send. The
// middleware reads it to flush the response before a Send that has work
// to do (Go only: PHP calls fastcgi_finish_request() unconditionally).
func (d *DeferredAlerts) Pending(ctx context.Context) int {
	b := d.bucketOf(ctx)
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.pending)
}

// Send sends the alerts of the events kept so far in ctx's bucket, in the
// order they came, and forgets them, so a second call sends nothing twice.
// ctx's cancellation is ignored, its values kept.
func (d *DeferredAlerts) Send(ctx context.Context) {
	pending := d.bucketOf(ctx).take()
	ctx = context.WithoutCancel(ctx)
	for _, event := range pending {
		d.alerts.Handle(ctx, event)
	}
}

// Listeners returns this holder for the events SendBanAlerts handles, for
// dispatch.New.
func (d *DeferredAlerts) Listeners() []dispatch.Listener {
	return banListeners(d.Hold)
}
