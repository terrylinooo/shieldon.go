package storeerr_test

import (
	"errors"
	"testing"

	"github.com/terrylinooo/shieldon.go/internal/storeerr"
)

func TestInvalidWrapsTheSentinel(t *testing.T) {
	err := storeerr.Invalid("bad %d", 7)
	if !errors.Is(err, storeerr.ErrInvalidArgument) || err.Error() != "bad 7" {
		t.Errorf("err = %v", err)
	}
}

func TestCheckTTL(t *testing.T) {
	if err := storeerr.CheckTTL(1); err != nil {
		t.Errorf("ttl 1: %v", err)
	}
	err := storeerr.CheckTTL(0)
	if !errors.Is(err, storeerr.ErrInvalidArgument) || err.Error() != "The TTL must be at least one second, 0 given." {
		t.Errorf("ttl 0: %v", err)
	}
}
