package captcha

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/inspection"
)

const (
	// ProofOfWorkAnswer is the form field of the number the browser found.
	ProofOfWorkAnswer = "shieldon_pow"
	// ProofOfWorkToken is the form field of the proof-of-work signed token.
	ProofOfWorkToken = "shieldon_pow_token"
	// ProofOfWorkDefaultMaxNumber is the default difficulty. Worst case, every
	// number tried: about 0.3 seconds in desktop Chrome, 1 to 1.5 seconds
	// on a mid-range phone and about 3 on an old low-end one. The average
	// is half of that.
	ProofOfWorkDefaultMaxNumber = 250_000
	// ProofOfWorkMinMaxNumber is the lowest difficulty accepted.
	ProofOfWorkMinMaxNumber = 1_000
	// ProofOfWorkMaxMaxNumber is the highest difficulty accepted: beyond it old
	// phones take minutes. The script has the same limit.
	ProofOfWorkMaxMaxNumber = 10_000_000
	// ProofOfWorkClockSkew is how many seconds a token may be dated beyond its
	// lifetime, for servers whose clocks differ.
	ProofOfWorkClockSkew = 5

	powScript = "assets/scripts/proof-of-work.js"
)

var (
	powTokenPattern = regexp.MustCompile(`^([a-f0-9]{32})\.(\d{1,12})\.(\d{1,8})\.([a-f0-9]{64})\.([A-Za-z0-9_-]{43})\z`)
	// powAnswerPattern is a whole number without leading zeros, no longer
	// than ProofOfWorkMaxMaxNumber.
	powAnswerPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,7})\z`)
)

// ProofOfWorkOptions are the options of the proof-of-work check.
type ProofOfWorkOptions struct {
	// MaxNumber is the difficulty: the highest number the browser may have
	// to try, ProofOfWorkMinMaxNumber to ProofOfWorkMaxMaxNumber.
	MaxNumber int
	// TTL is how many seconds the visitor's browser has to solve and send
	// it, at least one.
	TTL int
}

// DefaultProofOfWorkOptions returns PHP's defaults: ProofOfWorkDefaultMaxNumber
// and five minutes.
func DefaultProofOfWorkOptions() ProofOfWorkOptions {
	return ProofOfWorkOptions{MaxNumber: ProofOfWorkDefaultMaxNumber, TTL: 300}
}

// ProofOfWorkCaptcha is a proof-of-work check (PHP ProofOfWorkCaptcha):
// the visitor's browser runs a script that finds a number, then submits
// the form on its own. Nothing to type or click, no third party, no cookie,
// and it works on plain-HTTP pages.
//
// What it proves is that the client runs JavaScript; the CPU it burns is
// not the point. A scripted solver pays a few milliseconds per token, so
// such a client is held back only by the challenge route's throttle. Sites
// that must stop scrapers should use the image CAPTCHA, Turnstile or
// reCAPTCHA.
//
// The server picks a random salt and a secret number n from 0 to
// MaxNumber, and publishes challenge = SHA-256(salt . n). The browser
// tries every number until one hashes to the challenge; the server checks
// the answer with a single hash. The salt is the token's random nonce.
//
// The form carries a signed token instead of server-side state:
// nonce.expires.max.challenge.mac. One HMAC covers every value before it
// and the visitor's IP, so no part can be swapped, extended or moved to
// another address. Forged tokens are refused before the CounterStore is
// touched. Each token is good for one try: the first answer posted with it
// spends it, right or wrong, so the server cannot be used to test numbers.
// The store must be shared by every process. A token dated up to
// ProofOfWorkClockSkew seconds beyond the lifetime passes.
//
// The browser script (assets/scripts/proof-of-work.js) is inlined with the
// page's CSP nonce: with a Content-Security-Policy, the page must pass its
// nonce (FormOptions) or the script is blocked. After a failed try
// (FormOptions.Retry) it waits for the visitor to press the button instead
// of sending the form itself.
type ProofOfWorkCaptcha struct {
	secret   string
	counters contracts.CounterStore
	clock    contracts.Clock
	options  ProofOfWorkOptions
	scripts  *scriptSet
}

var _ Captcha = (*ProofOfWorkCaptcha)(nil)

// NewProofOfWorkCaptcha returns a proof-of-work check. The secret is at
// least 16 bytes, kept on the server. It returns an error wrapping
// ErrInvalidArgument when an option is out of range.
func NewProofOfWorkCaptcha(secret string, counters contracts.CounterStore, clock contracts.Clock, options ProofOfWorkOptions) (*ProofOfWorkCaptcha, error) {
	switch {
	case len(secret) < 16:
		return nil, invalid("The proof-of-work CAPTCHA secret must be at least 16 bytes long.")
	case options.MaxNumber < ProofOfWorkMinMaxNumber || options.MaxNumber > ProofOfWorkMaxMaxNumber:
		return nil, invalid("The proof-of-work CAPTCHA difficulty must be between %d and %d, %d given.", ProofOfWorkMinMaxNumber, ProofOfWorkMaxMaxNumber, options.MaxNumber)
	case options.TTL < 1:
		return nil, invalid("The proof-of-work CAPTCHA lifetime must be at least one second, %d given.", options.TTL)
	}
	return &ProofOfWorkCaptcha{secret: secret, counters: counters, clock: clock, options: options, scripts: driverScripts}, nil
}

// Form returns the challenge's values and texts in data attributes, a
// status line the script takes over, the answer and token fields and the
// inlined script. Until the script runs, the status line covers both
// reasons it may not (JavaScript off, or blocked by the page's CSP), so
// there is no separate <noscript> message to contradict it. It returns an
// error wrapping ErrScript when the script cannot be inlined.
func (c *ProofOfWorkCaptcha) Form(_ context.Context, visitor *inspection.Visitor, options FormOptions) (string, error) {
	script, err := c.scripts.script(powScript, options.Nonce)
	if err != nil {
		return "", err
	}
	nonce := randomHex(16)
	limit := strconv.Itoa(c.options.MaxNumber)
	challenge := sha256Hex(nonce + strconv.Itoa(randomInt(0, c.options.MaxNumber)))
	expires := strconv.FormatInt(c.clock.Now().Unix()+int64(c.options.TTL), 10)
	token := strings.Join([]string{nonce, expires, limit, challenge, c.mac(nonce, expires, limit, challenge, visitor.IP())}, ".")
	submit := "auto"
	if options.Retry {
		submit = "manual"
	}

	return fmt.Sprintf(
		`<div class="shieldon-pow-captcha" data-salt="%s" data-challenge="%s" data-max="%s" data-submit="%s"`+
			` data-working="%s" data-done="%s" data-ready="%s" data-failed="%s">`+
			`<p class="shieldon-pow-status" role="status" aria-live="polite">%s</p>`+
			`<input type="hidden" name="%s" value="">`+
			`<input type="hidden" name="%s" value="%s">`+
			`</div>%s`,
		nonce,
		challenge,
		limit,
		submit,
		escape(options.TextOr("pow.working", "Checking your browser…")),
		escape(options.TextOr("pow.done", "Done. Continuing…")),
		escape(options.TextOr("pow.ready", "Done. Press the button to continue.")),
		escape(options.TextOr("pow.failed", "Your browser could not finish the check. Send the form to try a new one.")),
		escape(options.TextOr("pow.blocked", blockedText)),
		ProofOfWorkAnswer,
		ProofOfWorkToken,
		token,
		script,
	), nil
}

// blockedText is the status of the self-hosted checks until their script
// runs.
const blockedText = "This check runs a script in your browser. If this message stays, JavaScript is off or blocked: turn it on and reload the page, or, if it is on, the site's security settings are blocking the check; please contact the site."

// Verify checks the number against the token, spending the token.
func (c *ProofOfWorkCaptcha) Verify(ctx context.Context, visitor *inspection.Visitor, input url.Values) (bool, error) {
	answer, okAnswer := field(input, ProofOfWorkAnswer)
	token, okToken := field(input, ProofOfWorkToken)
	if !okAnswer || !okToken || !powAnswerPattern.MatchString(answer) {
		return false, nil
	}
	parts := powTokenPattern.FindStringSubmatch(token)
	if parts == nil {
		return false, nil
	}
	nonce, expires, limit, challenge, tokenMAC := parts[1], parts[2], parts[3], parts[4], parts[5]
	left := mustAtoi(expires) - int(c.clock.Now().Unix())

	if left <= 0 || left > c.options.TTL+ProofOfWorkClockSkew || !equal(c.mac(nonce, expires, limit, challenge, visitor.IP()), tokenMAC) {
		return false, nil
	}

	// Spend the token before comparing, so each costs a full search and
	// the server cannot be asked whether a number is right.
	if spent, err := c.counters.Increment(ctx, "shieldon:captcha:pow:"+nonce, left); err != nil || spent != 1 {
		return false, err
	}

	return mustAtoi(answer) <= mustAtoi(limit) && equal(challenge, sha256Hex(nonce+answer)), nil
}

func (c *ProofOfWorkCaptcha) mac(values ...string) string {
	return mac(c.secret, append([]string{"shieldon-pow-captcha-v1"}, values...)...)
}

// sha256Hex is PHP's hash('sha256', ...).
func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
