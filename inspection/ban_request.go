package inspection

const (
	// MaxBanAfter is the most requests a ban may wait for.
	MaxBanAfter = 100
	// MaxBanWithin is the longest window those requests may be counted
	// in: a day.
	MaxBanWithin = 86400
)

// BanRequest is the ban a deny verdict asks for (Deny with a ban): the
// Firewall stores it through rules.RequestedBans, so the stage that asks
// stays free of side effects and the panel's dry run may run it. A stage
// that asks for bans says so in its description (StageDescription.Bans).
//
// A ban may wait for more than one such request (WaitingFor): with After
// above 1, RequestedBans counts the requests that asked for it, by client
// and reason, and stores the ban once After of them came within Within
// seconds or so. Each of them is denied all the same.
//
// Build one with BanFor or BanForGood. Its zero value is a ban for good at
// the first request.
type BanRequest struct {
	seconds int64 // 0: for good
	after   int   // 0 is read as 1
	within  int   // 0 when after is 1
}

// BanForGood returns a ban that never ends, stored at the first request.
func BanForGood() BanRequest { return BanRequest{after: 1} }

// BanFor returns a ban of seconds, stored at the first request. It returns
// an error wrapping ErrInvalidArgument when seconds is not between 1 and
// MaxBanSeconds.
func BanFor(seconds int64) (BanRequest, error) {
	if seconds < 1 || seconds > MaxBanSeconds {
		return BanRequest{}, invalid("A ban must last between 1 and %d seconds (null for good), %d given.", MaxBanSeconds, seconds)
	}
	return BanRequest{seconds: seconds, after: 1}, nil
}

// WaitingFor returns this ban, stored only at the after-th request asking
// for it within within seconds (within is not kept when after is 1). It
// returns an error wrapping ErrInvalidArgument when after or within is out
// of range.
func (b BanRequest) WaitingFor(after, within int) (BanRequest, error) {
	if after < 1 || after > MaxBanAfter {
		return BanRequest{}, invalid("A ban may wait for between 1 and %d requests, %d given.", MaxBanAfter, after)
	}
	if after > 1 && (within < 1 || within > MaxBanWithin) {
		return BanRequest{}, invalid("A ban that waits for %d requests needs a window of between 1 and %d seconds, %d given.", after, MaxBanWithin, within)
	}
	if after == 1 {
		within = 0
	}
	return BanRequest{seconds: b.seconds, after: after, within: within}, nil
}

// Seconds returns how long the ban lasts, and false for a ban for good.
func (b BanRequest) Seconds() (int64, bool) { return b.seconds, b.seconds > 0 }

// After returns how many requests asking for the ban, within Within
// seconds, it waits for; 1 bans at the first.
func (b BanRequest) After() int { return max(b.after, 1) }

// Within returns the window the requests are counted in, and false when
// After is 1.
func (b BanRequest) Within() (int, bool) { return b.within, b.within > 0 }
