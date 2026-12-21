package captcha

import (
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/storage"
)

const powCaptchaSecret = "a proof-of-work secret of 32 b.."

// powFixture is the form the browser script is tested against (PHP's
// resources/panel/test/fixtures/proof-of-work-form.html).
const powFixture = "testdata/proof-of-work-form.html"

type powFixtureT struct {
	clock    *clock.Frozen
	counters *storage.InMemoryCounterStore
	captcha  *ProofOfWorkCaptcha
}

// newPowFixture is PHP's beforeEach: the lowest difficulty keeps the
// search in these tests short.
func newPowFixture(t *testing.T) *powFixtureT {
	t.Helper()
	f := &powFixtureT{clock: clock.NewFrozenAt(1_728_000_000)}
	f.counters = storage.NewInMemoryCounterStore(f.clock)
	f.captcha = f.make(t, powCaptchaSecret, f.clock, 1_000, 300)
	return f
}

func (f *powFixtureT) make(t *testing.T, secret string, c *clock.Frozen, maxNumber, ttl int) *ProofOfWorkCaptcha {
	t.Helper()
	captcha, err := NewProofOfWorkCaptcha(secret, f.counters, c, ProofOfWorkOptions{MaxNumber: maxNumber, TTL: ttl})
	if err != nil {
		t.Fatal(err)
	}
	return captcha
}

type powValues struct {
	salt, challenge string
	max             int
	token           string
}

// powChallenge reads the challenge's public values from the form, as the
// browser does.
func powChallenge(html string) powValues {
	m := regexp.MustCompile(`data-salt="([^"]*)" data-challenge="([^"]*)" data-max="([^"]*)"`).FindStringSubmatch(html)
	if m == nil {
		m = []string{"", "", "", "0"}
	}
	limit, _ := strconv.Atoi(m[3])
	return powValues{salt: m[1], challenge: m[2], max: limit, token: submatch(`name="shieldon_pow_token" value="([^"]*)"`, html)}
}

// powSolve does the browser's work: the number whose hash is the challenge.
func powSolve(t *testing.T, html string) string {
	t.Helper()
	c := powChallenge(html)
	for n := 0; n <= c.max; n++ {
		if sha256Hex(c.salt+strconv.Itoa(n)) == c.challenge {
			return strconv.Itoa(n)
		}
	}
	t.Fatal("The challenge has no solution.")
	return ""
}

func powInput(t *testing.T, html string) map[string][]string {
	t.Helper()
	return map[string][]string{ProofOfWorkAnswer: {powSolve(t, html)}, ProofOfWorkToken: {powChallenge(html).token}}
}

// powTamper returns the token with one of its five parts replaced.
func powTamper(token string, part int, value string) string {
	parts := strings.Split(token, ".")
	parts[part] = value
	return strings.Join(parts, ".")
}

// PHP ProofOfWorkCaptchaTest: "renders the challenge, a status line, the
// fields, the script and a fallback"
func TestProofOfWorkRendersTheChallengeAStatusLineTheFieldsTheScriptAndAFallback(t *testing.T) {
	f := newPowFixture(t)
	html := mustForm(t, f.captcha, visitor(t, "192.0.2.1"), FormOptions{})
	c := powChallenge(html)

	if !strings.HasPrefix(html, `<div class="shieldon-pow-captcha" data-salt="`) ||
		!strings.HasSuffix(html, "})(document.currentScript.previousElementSibling);\n</script>") {
		t.Error("wrapped wrong")
	}
	mustContain(t, html,
		`data-max="1000" data-submit="auto" data-working="Checking your browser…" data-done="Done. Continuing…"`,
		`data-ready="Done. Press the button to continue."`,
		`data-failed="Your browser could not finish the check. Send the form to try a new one."`,
		// Until the script replaces it, the status says a script should run
		// here and what to do when it does not: no <noscript> besides.
		`<p class="shieldon-pow-status" role="status" aria-live="polite">This check runs a script in your browser. If this message stays, JavaScript is off or blocked: turn it on and reload the page, or, if it is on, the site&apos;s security settings are blocking the check; please contact the site.</p>`,
		`<input type="hidden" name="shieldon_pow" value="">`,
		`</div><script>(function (shieldonElement) {`,
		`function challengeForm(container, go)`,
		`function solve(salt, challenge, max)`,
	)
	mustNotContain(t, html, "<noscript>")
	if !regexp.MustCompile(`^[a-f0-9]{32}$`).MatchString(c.salt) || !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(c.challenge) || c.max != 1_000 {
		t.Errorf("values %+v", c)
	}
	if !regexp.MustCompile(`^` + c.salt + `\.1728000300\.1000\.` + c.challenge + `\.[\w-]{43}$`).MatchString(c.token) {
		t.Errorf("token %q", c.token)
	}
}

// PHP ProofOfWorkCaptchaTest: "waits for the visitor after a failed try"
func TestProofOfWorkWaitsForTheVisitorAfterAFailedTry(t *testing.T) {
	f := newPowFixture(t)
	mustContain(t, mustForm(t, f.captcha, visitor(t, "192.0.2.1"), FormOptions{Retry: true}), `data-max="1000" data-submit="manual"`)
}

// PHP ProofOfWorkCaptchaTest: "draws a new salt and number for every form"
func TestProofOfWorkDrawsANewSaltAndNumberForEveryForm(t *testing.T) {
	f := newPowFixture(t)
	v := visitor(t, "192.0.2.1")
	first := powChallenge(mustForm(t, f.captcha, v, FormOptions{}))
	second := powChallenge(mustForm(t, f.captcha, v, FormOptions{}))

	if first.salt == second.salt || first.challenge == second.challenge {
		t.Error("the same challenge twice")
	}
}

// PHP ProofOfWorkCaptchaTest: "adds the CSP nonce to the script and
// escapes the translated texts"
func TestProofOfWorkAddsTheCSPNonceToTheScriptAndEscapesTheTranslatedTexts(t *testing.T) {
	f := newPowFixture(t)
	html := mustForm(t, f.captcha, visitor(t, "192.0.2.1"), FormOptions{Locale: "ja", Nonce: `"n0nce"`, Text: map[string]string{
		"pow.blocked": "<script>",
		"pow.working": "<b>確認中</b>",
		"pow.done":    "a&b",
		"pow.ready":   "it's",
		"pow.failed":  `"failed"`,
	}})

	mustContain(t, html,
		`<script nonce="&quot;n0nce&quot;">(function (shieldonElement) {`,
		`data-working="&lt;b&gt;確認中&lt;/b&gt;" data-done="a&amp;b" data-ready="it&apos;s" data-failed="&quot;failed&quot;"`,
		`aria-live="polite">&lt;script&gt;</p>`,
	)
}

// PHP ProofOfWorkCaptchaTest: "renders what the browser script is tested
// against"
func TestProofOfWorkRendersWhatTheBrowserScriptIsTestedAgainst(t *testing.T) {
	// The fixture is a form rendered by PHP, with the script left out.
	// Comparing the markup around the random values keeps the two in step.
	f := newPowFixture(t)
	v := visitor(t, "192.0.2.1")
	shape := func(html string) string {
		for _, r := range [][2]string{
			{`(?s)<script>.*</script>`, `<script></script>`},
			{`"[a-f0-9]{32}"`, `"SALT"`},
			{`"[a-f0-9]{64}"`, `"CHALLENGE"`},
			{`value="[a-f0-9]{32}\.[^"]+"`, `value="TOKEN"`},
		} {
			html = regexp.MustCompile(r[0]).ReplaceAllString(html, r[1])
		}
		return html
	}
	data, err := os.ReadFile(powFixture)
	if err != nil {
		t.Fatal(err)
	}
	fixture := strings.TrimSpace(string(data))

	if shape(fixture) != shape(mustForm(t, f.captcha, v, FormOptions{})) {
		t.Errorf("the form differs from the fixture:\n%s\n%s", shape(fixture), shape(mustForm(t, f.captcha, v, FormOptions{})))
	}
	// The script's tests find 301 for it, and this driver takes 301: the
	// PHP token verifies here, so the signatures match PHP's.
	if got := powSolve(t, fixture); got != "301" {
		t.Errorf("solution %s", got)
	}
	if !mustVerify(t, f.captcha, v, map[string][]string{ProofOfWorkAnswer: {"301"}, ProofOfWorkToken: {powChallenge(fixture).token}}) {
		t.Error("the PHP token is refused")
	}
}

// PHP ProofOfWorkCaptchaTest: "accepts the number that hashes to the
// challenge, once"
func TestProofOfWorkAcceptsTheNumberThatHashesToTheChallengeOnce(t *testing.T) {
	f := newPowFixture(t)
	v := visitor(t, "192.0.2.1")
	input := powInput(t, mustForm(t, f.captcha, v, FormOptions{}))

	if !mustVerify(t, f.captcha, v, input) || mustVerify(t, f.captcha, v, input) {
		t.Error("not exactly once")
	}
}

// signedPow returns a token for a known secret number, rebuilt and
// re-signed the way Form does it.
func signedPow(f *powFixtureT, salt string, n int) string {
	challenge := sha256Hex(salt + strconv.Itoa(n))
	return strings.Join([]string{salt, "1728000300", "1000", challenge, f.captcha.mac(salt, "1728000300", "1000", challenge, "192.0.2.1")}, ".")
}

// PHP ProofOfWorkCaptchaTest: "accepts a solution at either end of the range"
func TestProofOfWorkAcceptsASolutionAtEitherEndOfTheRange(t *testing.T) {
	for _, n := range []int{0, 1_000} {
		f := newPowFixture(t)
		v := visitor(t, "192.0.2.1")
		salt := powChallenge(mustForm(t, f.captcha, v, FormOptions{})).salt

		if !mustVerify(t, f.captcha, v, map[string][]string{ProofOfWorkAnswer: {strconv.Itoa(n)}, ProofOfWorkToken: {signedPow(f, salt, n)}}) {
			t.Errorf("%d is refused", n)
		}
	}
}

// PHP ProofOfWorkCaptchaTest: "spends the token on a wrong number"
func TestProofOfWorkSpendsTheTokenOnAWrongNumber(t *testing.T) {
	f := newPowFixture(t)
	v := visitor(t, "192.0.2.1")
	html := mustForm(t, f.captcha, v, FormOptions{})
	right := powSolve(t, html)
	n, _ := strconv.Atoi(right)
	wrong := strconv.Itoa((n + 1) % 1_001)

	if mustVerify(t, f.captcha, v, map[string][]string{ProofOfWorkAnswer: {wrong}, ProofOfWorkToken: {powChallenge(html).token}}) ||
		mustVerify(t, f.captcha, v, powInput(t, html)) {
		t.Error("passed")
	}
}

// PHP ProofOfWorkCaptchaTest: "refuses a number above the maximum even
// when it hashes right"
func TestProofOfWorkRefusesANumberAboveTheMaximumEvenWhenItHashesRight(t *testing.T) {
	f := newPowFixture(t)
	v := visitor(t, "192.0.2.1")
	salt := powChallenge(mustForm(t, f.captcha, v, FormOptions{})).salt

	if mustVerify(t, f.captcha, v, map[string][]string{ProofOfWorkAnswer: {"1001"}, ProofOfWorkToken: {signedPow(f, salt, 1001)}}) {
		t.Error("passed")
	}
}

// PHP ProofOfWorkCaptchaTest: "refuses a token issued to another IP
// address without spending it"
func TestProofOfWorkRefusesATokenIssuedToAnotherIPAddressWithoutSpendingIt(t *testing.T) {
	f := newPowFixture(t)
	v := visitor(t, "192.0.2.1")
	input := powInput(t, mustForm(t, f.captcha, v, FormOptions{}))

	if mustVerify(t, f.captcha, visitor(t, "192.0.2.2"), input) || !mustVerify(t, f.captcha, v, input) {
		t.Error("wrong verdicts")
	}
}

// PHP ProofOfWorkCaptchaTest: "refuses an expired token"
func TestProofOfWorkRefusesAnExpiredToken(t *testing.T) {
	f := newPowFixture(t)
	v := visitor(t, "192.0.2.1")
	input := powInput(t, mustForm(t, f.captcha, v, FormOptions{}))
	f.clock.Advance(300 * time.Second)

	if mustVerify(t, f.captcha, v, input) {
		t.Error("passed")
	}
}

// PHP ProofOfWorkCaptchaTest: "accepts a token until its last second"
func TestProofOfWorkAcceptsATokenUntilItsLastSecond(t *testing.T) {
	f := newPowFixture(t)
	v := visitor(t, "192.0.2.1")
	input := powInput(t, mustForm(t, f.captcha, v, FormOptions{}))
	f.clock.Advance(299 * time.Second)

	if !mustVerify(t, f.captcha, v, input) {
		t.Error("refused")
	}
}

// PHP ProofOfWorkCaptchaTest: "allows a few seconds of clock skew between
// servers, no more"
func TestProofOfWorkAllowsAFewSecondsOfClockSkewBetweenServersNoMore(t *testing.T) {
	for name, tc := range map[string]struct {
		ahead  int64
		passes bool
	}{
		"in step":               {0, true},
		"the most skew allowed": {ProofOfWorkClockSkew, true},
		"one second more":       {ProofOfWorkClockSkew + 1, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPowFixture(t)
			v := visitor(t, "192.0.2.1")
			// Issued by a server whose clock runs ahead of this one.
			other := f.make(t, powCaptchaSecret, clock.NewFrozenAt(1_728_000_000+tc.ahead), 1_000, 300)

			if got := mustVerify(t, f.captcha, v, powInput(t, mustForm(t, other, v, FormOptions{}))); got != tc.passes {
				t.Errorf("passes %v", got)
			}
		})
	}
}

// PHP ProofOfWorkCaptchaTest: "refuses a token that expires later than the
// lifetime allows"
func TestProofOfWorkRefusesATokenThatExpiresLaterThanTheLifetimeAllows(t *testing.T) {
	// A secret shared with a driver configured with a longer lifetime signs
	// tokens this one must not honour.
	f := newPowFixture(t)
	v := visitor(t, "192.0.2.1")
	longer := f.make(t, powCaptchaSecret, f.clock, 1_000, 3_600)
	input := powInput(t, mustForm(t, longer, v, FormOptions{}))

	if mustVerify(t, f.captcha, v, input) || !mustVerify(t, longer, v, input) {
		t.Error("wrong verdicts")
	}
}

// PHP ProofOfWorkCaptchaTest: "refuses a token signed with another secret
// or tampered with, without spending it"
func TestProofOfWorkRefusesATokenSignedWithAnotherSecretOrTamperedWithWithoutSpendingIt(t *testing.T) {
	for name, tc := range map[string]struct {
		part  int
		value func(string) string
	}{
		"another salt":        {0, func(string) string { return strings.Repeat("a", 32) }},
		"a later expiry":      {1, func(e string) string { n, _ := strconv.Atoi(e); return strconv.Itoa(n + 60) }},
		"another maximum":     {2, func(string) string { return "999" }},
		"an easier challenge": {3, func(string) string { return sha256Hex("a known input") }},
		"another MAC":         {4, func(string) string { return strings.Repeat("A", 43) }},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPowFixture(t)
			v := visitor(t, "192.0.2.1")
			html := mustForm(t, f.captcha, v, FormOptions{})
			input := powInput(t, html)
			token := input[ProofOfWorkToken][0]
			tampered := powTamper(token, tc.part, tc.value(strings.Split(token, ".")[tc.part]))

			if tampered == token {
				t.Fatal("not tampered with")
			}
			if mustVerify(t, f.captcha, v, map[string][]string{ProofOfWorkAnswer: input[ProofOfWorkAnswer], ProofOfWorkToken: {tampered}}) {
				t.Error("passed")
			}
			if n, _ := f.counters.Get(ctx, "shieldon:captcha:pow:"+powChallenge(html).salt); n != 0 {
				t.Error("the token was spent")
			}
			if !mustVerify(t, f.captcha, v, input) {
				t.Error("the right answer is refused")
			}
		})
	}
}

// PHP ProofOfWorkCaptchaTest: "refuses a token from a driver with another
// secret"
func TestProofOfWorkRefusesATokenFromADriverWithAnotherSecret(t *testing.T) {
	f := newPowFixture(t)
	v := visitor(t, "192.0.2.1")
	other := f.make(t, strings.Repeat("x", 32), f.clock, 1_000, 300)
	html := mustForm(t, other, v, FormOptions{})

	if mustVerify(t, f.captcha, v, powInput(t, html)) {
		t.Error("passed")
	}
	if n, _ := f.counters.Get(ctx, "shieldon:captcha:pow:"+powChallenge(html).salt); n != 0 {
		t.Error("the token was spent")
	}
}

// PHP ProofOfWorkCaptchaTest: "refuses missing, malformed or oversized
// fields without spending the token"
func TestProofOfWorkRefusesMissingMalformedOrOversizedFieldsWithoutSpendingTheToken(t *testing.T) {
	for name, change := range map[string]func(answer, token string) map[string][]string{
		"nothing":   func(string, string) map[string][]string { return map[string][]string{} },
		"no token":  func(a, _ string) map[string][]string { return map[string][]string{ProofOfWorkAnswer: {a}} },
		"no answer": func(_, tk string) map[string][]string { return map[string][]string{ProofOfWorkToken: {tk}} },
		"array answer": func(a, tk string) map[string][]string {
			return map[string][]string{ProofOfWorkAnswer: {a, a}, ProofOfWorkToken: {tk}}
		},
		"array token": func(a, tk string) map[string][]string {
			return map[string][]string{ProofOfWorkAnswer: {a}, ProofOfWorkToken: {tk, tk}}
		},
		"empty answer": func(_, tk string) map[string][]string {
			return map[string][]string{ProofOfWorkAnswer: {""}, ProofOfWorkToken: {tk}}
		},
		"negative answer": func(_, tk string) map[string][]string {
			return map[string][]string{ProofOfWorkAnswer: {"-1"}, ProofOfWorkToken: {tk}}
		},
		"leading zero": func(a, tk string) map[string][]string {
			return map[string][]string{ProofOfWorkAnswer: {"0" + a}, ProofOfWorkToken: {tk}}
		},
		"spaces": func(a, tk string) map[string][]string {
			return map[string][]string{ProofOfWorkAnswer: {" " + a}, ProofOfWorkToken: {tk}}
		},
		"trailing newline": func(a, tk string) map[string][]string {
			return map[string][]string{ProofOfWorkAnswer: {a + "\n"}, ProofOfWorkToken: {tk}}
		},
		"decimal": func(a, tk string) map[string][]string {
			return map[string][]string{ProofOfWorkAnswer: {a + ".0"}, ProofOfWorkToken: {tk}}
		},
		"oversized answer": func(_, tk string) map[string][]string {
			return map[string][]string{ProofOfWorkAnswer: {strings.Repeat("9", 100_000)}, ProofOfWorkToken: {tk}}
		},
		"malformed token": func(a, _ string) map[string][]string {
			return map[string][]string{ProofOfWorkAnswer: {a}, ProofOfWorkToken: {"not a token"}}
		},
		"token with a newline": func(a, tk string) map[string][]string {
			return map[string][]string{ProofOfWorkAnswer: {a}, ProofOfWorkToken: {tk + "\n"}}
		},
		"oversized token": func(a, tk string) map[string][]string {
			return map[string][]string{ProofOfWorkAnswer: {a}, ProofOfWorkToken: {tk + strings.Repeat("a", 100_000)}}
		},
		"upper-case challenge": func(a, tk string) map[string][]string {
			return map[string][]string{ProofOfWorkAnswer: {a}, ProofOfWorkToken: {powTamper(tk, 3, strings.ToUpper(strings.Split(tk, ".")[3]))}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPowFixture(t)
			v := visitor(t, "192.0.2.1")
			input := powInput(t, mustForm(t, f.captcha, v, FormOptions{}))

			if mustVerify(t, f.captcha, v, change(input[ProofOfWorkAnswer][0], input[ProofOfWorkToken][0])) {
				t.Error("passed")
			}
			if !mustVerify(t, f.captcha, v, input) {
				t.Error("the token was spent")
			}
		})
	}
}

// PHP ProofOfWorkCaptchaTest: "uses the default difficulty when none is given"
func TestProofOfWorkUsesTheDefaultDifficultyWhenNoneIsGiven(t *testing.T) {
	f := newPowFixture(t)
	captcha, err := NewProofOfWorkCaptcha(powCaptchaSecret, f.counters, f.clock, DefaultProofOfWorkOptions())
	if err != nil {
		t.Fatal(err)
	}
	if got := powChallenge(mustForm(t, captcha, visitor(t, "192.0.2.1"), FormOptions{})).max; got != ProofOfWorkDefaultMaxNumber || ProofOfWorkDefaultMaxNumber != 250_000 {
		t.Errorf("max %d", got)
	}
}

// PHP ProofOfWorkCaptchaTest: "accepts the extreme difficulties"
func TestProofOfWorkAcceptsTheExtremeDifficulties(t *testing.T) {
	for _, limit := range []int{ProofOfWorkMinMaxNumber, ProofOfWorkMaxMaxNumber} {
		f := newPowFixture(t)
		captcha := f.make(t, powCaptchaSecret, f.clock, limit, 300)
		if got := powChallenge(mustForm(t, captcha, visitor(t, "192.0.2.1"), FormOptions{})).max; got != limit {
			t.Errorf("max %d, want %d", got, limit)
		}
	}
}

// PHP ProofOfWorkCaptchaTest: "rejects unsafe options"
func TestProofOfWorkRejectsUnsafeOptions(t *testing.T) {
	f := newPowFixture(t)
	for name, tc := range map[string]struct {
		secret  string
		options ProofOfWorkOptions
		message string
	}{
		"short secret": {strings.Repeat("s", 15), DefaultProofOfWorkOptions(), "The proof-of-work CAPTCHA secret must be at least 16 bytes long."},
		"too easy":     {powCaptchaSecret, ProofOfWorkOptions{MaxNumber: 999, TTL: 300}, "The proof-of-work CAPTCHA difficulty must be between 1000 and 10000000, 999 given."},
		"too hard":     {powCaptchaSecret, ProofOfWorkOptions{MaxNumber: 10_000_001, TTL: 300}, "The proof-of-work CAPTCHA difficulty must be between 1000 and 10000000, 10000001 given."},
		"no lifetime":  {powCaptchaSecret, ProofOfWorkOptions{MaxNumber: 1_000, TTL: 0}, "The proof-of-work CAPTCHA lifetime must be at least one second, 0 given."},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewProofOfWorkCaptcha(tc.secret, f.counters, f.clock, tc.options)
			wantInvalid(t, err, tc.message)
		})
	}
}

// Go: a store that fails, or a script that cannot be inlined, is an error.
func TestProofOfWorkReportsStoreAndScriptFailures(t *testing.T) {
	f := newPowFixture(t)
	v := visitor(t, "192.0.2.1")
	captcha, _ := NewProofOfWorkCaptcha(powCaptchaSecret, &fakes.FlakyCounters{Inner: f.counters, FailAt: 1}, f.clock, ProofOfWorkOptions{MaxNumber: 1_000, TTL: 300})
	if ok, err := captcha.Verify(ctx, v, powInput(t, mustForm(t, captcha, v, FormOptions{}))); ok || !errors.Is(err, fakes.ErrFlaky) {
		t.Errorf("store: %v, %v", ok, err)
	}

	captcha.scripts = newScriptSet(fstest.MapFS{})
	if _, err := captcha.Form(ctx, v, FormOptions{}); !errors.Is(err, ErrScript) {
		t.Errorf("script: %v", err)
	}
}
