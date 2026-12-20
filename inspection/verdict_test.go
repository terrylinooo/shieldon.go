package inspection_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
)

// Go: Verdict and BanRequest have no test file of their own in PHP; these
// cover what the stage tests lean on.
func TestVerdictConstructors(t *testing.T) {
	undecided := inspection.Undecided()
	if !undecided.Undecided() || !undecided.IsAllowed() || undecided.Reason() != "" || undecided.Ban() != nil || len(undecided.Context()) != 0 {
		t.Fatal("undecided")
	}
	allow := inspection.Allow(enums.ReasonIPAllowed, "10.0.0.0/8")
	if allow.Undecided() || !allow.IsAllowed() || allow.Reason() != enums.ReasonIPAllowed || allow.Detail() != "10.0.0.0/8" {
		t.Fatal("allow")
	}
	facts := map[string]any{inspection.ContextRetryAfter: 5, "limit": 3}
	challenge := inspection.Challenge(enums.ReasonSecondlyLimit, "", facts)
	facts["limit"] = 99
	if challenge.Action() != enums.ActionChallenge || challenge.IsAllowed() || challenge.Context()["limit"] != 3 {
		t.Fatal("challenge keeps its own context")
	}
	queue := inspection.Queue(enums.ReasonOnlineLimitReached, map[string]any{inspection.ContextPosition: 2})
	if queue.Action() != enums.ActionQueue || queue.Detail() != "" {
		t.Fatal("queue")
	}
	if got := queue.VisibleContext(); !reflect.DeepEqual(got, map[string]any{inspection.ContextPosition: 2}) {
		t.Fatalf("%v", got)
	}
	if !reflect.DeepEqual(inspection.VisibleContextKeys(), []string{"retry_after", "position"}) {
		t.Fatal("visible keys")
	}
}

func TestVerdictDenyCarriesACopyOfItsBan(t *testing.T) {
	ban, err := inspection.BanFor(60)
	if err != nil {
		t.Fatal(err)
	}
	deny := inspection.Deny(enums.ReasonHoneypot, "/trap", nil, &ban)
	ban, _ = inspection.BanFor(120)
	got := deny.Ban()
	if seconds, ok := got.Seconds(); !ok || seconds != 60 {
		t.Fatal("deny keeps its own ban")
	}
	if inspection.Deny(enums.ReasonIPDenied, "", nil, nil).Ban() != nil {
		t.Fatal("ban without one")
	}
	if _, ok := deny.ContextValue("anything"); ok || len(deny.Context()) != 0 {
		t.Fatal("empty context")
	}
}

func TestVerdictWithContextMergesOverItsOwn(t *testing.T) {
	first := inspection.Challenge(enums.ReasonSecondlyLimit, "d", map[string]any{"retry_after": 1, "limit": 2})
	second := first.WithContext(map[string]any{"retry_after": 30})
	if !reflect.DeepEqual(second.Context(), map[string]any{"retry_after": 30, "limit": 2}) || second.Detail() != "d" {
		t.Fatalf("%v", second.Context())
	}
	if value, _ := first.ContextValue("retry_after"); value != 1 {
		t.Fatal("WithContext changed the original")
	}
	if got := inspection.Allow("", "").WithContext(map[string]any{"a": "b"}).Context(); !reflect.DeepEqual(got, map[string]any{"a": "b"}) {
		t.Fatalf("%v", got)
	}
}

func TestBanRequestBounds(t *testing.T) {
	forGood := inspection.BanForGood()
	if _, ok := forGood.Seconds(); ok || forGood.After() != 1 {
		t.Fatal("for good")
	}
	if _, ok := forGood.Within(); ok {
		t.Fatal("within for good")
	}
	var zero inspection.BanRequest
	if zero.After() != 1 {
		t.Fatal("zero value")
	}
	for _, seconds := range []int64{0, -1, inspection.MaxBanSeconds + 1} {
		_, err := inspection.BanFor(seconds)
		if !errors.Is(err, inspection.ErrInvalidArgument) {
			t.Fatalf("%d: %v", seconds, err)
		}
	}
	_, err := inspection.BanFor(0)
	if err.Error() != "A ban must last between 1 and 3153600000 seconds (null for good), 0 given." {
		t.Fatal(err)
	}
	ban, err := inspection.BanFor(inspection.MaxBanSeconds)
	if err != nil {
		t.Fatal(err)
	}
	waiting, err := ban.WaitingFor(3, 600)
	if err != nil {
		t.Fatal(err)
	}
	within, ok := waiting.Within()
	seconds, _ := waiting.Seconds()
	if waiting.After() != 3 || !ok || within != 600 || seconds != inspection.MaxBanSeconds {
		t.Fatalf("%+v", waiting)
	}
	once, err := ban.WaitingFor(1, 600)
	if _, ok := once.Within(); err != nil || ok || once.After() != 1 {
		t.Fatal("within is dropped for one request")
	}
	for _, c := range []struct {
		after, within int
		message       string
	}{
		{0, 600, "A ban may wait for between 1 and 100 requests, 0 given."},
		{101, 600, "A ban may wait for between 1 and 100 requests, 101 given."},
		{2, 0, "A ban that waits for 2 requests needs a window of between 1 and 86400 seconds, 0 given."},
		{2, 86401, "A ban that waits for 2 requests needs a window of between 1 and 86400 seconds, 86401 given."},
	} {
		_, err := ban.WaitingFor(c.after, c.within)
		if !errors.Is(err, inspection.ErrInvalidArgument) || err.Error() != c.message {
			t.Errorf("%d/%d: %v", c.after, c.within, err)
		}
	}
}

type fixedStage struct {
	verdict *inspection.Verdict
	err     error
	calls   *int
}

func (s fixedStage) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	*s.calls++
	return s.verdict, s.err
}

type resettableStage struct {
	fixedStage
	resets *int
	err    error
}

func (s resettableStage) Reset(context.Context, *inspection.Visitor) error {
	*s.resets++
	return s.err
}

func TestInspectionPipelineStopsAtTheFirstVerdict(t *testing.T) {
	ctx := context.Background()
	visitor := newVisitor(t, inspection.VisitorParams{IP: "203.0.113.7"})
	calls := 0
	deny := inspection.Deny(enums.ReasonIPDenied, "", nil, nil)
	pipeline := inspection.NewInspectionPipeline(
		fixedStage{calls: &calls},
		fixedStage{verdict: deny, calls: &calls},
		fixedStage{verdict: inspection.Allow("", ""), calls: &calls},
	)
	verdict, err := pipeline.Inspect(ctx, visitor)
	if err != nil || verdict != deny || calls != 2 || len(pipeline.Stages()) != 3 {
		t.Fatalf("%v %v %d", verdict, err, calls)
	}
	verdict, err = inspection.NewInspectionPipeline(fixedStage{calls: &calls}).Inspect(ctx, visitor)
	if err != nil || !verdict.Undecided() {
		t.Fatal("undecided")
	}
	failure := errors.New("store down")
	if _, err := inspection.NewInspectionPipeline(fixedStage{err: failure, calls: &calls}).Inspect(ctx, visitor); err != failure {
		t.Fatal(err)
	}
}

func TestInspectionPipelineResetsOnlyResettableStages(t *testing.T) {
	ctx := context.Background()
	visitor := newVisitor(t, inspection.VisitorParams{IP: "203.0.113.7"})
	calls, resets := 0, 0
	plain := fixedStage{calls: &calls}
	pipeline := inspection.NewInspectionPipeline(plain, resettableStage{fixedStage: plain, resets: &resets}, resettableStage{fixedStage: plain, resets: &resets})
	if err := pipeline.Reset(ctx, visitor); err != nil || resets != 2 {
		t.Fatalf("%v %d", err, resets)
	}
	failure := errors.New("store down")
	resets = 0
	pipeline = inspection.NewInspectionPipeline(resettableStage{fixedStage: plain, resets: &resets, err: failure}, resettableStage{fixedStage: plain, resets: &resets})
	if err := pipeline.Reset(ctx, visitor); err != failure || resets != 1 {
		t.Fatalf("%v %d", err, resets)
	}
}
