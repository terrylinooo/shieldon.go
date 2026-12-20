package checks_test

import (
	"context"
	"testing"

	"github.com/terrylinooo/shieldon.go/inspection"
)

type params = inspection.VisitorParams

func visitor(t *testing.T, p params) *inspection.Visitor {
	t.Helper()
	v, err := inspection.NewVisitor(p)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func ip(t *testing.T, address string) *inspection.Visitor {
	t.Helper()
	return visitor(t, params{IP: address})
}

func inspect(t *testing.T, stage inspection.Stage, v *inspection.Visitor) *inspection.Verdict {
	t.Helper()
	verdict, err := stage.Inspect(context.Background(), v)
	if err != nil {
		t.Fatal(err)
	}
	return verdict
}

// must returns the value of a constructor, failing the test on its error.
func must[T any](t *testing.T) func(T, error) T {
	return func(value T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
}

func ptr[T any](v T) *T { return &v }
