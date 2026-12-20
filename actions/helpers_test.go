package actions_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/edge"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/rules"
)

// must returns v, or fails the test (by a panic) on an error.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func visitor(t *testing.T, ip, session string) *inspection.Visitor {
	t.Helper()
	return must(inspection.NewVisitor(inspection.VisitorParams{IP: ip, SessionID: session}))
}

func action(t *testing.T, f *shieldon.Firewall, v *inspection.Visitor) enums.Action {
	t.Helper()
	return must(f.Inspect(t.Context(), v)).Action()
}

func save(t *testing.T, repo rules.RuleRepository, rule rules.Rule, err error) rules.Rule {
	t.Helper()
	rule = must(rule, err)
	if err := repo.Save(t.Context(), rule); err != nil {
		t.Fatal(err)
	}
	return rule
}

func find(t *testing.T, repo rules.RuleRepository, ip string) *rules.Rule {
	t.Helper()
	return must(repo.Find(t.Context(), ip))
}

// layout is Pipelines::layout() of PHP's tests: the configured stages,
// then every built-in.
func layout(t *testing.T, configured ...inspection.DescribedStage) *pipeline.Layout {
	t.Helper()
	entry := func(stage inspection.DescribedStage) pipeline.Entry {
		return pipeline.Entry{Stage: inspection.Describe(stage), Source: enums.StageSourceBuiltin, Enabled: true, TypeName: inspection.TypeName(stage)}
	}
	var conf, builtins []pipeline.Entry
	for _, stage := range configured {
		conf = append(conf, entry(stage))
	}
	for _, stage := range pipeline.BuiltinStages() {
		builtins = append(builtins, entry(stage))
	}
	return must(pipeline.Arrange(conf, builtins, nil, pipeline.Stored{}))
}

// fakeEdge is an edge firewall in memory (PHP FakeEdge): keeps its
// entries, counts the batches, and can fail on a given Apply call or on
// Read.
type fakeEdge struct {
	order       []string
	entries     map[string]edge.Entry
	batches     int
	failOnApply int
	failOnRead  error
}

func newFakeEdge(t *testing.T, seed ...string) *fakeEdge {
	f := &fakeEdge{entries: map[string]edge.Entry{}}
	for _, r := range seed {
		f.put(must(edge.NewEntry(r, "", time.Time{})))
	}
	return f
}

func (f *fakeEdge) put(e edge.Entry) {
	if _, ok := f.entries[e.CIDR()]; !ok {
		f.order = append(f.order, e.CIDR())
	}
	f.entries[e.CIDR()] = e
}

func (f *fakeEdge) cidrs() []string {
	out := []string{}
	for _, cidr := range f.order {
		if _, ok := f.entries[cidr]; ok {
			out = append(out, cidr)
		}
	}
	return out
}

func (f *fakeEdge) Provider() string                          { return "Fake" }
func (f *fakeEdge) BatchSize() int                            { return 1 }
func (f *fakeEdge) Normalize(e edge.Entry) (edge.Entry, bool) { return e, true }

func (f *fakeEdge) Read(context.Context) (edge.Set, error) {
	if f.failOnRead != nil {
		return edge.Set{}, f.failOnRead
	}
	var list []edge.Entry
	for _, cidr := range f.cidrs() {
		list = append(list, f.entries[cidr])
	}
	return edge.NewSet(list, nil, nil, nil), nil
}

func (f *fakeEdge) Apply(_ context.Context, current edge.Set, add, remove []edge.Entry) (edge.Set, error) {
	f.batches++
	if f.failOnApply == f.batches {
		return edge.Set{}, errors.New("apply failed")
	}
	for _, e := range remove {
		delete(f.entries, e.CIDR())
		f.order = slices.DeleteFunc(f.order, func(c string) bool { return c == e.CIDR() })
	}
	for _, e := range add {
		f.put(e)
	}
	return current.With(add, remove, nil), nil
}

// failingDispatcher fails every dispatch.
type failingDispatcher struct{}

func (failingDispatcher) Dispatch(context.Context, any) error { return errors.New("listener failed") }

// logRecorder collects what a *slog.Logger writes.
type logRecorder struct{ strings.Builder }

func (r *logRecorder) logger() *slog.Logger {
	return slog.New(slog.NewTextHandler(&r.Builder, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func (r *logRecorder) has(s string) bool { return strings.Contains(r.String(), s) }
