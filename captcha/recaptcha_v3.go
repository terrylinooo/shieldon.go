package captcha

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/inspection"
)

// ReCaptchaV3Options are the options of reCAPTCHA v3.
type ReCaptchaV3Options struct {
	// MinScore is the lowest score that passes, from 0 to 1.
	MinScore float64
	// Action is the action the token must be made for: letters, digits,
	// "_" and "/", up to 100 characters.
	Action string
}

// DefaultReCaptchaV3Options returns PHP's defaults: a score of 0.5 and the
// action "shieldon_challenge".
func DefaultReCaptchaV3Options() ReCaptchaV3Options {
	return ReCaptchaV3Options{MinScore: 0.5, Action: "shieldon_challenge"}
}

var actionPattern = regexp.MustCompile(`^[A-Za-z0-9_/]{1,100}\z`)

// ReCaptchaV3 is Google reCAPTCHA v3 (PHP ReCaptchaV3): no puzzle, Google
// scores the visitor from 0.0 (a bot) to 1.0 (a person) when they submit
// the form.
//
// A token passes when Google confirms it, it was made for the action and
// its score is at least the minimum. A visitor scored below the threshold
// has no puzzle to fall back on and stays challenged; prefer reCAPTCHA v2
// or Turnstile when that matters. The Content-Security-Policy needs the
// same sources as reCAPTCHA v2, and the page's nonce for the inline script.
type ReCaptchaV3 struct {
	siteKey      string
	minScore     float64
	action       string
	verification siteVerification
}

var _ Captcha = (*ReCaptchaV3)(nil)

// NewReCaptchaV3 returns reCAPTCHA v3 with the site's keys. It returns an
// error wrapping ErrInvalidArgument when a key is empty, the score is
// outside 0 to 1 or the action is not made of letters, digits, "_" and
// "/".
func NewReCaptchaV3(poster contracts.FormPoster, siteKey, secretKey string, options ReCaptchaV3Options) (*ReCaptchaV3, error) {
	if err := checkSiteKey(siteKey); err != nil {
		return nil, err
	}
	if options.MinScore < 0.0 || options.MinScore > 1.0 {
		return nil, invalid("The reCAPTCHA v3 score must be between 0 and 1, %s given.", strconv.FormatFloat(options.MinScore, 'f', -1, 64))
	}
	if !actionPattern.MatchString(options.Action) {
		return nil, invalid(`The reCAPTCHA v3 action may only contain letters, digits, "_" and "/".`)
	}
	verification, err := newSiteVerification(poster, ReCaptchaVerifyURL, secretKey, ReCaptchaField)
	if err != nil {
		return nil, err
	}
	return &ReCaptchaV3{siteKey: siteKey, minScore: options.MinScore, action: options.Action, verification: verification}, nil
}

// recaptchaV3Script fills the hidden field with a fresh token when the
// form is submitted. %[1]s is the site key, %[2]s the action, both as
// JavaScript literals.
const recaptchaV3Script = `(function () {
    var field = document.getElementById('shieldon-recaptcha-token');
    var form = field.form;
    if (!form) { return; }
    form.addEventListener('submit', function (event) {
        // Without Google's script (blocked by a CSP or the network)
        // the form is sent as it is, and the empty token fails
        // visibly instead of leaving the button dead.
        if (field.value !== '' || typeof grecaptcha === 'undefined') { return; }
        event.preventDefault();
        grecaptcha.ready(function () {
            grecaptcha.execute(%[1]s, { action: %[2]s }).then(function (token) {
                field.value = token;
                form.submit();
            });
        });
    });
})();`

// Form returns a hidden field and a script that fills it with a fresh
// token when the form is submitted; tokens expire after two minutes, so it
// is not fetched when the page loads. When Google's script did not load,
// the form is posted without a token and fails like a wrong answer. It
// returns an error when the site key is not valid UTF-8 (PHP's
// json_encode() throws).
func (c *ReCaptchaV3) Form(_ context.Context, _ *inspection.Visitor, options FormOptions) (string, error) {
	siteKey, err := jsString(c.siteKey)
	if err != nil {
		return "", err
	}
	// The action is letters, digits, "_" and "/": always valid.
	action, _ := jsString(c.action)
	nonce := nonceAttribute(options.Nonce)
	return fmt.Sprintf(
		`<input type="hidden" id="shieldon-recaptcha-token" name="%s" value="">`+
			`<script src="https://www.google.com/recaptcha/api.js?render=%s&amp;hl=%s"%s></script>`+
			`<script%s>%s</script>%s`,
		ReCaptchaField,
		escape(rawURLEncode(c.siteKey)),
		escape(rawURLEncode(options.Language())),
		nonce,
		nonce,
		fmt.Sprintf(recaptchaV3Script, siteKey, action),
		noscript(options),
	), nil
}

// Verify asks Google about the token, and checks its action and score.
func (c *ReCaptchaV3) Verify(ctx context.Context, visitor *inspection.Visitor, input url.Values) (bool, error) {
	answer, err := c.verification.confirm(ctx, visitor, input)
	if answer == nil {
		return false, err
	}
	action, _ := answer["action"].(string)
	score, isNumber := answer["score"].(float64)
	return action == c.action && isNumber && score >= c.minScore, nil
}
