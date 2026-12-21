package captcha

import (
	"context"
	"encoding/base64"
	"fmt"
	"io/fs"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/ipnet"
)

const (
	// SliderAnswer is the form field of the gap's x the visitor chose.
	SliderAnswer = "shieldon_slider"
	// SliderToken is the form field of the slider's signed token.
	SliderToken = "shieldon_slider_token"
	// SliderDuration is the form field of how long the drag took, in
	// milliseconds.
	SliderDuration = "shieldon_slider_duration"
	// SliderTrail is the form field of the drag's trail.
	SliderTrail = "shieldon_slider_trail"
	// SliderKeyboard is the trail of an answer given with the keyboard.
	SliderKeyboard = "keyboard"
	// SliderClockSkew is how many seconds a token may be dated beyond its
	// lifetime, for servers whose clocks differ.
	SliderClockSkew = 5
	// SliderMinTrailPoints is the fewest points a pointer trail may have.
	// The script records one every 16 ms or so.
	SliderMinTrailPoints = 5
	// SliderMaxTrailPoints is the most points a trail may have; the script
	// keeps fewer.
	SliderMaxTrailPoints = 300
	// SliderMaxBlindRate is the largest share of blind guesses the options
	// may let through: (2 × tolerance + 1) / positions. The defaults give
	// 5.3%; with three tries per window a blind script passes at most
	// about one window in six.
	SliderMaxBlindRate = 0.06
	// SliderMaxBackgroundPixels is the largest background picture taken,
	// in pixels: decoding a larger one takes too much memory.
	SliderMaxBackgroundPixels = 12_000_000

	sliderScript     = "assets/scripts/slider.js"
	sliderStylesheet = "assets/styles/slider.css"

	// maxTrailLength is the longest trail the format allows: 300 points of
	// at most 7 + 4 + 5 digits and signs, and separators.
	maxTrailLength = 300 * 19

	// padding is the blank pixels around the piece, wide enough for its
	// outline, which would be cut off at the picture's left edge otherwise.
	padding = 4

	// refreshIcon is a refresh arrow, drawn here rather than taken from a
	// font, where the glyph varies.
	refreshIcon = `<svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true" focusable="false">` +
		`<path d="M20 12a8 8 0 1 1-2.34-5.66M20 4v5h-5" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/></svg>`
)

var (
	sliderTokenPattern    = regexp.MustCompile(`^([a-f0-9]{32})\.(\d{1,12})\.([A-Za-z0-9_-]{43})\.([A-Za-z0-9_-]{43})\z`)
	sliderXPattern        = regexp.MustCompile(`^(0|[1-9][0-9]{0,3})\z`)
	sliderDurationPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,6})\z`)
)

// SliderOptions are the options of the slider puzzle.
type SliderOptions struct {
	// Width is the picture's width in pixels, 200 to 640.
	Width int
	// Height is the picture's height in pixels, 100 to 400.
	Height int
	// PieceSize is the side of the piece's square body, 30 to 80 pixels;
	// its tabs add a fifth.
	PieceSize int
	// Tolerance is how many pixels the piece may be off, 1 to 10, within
	// SliderMaxBlindRate.
	Tolerance int
	// TTL is how many seconds a visitor has to solve it, at least one.
	TTL int
	// MinDuration is the shortest drag accepted, in milliseconds, 0 to
	// 5000 and shorter than the lifetime.
	MinDuration int
	// Backgrounds are pictures to cut the puzzle from (JPEG, PNG or GIF
	// files of at most SliderMaxBackgroundPixels), cropped to fit; none
	// draws one.
	Backgrounds []string
	// MaxMisses is how many wrong answers a client may give within
	// MissWindow, 1 to 100; 0 turns the limit off.
	MaxMisses int
	// MissWindow is how many seconds from a client's first try until its
	// count starts over, 60 to 86400.
	MissWindow int
	// IPv6Prefix is the bits of an IPv6 address that make one client, 1 to
	// 128, as for the filters.
	IPv6Prefix int
	// CacheDirectory is a directory the site's user can write, made when
	// missing, to keep each background's scaled copy in across processes;
	// "" keeps it for the process only.
	CacheDirectory string
}

// DefaultSliderOptions returns PHP's defaults: a 320 x 160 picture, a
// piece of 50 pixels, a tolerance of 4 pixels, five minutes, a drag of at
// least 300 ms, a drawn picture, three misses in ten minutes per IPv4
// address or IPv6 /64, and no cache directory.
func DefaultSliderOptions() SliderOptions {
	return SliderOptions{
		Width: 320, Height: 160, PieceSize: 50, Tolerance: 4, TTL: 300, MinDuration: 300,
		MaxMisses: 3, MissWindow: 600, IPv6Prefix: 64,
	}
}

// SliderCaptcha is a slider puzzle (PHP SliderCaptcha): the visitor drags
// a jigsaw piece into the gap cut out of a picture, or moves it with the
// arrow keys. No third party, no session, no typing. Its upside is
// usability on touch screens, nothing more.
//
// What it does not stop. A script that never looks at the picture and
// posts any x within reach passes (2 × tolerance + 1) / positions of its
// tries, about 5% at the defaults; the constructor refuses options above
// SliderMaxBlindRate, and the miss limit caps the tries. A script that
// looks finds the gap: the shading of the gap changes with every render,
// which defeats a fixed-multiple comparison, but template matching, edge
// detection or a vision model still find it. A fainter decoy gap may be
// cut to its right, for people, to make them look at the shape. The drag
// checks are made by the visitor's browser, so a bot can send any
// duration and trail it likes; they raise the cost of a script, nothing
// more. What holds a scripted client back is the challenge route's
// throttle and the miss limit.
//
// The miss limit: answers are counted per client (an IPv4 address or an
// IPv6 network of IPv6Prefix bits) in the CounterStore. Each answer with
// an authentic token reserves one try with an atomic increment before it
// is checked, so answers posted at once count as they arrive, not after
// their verdicts; a pass clears the count, a miss keeps its try. Once a
// client has used MaxMisses tries within MissWindow seconds of its first,
// Verify refuses without looking and Form says how long to wait. A forged
// token is refused before the count, so nobody can lock out another
// address. Everyone challenged behind one address (a carrier's NAT, an
// office) shares the count; raise MaxMisses, shorten MissWindow or set
// MaxMisses to 0 for a site with many visitors behind shared addresses.
//
// The answer stays on the server's side without server-side state. The
// token is nonce.expires.tokenmac.answermac: the answer HMAC covers the
// nonce, expiry, visitor's IP and the gap's x, and the token HMAC covers
// all of those but x, the answer HMAC included, so a forged or altered
// token is refused before the store is written, as is a malformed answer.
// The first answer posted with a token spends it, right or wrong; then the
// answer HMAC is recomputed for each x within the tolerance of the posted
// one, so x cannot be found offline without the secret.
//
// The behaviour checks, lenient so as not to turn people away: the drag
// lasted at least MinDuration milliseconds and no longer than the token; a
// pointer drag has a trail of at least SliderMinTrailPoints points with
// times that never go back, ends where the answer says, and is not a
// perfectly straight line at a perfectly even speed. Keyboard users leave
// no trail: their answer says SliderKeyboard and only the duration is
// checked.
//
// Every Form call draws two images, inlined as data: URIs: the picture (a
// 256-colour PNG when drawn, a JPEG when cut from a photo of the site's)
// and the piece, a PNG with alpha. The browser script is inlined with the
// page's CSP nonce; the styles come from Styles (HasStyles), for the
// page's <head>.
type SliderCaptcha struct {
	secret   string
	counters contracts.CounterStore
	clock    contracts.Clock
	options  SliderOptions
	// tab is the piece's tab radius.
	tab int
	// span is the width (and height) of the piece's image column.
	span    int
	scripts *scriptSet
	// owned reports whether a kept copy belongs to this process's user
	// (ownedByCurrentUser); the tests stand in for another user's file.
	owned func(fs.FileInfo) bool
}

var (
	_ Captcha   = (*SliderCaptcha)(nil)
	_ HasStyles = (*SliderCaptcha)(nil)
)

// NewSliderCaptcha returns a slider puzzle. The secret is at least 16
// bytes, kept on the server. It returns an error wrapping
// ErrInvalidArgument when an option is out of range or a background
// cannot be used.
func NewSliderCaptcha(secret string, counters contracts.CounterStore, clock contracts.Clock, options SliderOptions) (*SliderCaptcha, error) {
	o := options
	if len(secret) < 16 {
		return nil, invalid("The slider CAPTCHA secret must be at least 16 bytes long.")
	}
	if o.Width < 200 || o.Width > 640 || o.Height < 100 || o.Height > 400 {
		return nil, invalid("The slider CAPTCHA must be 200 to 640 pixels wide and 100 to 400 high, %dx%d given.", o.Width, o.Height)
	}
	if o.PieceSize < 30 || o.PieceSize > 80 {
		return nil, invalid("The slider CAPTCHA piece size must be between 30 and 80 pixels, %d given.", o.PieceSize)
	}
	c := &SliderCaptcha{secret: secret, counters: counters, clock: clock, scripts: driverScripts, owned: ownedByCurrentUser}
	c.tab = o.PieceSize / 5
	c.span = o.PieceSize + c.tab + 2*padding
	c.options = o

	// Room for the piece at the start, a gap clear of it and of the right
	// edge, and a gap that fits the height.
	if o.Width < 3*c.span+20 || o.Height < c.span+8 {
		return nil, invalid("The slider CAPTCHA piece of %d pixels needs a picture at least %dx%d.", o.PieceSize, 3*c.span+20, c.span+8)
	}
	if o.Tolerance < 1 || o.Tolerance > 10 {
		return nil, invalid("The slider CAPTCHA tolerance must be between 1 and 10 pixels, %d given.", o.Tolerance)
	}
	positions := c.lastX() - c.firstX() + 1
	if blind := float64(2*o.Tolerance+1) / float64(positions); blind > SliderMaxBlindRate {
		return nil, invalid(
			"The slider CAPTCHA would let a blind guess pass %.1f%% of the time (a tolerance of %d pixels over %d positions); at most %d%% is allowed: lower the tolerance, or widen the picture or shrink the piece.",
			blind*100, o.Tolerance, positions, int(SliderMaxBlindRate*100),
		)
	}
	if o.TTL < 1 {
		return nil, invalid("The slider CAPTCHA lifetime must be at least one second, %d given.", o.TTL)
	}
	if o.MinDuration < 0 || o.MinDuration > 5000 || o.MinDuration >= o.TTL*1000 {
		return nil, invalid("The slider CAPTCHA minimum duration must be between 0 and 5000 milliseconds and shorter than the lifetime, %d given.", o.MinDuration)
	}
	if o.MaxMisses < 0 || o.MaxMisses > 100 {
		return nil, invalid("The slider CAPTCHA miss limit must be between 0 (off) and 100, %d given.", o.MaxMisses)
	}
	if o.MissWindow < 60 || o.MissWindow > 86400 {
		return nil, invalid("The slider CAPTCHA miss window must be between 60 and 86400 seconds, %d given.", o.MissWindow)
	}
	if o.IPv6Prefix < 1 || o.IPv6Prefix > 128 {
		return nil, invalid("The slider CAPTCHA IPv6 prefix must be between 1 and 128 bits, %d given.", o.IPv6Prefix)
	}
	for _, file := range o.Backgrounds {
		if err := checkPicture(file); err != nil {
			return nil, err
		}
	}
	c.options.Backgrounds = append([]string(nil), o.Backgrounds...)
	return c, nil
}

// Styles returns the slider's styles, for a <style> element in the page's
// <head>. A page of your own must include them, or the puzzle is not laid
// out.
func (c *SliderCaptcha) Styles() string {
	css, _ := assets.ReadFile(sliderStylesheet)
	return string(css)
}

// Form returns the picture with its gap, the piece (a column as high as
// the picture, transparent but for the piece at the gap's height, so only
// x moves), the track, a refresh button, the status line, the answer
// fields and the inlined script. The track and refresh button stay hidden
// until the script runs; until then the status line says what to do when
// it does not. A client over the miss limit gets only the status line,
// saying how long to wait at most: the window counts from its first try,
// and the store cannot say how much of it is left, so :minutes in the text
// is the whole window, rounded up.
//
// The picture and the track are left to right on a right-to-left page too:
// the answer is the gap's x from the picture's left edge.
//
// It returns an error when the store fails, a background cannot be read
// or the script cannot be inlined.
func (c *SliderCaptcha) Form(ctx context.Context, visitor *inspection.Visitor, options FormOptions) (string, error) {
	text := func(key, def string) string { return escape(options.TextOr("slider."+key, def)) }

	if c.options.MaxMisses > 0 {
		misses, err := c.counters.Get(ctx, c.missKey(visitor))
		if err != nil {
			return "", err
		}
		if misses >= c.options.MaxMisses {
			minutes := strconv.Itoa(int(math.Ceil(float64(c.options.MissWindow) / 60)))
			return `<div class="shieldon-slider-captcha" data-locked="true"><p class="shieldon-slider-status" role="status" aria-live="polite">` +
				strings.ReplaceAll(text("locked", "Too many wrong tries. Please wait up to :minutes min, then reload the page."), ":minutes", minutes) +
				`</p></div>`, nil
		}
	}

	script, err := c.scripts.script(sliderScript, options.Nonce)
	if err != nil {
		return "", err
	}
	x := randomInt(c.firstX(), c.lastX())
	y := randomInt(4, c.options.Height-c.span-4)
	decoy, hasDecoy := c.decoy(x)
	picture, mime, piece, err := c.draw(x, y, decoy, hasDecoy)
	if err != nil {
		return "", err
	}

	nonce := randomHex(16)
	expires := strconv.FormatInt(c.clock.Now().Unix()+int64(c.options.TTL), 10)
	answerMAC := c.mac("answer", nonce, expires, visitor.IP(), strconv.Itoa(x))
	token := strings.Join([]string{nonce, expires, c.mac("token", nonce, expires, visitor.IP(), answerMAC), answerMAC}, ".")
	submit := "auto"
	if options.Retry {
		submit = "manual"
	}
	refresh := text("refresh", "Get a new puzzle")

	return fmt.Sprintf(
		`<div class="shieldon-slider-captcha" data-max="%d" data-submit="%s" data-hint="%s" data-done="%s" data-ready="%s">`+
			`<div class="shieldon-slider-panel" dir="ltr">`+
			`<img class="shieldon-slider-picture" src="data:%s;base64,%s" alt="%s" width="%d" height="%d">`+
			`<img class="shieldon-slider-piece" src="data:image/png;base64,%s" alt="" width="%d" height="%d">`+
			`<button type="button" class="shieldon-slider-refresh" aria-label="%s" title="%s" hidden>%s</button>`+
			`</div>`+
			`<div class="shieldon-slider-track" dir="ltr" hidden>`+
			`<span class="shieldon-slider-label" dir="auto" aria-hidden="true">%s</span>`+
			`<div class="shieldon-slider-rail"><div class="shieldon-slider-fill"></div>`+
			`<div class="shieldon-slider-handle" role="slider" tabindex="0" aria-label="%s" aria-valuemin="0" aria-valuemax="%d" aria-valuenow="0"></div>`+
			`</div></div>`+
			`<p class="shieldon-slider-status" role="status" aria-live="polite">%s</p>`+
			`<input type="hidden" name="%s" value="">`+
			`<input type="hidden" name="%s" value="">`+
			`<input type="hidden" name="%s" value="">`+
			`<input type="hidden" name="%s" value="%s">`+
			`</div>%s`,
		c.options.Width-c.span,
		submit,
		text("hint", "Drag the slider, or move it with the arrow keys and press Enter, to fit the piece into the gap."),
		text("done", "Sending your answer…"),
		text("ready", "Press the button to send your answer."),
		mime,
		base64.StdEncoding.EncodeToString(picture),
		text("alt", "A picture with a piece cut out"),
		c.options.Width,
		c.options.Height,
		base64.StdEncoding.EncodeToString(piece),
		c.span,
		c.options.Height,
		refresh,
		refresh,
		refreshIcon,
		text("track", "Drag to fit the piece"),
		text("handle", "Position of the piece"),
		c.options.Width-c.span,
		text("blocked", blockedText),
		SliderAnswer,
		SliderDuration,
		SliderTrail,
		SliderToken,
		token,
		script,
	), nil
}

// Verify checks the answer and the drag against the token, spending the
// token and, with the miss limit on, reserving a try.
func (c *SliderCaptcha) Verify(ctx context.Context, visitor *inspection.Visitor, input url.Values) (bool, error) {
	answer, okAnswer := field(input, SliderAnswer)
	token, okToken := field(input, SliderToken)
	duration, okDuration := field(input, SliderDuration)
	trail, okTrail := field(input, SliderTrail)
	if !okAnswer || !okToken || !okDuration || !okTrail ||
		len(trail) > maxTrailLength ||
		!sliderXPattern.MatchString(answer) || mustAtoi(answer) > c.options.Width-c.span ||
		!sliderDurationPattern.MatchString(duration) {
		return false, nil
	}
	points, ok := parseTrail(trail)
	if !ok {
		return false, nil
	}
	parts := sliderTokenPattern.FindStringSubmatch(token)
	if parts == nil {
		return false, nil
	}
	nonce, expires, tokenMAC, answerMAC := parts[1], parts[2], parts[3], parts[4]
	left := mustAtoi(expires) - int(c.clock.Now().Unix())

	if left <= 0 || left > c.options.TTL+SliderClockSkew || !equal(c.mac("token", nonce, expires, visitor.IP(), answerMAC), tokenMAC) {
		return false, nil
	}

	// Spend the token before looking at the answer, so a wrong answer or a
	// failed drag check costs the puzzle too. A token sent again (a reload
	// that re-posts the form) stops here, before the miss count: it is not
	// a new try.
	if spent, err := c.counters.Increment(ctx, "shieldon:captcha:slider:"+nonce, left); err != nil || spent != 1 {
		return false, err
	}

	misses := c.missKey(visitor)

	// Then reserve a try, with one atomic increment, before the answer is
	// looked at, so answers posted at once each take a try as they arrive.
	// The count lives MissWindow seconds from the first try.
	if c.options.MaxMisses > 0 {
		tries, err := c.counters.Increment(ctx, misses, c.options.MissWindow)
		if err != nil || tries > c.options.MaxMisses {
			return false, err
		}
	}

	x := mustAtoi(answer)
	match := false
	for candidate := x - c.options.Tolerance; candidate <= x+c.options.Tolerance; candidate++ {
		// Every candidate is checked, whether one matched already or not.
		match = equal(c.mac("answer", nonce, expires, visitor.IP(), strconv.Itoa(candidate)), answerMAC) || match
	}

	if match && c.moved(x, mustAtoi(duration), trail == SliderKeyboard, points) {
		if c.options.MaxMisses > 0 {
			if err := c.counters.Forget(ctx, misses); err != nil {
				return false, err
			}
		}
		return true, nil
	}

	// A miss keeps the try it reserved.
	return false, nil
}

func (c *SliderCaptcha) firstX() int { return c.span + 10 }

func (c *SliderCaptcha) lastX() int { return c.options.Width - c.span - 4 }

func (c *SliderCaptcha) missKey(visitor *inspection.Visitor) string {
	return "shieldon:captcha:slider:misses:" + ipnet.ClientKey(visitor.IP(), c.options.IPv6Prefix)
}

func (c *SliderCaptcha) mac(purpose string, values ...string) string {
	return mac(c.secret, append([]string{"shieldon-slider-captcha-v1", purpose}, values...)...)
}

// point is a point of a trail: milliseconds since the start, the piece's
// x and the pointer's vertical drift.
type point struct{ t, x, y int }

// parseTrail reads a trail of "t,x,y" points with ";" between them: one to
// SliderMaxTrailPoints points, t of 1 to 7 digits, x of 1 to 4, y of 1 to
// 4 with an optional "-". The keyboard's trail has no points.
func parseTrail(trail string) ([]point, bool) {
	if trail == SliderKeyboard {
		return nil, true
	}
	items := strings.Split(trail, ";")
	if len(items) > SliderMaxTrailPoints {
		return nil, false
	}
	points := make([]point, len(items))
	for i, item := range items {
		values := strings.Split(item, ",")
		if len(values) != 3 {
			return nil, false
		}
		t, okT := digits(values[0], 7)
		x, okX := digits(values[1], 4)
		y, okY := digits(strings.TrimPrefix(values[2], "-"), 4)
		if !okT || !okX || !okY {
			return nil, false
		}
		if strings.HasPrefix(values[2], "-") {
			y = -y
		}
		points[i] = point{t: t, x: x, y: y}
	}
	return points, true
}

// digits parses 1 to n ASCII digits (leading zeros allowed).
func digits(s string, n int) (int, bool) {
	if len(s) < 1 || len(s) > n {
		return 0, false
	}
	v := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		v = v*10 + int(s[i]-'0')
	}
	return v, true
}

// moved runs the drag checks: how long it took, and for a pointer, its
// trail.
func (c *SliderCaptcha) moved(x, duration int, keyboard bool, points []point) bool {
	if duration < c.options.MinDuration || duration > c.options.TTL*1000 {
		return false
	}
	if keyboard {
		return true
	}
	if len(points) < SliderMinTrailPoints {
		return false
	}
	first, last := points[0], points[len(points)-1]
	if last.t <= first.t || last.t > duration || abs(last.x-x) > c.options.Tolerance {
		return false
	}

	drift := map[int]bool{first.y: true}
	var speeds []float64
	for i := 1; i < len(points); i++ {
		now, before := points[i], points[i-1]
		if now.t < before.t {
			return false
		}
		if now.t > before.t {
			speeds = append(speeds, float64(now.x-before.x)/float64(now.t-before.t))
		}
		drift[now.y] = true
	}

	// A hand drifts up or down, or changes speed; a scripted line at an
	// even speed does neither.
	if len(drift) > 1 {
		return true
	}
	low, high := speeds[0], speeds[0]
	for _, speed := range speeds {
		low, high = math.Min(low, speed), math.Max(high, speed)
	}
	return high-low >= 0.01
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
