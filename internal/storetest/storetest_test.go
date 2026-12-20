package storetest

import (
	"errors"
	"fmt"
	"testing"
)

// recorder is a testing.TB that records failures instead of failing.
type recorder struct {
	testing.TB
	errors, fatals []string
}

func (r *recorder) Helper() {}
func (r *recorder) Errorf(format string, args ...any) {
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}
func (r *recorder) Fatalf(format string, args ...any) {
	r.fatals = append(r.fatals, fmt.Sprintf(format, args...))
}

func TestHelpersReportFailures(t *testing.T) {
	r := &recorder{}
	errBad := errors.New("bad")
	eq(r, "eq", 1, 2)
	want(r, "want", 1)(2, nil)
	if got := must[int](r)(7, errBad); got != 7 {
		t.Errorf("must returned %d", got)
	}
	fails(r, "fails", nil, errBad)
	if len(r.errors) != 3 || len(r.fatals) != 1 {
		t.Errorf("errors %q, fatals %q", r.errors, r.fatals)
	}
	quiet := &recorder{}
	eq(quiet, "eq", 1, 1)
	fails(quiet, "fails", fmt.Errorf("wrapped: %w", errBad), errBad)
	if len(quiet.errors)+len(quiet.fatals) != 0 {
		t.Errorf("passing checks reported %q %q", quiet.errors, quiet.fatals)
	}
}
