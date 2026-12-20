package captcha

import (
	"regexp"
	"strings"
)

// FormOptions says how a CAPTCHA renders its form (PHP FormOptions): the
// visitor's language, the page's Content-Security-Policy nonce, the
// translated texts and whether the visitor's last try failed. The zero
// value is English, no nonce, the drivers' own texts and a first try.
//
// Text keys are prefixed with the driver that shows them, so a new driver
// only needs entries in the language files: "noscript" (shared: shown when
// a CAPTCHA needs JavaScript and it is off), "image.label" and "image.alt"
// (the image CAPTCHA's field label and alternative text), "pow.blocked",
// "pow.working", "pow.done", "pow.ready" and "pow.failed" (the
// proof-of-work status before its script runs, while it works, once it
// submits, once it waits for the visitor and when it could not finish),
// "slider.blocked", "slider.hint", "slider.track", "slider.done",
// "slider.ready", "slider.alt", "slider.handle", "slider.refresh" and
// "slider.locked" (the slider puzzle's status before its script runs, its
// keyboard hint, the text in its track, the two finishing texts, the
// picture's alternative text, the names of the handle and the refresh
// button, and the miss limit's message, whose :minutes the driver fills
// in). A driver of your own uses a prefix of its own. Missing keys fall
// back to the driver's English.
//
// Retry matters to drivers that send the form by themselves (the
// proof-of-work check, the slider): after a failed try they wait for the
// visitor instead, so a check that keeps failing does not loop. The image
// CAPTCHA and the providers' widgets never send the form themselves.
type FormOptions struct {
	// Locale is a language tag such as "zh_TW" or "zh-TW"; Language
	// normalizes it.
	Locale string
	// Nonce is the page's CSP nonce, or "" for none.
	Nonce string
	// Text holds translated texts by key.
	Text map[string]string
	// Retry is set when the visitor's last answer failed.
	Retry bool
}

// localePattern is a BCP 47 tag of letters and digits after "_" became "-".
var localePattern = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*\z`)

// Language returns the locale as a BCP 47 tag, such as "en" or "zh-TW":
// "_" becomes "-", and anything that is not a language tag becomes "en".
func (o FormOptions) Language() string {
	locale := strings.ReplaceAll(o.Locale, "_", "-")
	if !localePattern.MatchString(locale) {
		return "en"
	}
	return locale
}

// TextOr returns the translated text for key, or def when there is none.
func (o FormOptions) TextOr(key, def string) string {
	if text, ok := o.Text[key]; ok {
		return text
	}
	return def
}
