package captcha

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/storage"
)

const sliderCaptchaSecret = "a slider puzzle secret of 32 b.."

// sliderFixture is the form the browser script is tested against (PHP's
// resources/panel/test/fixtures/slider-form.html), and sliderFixtureX
// where its gap is.
const (
	sliderFixture  = "testdata/slider-form.html"
	sliderFixtureX = 244
)

type sliderT struct {
	clock    *clock.Frozen
	counters *storage.InMemoryCounterStore
	captcha  *SliderCaptcha
	visitor  *inspection.Visitor
}

// newSlider is PHP's beforeEach.
func newSlider(t *testing.T) *sliderT {
	t.Helper()
	s := &sliderT{clock: clock.NewFrozenAt(1_728_000_000), visitor: visitor(t, "192.0.2.1")}
	s.counters = storage.NewInMemoryCounterStore(s.clock)
	s.captcha = s.make(t, func(*SliderOptions) {})
	return s
}

// make returns a slider on the fixture's store and clock with the default
// options changed.
func (s *sliderT) make(t *testing.T, change func(*SliderOptions)) *SliderCaptcha {
	t.Helper()
	return mustSlider(t, s.counters, s.clock, change)
}

func mustSlider(t *testing.T, counters contracts.CounterStore, c contracts.Clock, change func(*SliderOptions)) *SliderCaptcha {
	t.Helper()
	options := DefaultSliderOptions()
	change(&options)
	captcha, err := NewSliderCaptcha(sliderCaptchaSecret, counters, c, options)
	if err != nil {
		t.Fatal(err)
	}
	return captcha
}

func (s *sliderT) form(t *testing.T, o FormOptions) string {
	t.Helper()
	return mustForm(t, s.captcha, s.visitor, o)
}

func (s *sliderT) verify(t *testing.T, input map[string][]string) bool {
	t.Helper()
	return mustVerify(t, s.captcha, s.visitor, input)
}

func sliderToken(html string) string {
	return submatch(`name="shieldon_slider_token" value="([^"]*)"`, html)
}

// sliderAnswer finds where the gap is, the way only the server can: the x
// whose answer MAC is the token's.
func sliderAnswer(t *testing.T, html string, ip ...string) int {
	t.Helper()
	address := "192.0.2.1"
	if len(ip) > 0 {
		address = ip[0]
	}
	parts := strings.Split(sliderToken(html), ".")
	limit, _ := strconv.Atoi(submatch(`data-max="(\d+)"`, html))
	for x := 0; x <= limit; x++ {
		if mac(sliderCaptchaSecret, "shieldon-slider-captcha-v1", "answer", parts[0], parts[1], address, strconv.Itoa(x)) == parts[3] {
			return x
		}
	}
	t.Fatal("The token has no answer.")
	return 0
}

// sliderTrail is a drag as a hand makes it: from 0 to x over duration
// milliseconds, slowing down at the end, drifting a pixel or two.
func sliderTrail(x, duration, points int) string {
	trail := make([]string, points)
	for i := range trail {
		t := float64(i) / float64(points-1)
		trail[i] = fmt.Sprintf("%d,%d,%d",
			int(math.Round(t*float64(duration-50))), int(math.Round(float64(x)*(1-(1-t)*(1-t)))), int(math.Round(math.Sin(t*3)*2)))
	}
	return strings.Join(trail, ";")
}

func sliderInput(x int, duration, trail, token string) map[string][]string {
	return map[string][]string{
		SliderAnswer:   {strconv.Itoa(x)},
		SliderDuration: {duration},
		SliderTrail:    {trail},
		SliderToken:    {token},
	}
}

// sliderRight is the right answer to a form, dragged by hand over 800 ms.
func sliderRight(t *testing.T, html string) map[string][]string {
	t.Helper()
	x := sliderAnswer(t, html)
	return sliderInput(x, "800", sliderTrail(x, 800, 20), sliderToken(html))
}

// sliderAt is an answer of x to a form, dragged by hand over 800 ms.
func sliderAt(html string, x int) map[string][]string {
	return sliderInput(x, "800", sliderTrail(x, 800, 20), sliderToken(html))
}

func sliderTamper(token string, part int, value string) string {
	parts := strings.Split(token, ".")
	parts[part] = value
	return strings.Join(parts, ".")
}

// sliderImages returns the picture and the piece, decoded from base64.
func sliderImages(t *testing.T, html string) [][]byte {
	t.Helper()
	var images [][]byte
	for _, m := range regexp.MustCompile(`src="data:image/(?:png|jpeg);base64,([^"]+)"`).FindAllStringSubmatch(html, -1) {
		data, err := base64.StdEncoding.DecodeString(m[1])
		if err != nil {
			t.Fatal(err)
		}
		images = append(images, data)
	}
	return images
}

func decodeImage(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func rgbAt(img image.Image, x, y int) (int, int, int, int) {
	r, g, b, a := img.At(x, y).RGBA()
	return int(r >> 8), int(g >> 8), int(b >> 8), int(a >> 8)
}

// PHP SliderCaptchaTest: "renders the puzzle, its controls and the answer fields"
func TestSliderRendersThePuzzleItsControlsAndTheAnswerFields(t *testing.T) {
	s := newSlider(t)
	html := s.form(t, FormOptions{Nonce: "n0nce"})

	if !strings.HasPrefix(html, `<div class="shieldon-slider-captcha" data-max="252" data-submit="auto" data-hint="Drag the slider, or move it with the arrow keys and press Enter`) {
		t.Errorf("starts %.120q", html)
	}
	mustContain(t, html,
		`<img class="shieldon-slider-picture" src="data:image/png;base64,`,
		`alt="A picture with a piece cut out" width="320" height="160">`,
		`<img class="shieldon-slider-piece" src="data:image/png;base64,`,
		`alt="" width="68" height="160">`,
		`<button type="button" class="shieldon-slider-refresh" aria-label="Get a new puzzle" title="Get a new puzzle" hidden><svg viewBox="0 0 24 24"`,
		`<div class="shieldon-slider-track" dir="ltr" hidden><span class="shieldon-slider-label" dir="auto" aria-hidden="true">Drag to fit the piece</span>`,
		`<div class="shieldon-slider-rail"><div class="shieldon-slider-fill"></div>`,
		`role="slider" tabindex="0" aria-label="Position of the piece" aria-valuemin="0" aria-valuemax="252" aria-valuenow="0"`,
		`<p class="shieldon-slider-status" role="status" aria-live="polite">This check runs a script in your browser.`,
		`<input type="hidden" name="shieldon_slider" value=""><input type="hidden" name="shieldon_slider_duration" value="">`,
		`</div><script nonce="n0nce">(function (shieldonElement) {`,
	)
	if !regexp.MustCompile(`name="shieldon_slider_token" value="[a-f0-9]{32}\.1728000300\.[A-Za-z0-9_-]{43}\.[A-Za-z0-9_-]{43}"`).MatchString(html) {
		t.Error("no token")
	}
	// The script's leading comment is left out of the page.
	mustNotContain(t, html, "Shieldon slider CAPTCHA: the browser side")
}

// PHP SliderCaptchaTest: "waits for the visitor after a failed try, and
// uses the texts it is given, escaped"
func TestSliderWaitsForTheVisitorAfterAFailedTryAndUsesTheTextsItIsGivenEscaped(t *testing.T) {
	s := newSlider(t)
	html := s.form(t, FormOptions{Text: map[string]string{
		"slider.hint":    "<b>拖動</b>",
		"slider.blocked": "<script>",
		"slider.refresh": `"換一張"`,
		"slider.track":   "<i>拖</i>",
	}, Retry: true})

	mustContain(t, html,
		`data-submit="manual" data-hint="&lt;b&gt;拖動&lt;/b&gt;"`,
		`aria-hidden="true">&lt;i&gt;拖&lt;/i&gt;</span>`,
		`aria-label="&quot;換一張&quot;"`,
		`aria-live="polite">&lt;script&gt;</p>`,
	)
}

// PHP SliderCaptchaTest: "renders what the browser script is tested against"
func TestSliderRendersWhatTheBrowserScriptIsTestedAgainst(t *testing.T) {
	// The fixture is a form rendered by PHP, with the script left out.
	// Comparing the markup around the random values keeps the two in step.
	s := newSlider(t)
	shape := func(html string) string {
		for _, r := range [][2]string{
			{`(?s)<script>.*</script>`, `<script></script>`},
			{`base64,[^"]+"`, `base64,IMAGE"`},
			{`value="[a-f0-9]{32}\.[^"]+"`, `value="TOKEN"`},
		} {
			html = regexp.MustCompile(r[0]).ReplaceAllString(html, r[1])
		}
		return html
	}
	data, err := os.ReadFile(sliderFixture)
	if err != nil {
		t.Fatal(err)
	}
	fixture := strings.TrimSpace(string(data))

	if got := shape(s.form(t, FormOptions{})); shape(fixture) != got {
		t.Errorf("the form differs from the fixture:\n%s\n%s", shape(fixture), got)
	}
	// The PHP token verifies here, so the signatures match PHP's.
	if x := sliderAnswer(t, fixture); x != sliderFixtureX {
		t.Errorf("x %d", x)
	}
	if !s.verify(t, sliderAt(fixture, sliderFixtureX)) {
		t.Error("the PHP token is refused")
	}
}

// PHP SliderCaptchaTest: "accepts the gap's x, once"
func TestSliderAcceptsTheGapsXOnce(t *testing.T) {
	s := newSlider(t)
	input := sliderRight(t, s.form(t, FormOptions{}))

	if !s.verify(t, input) || s.verify(t, input) {
		t.Error("not exactly once")
	}
}

// PHP SliderCaptchaTest: "accepts the piece up to the tolerance off, no further"
func TestSliderAcceptsThePieceUpToTheToleranceOffNoFurther(t *testing.T) {
	for name, tc := range map[string]struct {
		off    int
		passes bool
	}{
		"the tolerance short":  {-4, true},
		"the tolerance beyond": {4, true},
		"a pixel more short":   {-5, false},
		"a pixel more beyond":  {5, false},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSlider(t)
			html := s.form(t, FormOptions{})
			if got := s.verify(t, sliderAt(html, sliderAnswer(t, html)+tc.off)); got != tc.passes {
				t.Errorf("passes %v", got)
			}
		})
	}
}

// PHP SliderCaptchaTest: "takes a tolerance of its own"
func TestSliderTakesAToleranceOfItsOwn(t *testing.T) {
	s := newSlider(t)
	captcha := s.make(t, func(o *SliderOptions) { o.Tolerance = 1 })
	html := mustForm(t, captcha, s.visitor, FormOptions{})
	again := mustForm(t, captcha, s.visitor, FormOptions{})

	if !mustVerify(t, captcha, s.visitor, sliderAt(html, sliderAnswer(t, html)+1)) {
		t.Error("one pixel off is refused")
	}
	if mustVerify(t, captcha, s.visitor, sliderAt(again, sliderAnswer(t, again)+2)) {
		t.Error("two pixels off passed")
	}
}

// PHP SliderCaptchaTest: "spends the token on a wrong answer too"
func TestSliderSpendsTheTokenOnAWrongAnswerToo(t *testing.T) {
	s := newSlider(t)
	html := s.form(t, FormOptions{})

	if s.verify(t, sliderAt(html, sliderAnswer(t, html)-20)) || s.verify(t, sliderRight(t, html)) {
		t.Error("passed")
	}
}

// PHP SliderCaptchaTest: "spends the token on a failed drag check too"
func TestSliderSpendsTheTokenOnAFailedDragCheckToo(t *testing.T) {
	s := newSlider(t)
	html := s.form(t, FormOptions{})
	fast := sliderRight(t, html)
	fast[SliderDuration] = []string{"10"}

	if s.verify(t, fast) || s.verify(t, sliderRight(t, html)) {
		t.Error("passed")
	}
}

// PHP SliderCaptchaTest: "refuses an answer after the token expires"
func TestSliderRefusesAnAnswerAfterTheTokenExpires(t *testing.T) {
	s := newSlider(t)
	input := sliderRight(t, s.form(t, FormOptions{}))
	s.clock.Advance(300 * time.Second)

	if s.verify(t, input) {
		t.Error("passed")
	}
}

// PHP SliderCaptchaTest: "allows a few seconds of clock skew between
// servers, no more"
func TestSliderAllowsAFewSecondsOfClockSkewBetweenServersNoMore(t *testing.T) {
	for name, tc := range map[string]struct {
		ahead  int64
		passes bool
	}{
		"the most skew allowed": {SliderClockSkew, true},
		"one second more":       {SliderClockSkew + 1, false},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSlider(t)
			// Issued by a server whose clock runs ahead of this one.
			other := mustSlider(t, s.counters, clock.NewFrozenAt(1_728_000_000+tc.ahead), func(*SliderOptions) {})
			if got := s.verify(t, sliderRight(t, mustForm(t, other, s.visitor, FormOptions{}))); got != tc.passes {
				t.Errorf("passes %v", got)
			}
		})
	}
}

// PHP SliderCaptchaTest: "refuses the token from another IP address,
// without spending it"
func TestSliderRefusesTheTokenFromAnotherIPAddressWithoutSpendingIt(t *testing.T) {
	s := newSlider(t)
	html := s.form(t, FormOptions{})

	if mustVerify(t, s.captcha, visitor(t, "192.0.2.2"), sliderRight(t, html)) || !s.verify(t, sliderRight(t, html)) {
		t.Error("wrong verdicts")
	}
}

// PHP SliderCaptchaTest: "refuses a token that was altered, without spending it"
func TestSliderRefusesATokenThatWasAlteredWithoutSpendingIt(t *testing.T) {
	for name, tc := range map[string]struct {
		part  int
		value string
	}{
		"nonce":      {0, strings.Repeat("a", 32)},
		"expiry":     {1, "1728000299"},
		"token MAC":  {2, strings.Repeat("A", 43)},
		"answer MAC": {3, strings.Repeat("A", 43)},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSlider(t)
			input := sliderRight(t, s.form(t, FormOptions{}))
			altered := map[string][]string{}
			for k, v := range input {
				altered[k] = v
			}
			altered[SliderToken] = []string{sliderTamper(input[SliderToken][0], tc.part, tc.value)}

			if s.verify(t, altered) || !s.verify(t, input) {
				t.Error("wrong verdicts")
			}
		})
	}
}

// PHP SliderCaptchaTest: "refuses malformed or oversized answers before
// writing the store"
func TestSliderRefusesMalformedOrOversizedAnswersBeforeWritingTheStore(t *testing.T) {
	set := func(name, value string) func(map[string][]string) {
		return func(in map[string][]string) { in[name] = []string{value} }
	}
	prefix := func(name, value string) func(map[string][]string) {
		return func(in map[string][]string) { in[name] = []string{value + in[name][0]} }
	}
	suffix := func(name, value string) func(map[string][]string) {
		return func(in map[string][]string) { in[name] = []string{in[name][0] + value} }
	}
	drop := func(name string) func(map[string][]string) {
		return func(in map[string][]string) { delete(in, name) }
	}
	for name, change := range map[string]func(map[string][]string){
		"no answer":                          drop(SliderAnswer),
		"no duration":                        drop(SliderDuration),
		"no trail":                           drop(SliderTrail),
		"no token":                           drop(SliderToken),
		"an array":                           func(in map[string][]string) { in[SliderAnswer] = append(in[SliderAnswer], in[SliderAnswer][0]) },
		"a fraction":                         suffix(SliderAnswer, ".0"),
		"a leading zero":                     prefix(SliderAnswer, "0"),
		"a sign":                             prefix(SliderAnswer, "+"),
		"a new line":                         suffix(SliderAnswer, "\n"),
		"beyond the picture":                 set(SliderAnswer, "253"),
		"a negative duration":                set(SliderDuration, "-800"),
		"a duration of eight digits":         set(SliderDuration, "10000000"),
		"letters in the trail":               prefix(SliderTrail, "a,b,c;"),
		"a trail that ends with a separator": suffix(SliderTrail, ";"),
		"a point of two values":              prefix(SliderTrail, "0,0;"),
		"a trail of 301 points": func(in map[string][]string) {
			x, _ := strconv.Atoi(in[SliderAnswer][0])
			in[SliderTrail] = []string{sliderTrail(x, 3000, 301)}
		},
		"a trail too long to match": set(SliderTrail, strings.Repeat("1", 300*19+1)),
		"a malformed token":         suffix(SliderToken, "."),
		// Go: the parts of a point are checked one by one.
		"a time of eight digits":   prefix(SliderTrail, "12345678,0,0;"),
		"an x of five digits":      prefix(SliderTrail, "0,12345,0;"),
		"a drift of five digits":   prefix(SliderTrail, "0,0,-12345;"),
		"a drift of a sign alone":  prefix(SliderTrail, "0,0,-;"),
		"an empty time":            prefix(SliderTrail, ",0,0;"),
		"a drift with two signs":   prefix(SliderTrail, "0,0,--1;"),
		"a point of four values":   prefix(SliderTrail, "0,0,0,0;"),
		"an empty trail":           set(SliderTrail, ""),
		"a keyboard with a suffix": set(SliderTrail, "keyboard;"),
	} {
		t.Run(name, func(t *testing.T) {
			s := newSlider(t)
			input := sliderRight(t, s.form(t, FormOptions{}))
			changed := map[string][]string{}
			for k, v := range input {
				changed[k] = v
			}
			change(changed)

			if s.verify(t, changed) {
				t.Error("passed")
			}
			if !s.verify(t, input) {
				t.Error("the token was spent")
			}
		})
	}
}

// PHP SliderCaptchaTest: "takes the longest trail the script may send"
func TestSliderTakesTheLongestTrailTheScriptMaySend(t *testing.T) {
	s := newSlider(t)
	html := s.form(t, FormOptions{})
	x := sliderAnswer(t, html)

	if !s.verify(t, sliderInput(x, "5000", sliderTrail(x, 5000, 300), sliderToken(html))) {
		t.Error("refused")
	}
}

// PHP SliderCaptchaTest: "checks how long the drag took"
func TestSliderChecksHowLongTheDragTook(t *testing.T) {
	for name, tc := range map[string]struct {
		duration string
		passes   bool
	}{
		"the shortest":               {"300", true},
		"a little too short":         {"299", false},
		"as long as the token lasts": {"300000", true},
		"longer than the token":      {"300001", false},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSlider(t)
			html := s.form(t, FormOptions{})
			x := sliderAnswer(t, html)
			d, _ := strconv.Atoi(tc.duration)
			if got := s.verify(t, sliderInput(x, tc.duration, sliderTrail(x, d, 20), sliderToken(html))); got != tc.passes {
				t.Errorf("passes %v", got)
			}
		})
	}
}

// PHP SliderCaptchaTest: "takes a minimum duration of its own, or none"
func TestSliderTakesAMinimumDurationOfItsOwnOrNone(t *testing.T) {
	s := newSlider(t)
	captcha := s.make(t, func(o *SliderOptions) { o.MinDuration = 0 })
	html := mustForm(t, captcha, s.visitor, FormOptions{})
	x := sliderAnswer(t, html)

	if !mustVerify(t, captcha, s.visitor, sliderInput(x, "60", sliderTrail(x, 60, 5), sliderToken(html))) {
		t.Error("refused")
	}
}

// evenSteps is a trail of five points 100 ms apart, x in even steps of a
// quarter of the answer, with a drift per point.
func evenSteps(x int, drift func(i int) int) string {
	points := make([]string, 5)
	for i := range points {
		points[i] = fmt.Sprintf("%d,%d,%d", i*100, i*(x/4), drift(i))
	}
	return strings.Join(points, ";")
}

// PHP SliderCaptchaTest: "checks the trail of a pointer drag"
func TestSliderChecksTheTrailOfAPointerDrag(t *testing.T) {
	for name, tc := range map[string]struct {
		trail  func(x int) string
		passes bool
	}{
		"five points":                 {func(x int) string { return sliderTrail(x, 800, 5) }, true},
		"four points":                 {func(x int) string { return sliderTrail(x, 800, 4) }, false},
		"time that goes back":         {func(x int) string { return fmt.Sprintf("0,0,0;100,10,1;90,20,1;200,40,0;300,%d,0", x) }, false},
		"points at the same time":     {func(x int) string { return fmt.Sprintf("0,0,0;100,10,1;100,12,1;200,40,0;300,%d,0", x) }, true},
		"all at the same time":        {func(x int) string { return fmt.Sprintf("5,0,0;5,10,1;5,20,1;5,40,0;5,%d,0", x) }, false},
		"longer than the duration":    {func(x int) string { return fmt.Sprintf("0,0,0;100,10,1;200,20,1;300,40,0;801,%d,0", x) }, false},
		"ending elsewhere":            {func(x int) string { return sliderTrail(x-5, 800, 20) }, false},
		"ending within the tolerance": {func(x int) string { return sliderTrail(x-4, 800, 20) }, true},
		// Even steps that end within the tolerance of the answer.
		"a ruler-straight line at an even speed": {func(x int) string { return evenSteps(x, func(int) int { return 0 }) }, false},
		"a straight line at an uneven speed":     {func(x int) string { return fmt.Sprintf("0,0,0;100,10,0;200,30,0;300,60,0;400,%d,0", x) }, true},
		"an even speed that drifts": {func(x int) string {
			return evenSteps(x, func(i int) int {
				if i == 2 {
					return 1
				}
				return 0
			})
		}, true},
		"drift only at the start": {func(x int) string {
			return evenSteps(x, func(i int) int {
				if i == 0 {
					return -1
				}
				return 0
			})
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSlider(t)
			html := s.form(t, FormOptions{})
			x := sliderAnswer(t, html)
			if got := s.verify(t, sliderInput(x, "800", tc.trail(x), sliderToken(html))); got != tc.passes {
				t.Errorf("passes %v", got)
			}
		})
	}
}

// PHP SliderCaptchaTest: "takes a keyboard answer without a trail,
// checking only the duration"
func TestSliderTakesAKeyboardAnswerWithoutATrailCheckingOnlyTheDuration(t *testing.T) {
	for name, tc := range map[string]struct {
		duration string
		passes   bool
	}{
		"slow enough": {"1500", true},
		"too fast":    {"120", false},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSlider(t)
			html := s.form(t, FormOptions{})
			if got := s.verify(t, sliderInput(sliderAnswer(t, html), tc.duration, SliderKeyboard, sliderToken(html))); got != tc.passes {
				t.Errorf("passes %v", got)
			}
		})
	}
}

// PHP SliderCaptchaTest: "draws a PNG picture and piece of the configured size"
func TestSliderDrawsAPNGPictureAndPieceOfTheConfiguredSize(t *testing.T) {
	s := newSlider(t)
	captcha := s.make(t, func(o *SliderOptions) { o.Width, o.Height, o.PieceSize = 400, 200, 60 })
	images := sliderImages(t, mustForm(t, captcha, s.visitor, FormOptions{}))
	picture, err := png.DecodeConfig(bytes.NewReader(images[0]))
	if err != nil || picture.Width != 400 || picture.Height != 200 {
		t.Errorf("picture %+v, %v", picture, err)
	}
	// A side of 60, a tab of 12 and 4 pixels of padding on each side.
	piece, err := png.Decode(bytes.NewReader(images[1]))
	if err != nil || piece.Bounds().Dx() != 80 || piece.Bounds().Dy() != 200 {
		t.Fatalf("piece %v, %v", piece, err)
	}
	if len(images[0]) >= 20_000 {
		t.Errorf("the picture takes %d bytes", len(images[0]))
	}
	// The corners of the piece's column are transparent.
	if _, _, _, a := rgbAt(piece, 0, 0); a != 0 {
		t.Errorf("top left alpha %d", a)
	}
	if _, _, _, a := rgbAt(piece, 79, 199); a != 0 {
		t.Errorf("bottom right alpha %d", a)
	}
}

// PHP SliderCaptchaTest: "keeps the gap clear of the start and the right
// edge, and the piece within the picture"
func TestSliderKeepsTheGapClearOfTheStartAndTheRightEdgeAndThePieceWithinThePicture(t *testing.T) {
	s := newSlider(t)
	for i := 0; i < 40; i++ {
		html := s.form(t, FormOptions{})
		x := sliderAnswer(t, html)
		piece := decodeImage(t, sliderImages(t, html)[1])
		low, high, edge := 160, -1, 0
		for row := 0; row < 160; row++ {
			for column := 0; column < 68; column++ {
				if _, _, _, a := rgbAt(piece, column, row); a > 0 {
					low, high = min(low, row), max(high, row)
					if column == 0 {
						edge++
					}
				}
			}
		}
		// 68 is the piece's column: the gap is beyond a piece's width from
		// the start and ends inside the picture. The outline stays inside
		// the column, so nothing of it is cut off at the left edge.
		if x < 78 || x > 320-68-4 || low < 4 || high > 160-4 || high-low >= 68 || edge != 0 {
			t.Fatalf("x %d, rows %d to %d, %d pixels in the first column", x, low, high, edge)
		}
	}
}

// writePNG writes a picture of one colour to a file in dir.
func writePNG(t *testing.T, file string, width, height int, c color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

var (
	red  = color.RGBA{R: 0xC8, G: 0x1E, B: 0x1E, A: 0xFF}
	blue = color.RGBA{R: 0x1E, G: 0x1E, B: 0xC8, A: 0xFF}
)

// sliderBackground is a picture of one colour in a temporary file.
func sliderBackground(t *testing.T, width, height int, c color.RGBA) string {
	t.Helper()
	file := t.TempDir() + "/slider.png"
	writePNG(t, file, width, height, c)
	return file
}

// PHP SliderCaptchaTest: "cuts the puzzle from a background file, cropped
// to cover the picture"
func TestSliderCutsThePuzzleFromABackgroundFileCroppedToCoverThePicture(t *testing.T) {
	for name, size := range map[string][2]int{"larger and wider": {1200, 300}, "smaller and taller": {100, 300}} {
		t.Run(name, func(t *testing.T) {
			s := newSlider(t)
			file := sliderBackground(t, size[0], size[1], color.RGBA{R: 200, G: 30, B: 30, A: 255})
			captcha := s.make(t, func(o *SliderOptions) { o.Backgrounds = []string{file} })
			html := mustForm(t, captcha, s.visitor, FormOptions{})
			picture := decodeImage(t, sliderImages(t, html)[0])
			r, g, _, _ := rgbAt(picture, 319, 159)

			if picture.Bounds().Dx() != 320 || picture.Bounds().Dy() != 160 || r <= 185 || g >= 45 {
				t.Errorf("picture %v, corner %d,%d", picture.Bounds(), r, g)
			}
			if !mustVerify(t, captcha, s.visitor, sliderRight(t, html)) {
				t.Error("refused")
			}
		})
	}
}

// PHP SliderCaptchaTest: "refuses background files it cannot use" and
// "names the background file it cannot use"
func TestSliderRefusesBackgroundFilesItCannotUse(t *testing.T) {
	bmpFile := t.TempDir() + "/picture.bmp"
	if err := os.WriteFile(bmpFile, []byte("BM not a picture Go reads"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, file := range map[string]string{
		"missing":       "/nonexistent/picture.png",
		"a directory":   t.TempDir(),
		"not a picture": "slider_captcha_test.go",
		"a BMP file":    bmpFile,
	} {
		t.Run(name, func(t *testing.T) {
			s := newSlider(t)
			_, err := NewSliderCaptcha(sliderCaptchaSecret, s.counters, s.clock, SliderOptions{
				Width: 320, Height: 160, PieceSize: 50, Tolerance: 4, TTL: 300, MinDuration: 300,
				MaxMisses: 3, MissWindow: 600, IPv6Prefix: 64, Backgrounds: []string{file},
			})
			wantInvalid(t, err, `The slider CAPTCHA background "`+file+`" must be a readable JPEG, PNG or GIF file.`)
		})
	}
}

// PHP SliderCaptchaTest: "checks its options"
func TestSliderChecksItsOptions(t *testing.T) {
	for name, tc := range map[string]struct {
		secret  string
		change  func(*SliderOptions)
		message string
	}{
		"a short secret":                   {strings.Repeat("s", 15), func(*SliderOptions) {}, "The slider CAPTCHA secret must be at least 16 bytes long."},
		"too narrow":                       {"", func(o *SliderOptions) { o.Width = 199 }, "The slider CAPTCHA must be 200 to 640 pixels wide and 100 to 400 high, 199x160 given."},
		"too wide":                         {"", func(o *SliderOptions) { o.Width = 641 }, "The slider CAPTCHA must be 200 to 640 pixels wide and 100 to 400 high, 641x160 given."},
		"too low":                          {"", func(o *SliderOptions) { o.Height = 99 }, "The slider CAPTCHA must be 200 to 640 pixels wide and 100 to 400 high, 320x99 given."},
		"too high":                         {"", func(o *SliderOptions) { o.Height = 401 }, "The slider CAPTCHA must be 200 to 640 pixels wide and 100 to 400 high, 320x401 given."},
		"a small piece":                    {"", func(o *SliderOptions) { o.PieceSize = 29 }, "The slider CAPTCHA piece size must be between 30 and 80 pixels, 29 given."},
		"a large piece":                    {"", func(o *SliderOptions) { o.PieceSize = 81 }, "The slider CAPTCHA piece size must be between 30 and 80 pixels, 81 given."},
		"a piece too wide for the picture": {"", func(o *SliderOptions) { o.Width, o.PieceSize = 200, 50 }, "The slider CAPTCHA piece of 50 pixels needs a picture at least 224x76."},
		"a piece too high for the picture": {"", func(o *SliderOptions) { o.Height, o.PieceSize = 100, 80 }, "The slider CAPTCHA piece of 80 pixels needs a picture at least 332x112."},
		"blind guesses passing too often":  {"", func(o *SliderOptions) { o.Tolerance = 6 }, "The slider CAPTCHA would let a blind guess pass 7.6% of the time (a tolerance of 6 pixels over 171 positions); at most 6% is allowed: lower the tolerance, or widen the picture or shrink the piece."},
		"a small picture with a large tolerance": {"", func(o *SliderOptions) { o.Width, o.Height, o.PieceSize, o.Tolerance = 200, 100, 30, 10 },
			"The slider CAPTCHA would let a blind guess pass 21.2% of the time (a tolerance of 10 pixels over 99 positions); at most 6% is allowed: lower the tolerance, or widen the picture or shrink the piece."},
		"a negative miss limit":   {"", func(o *SliderOptions) { o.MaxMisses = -1 }, "The slider CAPTCHA miss limit must be between 0 (off) and 100, -1 given."},
		"too many misses allowed": {"", func(o *SliderOptions) { o.MaxMisses = 101 }, "The slider CAPTCHA miss limit must be between 0 (off) and 100, 101 given."},
		"a short miss window":     {"", func(o *SliderOptions) { o.MissWindow = 59 }, "The slider CAPTCHA miss window must be between 60 and 86400 seconds, 59 given."},
		"a long miss window":      {"", func(o *SliderOptions) { o.MissWindow = 86401 }, "The slider CAPTCHA miss window must be between 60 and 86400 seconds, 86401 given."},
		"no IPv6 prefix":          {"", func(o *SliderOptions) { o.IPv6Prefix = 0 }, "The slider CAPTCHA IPv6 prefix must be between 1 and 128 bits, 0 given."},
		"a long IPv6 prefix":      {"", func(o *SliderOptions) { o.IPv6Prefix = 129 }, "The slider CAPTCHA IPv6 prefix must be between 1 and 128 bits, 129 given."},
		"no tolerance":            {"", func(o *SliderOptions) { o.Tolerance = 0 }, "The slider CAPTCHA tolerance must be between 1 and 10 pixels, 0 given."},
		"too much tolerance":      {"", func(o *SliderOptions) { o.Tolerance = 11 }, "The slider CAPTCHA tolerance must be between 1 and 10 pixels, 11 given."},
		"no lifetime":             {"", func(o *SliderOptions) { o.TTL = 0 }, "The slider CAPTCHA lifetime must be at least one second, 0 given."},
		"a negative minimum duration": {"", func(o *SliderOptions) { o.MinDuration = -1 },
			"The slider CAPTCHA minimum duration must be between 0 and 5000 milliseconds and shorter than the lifetime, -1 given."},
		"a long minimum duration": {"", func(o *SliderOptions) { o.MinDuration = 5001 },
			"The slider CAPTCHA minimum duration must be between 0 and 5000 milliseconds and shorter than the lifetime, 5001 given."},
		"a minimum duration as long as the lifetime": {"", func(o *SliderOptions) { o.TTL, o.MinDuration = 1, 1000 },
			"The slider CAPTCHA minimum duration must be between 0 and 5000 milliseconds and shorter than the lifetime, 1000 given."},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSlider(t)
			secret := tc.secret
			if secret == "" {
				secret = sliderCaptchaSecret
			}
			options := DefaultSliderOptions()
			tc.change(&options)
			_, err := NewSliderCaptcha(secret, s.counters, s.clock, options)
			wantInvalid(t, err, tc.message)
		})
	}
}

// PHP SliderCaptchaTest: "takes the smallest and largest sizes"
func TestSliderTakesTheSmallestAndLargestSizes(t *testing.T) {
	for name, size := range map[string][3]int{"smallest": {200, 100, 30}, "largest": {640, 400, 80}} {
		t.Run(name, func(t *testing.T) {
			s := newSlider(t)
			// The smallest needs a smaller tolerance to stay within
			// SliderMaxBlindRate.
			captcha := s.make(t, func(o *SliderOptions) { o.Width, o.Height, o.PieceSize, o.Tolerance = size[0], size[1], size[2], 2 })
			if !mustVerify(t, captcha, s.visitor, sliderRight(t, mustForm(t, captcha, s.visitor, FormOptions{}))) {
				t.Error("refused")
			}
		})
	}
}

// PHP SliderCaptchaTest: "ships its styles for the page's <head>"
func TestSliderShipsItsStylesForThePagesHead(t *testing.T) {
	var captcha any = newSlider(t).captcha
	styled, ok := captcha.(HasStyles)
	if !ok {
		t.Fatal("not HasStyles")
	}
	css := styled.Styles()
	mustContain(t, css, ".shieldon-slider-piece", "prefers-reduced-motion", "touch-action: none")
	mustNotContain(t, css, "</style")
}

// sliderChanged returns the pixels of the picture that differ from its
// colour at (0, 0): the gap and the decoy, cut into a picture of one
// colour, as red, green, blue and the pixel's x.
func sliderChanged(t *testing.T, picture []byte) [][4]int {
	t.Helper()
	img := decodeImage(t, picture)
	r0, g0, b0, _ := rgbAt(img, 0, 0)
	var changed [][4]int
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			r, g, b, _ := rgbAt(img, x, y)
			if abs(r-r0)+abs(g-g0)+abs(b-b0) > 12 {
				changed = append(changed, [4]int{r, g, b, x})
			}
		}
	}
	return changed
}

// PHP SliderCaptchaTest: "cuts a fainter decoy of another shape right of
// the gap, never left of it"
func TestSliderCutsAFainterDecoyOfAnotherShapeRightOfTheGapNeverLeftOfIt(t *testing.T) {
	s := newSlider(t)
	file := sliderBackground(t, 320, 160, red)
	// At the defaults the gap is at 78 to 248 and its column is 68 wide: a
	// gap up to 176 leaves room for a decoy on its right.
	seen := map[string]int{"decoy": 0, "none": 0}
	captcha := s.make(t, func(o *SliderOptions) { o.Backgrounds = []string{file} })

	for render := 0; render < 60 && min(seen["decoy"], seen["none"]) < 2; render++ {
		html := mustForm(t, captcha, s.visitor, FormOptions{})
		x := sliderAnswer(t, html)
		changed := sliderChanged(t, sliderImages(t, html)[0])
		// The shapes sit 4 pixels inside their columns; the margins absorb
		// the fringe JPEG adds (blocks of up to 16 pixels with its colour
		// subsampling).
		right, leftmost := 0, 320
		for _, p := range changed {
			leftmost = min(leftmost, p[3])
			if p[3] >= x+68+16 {
				right++
			}
		}
		if leftmost < x-16 {
			t.Fatalf("a change left of the gap: %d < %d", leftmost, x-16)
		}
		if x <= 176 {
			if right <= 1_500 {
				t.Fatalf("x %d: %d pixels changed on the right", x, right)
			}
			seen["decoy"]++
		} else {
			if right != 0 {
				t.Fatalf("x %d: %d pixels changed on the right", x, right)
			}
			seen["none"]++
		}
	}
	if min(seen["decoy"], seen["none"]) < 2 {
		t.Errorf("seen %v", seen)
	}
}

// PHP SliderCaptchaTest: "shades the gap differently on every render"
func TestSliderShadesTheGapDifferentlyOnEveryRender(t *testing.T) {
	s := newSlider(t)
	file := sliderBackground(t, 320, 160, red)
	captcha := s.make(t, func(o *SliderOptions) { o.Width, o.Tolerance, o.Backgrounds = 224, 1, []string{file} })
	looks := map[string]bool{}
	for i := 0; i < 4; i++ {
		changed := sliderChanged(t, sliderImages(t, mustForm(t, captcha, s.visitor, FormOptions{}))[0])
		var sum [3]float64
		for _, p := range changed {
			for k := range sum {
				sum[k] += float64(p[k])
			}
		}
		n := float64(len(changed))
		looks[fmt.Sprintf("%.1f,%.1f,%.1f", sum[0]/n, sum[1]/n, sum[2]/n)] = true
	}
	// Four renders of the same picture: never twice the same mean colour.
	if len(looks) != 4 {
		t.Errorf("looks %v", looks)
	}
}

// PHP SliderCaptchaTest: "sends a photo of the site's as JPEG" and "sends
// a photo as PNG when GD has no JPEG, and a drawn picture always": the
// standard library always has JPEG, so a photo is always a JPEG and a
// drawn picture always a PNG.
func TestSliderSendsAPhotoOfTheSitesAsJPEG(t *testing.T) {
	s := newSlider(t)
	file := sliderBackground(t, 640, 320, red)
	html := mustForm(t, s.make(t, func(o *SliderOptions) { o.Backgrounds = []string{file} }), s.visitor, FormOptions{})

	mustContain(t, html, `<img class="shieldon-slider-picture" src="data:image/jpeg;base64,`)
	config, format, err := image.DecodeConfig(bytes.NewReader(sliderImages(t, html)[0]))
	if err != nil || format != "jpeg" || config.Width != 320 || config.Height != 160 {
		t.Errorf("%+v %s %v", config, format, err)
	}
	mustContain(t, s.form(t, FormOptions{}), `<img class="shieldon-slider-picture" src="data:image/png;base64,`)
}

// PHP SliderCaptchaTest: "refuses a background too large to decode, from
// its header alone"
func TestSliderRefusesABackgroundTooLargeToDecodeFromItsHeaderAlone(t *testing.T) {
	s := newSlider(t)
	file := t.TempDir() + "/huge.png"
	writePNGHeader(t, file, 4001, 3000)
	_, err := NewSliderCaptcha(sliderCaptchaSecret, s.counters, s.clock, withBackground(file))
	if !errors.Is(err, ErrInvalidArgument) || !strings.Contains(err.Error(), "is 4001x3000 pixels; at most 12 megapixels are taken") {
		t.Fatalf("error %v", err)
	}
}

func withBackground(files ...string) SliderOptions {
	options := DefaultSliderOptions()
	options.Backgrounds = files
	return options
}

// writePNGHeader writes a PNG header that says width x height pixels,
// with no picture after it.
func writePNGHeader(t *testing.T, file string, width, height int) {
	t.Helper()
	header := []byte{byte(width >> 24), byte(width >> 16), byte(width >> 8), byte(width), byte(height >> 24), byte(height >> 16), byte(height >> 8), byte(height), 8, 2, 0, 0, 0}
	chunk := append([]byte("IHDR"), header...)
	crc := crc32.ChecksumIEEE(chunk)
	data := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d"), chunk...)
	data = append(data, byte(crc>>24), byte(crc>>16), byte(crc>>8), byte(crc))
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// PHP SliderCaptchaTest: "locks a client out after three misses until the
// window has passed"
func TestSliderLocksAClientOutAfterThreeMissesUntilTheWindowHasPassed(t *testing.T) {
	s := newSlider(t)
	// Issued before the misses, answered right after them.
	early := s.form(t, FormOptions{})
	for i := 0; i < 3; i++ {
		html := s.form(t, FormOptions{})
		if s.verify(t, sliderAt(html, sliderAnswer(t, html)-20)) {
			t.Fatal("a miss passed")
		}
	}

	if s.verify(t, sliderRight(t, early)) {
		t.Error("a locked client passed")
	}
	if got := s.form(t, FormOptions{Text: map[string]string{"slider.locked": "<請稍候>"}}); got != `<div class="shieldon-slider-captcha" data-locked="true"><p class="shieldon-slider-status" role="status" aria-live="polite">&lt;請稍候&gt;</p></div>` {
		t.Errorf("locked form %q", got)
	}
	mustContain(t, s.form(t, FormOptions{}), "Too many wrong tries.")
	// Other clients are not locked out.
	mustContain(t, mustForm(t, s.captcha, visitor(t, "192.0.2.2"), FormOptions{}), "shieldon_slider_token")

	s.clock.Advance(600 * time.Second)
	if !s.verify(t, sliderRight(t, s.form(t, FormOptions{}))) {
		t.Error("still locked after the window")
	}
}

// PHP SliderCaptchaTest: "says how long to wait at most, in minutes
// rounded up from the window"
func TestSliderSaysHowLongToWaitAtMostInMinutesRoundedUpFromTheWindow(t *testing.T) {
	for name, tc := range map[string]struct {
		window  int
		minutes string
	}{
		"one minute":              {60, "1"},
		"a part of a minute more": {61, "2"},
		"the default":             {600, "10"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSlider(t)
			captcha := s.make(t, func(o *SliderOptions) { o.MaxMisses, o.MissWindow = 1, tc.window })
			html := mustForm(t, captcha, s.visitor, FormOptions{})
			mustVerify(t, captcha, s.visitor, sliderAt(html, sliderAnswer(t, html)-20))

			mustContain(t, mustForm(t, captcha, s.visitor, FormOptions{}), "Too many wrong tries. Please wait up to "+tc.minutes+" min, then reload the page.")
			mustContain(t, mustForm(t, captcha, s.visitor, FormOptions{Text: map[string]string{"slider.locked": "請等候最多 :minutes 分鐘。"}}), "請等候最多 "+tc.minutes+" 分鐘。")
		})
	}
}

// PHP SliderCaptchaTest: "turns the miss limit off at 0, leaving the store alone"
func TestSliderTurnsTheMissLimitOffAt0LeavingTheStoreAlone(t *testing.T) {
	s := newSlider(t)
	captcha := s.make(t, func(o *SliderOptions) { o.MaxMisses = 0 })
	for i := 0; i < 20; i++ {
		html := mustForm(t, captcha, s.visitor, FormOptions{})
		if mustVerify(t, captcha, s.visitor, sliderAt(html, sliderAnswer(t, html)-20)) {
			t.Fatal("a miss passed")
		}
	}
	html := mustForm(t, captcha, s.visitor, FormOptions{})

	mustContain(t, html, "shieldon_slider_token")
	if n, _ := s.counters.Get(ctx, "shieldon:captcha:slider:misses:192.0.2.1"); n != 0 {
		t.Errorf("misses %d", n)
	}
	if !mustVerify(t, captcha, s.visitor, sliderRight(t, html)) {
		t.Error("refused")
	}
}

// lockstep is a store that holds each call until every request still
// running has made its call of the same round, as concurrent requests
// interleave: every request makes its first call before any makes its
// second (PHP runs the requests as fibers that suspend after each call).
type lockstep struct {
	contracts.CounterStore
	mu      sync.Mutex
	cond    *sync.Cond
	active  int
	arrived int
	round   int
}

func newLockstep(inner contracts.CounterStore, requests int) *lockstep {
	l := &lockstep{CounterStore: inner, active: requests}
	l.cond = sync.NewCond(&l.mu)
	return l
}

func (l *lockstep) pause() {
	l.mu.Lock()
	defer l.mu.Unlock()
	round := l.round
	l.arrived++
	l.release()
	for round == l.round {
		l.cond.Wait()
	}
}

// release starts the next round once every running request has arrived.
// l.mu is held.
func (l *lockstep) release() {
	if l.arrived > 0 && l.arrived >= l.active {
		l.arrived = 0
		l.round++
		l.cond.Broadcast()
	}
}

func (l *lockstep) done() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.active--
	l.release()
}

func (l *lockstep) Increment(ctx context.Context, key string, ttl int) (int, error) {
	n, err := l.CounterStore.Increment(ctx, key, ttl)
	l.pause()
	return n, err
}

func (l *lockstep) Forget(ctx context.Context, key string) error {
	err := l.CounterStore.Forget(ctx, key)
	l.pause()
	return err
}

// PHP SliderCaptchaTest: "counts answers posted at once as they arrive,
// not after their verdicts"
func TestSliderCountsAnswersPostedAtOnceAsTheyArriveNotAfterTheirVerdicts(t *testing.T) {
	s := newSlider(t)
	store := newLockstep(s.counters, 10)
	captcha := mustSlider(t, store, s.clock, func(*SliderOptions) {})
	// A script fetches ten puzzles, then posts ten answers at once; all ten
	// are right, to show how many are looked at.
	inputs := make([]map[string][]string, 10)
	for i := range inputs {
		inputs[i] = sliderRight(t, s.form(t, FormOptions{}))
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	passed := 0
	for _, input := range inputs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer store.done()
			ok, err := captcha.Verify(ctx, s.visitor, input)
			if err != nil {
				t.Error(err)
			}
			if ok {
				mu.Lock()
				passed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	// Three tries were reserved before any verdict; the other seven were
	// refused unseen.
	if passed != 3 {
		t.Errorf("%d passed", passed)
	}
}

// PHP SliderCaptchaTest: "does not count a spent token sent again, as a
// reload of the failed page sends it"
func TestSliderDoesNotCountASpentTokenSentAgain(t *testing.T) {
	s := newSlider(t)
	html := s.form(t, FormOptions{})
	input := sliderAt(html, sliderAnswer(t, html)-20)
	for i := 0; i < 5; i++ {
		if s.verify(t, input) {
			t.Fatal("passed")
		}
	}

	// One miss, the first post's; not five, which would lock the visitor out.
	if n, _ := s.counters.Get(ctx, "shieldon:captcha:slider:misses:192.0.2.1"); n != 1 {
		t.Errorf("misses %d", n)
	}
	mustContain(t, s.form(t, FormOptions{}), "shieldon_slider_token")
}

// PHP SliderCaptchaTest: "counts a failed drag check as a miss, and a pass
// clears the count"
func TestSliderCountsAFailedDragCheckAsAMissAndAPassClearsTheCount(t *testing.T) {
	s := newSlider(t)
	miss := func() {
		input := sliderRight(t, s.form(t, FormOptions{}))
		input[SliderDuration] = []string{"10"}
		s.verify(t, input)
	}
	for round := 0; round < 2; round++ {
		miss()
		miss()
		if !s.verify(t, sliderRight(t, s.form(t, FormOptions{}))) {
			t.Fatalf("round %d: refused", round)
		}
	}
}

// PHP SliderCaptchaTest: "counts only answers with an authentic token, so
// nobody can lock out another address"
func TestSliderCountsOnlyAnswersWithAnAuthenticToken(t *testing.T) {
	s := newSlider(t)
	for i := 0; i < 10; i++ {
		html := s.form(t, FormOptions{})
		input := sliderAt(html, sliderAnswer(t, html)-20)
		forged := sliderAt(html, sliderAnswer(t, html)-20)
		forged[SliderToken] = []string{sliderTamper(input[SliderToken][0], 3, strings.Repeat("A", 43))}
		s.verify(t, forged)
		// Another address sending this visitor's tokens.
		mustVerify(t, s.captcha, visitor(t, "192.0.2.99"), input)
	}

	if !s.verify(t, sliderRight(t, s.form(t, FormOptions{}))) {
		t.Error("locked out")
	}
}

// PHP SliderCaptchaTest: "counts an IPv6 network as one client, by the
// prefix it is given"
func TestSliderCountsAnIPv6NetworkAsOneClientByThePrefixItIsGiven(t *testing.T) {
	s := newSlider(t)
	captcha := s.make(t, func(o *SliderOptions) { o.MaxMisses, o.MissWindow, o.IPv6Prefix = 2, 60, 64 })
	miss := func(ip string) {
		v := visitor(t, ip)
		html := mustForm(t, captcha, v, FormOptions{})
		mustVerify(t, captcha, v, sliderAt(html, sliderAnswer(t, html, ip)-20))
	}
	miss("2001:db8::1")
	miss("2001:db8::2")

	mustContain(t, mustForm(t, captcha, visitor(t, "2001:db8::3"), FormOptions{}), `data-locked="true"`)
	mustContain(t, mustForm(t, captcha, visitor(t, "2001:db8:0:1::1"), FormOptions{}), "shieldon_slider_token")

	s.clock.Advance(60 * time.Second)
	mustContain(t, mustForm(t, captcha, visitor(t, "2001:db8::3"), FormOptions{}), "shieldon_slider_token")
}

// Go: a store that fails, or a script that cannot be inlined, is an error
// and never a pass.
func TestSliderReportsStoreAndScriptFailures(t *testing.T) {
	s := newSlider(t)
	html := s.form(t, FormOptions{})
	for call := 1; call <= 3; call++ {
		flaky := &fakes.FlakyCounters{Inner: s.counters, FailAt: call}
		captcha := mustSlider(t, flaky, s.clock, func(*SliderOptions) {})
		ok, err := captcha.Verify(ctx, s.visitor, sliderRight(t, html))
		if ok || !errors.Is(err, fakes.ErrFlaky) {
			t.Errorf("call %d: %v, %v", call, ok, err)
		}
		html = s.form(t, FormOptions{})
	}

	flaky := &fakes.FlakyCounters{Inner: s.counters, FailAt: 1}
	if _, err := mustSlider(t, flaky, s.clock, func(*SliderOptions) {}).Form(ctx, s.visitor, FormOptions{}); !errors.Is(err, fakes.ErrFlaky) {
		t.Errorf("form: %v", err)
	}

	captcha := mustSlider(t, s.counters, s.clock, func(*SliderOptions) {})
	captcha.scripts = newScriptSet(fstest.MapFS{})
	if _, err := captcha.Form(ctx, s.visitor, FormOptions{}); !errors.Is(err, ErrScript) {
		t.Errorf("script: %v", err)
	}
}
