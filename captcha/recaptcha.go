package captcha

import (
	"context"
	"fmt"
	"net/url"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/inspection"
)

const (
	// ReCaptchaField is the form field reCAPTCHA (v2 and v3) fills.
	ReCaptchaField = "g-recaptcha-response"
	// ReCaptchaVerifyURL is Google's siteverify endpoint.
	ReCaptchaVerifyURL = "https://www.google.com/recaptcha/api/siteverify"
)

// ReCaptcha is Google reCAPTCHA v2, the "I'm not a robot" checkbox (PHP
// ReCaptcha).
//
// The page loads Google's script, so a Content-Security-Policy must allow
// https://www.google.com/recaptcha/ and https://www.gstatic.com/recaptcha/.
type ReCaptcha struct {
	siteKey      string
	verification siteVerification
}

var _ Captcha = (*ReCaptcha)(nil)

// NewReCaptcha returns reCAPTCHA v2 with the site's keys. It returns an
// error wrapping ErrInvalidArgument when a key is empty.
func NewReCaptcha(poster contracts.FormPoster, siteKey, secretKey string) (*ReCaptcha, error) {
	if err := checkSiteKey(siteKey); err != nil {
		return nil, err
	}
	verification, err := newSiteVerification(poster, ReCaptchaVerifyURL, secretKey, ReCaptchaField)
	if err != nil {
		return nil, err
	}
	return &ReCaptcha{siteKey: siteKey, verification: verification}, nil
}

// Form returns the widget and Google's script, in the visitor's language.
func (c *ReCaptcha) Form(_ context.Context, _ *inspection.Visitor, options FormOptions) (string, error) {
	return fmt.Sprintf(
		`<div class="g-recaptcha" data-sitekey="%s"></div>`+
			`<script src="https://www.google.com/recaptcha/api.js?hl=%s" async defer%s></script>%s`,
		escape(c.siteKey),
		escape(rawURLEncode(options.Language())),
		nonceAttribute(options.Nonce),
		noscript(options),
	), nil
}

// Verify asks Google whether the token in the form is good.
func (c *ReCaptcha) Verify(ctx context.Context, visitor *inspection.Visitor, input url.Values) (bool, error) {
	answer, err := c.verification.confirm(ctx, visitor, input)
	return answer != nil, err
}
