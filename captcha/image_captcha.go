package captcha

import (
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

const (
	// ImageAnswer is the form field of the image CAPTCHA's answer.
	ImageAnswer = "shieldon_captcha"
	// ImageToken is the form field of the image CAPTCHA's signed token.
	ImageToken = "shieldon_captcha_token"
	// ImageClockSkew is how many seconds an image CAPTCHA token may be
	// dated beyond its lifetime, for servers whose clocks differ.
	ImageClockSkew = 5
)

// The glyphs of GD's font 5, which PHP draws the code in.
const (
	fontWidth  = 9
	fontHeight = 15
)

var (
	imageTokenPattern    = regexp.MustCompile(`^([a-f0-9]{32})\.(\d{1,12})\.([A-Za-z0-9_-]{43})\.([A-Za-z0-9_-]{43})\z`)
	imageAlphabetPattern = regexp.MustCompile(`^[A-Z0-9]+\z`)
	// whitespace is PCRE's \s: space, \t, \n, \v, \f and \r.
	whitespace = regexp.MustCompile(`[\t\n\v\f\r ]+`)
)

// ImageOptions are the options of the image CAPTCHA.
type ImageOptions struct {
	// Length is how many characters the code has, 4 to 12.
	Length int
	// TTL is how many seconds a visitor has to answer, at least one.
	TTL int
	// Width is the image's width in pixels, 80 to 600.
	Width int
	// Height is the image's height in pixels, 30 to 200.
	Height int
	// Alphabet is the upper-case letters and digits to draw from.
	Alphabet string
}

// DefaultImageOptions returns PHP's defaults: six characters, ten minutes,
// 200 x 64 pixels and an alphabet without look-alikes (0/O, 1/I).
func DefaultImageOptions() ImageOptions {
	return ImageOptions{Length: 6, TTL: 600, Width: 200, Height: 64, Alphabet: "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"}
}

// ImageCaptcha is a CAPTCHA drawn as a picture: the visitor types the
// characters in it (PHP ImageCaptcha). It needs no third-party service and
// no session.
//
// The form carries a signed token instead of server-side state: a random
// nonce, an expiry, an HMAC that proves Shieldon issued them to this IP,
// and an HMAC over the same values and the answer. The answer itself is
// never sent. Each token is good for one try: the first answer posted with
// it spends it in the CounterStore, right or wrong, so an image cannot be
// guessed at repeatedly or replayed. Forged tokens are refused before the
// store is written. The store must be shared by every process, as for the
// filters. A token dated up to ImageClockSkew seconds beyond the lifetime
// passes, for servers whose clocks differ a little; the expiry is signed,
// so this cannot lengthen a token.
//
// Answers are case-insensitive and ignore spaces. An image is no use to
// visitors who cannot see it; offer them the contact link of the challenge
// page, or a provider with an audio fallback (reCAPTCHA v2).
//
// Every Form call draws a new image, a few milliseconds of CPU: every
// challenged request and every wrong answer pays it.
type ImageCaptcha struct {
	secret   string
	counters contracts.CounterStore
	clock    contracts.Clock
	options  ImageOptions
}

var _ Captcha = (*ImageCaptcha)(nil)

// NewImageCaptcha returns an image CAPTCHA. The secret is at least 16
// bytes, kept on the server. It returns an error wrapping
// ErrInvalidArgument when an option is out of range.
func NewImageCaptcha(secret string, counters contracts.CounterStore, clock contracts.Clock, options ImageOptions) (*ImageCaptcha, error) {
	switch {
	case len(secret) < 16:
		return nil, invalid("The image CAPTCHA secret must be at least 16 bytes long.")
	case options.Length < 4 || options.Length > 12:
		return nil, invalid("The image CAPTCHA length must be between 4 and 12, %d given.", options.Length)
	case options.TTL < 1:
		return nil, invalid("The image CAPTCHA lifetime must be at least one second, %d given.", options.TTL)
	case options.Width < 80 || options.Width > 600 || options.Height < 30 || options.Height > 200:
		return nil, invalid("The image CAPTCHA must be 80 to 600 pixels wide and 30 to 200 high.")
	case !imageAlphabetPattern.MatchString(options.Alphabet):
		return nil, invalid("The image CAPTCHA alphabet may only contain upper-case letters and digits.")
	}
	return &ImageCaptcha{secret: secret, counters: counters, clock: clock, options: options}, nil
}

// Form returns the image, a labelled field for the answer and the token.
func (c *ImageCaptcha) Form(_ context.Context, visitor *inspection.Visitor, options FormOptions) (string, error) {
	alphabet := c.options.Alphabet
	code := make([]byte, c.options.Length)
	for i := range code {
		code[i] = alphabet[randomInt(0, len(alphabet)-1)]
	}
	nonce := randomHex(16)
	expires := strconv.FormatInt(c.clock.Now().Unix()+int64(c.options.TTL), 10)
	token := strings.Join([]string{
		nonce,
		expires,
		c.mac("token", nonce, expires, visitor.IP()),
		c.mac("answer", nonce, expires, visitor.IP(), string(code)),
	}, ".")

	return fmt.Sprintf(
		`<div class="shieldon-image-captcha">`+
			`<img src="data:image/png;base64,%s" alt="%s" width="%d" height="%d">`+
			`<label for="shieldon-captcha-answer">%s</label>`+
			`<input id="shieldon-captcha-answer" name="%s" type="text" dir="ltr" required autofocus`+
			` autocomplete="off" autocapitalize="characters" spellcheck="false" maxlength="%d">`+
			`<input type="hidden" name="%s" value="%s">`+
			`</div>`,
		base64.StdEncoding.EncodeToString(c.draw(code)),
		escape(options.TextOr("image.alt", "Distorted characters to type into the field below")),
		c.options.Width,
		c.options.Height,
		escape(options.TextOr("image.label", "Type the characters shown in the image")),
		ImageAnswer,
		c.options.Length*2,
		ImageToken,
		token,
	), nil
}

// Verify checks the answer against the token, spending the token.
func (c *ImageCaptcha) Verify(ctx context.Context, visitor *inspection.Visitor, input url.Values) (bool, error) {
	answer, okAnswer := field(input, ImageAnswer)
	token, okToken := field(input, ImageToken)
	if !okAnswer || !okToken {
		return false, nil
	}
	parts := imageTokenPattern.FindStringSubmatch(token)
	if parts == nil {
		return false, nil
	}
	nonce, expires, tokenMAC, answerMAC := parts[1], parts[2], parts[3], parts[4]
	left := mustAtoi(expires) - int(c.clock.Now().Unix())

	if left <= 0 || left > c.options.TTL+ImageClockSkew || !equal(c.mac("token", nonce, expires, visitor.IP()), tokenMAC) {
		return false, nil
	}

	// Spend the token before comparing, so a wrong answer costs the image too.
	if spent, err := c.counters.Increment(ctx, "shieldon:captcha:"+nonce, left); err != nil || spent != 1 {
		return false, err
	}

	answer = phpstr.Upper(whitespace.ReplaceAllString(answer, ""))
	return len(answer) == c.options.Length && equal(c.mac("answer", nonce, expires, visitor.IP(), answer), answerMAC), nil
}

func (c *ImageCaptcha) mac(purpose string, values ...string) string {
	return mac(c.secret, append([]string{"shieldon-image-captcha-v1", purpose}, values...)...)
}

// draw draws the code in GD's font 5 on a small canvas, scales it up so
// the glyphs blur and stretch, then crosses it with noise, and returns the
// PNG.
func (c *ImageCaptcha) draw(code []byte) []byte {
	step := fontWidth + 5
	text := newCanvas(len(code)*step+8, fontHeight+10)
	fillRect(text, 0, 0, text.Rect.Dx(), text.Rect.Dy(), rgb(248, 250, 252))
	ink := rgb(15, 23, 42)
	for i, char := range code {
		drawGlyph(text, 4+i*step+randomInt(-1, 2), randomInt(1, 9), char, ink)
	}

	width, height := c.options.Width, c.options.Height
	img := resample(text, text.Rect, width, height)
	noise := rgb(71, 85, 105)
	for i := 0; i < 5; i++ {
		thickLine(img, 0, randomInt(0, height-1), width-1, randomInt(0, height-1), noise)
	}
	for i := 0; i < width*height/40; i++ {
		img.SetRGBA(randomInt(0, width-1), randomInt(0, height-1), noise)
	}
	return encodePNG(img)
}

// drawGlyph draws a character of GD's font 5 with its top left corner at
// (x, y), clipped to the canvas (GD imagestring).
func drawGlyph(img *image.RGBA, x, y int, char byte, ink color.RGBA) {
	rows := glyphs[char]
	for row, bits := range rows {
		for column := 0; column < fontWidth; column++ {
			if bits&(1<<(fontWidth-1-column)) != 0 && (image.Point{X: x + column, Y: y + row}).In(img.Rect) {
				img.SetRGBA(x+column, y+row, ink)
			}
		}
	}
}

// mustAtoi parses a string of at most twelve digits, already matched.
func mustAtoi(digits string) int {
	n, _ := strconv.Atoi(digits)
	return n
}
