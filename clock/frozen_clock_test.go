package clock

import (
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/contracts"
)

var (
	_ contracts.Clock = System{}
	_ contracts.Clock = (*Frozen)(nil)
)

func TestStandsStillUntilMoved(t *testing.T) {
	c := NewFrozenAt(1_000)
	check := func(want int64) {
		t.Helper()
		if got := c.Now().Unix(); got != want {
			t.Fatalf("Now() = %d, want %d", got, want)
		}
	}
	check(1_000)
	if c.Now().Location() != time.UTC {
		t.Errorf("Now() is in %v, want UTC", c.Now().Location())
	}

	c.Advance(61 * time.Second)
	check(1_061)

	c.Advance(-time.Second)
	check(1_060)

	c.Set(time.Unix(5000, 0))
	check(5_000)

	c.SetUnix(42)
	check(42)
}

func TestReadsTheSystemTime(t *testing.T) {
	before := time.Now().Unix()
	got := System{}.Now().Unix()
	if got < before-1 || got > time.Now().Unix()+1 {
		t.Fatalf("System.Now() = %d, not within a second of %d", got, before)
	}
}

func TestTimestampsAreWholeSecondsInUTC(t *testing.T) {
	if got := At(1_700_000_000); got.Unix() != 1_700_000_000 || got.Location() != time.UTC {
		t.Errorf("At() = %v", got)
	}
	local := time.Date(2026, 1, 1, 2, 0, 0, 999_999_999, time.FixedZone("X", 3600))
	if got, want := Truncate(local), time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC); !got.Equal(want) || got.Location() != time.UTC || got.Nanosecond() != 0 {
		t.Errorf("Truncate() = %v, want %v", got, want)
	}
	if got := Nullable(nil); !got.IsZero() {
		t.Errorf("Nullable(nil) = %v, want the zero time", got)
	}
	zero := int64(0)
	if got := Nullable(&zero); got.IsZero() || got.Unix() != 0 {
		t.Errorf("Nullable(&0) = %v, want the Unix epoch", got)
	}
}
