package paging_test

import (
	"testing"

	"github.com/terrylinooo/shieldon.go/internal/paging"
)

func TestProblem(t *testing.T) {
	cases := []struct {
		limit, offset int
		want          string
	}{
		{1, 0, ""},
		{paging.MaxLimit, 5, ""},
		{0, 0, "The limit must be between 1 and 1000, 0 given."},
		{1001, 0, "The limit must be between 1 and 1000, 1001 given."},
		{10, -1, "The offset cannot be negative, -1 given."},
	}
	for _, c := range cases {
		if got := paging.Problem(c.limit, c.offset); got != c.want {
			t.Errorf("Problem(%d, %d) = %q, want %q", c.limit, c.offset, got, c.want)
		}
	}
}
