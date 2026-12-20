package captcha

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
)

func mustContain(t *testing.T, html string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in\n%s", want, html)
		}
	}
}

func mustNotContain(t *testing.T, html string, unwanted ...string) {
	t.Helper()
	for _, s := range unwanted {
		if strings.Contains(html, s) {
			t.Errorf("unexpected %q in\n%s", s, html)
		}
	}
}

// PHP ReCaptchaTest: "renders the reCAPTCHA v2 widget in the visitor language"
func TestRendersTheReCaptchaV2WidgetInTheVisitorLanguage(t *testing.T) {
	c, err := NewReCaptcha(fakes.NewFormPoster(), `site"key`, "secret")
	if err != nil {
		t.Fatal(err)
	}
	html := mustForm(t, c, visitor(t, "2001:DB8::1"), FormOptions{Locale: "zh_TW", Nonce: "n0nce"})

	mustContain(t, html,
		`<div class="g-recaptcha" data-sitekey="site&quot;key"></div>`,
		`src="https://www.google.com/recaptcha/api.js?hl=zh-TW" async defer nonce="n0nce"`,
		`<noscript>`,
	)
}

// PHP ReCaptchaTest: "renders the reCAPTCHA v3 token script with safe literals"
func TestRendersTheReCaptchaV3TokenScriptWithSafeLiterals(t *testing.T) {
	options := DefaultReCaptchaV3Options()
	options.Action = "login/check"
	c, err := NewReCaptchaV3(fakes.NewFormPoster(), "</script>", "secret", options)
	if err != nil {
		t.Fatal(err)
	}
	html := mustForm(t, c, visitor(t, "2001:DB8::1"), FormOptions{Locale: "ja"})

	mustContain(t, html,
		`name="g-recaptcha-response"`,
		`api.js?render=%3C%2Fscript%3E&amp;hl=ja"`,
		`grecaptcha.execute("\u003C\/script\u003E", { action: "login\/check" })`,
		`typeof grecaptcha === 'undefined'`,
	)
	mustNotContain(t, html, "nonce=")
}

// Go: a site key that is not UTF-8 cannot be a JavaScript literal (PHP's
// json_encode() throws).
func TestReCaptchaV3RefusesASiteKeyThatIsNotUTF8(t *testing.T) {
	c, err := NewReCaptchaV3(fakes.NewFormPoster(), "\xff", "secret", DefaultReCaptchaV3Options())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Form(ctx, visitor(t, "192.0.2.1"), FormOptions{}); err == nil {
		t.Fatal("no error")
	}
}

// PHP ReCaptchaTest: "waits for the visitor on every page, so a failed try
// cannot loop"
func TestReCaptchaV3WaitsForTheVisitorOnEveryPage(t *testing.T) {
	// The reCAPTCHA v3 script only asks Google for a token when the visitor
	// sends the form; it never sends the form by itself, so the page after a
	// failed try (Retry) needs nothing different.
	c, err := NewReCaptchaV3(fakes.NewFormPoster(), "key", "secret", DefaultReCaptchaV3Options())
	if err != nil {
		t.Fatal(err)
	}
	v := visitor(t, "2001:DB8::1")
	html := mustForm(t, c, v, FormOptions{Locale: "en"})

	if mustForm(t, c, v, FormOptions{Locale: "en", Retry: true}) != html {
		t.Error("the retry page differs")
	}
	if strings.Count(html, "form.submit()") != 1 || strings.Index(html, "form.addEventListener('submit'") > strings.Index(html, "form.submit()") {
		t.Error("the form is not sent from the submit handler only")
	}
}

// PHP ReCaptchaTest: "renders the Turnstile widget"
func TestRendersTheTurnstileWidget(t *testing.T) {
	c, err := NewTurnstile(fakes.NewFormPoster(), "key", "secret")
	if err != nil {
		t.Fatal(err)
	}
	html := mustForm(t, c, visitor(t, "2001:DB8::1"), FormOptions{Locale: "zh-TW", Nonce: "abc"})

	mustContain(t, html,
		`<div class="cf-turnstile" data-sitekey="key" data-language="zh-tw"></div>`,
		`src="https://challenges.cloudflare.com/turnstile/v0/api.js" async defer nonce="abc"`,
	)
}

// PHP ReCaptchaTest: "falls back to English for a malformed locale"
func TestFallsBackToEnglishForAMalformedLocale(t *testing.T) {
	for locale, want := range map[string]string{`"><script>`: "en", "zh_Hant_TW": "zh-Hant-TW", "": "en"} {
		if got := (FormOptions{Locale: locale}).Language(); got != want {
			t.Errorf("%q: %q, want %q", locale, got, want)
		}
	}
}

type providerCase struct {
	name  string
	make  func(contracts.FormPoster, string, string) (Captcha, error)
	field string
	url   string
}

var providers = []providerCase{
	{"reCAPTCHA v2", func(p contracts.FormPoster, site, secret string) (Captcha, error) {
		return NewReCaptcha(p, site, secret)
	}, "g-recaptcha-response", "https://www.google.com/recaptcha/api/siteverify"},
	{"Turnstile", func(p contracts.FormPoster, site, secret string) (Captcha, error) {
		return NewTurnstile(p, site, secret)
	}, "cf-turnstile-response", "https://challenges.cloudflare.com/turnstile/v0/siteverify"},
}

// PHP ReCaptchaTest: "verifies the token with the provider"
func TestVerifiesTheTokenWithTheProvider(t *testing.T) {
	for _, p := range providers {
		t.Run(p.name, func(t *testing.T) {
			poster := fakes.NewFormPoster()
			c, err := p.make(poster, "key", "secret")
			if err != nil {
				t.Fatal(err)
			}
			if !mustVerify(t, c, visitor(t, "2001:DB8::1"), map[string][]string{p.field: {"token"}}) {
				t.Error("refused")
			}
			want := []fakes.Post{{URL: p.url, Fields: map[string]string{"secret": "secret", "response": "token", "remoteip": "2001:db8::1"}}}
			if !reflect.DeepEqual(poster.Posts, want) {
				t.Errorf("posts %v", poster.Posts)
			}
		})
	}
}

// PHP ReCaptchaTest: "fails when the provider refuses the token or cannot
// be reached"
func TestFailsWhenTheProviderRefusesTheTokenOrCannotBeReached(t *testing.T) {
	for name, reply := range map[string]map[string]any{
		"refused":             {"success": false, "error-codes": []any{"invalid-input-response"}},
		"truthy but not true": {"success": "true"},
		"unreachable":         nil,
	} {
		t.Run(name, func(t *testing.T) {
			for _, p := range providers {
				poster := &fakes.FormPoster{Reply: reply}
				c, _ := p.make(poster, "key", "secret")
				ok, err := c.Verify(ctx, visitor(t, "2001:DB8::1"), map[string][]string{p.field: {"token"}})
				if ok {
					t.Errorf("%s passed", p.name)
				}
				if (reply == nil) != errors.Is(err, fakes.ErrUnreachable) {
					t.Errorf("%s: error %v", p.name, err)
				}
			}
		})
	}
}

// PHP ReCaptchaTest: "fails without asking the provider when the token is
// missing or oversized"
func TestFailsWithoutAskingTheProviderWhenTheTokenIsMissingOrOversized(t *testing.T) {
	for name, input := range map[string]map[string][]string{
		"empty":     {ReCaptchaField: {""}},
		"array":     {ReCaptchaField: {"token", "token"}},
		"oversized": {ReCaptchaField: {strings.Repeat("a", 4097)}},
		"missing":   {},
	} {
		t.Run(name, func(t *testing.T) {
			poster := fakes.NewFormPoster()
			c, _ := NewReCaptcha(poster, "key", "secret")
			if mustVerify(t, c, visitor(t, "2001:DB8::1"), input) || len(poster.Posts) != 0 {
				t.Error("asked the provider")
			}
		})
	}
}

// PHP ReCaptchaTest: "passes a reCAPTCHA v3 token only with the action and
// a high enough score"
func TestPassesAReCaptchaV3TokenOnlyWithTheActionAndAHighEnoughScore(t *testing.T) {
	for name, tc := range map[string]struct {
		reply  map[string]any
		passes bool
	}{
		"person":           {map[string]any{"success": true, "score": 0.9, "action": "shieldon_challenge"}, true},
		"at the threshold": {map[string]any{"success": true, "score": 0.5, "action": "shieldon_challenge"}, true},
		"whole score":      {map[string]any{"success": true, "score": 1.0, "action": "shieldon_challenge"}, true},
		"bot":              {map[string]any{"success": true, "score": 0.1, "action": "shieldon_challenge"}, false},
		"other action":     {map[string]any{"success": true, "score": 0.9, "action": "login"}, false},
		"no score":         {map[string]any{"success": true, "action": "shieldon_challenge"}, false},
		"text score":       {map[string]any{"success": true, "score": "0.9", "action": "shieldon_challenge"}, false},
		"refused":          {map[string]any{"success": false, "score": 0.9, "action": "shieldon_challenge"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			options := DefaultReCaptchaV3Options()
			options.MinScore = 0.5
			c, _ := NewReCaptchaV3(&fakes.FormPoster{Reply: tc.reply}, "key", "secret", options)
			if got := mustVerify(t, c, visitor(t, "2001:DB8::1"), map[string][]string{ReCaptchaField: {"token"}}); got != tc.passes {
				t.Errorf("passes %v", got)
			}
		})
	}
	// An unreachable provider is a failure with its error.
	c, _ := NewReCaptchaV3(&fakes.FormPoster{}, "key", "secret", DefaultReCaptchaV3Options())
	if ok, err := c.Verify(ctx, visitor(t, "2001:DB8::1"), map[string][]string{ReCaptchaField: {"token"}}); ok || !errors.Is(err, fakes.ErrUnreachable) {
		t.Errorf("unreachable: %v, %v", ok, err)
	}
}

// PHP ReCaptchaTest: "rejects empty keys and bad reCAPTCHA v3 options"
func TestRejectsEmptyKeysAndBadReCaptchaV3Options(t *testing.T) {
	poster := fakes.NewFormPoster()
	withScore := DefaultReCaptchaV3Options()
	withScore.MinScore = 1.5
	withAction := DefaultReCaptchaV3Options()
	withAction.Action = "a-b"
	for name, tc := range map[string]struct {
		make    func() error
		message string
	}{
		"v2 site key":        {func() error { _, err := NewReCaptcha(poster, " ", "secret"); return err }, "The CAPTCHA site key must not be empty."},
		"v2 secret":          {func() error { _, err := NewReCaptcha(poster, "key", ""); return err }, "The CAPTCHA secret key must not be empty."},
		"Turnstile site key": {func() error { _, err := NewTurnstile(poster, "", "secret"); return err }, "The CAPTCHA site key must not be empty."},
		"Turnstile secret":   {func() error { _, err := NewTurnstile(poster, "key", " "); return err }, "The CAPTCHA secret key must not be empty."},
		"v3 site key":        {func() error { _, err := NewReCaptchaV3(poster, "", "secret", DefaultReCaptchaV3Options()); return err }, "The CAPTCHA site key must not be empty."},
		"v3 secret":          {func() error { _, err := NewReCaptchaV3(poster, "key", "\t", DefaultReCaptchaV3Options()); return err }, "The CAPTCHA secret key must not be empty."},
		"v3 score":           {func() error { _, err := NewReCaptchaV3(poster, "key", "secret", withScore); return err }, "The reCAPTCHA v3 score must be between 0 and 1, 1.5 given."},
		"v3 action":          {func() error { _, err := NewReCaptchaV3(poster, "key", "secret", withAction); return err }, `The reCAPTCHA v3 action may only contain letters, digits, "_" and "/".`},
	} {
		t.Run(name, func(t *testing.T) { wantInvalid(t, tc.make(), tc.message) })
	}
}
