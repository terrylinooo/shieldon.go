package actions

import (
	"context"
	"log/slog"
	"net/url"

	"github.com/terrylinooo/shieldon.go/captcha"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/rules"
)

// ResolveChallenge is a challenged visitor answering the CAPTCHA (PHP
// ResolveChallenge; 2.x: captchaResponse() and unban()).
//
// When the CAPTCHA is solved, the visitor's temporary ban is lifted and
// every inspection.Resettable stage forgets what it counted for them, so
// the next request goes through instead of tripping the same filter window
// again. A permanent ban is never lifted: such a visitor gets
// enums.ChallengeOutcomeDenied without the CAPTCHA being checked, which
// also spares the provider a request. It dispatches events.CaptchaPassed.
//
// Cost: one rule lookup, the CAPTCHA check, and on success one conditional
// delete and one counter delete per reset window.
type ResolveChallenge struct {
	rules    rules.RuleRepository
	pipeline *inspection.InspectionPipeline
	events   contracts.EventDispatcher
	logger   *slog.Logger
}

// NewResolveChallenge returns the action. events may be nil. logger, when
// not nil, gets why a CAPTCHA check failed (a provider that cannot be
// reached, a store that fails), at debug level; the answer is never
// logged.
func NewResolveChallenge(rules rules.RuleRepository, pipeline *inspection.InspectionPipeline, events contracts.EventDispatcher, logger *slog.Logger) *ResolveChallenge {
	return &ResolveChallenge{rules: rules, pipeline: pipeline, events: events, logger: logger}
}

// Resolve checks the posted form fields (the parsed request body of the
// challenge form) with the CAPTCHA. A failed check, whatever the reason,
// is enums.ChallengeOutcomeFailed; an error is returned only when a store
// or a listener fails.
func (a *ResolveChallenge) Resolve(ctx context.Context, visitor *inspection.Visitor, driver captcha.Captcha, input url.Values) (enums.ChallengeOutcome, error) {
	rule, err := a.rules.Find(ctx, visitor.IP())
	if err != nil {
		return "", err
	}
	if rule != nil && rule.Type() == enums.RuleTypeDeny {
		return enums.ChallengeOutcomeDenied, nil
	}
	ok, err := driver.Verify(ctx, visitor, input)
	if err != nil && a.logger != nil {
		a.logger.DebugContext(ctx, "Shieldon CAPTCHA check failed", "ip", visitor.IP(), "error", err.Error())
	}
	if !ok || err != nil {
		return enums.ChallengeOutcomeFailed, nil
	}
	// Lift only deletes a temporary ban that is still stored: a ban
	// escalated since Find stays, and the next request is denied.
	lifted, err := a.rules.Lift(ctx, visitor.IP())
	if err != nil {
		return "", err
	}
	if err := a.pipeline.Reset(ctx, visitor); err != nil {
		return "", err
	}
	return enums.ChallengeOutcomePassed, dispatch(ctx, a.events, &events.CaptchaPassed{Visitor: visitor, BanLifted: lifted})
}
