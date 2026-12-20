package enums

// ChallengeOutcome is what came of a visitor's answer to a challenge.
type ChallengeOutcome string

const (
	// ChallengeOutcomePassed: the CAPTCHA is solved; the temporary ban is
	// lifted and the counts start over.
	ChallengeOutcomePassed ChallengeOutcome = "passed"
	// ChallengeOutcomeFailed: the answer is wrong, expired or missing; the
	// visitor may try again.
	ChallengeOutcomeFailed ChallengeOutcome = "failed"
	// ChallengeOutcomeDenied: the visitor is banned for good; a CAPTCHA
	// cannot lift that.
	ChallengeOutcomeDenied ChallengeOutcome = "denied"
)

// ChallengeOutcomes returns every ChallengeOutcome in declaration order.
func ChallengeOutcomes() []ChallengeOutcome {
	return []ChallengeOutcome{ChallengeOutcomePassed, ChallengeOutcomeFailed, ChallengeOutcomeDenied}
}

// ParseChallengeOutcome returns the ChallengeOutcome whose value is s.
func ParseChallengeOutcome(s string) (ChallengeOutcome, bool) { return parse(s, ChallengeOutcomes()) }
