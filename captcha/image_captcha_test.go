package captcha

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image/png"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/storage"
)

const imageCaptchaSecret = "an image captcha secret of 32 b."

type imageFixture struct {
	clock    *clock.Frozen
	counters *storage.InMemoryCounterStore
	captcha  *ImageCaptcha
}

// newImageFixture is PHP's beforeEach: a one-letter alphabet makes the
// answer known, AAAA.
func newImageFixture(t *testing.T) *imageFixture {
	t.Helper()
	f := &imageFixture{clock: clock.NewFrozenAt(1_728_000_000)}
	f.counters = storage.NewInMemoryCounterStore(f.clock)
	f.captcha = f.make(t, imageCaptchaSecret, f.clock)
	return f
}

func (f *imageFixture) make(t *testing.T, secret string, c *clock.Frozen) *ImageCaptcha {
	t.Helper()
	options := DefaultImageOptions()
	options.Length, options.TTL, options.Alphabet = 4, 600, "A"
	captcha, err := NewImageCaptcha(secret, f.counters, c, options)
	if err != nil {
		t.Fatal(err)
	}
	return captcha
}

func imageToken(html string) string {
	return submatch(`name="shieldon_captcha_token" value="([^"]+)"`, html)
}

func imageInput(answer, token string) map[string][]string {
	return map[string][]string{ImageAnswer: {answer}, ImageToken: {token}}
}

// PHP ImageCaptchaTest: "renders a labelled image and a signed token"
func TestImageCaptchaRendersALabelledImageAndASignedToken(t *testing.T) {
	f := newImageFixture(t)
	html := mustForm(t, f.captcha, visitor(t, "192.0.2.1"), FormOptions{})

	mustContain(t, html,
		`<label for="shieldon-captcha-answer">Type the characters shown in the image</label>`,
		`id="shieldon-captcha-answer" name="shieldon_captcha" type="text" dir="ltr"`,
		`alt="Distorted characters to type into the field below"`,
		`width="200" height="64"`,
	)
	if !regexp.MustCompile(`^[a-f0-9]{32}\.1728000600\.[\w-]{43}\.[\w-]{43}$`).MatchString(imageToken(html)) {
		t.Errorf("token %q", imageToken(html))
	}
	if strings.Contains(regexp.MustCompile(`src="[^"]*"`).ReplaceAllString(html, ""), "AAAA") {
		t.Error("the answer is in the page")
	}

	data, err := base64.StdEncoding.DecodeString(submatch(`src="data:image/png;base64,([^"]+)"`, html))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 200 || img.Bounds().Dy() != 64 {
		t.Errorf("image %v", img.Bounds())
	}
}

// PHP ImageCaptchaTest: "escapes the translated texts"
func TestImageCaptchaEscapesTheTranslatedTexts(t *testing.T) {
	f := newImageFixture(t)
	html := mustForm(t, f.captcha, visitor(t, "192.0.2.1"), FormOptions{Locale: "ja", Text: map[string]string{"image.label": `<b>"x"</b>`, "image.alt": "a&b"}})

	mustContain(t, html, "&lt;b&gt;&quot;x&quot;&lt;/b&gt;", `alt="a&amp;b"`)
}

// PHP ImageCaptchaTest: "accepts the right answer once, in any case and
// with spaces"
func TestImageCaptchaAcceptsTheRightAnswerOnceInAnyCaseAndWithSpaces(t *testing.T) {
	f := newImageFixture(t)
	v := visitor(t, "192.0.2.1")
	input := imageInput(" aa \tAA ", imageToken(mustForm(t, f.captcha, v, FormOptions{})))

	if !mustVerify(t, f.captcha, v, input) {
		t.Error("the right answer is refused")
	}
	if mustVerify(t, f.captcha, v, input) {
		t.Error("the token passed twice")
	}
}

// PHP ImageCaptchaTest: "spends the token on a wrong answer"
func TestImageCaptchaSpendsTheTokenOnAWrongAnswer(t *testing.T) {
	f := newImageFixture(t)
	v := visitor(t, "192.0.2.1")
	token := imageToken(mustForm(t, f.captcha, v, FormOptions{}))

	if mustVerify(t, f.captcha, v, imageInput("AAAB", token)) || mustVerify(t, f.captcha, v, imageInput("AAAA", token)) {
		t.Error("passed")
	}
}

// PHP ImageCaptchaTest: "refuses a token issued to another IP address
// without spending it"
func TestImageCaptchaRefusesATokenIssuedToAnotherIPAddressWithoutSpendingIt(t *testing.T) {
	f := newImageFixture(t)
	v := visitor(t, "192.0.2.1")
	input := imageInput("AAAA", imageToken(mustForm(t, f.captcha, v, FormOptions{})))

	if mustVerify(t, f.captcha, visitor(t, "192.0.2.2"), input) {
		t.Error("another address passed")
	}
	if !mustVerify(t, f.captcha, v, input) {
		t.Error("the token was spent")
	}
}

// PHP ImageCaptchaTest: "refuses an expired token"
func TestImageCaptchaRefusesAnExpiredToken(t *testing.T) {
	f := newImageFixture(t)
	v := visitor(t, "192.0.2.1")
	token := imageToken(mustForm(t, f.captcha, v, FormOptions{}))
	f.clock.Advance(600 * time.Second)

	if mustVerify(t, f.captcha, v, imageInput("AAAA", token)) {
		t.Error("passed")
	}
}

// PHP ImageCaptchaTest: "allows a few seconds of clock skew between
// servers, no more"
func TestImageCaptchaAllowsAFewSecondsOfClockSkewBetweenServersNoMore(t *testing.T) {
	for name, tc := range map[string]struct {
		ahead  int64
		passes bool
	}{
		"the most skew allowed": {ImageClockSkew, true},
		"one second more":       {ImageClockSkew + 1, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newImageFixture(t)
			v := visitor(t, "192.0.2.1")
			// Issued by a server whose clock runs ahead of this one.
			other := f.make(t, imageCaptchaSecret, clock.NewFrozenAt(1_728_000_000+tc.ahead))
			token := imageToken(mustForm(t, other, v, FormOptions{}))

			if got := mustVerify(t, f.captcha, v, imageInput("AAAA", token)); got != tc.passes {
				t.Errorf("passes %v", got)
			}
		})
	}
}

// PHP ImageCaptchaTest: "refuses a token signed with another secret or
// tampered with"
func TestImageCaptchaRefusesATokenSignedWithAnotherSecretOrTamperedWith(t *testing.T) {
	f := newImageFixture(t)
	v := visitor(t, "192.0.2.1")
	other := f.make(t, strings.Repeat("x", 32), f.clock)
	forged := imageToken(mustForm(t, other, v, FormOptions{}))
	parts := strings.Split(imageToken(mustForm(t, f.captcha, v, FormOptions{})), ".")
	extended := strings.Join([]string{parts[0], "1728000660", parts[2], parts[3]}, ".")

	if mustVerify(t, f.captcha, v, imageInput("AAAA", forged)) || mustVerify(t, f.captcha, v, imageInput("AAAA", extended)) {
		t.Error("passed")
	}
	if n, _ := f.counters.Get(ctx, "shieldon:captcha:"+parts[0]); n != 0 {
		t.Errorf("the store was written: %d", n)
	}
}

// PHP ImageCaptchaTest: "refuses missing or malformed fields"
func TestImageCaptchaRefusesMissingOrMalformedFields(t *testing.T) {
	f := newImageFixture(t)
	for name, input := range map[string]map[string][]string{
		"nothing":         {},
		"no token":        {ImageAnswer: {"AAAA"}},
		"no answer":       {ImageToken: {strings.Repeat("a", 32) + ".1728000600." + strings.Repeat("a", 43) + "." + strings.Repeat("a", 43)}},
		"array answer":    {ImageAnswer: {"AAAA", "AAAA"}, ImageToken: {"x"}},
		"malformed token": imageInput("AAAA", "not a token"),
	} {
		if mustVerify(t, f.captcha, visitor(t, "192.0.2.1"), input) {
			t.Errorf("%s passed", name)
		}
	}
}

// PHP ImageCaptchaTest: "draws from the whole alphabet"
func TestImageCaptchaDrawsFromTheWholeAlphabet(t *testing.T) {
	f := newImageFixture(t)
	captcha, err := NewImageCaptcha(imageCaptchaSecret, f.counters, f.clock, DefaultImageOptions())
	if err != nil {
		t.Fatal(err)
	}
	v := visitor(t, "192.0.2.1")
	html := mustForm(t, captcha, v, FormOptions{})

	mustContain(t, html, `maxlength="12"`)
	if mustVerify(t, captcha, v, imageInput("ABCDEF", imageToken(html))) {
		t.Error("a guess passed")
	}
}

// Go: a store that fails is a failure with its error.
func TestImageCaptchaFailsWhenTheStoreFails(t *testing.T) {
	f := newImageFixture(t)
	v := visitor(t, "192.0.2.1")
	options := DefaultImageOptions()
	options.Length, options.Alphabet = 4, "A"
	captcha, _ := NewImageCaptcha(imageCaptchaSecret, &fakes.FlakyCounters{Inner: f.counters, FailAt: 1}, f.clock, options)

	ok, err := captcha.Verify(ctx, v, imageInput("AAAA", imageToken(mustForm(t, captcha, v, FormOptions{}))))
	if ok || !errors.Is(err, fakes.ErrFlaky) {
		t.Fatalf("%v, %v", ok, err)
	}
}

// PHP ImageCaptchaTest: "rejects unsafe options"
func TestImageCaptchaRejectsUnsafeOptions(t *testing.T) {
	f := newImageFixture(t)
	for name, tc := range map[string]struct {
		secret string
		change func(*ImageOptions)
	}{
		"short secret":        {"too short", func(*ImageOptions) {}},
		"short code":          {"", func(o *ImageOptions) { o.Length = 3 }},
		"long code":           {"", func(o *ImageOptions) { o.Length = 13 }},
		"no lifetime":         {"", func(o *ImageOptions) { o.TTL = 0 }},
		"too narrow":          {"", func(o *ImageOptions) { o.Width = 79 }},
		"too wide":            {"", func(o *ImageOptions) { o.Width = 601 }},
		"too low":             {"", func(o *ImageOptions) { o.Height = 29 }},
		"too high":            {"", func(o *ImageOptions) { o.Height = 201 }},
		"lower-case alphabet": {"", func(o *ImageOptions) { o.Alphabet = "abc" }},
		"empty alphabet":      {"", func(o *ImageOptions) { o.Alphabet = "" }},
	} {
		t.Run(name, func(t *testing.T) {
			secret := tc.secret
			if secret == "" {
				secret = imageCaptchaSecret
			}
			options := DefaultImageOptions()
			tc.change(&options)
			_, err := NewImageCaptcha(secret, f.counters, f.clock, options)
			wantInvalid(t, err, "")
		})
	}
}
