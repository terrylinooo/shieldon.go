// Package captcha holds the CAPTCHAs a challenged visitor solves to prove
// they are a person (src/Core/Captcha in PHP): the self-hosted image,
// slider and proof-of-work checks, Google reCAPTCHA v2 and v3, Cloudflare
// Turnstile, the form poster the providers' checks use, and the escaping
// of the HTML fragments they render.
//
// Every driver renders its part of a challenge form with Form and checks
// what the visitor sent back with Verify. Drivers keep no state between
// the two calls, so the form and the answer may be handled by different
// processes or servers; the self-hosted ones sign a token instead and spend
// it in a shared contracts.CounterStore. All randomness comes from
// crypto/rand, and every comparison of a MAC, a hash or an answer is
// constant-time.
package captcha

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/terrylinooo/shieldon.go/inspection"
)

// Captcha is a CAPTCHA a challenged visitor solves (PHP CaptchaInterface).
//
// A driver renders its part of the challenge form and later checks what
// the visitor sent back. Drivers keep no state between the two calls, so
// the form and the answer may be handled by different processes.
type Captcha interface {
	// Form returns the form fields and scripts of the challenge, as an HTML
	// fragment placed inside a <form method="post">. Every value in it is
	// escaped. It returns an error only when a store or file it needs
	// fails.
	Form(ctx context.Context, visitor *inspection.Visitor, options FormOptions) (string, error)

	// Verify reports whether the posted form fields (the parsed request
	// body) solve the challenge for this visitor. Any error (a missing
	// field, a provider that cannot be reached, a store that fails) is a
	// failure, never a pass; the error, if any, says why, for logging.
	Verify(ctx context.Context, visitor *inspection.Visitor, input url.Values) (bool, error)
}

// HasStyles is a CAPTCHA whose form needs styles of its own.
//
// The page puts them in a <style> element in its <head>, with the CSP
// nonce if it has one, so the form's markup carries no style attribute for
// a policy to refuse. A page of your own must do this for any driver that
// implements it.
type HasStyles interface {
	// Styles returns a stylesheet, as plain CSS without a <style> element.
	Styles() string
}

// ErrInvalidArgument is wrapped by every error a constructor of this
// package returns for an option out of range (PHP
// InvalidArgumentException).
var ErrInvalidArgument = errors.New("captcha: invalid argument")

// argumentError is an ErrInvalidArgument whose message is the PHP sentence.
type argumentError struct{ msg string }

func (e *argumentError) Error() string { return e.msg }
func (e *argumentError) Unwrap() error { return ErrInvalidArgument }

func invalid(format string, args ...any) error {
	return &argumentError{msg: fmt.Sprintf(format, args...)}
}

// field returns the one value of a posted field. A field that is missing
// or sent more than once is no answer (PHP refuses a field that is not a
// string, such as name[]=...).
func field(input url.Values, name string) (string, bool) {
	values := input[name]
	if len(values) != 1 {
		return "", false
	}
	return values[0], true
}

// mac signs values with the secret: HMAC-SHA256 over the values joined by
// "\n", in base64url without padding (43 characters).
func mac(secret string, values ...string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(strings.Join(values, "\n")))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

// equal compares two strings in constant time (PHP hash_equals).
func equal(known, given string) bool {
	return hmac.Equal([]byte(known), []byte(given))
}
