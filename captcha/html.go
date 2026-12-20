package captcha

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// assets holds the browser scripts and styles, copied verbatim from PHP's
// src/Core/Captcha/scripts and styles.
//
//go:embed assets/scripts/*.js assets/styles/*.css
var assets embed.FS

const (
	// inlineScript is the template of the inlined <script>.
	inlineScript = "assets/scripts/inline.js"
	// libScript is the code every driver script shares.
	libScript = "assets/scripts/challenge-form.js"
)

// htmlEscaper is PHP's htmlspecialchars() with ENT_QUOTES | ENT_HTML5.
var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")

// escape escapes a value for HTML text and attributes as PHP's
// htmlspecialchars(ENT_QUOTES | ENT_SUBSTITUTE | ENT_HTML5) does: invalid
// UTF-8 becomes U+FFFD, sequence for sequence.
func escape(value string) string {
	return htmlEscaper.Replace(phpstr.Scrub(value))
}

// nonceAttribute returns a nonce attribute with a leading space, or "".
func nonceAttribute(nonce string) string {
	if nonce == "" {
		return ""
	}
	return ` nonce="` + escape(nonce) + `"`
}

// errNotUTF8 is returned by jsString for a value that is not valid UTF-8.
type errNotUTF8 struct{}

func (errNotUTF8) Error() string { return "Malformed UTF-8 characters, possibly incorrectly encoded" }

// jsString returns a JavaScript string literal that is safe inside a
// <script> element: PHP's json_encode() with JSON_HEX_TAG, JSON_HEX_AMP,
// JSON_HEX_APOS and JSON_HEX_QUOT, slashes and non-ASCII characters
// escaped. Invalid UTF-8 is an error, as JSON_THROW_ON_ERROR makes it.
func jsString(value string) (string, error) {
	if !utf8.ValidString(value) {
		return "", errNotUTF8{}
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range value {
		switch r {
		case '"':
			b.WriteString(`\u0022`)
		case '&':
			b.WriteString(`\u0026`)
		case '\'':
			b.WriteString(`\u0027`)
		case '<':
			b.WriteString(`\u003C`)
		case '>':
			b.WriteString(`\u003E`)
		case '\\':
			b.WriteString(`\\`)
		case '/':
			b.WriteString(`\/`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			switch {
			case r < 0x20 || (r >= 0x80 && r <= 0xFFFF):
				fmt.Fprintf(&b, `\u%04x`, r)
			case r > 0xFFFF:
				r -= 0x10000
				fmt.Fprintf(&b, `\u%04x\u%04x`, 0xD800+(r>>10), 0xDC00+(r&0x3FF))
			default:
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String(), nil
}

// rawURLEncode is PHP's rawurlencode(): every byte but letters, digits and
// "-_.~" percent-encoded, in upper-case hex.
func rawURLEncode(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		if 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || strings.IndexByte("-_.~", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// noscript returns the message shown when a CAPTCHA needs JavaScript and
// it is off.
func noscript(options FormOptions) string {
	return "<noscript><p>" + escape(options.TextOr(
		"noscript", "This check needs JavaScript. Please turn it on and reload the page.",
	)) + "</p></noscript>"
}

// leadingComment is the comment at the top of a script, with the space
// around it (PCRE's \s, which has \v, unlike RE2's).
var leadingComment = regexp.MustCompile(`(?s)\A[\t\n\v\f\r ]*/\*.*?\*/[\t\n\v\f\r ]*`)

// scriptSet reads the browser scripts from a file system, each once per
// process. It is safe for concurrent use.
type scriptSet struct {
	fsys    fs.FS
	mu      sync.Mutex
	scripts map[string]string
}

// driverScripts reads the scripts shipped with this package.
var driverScripts = newScriptSet(assets)

func newScriptSet(fsys fs.FS) *scriptSet {
	return &scriptSet{fsys: fsys, scripts: map[string]string{}}
}

// script returns a driver's browser script inlined in a <script> with the
// page's nonce: no file for the browser to fetch, nothing for a CSP to
// allow beyond the nonce, and no global names (PHP Html::script).
//
// The driver file sets module.exports.start(element, lib). inline.js puts
// it and the shared challenge-form.js (lib) in module scopes of their own
// and calls start() with the element just before the <script>, once the
// page is parsed; render the driver's container right before this. Each
// file is read once per process, without its leading comment.
//
// It returns an error when a file cannot be read, or could end the
// <script> element early.
func (s *scriptSet) script(file, nonce string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	template, err := s.read(inlineScript)
	if err != nil {
		return "", err
	}
	lib, err := s.read(libScript)
	if err != nil {
		return "", err
	}
	driver, err := s.read(file)
	if err != nil {
		return "", err
	}
	source := strings.NewReplacer("/* shieldon:lib */", lib, "/* shieldon:driver */", driver).Replace(template)
	return "<script" + nonceAttribute(nonce) + ">" + source + "</script>", nil
}

// ErrScript is wrapped by the error Form returns when a browser script
// cannot be read or could end its <script> element early (PHP
// RuntimeException and LogicException of Html::script).
var ErrScript = errors.New("captcha: unusable browser script")

// scriptError is an ErrScript whose message is the PHP sentence.
type scriptError struct{ msg string }

func (e *scriptError) Error() string { return e.msg }
func (e *scriptError) Unwrap() error { return ErrScript }

// read returns a file without its leading comment, from the cache when it
// was read before. s.mu is held.
func (s *scriptSet) read(file string) (string, error) {
	if source, ok := s.scripts[file]; ok {
		return source, nil
	}
	data, err := fs.ReadFile(s.fsys, file)
	if err != nil {
		return "", &scriptError{msg: fmt.Sprintf(`The CAPTCHA script "%s" cannot be read.`, file)}
	}
	// The leading comment explains the file to its readers, not to the
	// browser: about 1.5 KB less on every challenge page.
	source := string(data)
	if loc := leadingComment.FindStringIndex(source); loc != nil {
		source = source[loc[1]:]
	}
	// Inside <script>, the HTML parser ends the element at "</script" and
	// treats "<!--" specially; neither belongs in a driver script.
	if strings.Contains(phpstr.Lower(source), "</script") || strings.Contains(source, "<!--") {
		return "", &scriptError{msg: fmt.Sprintf(`The CAPTCHA script "%s" must not contain "</script" or "<!--".`, file)}
	}
	s.scripts[file] = source
	return source, nil
}
