package captcha

import (
	"context"
	"fmt"
	"net/url"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

const (
	// TurnstileField is the form field Turnstile fills.
	TurnstileField = "cf-turnstile-response"
	// TurnstileVerifyURL is Cloudflare's siteverify endpoint.
	TurnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
)

// Turnstile is Cloudflare Turnstile (PHP Turnstile). It works on any site,
// proxied by Cloudflare or not.
//
// The page loads Cloudflare's script, so a Content-Security-Policy must
// allow https://challenges.cloudflare.com for scripts and frames.
type Turnstile struct {
	siteKey      string
	verification siteVerification
}

var _ Captcha = (*Turnstile)(nil)

// NewTurnstile returns Turnstile with the site's keys. It returns an error
// wrapping ErrInvalidArgument when a key is empty.
func NewTurnstile(poster contracts.FormPoster, siteKey, secretKey string) (*Turnstile, error) {
	if err := checkSiteKey(siteKey); err != nil {
		return nil, err
	}
	verification, err := newSiteVerification(poster, TurnstileVerifyURL, secretKey, TurnstileField)
	if err != nil {
		return nil, err
	}
	return &Turnstile{siteKey: siteKey, verification: verification}, nil
}

// Form returns the widget and Cloudflare's script, in the visitor's
// language.
func (c *Turnstile) Form(_ context.Context, _ *inspection.Visitor, options FormOptions) (string, error) {
	return fmt.Sprintf(
		`<div class="cf-turnstile" data-sitekey="%s" data-language="%s"></div>`+
			`<script src="https://challenges.cloudflare.com/turnstile/v0/api.js" async defer%s></script>%s`,
		escape(c.siteKey),
		escape(phpstr.Lower(options.Language())),
		nonceAttribute(options.Nonce),
		noscript(options),
	), nil
}

// Verify asks Cloudflare whether the token in the form is good.
func (c *Turnstile) Verify(ctx context.Context, visitor *inspection.Visitor, input url.Values) (bool, error) {
	answer, err := c.verification.confirm(ctx, visitor, input)
	return answer != nil, err
}
