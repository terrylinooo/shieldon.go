package filters_test

import (
	"context"
	"testing"

	"github.com/terrylinooo/shieldon.go/inspection"
)

func visitor(t *testing.T, p inspection.VisitorParams) *inspection.Visitor {
	t.Helper()
	v, err := inspection.NewVisitor(p)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func ip(t *testing.T, address string) *inspection.Visitor {
	t.Helper()
	return visitor(t, inspection.VisitorParams{IP: address})
}

func inspect(t *testing.T, stage inspection.Stage, v *inspection.Visitor) *inspection.Verdict {
	t.Helper()
	verdict, err := stage.Inspect(context.Background(), v)
	if err != nil {
		t.Fatal(err)
	}
	return verdict
}

func reset(t *testing.T, stage inspection.Resettable, v *inspection.Visitor) {
	t.Helper()
	if err := stage.Reset(context.Background(), v); err != nil {
		t.Fatal(err)
	}
}

func ptr(n int) *int { return &n }
