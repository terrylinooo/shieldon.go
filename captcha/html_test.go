package captcha

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

// captchaScripts is a script set of the shipped inline.js and
// challenge-form.js and a driver script, driver.js.
func captchaScripts(t *testing.T, driver string) (*scriptSet, fstest.MapFS) {
	t.Helper()
	fsys := fstest.MapFS{"driver.js": {Data: []byte(driver)}}
	for _, name := range []string{inlineScript, libScript} {
		data, err := assets.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		fsys[name] = &fstest.MapFile{Data: data}
	}
	return newScriptSet(fsys), fsys
}

func mustScript(t *testing.T, s *scriptSet, nonce string) string {
	t.Helper()
	html, err := s.script("driver.js", nonce)
	if err != nil {
		t.Fatal(err)
	}
	return html
}

// PHP HtmlTest: "inlines a driver script after the shared one, each in a
// scope of its own, and starts it once the page is parsed"
func TestHTMLInlinesADriverScriptAfterTheSharedOne(t *testing.T) {
	s, _ := captchaScripts(t, "module.exports = { start: function (element, lib) {} };")
	html := mustScript(t, s, `n"0`)
	lib, _ := assets.ReadFile(libScript)
	// Without its leading comment.
	libSource := string(lib)[strings.Index(string(lib), "'use strict';"):]

	for _, want := range []string{
		"var shieldonLib = (function (module) {\n    " + libSource + "\n    return module.exports;",
		"var shieldonDriver = (function (module) {\n    module.exports = { start: function (element, lib) {} };\n    return module.exports;",
		"document.addEventListener('DOMContentLoaded', function () { shieldonDriver.start(shieldonElement, shieldonLib); });",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	if !strings.HasPrefix(html, `<script nonce="n&quot;0">(function (shieldonElement) {`) ||
		!strings.HasSuffix(html, "})(document.currentScript.previousElementSibling);\n</script>") {
		t.Errorf("wrapped wrong: %.80q ... %q", html, html[len(html)-80:])
	}
	if strings.Contains(html, "shieldon:lib") || strings.Contains(html, "shieldon:driver") {
		t.Error("a marker is left")
	}
	if got := mustScript(t, s, ""); !strings.HasPrefix(got, "<script>(function") {
		t.Errorf("without a nonce: %.40q", got)
	}
}

// PHP HtmlTest: "leaves out the leading comment of each script, and only
// that one"
func TestHTMLLeavesOutTheLeadingCommentOfEachScriptAndOnlyThatOne(t *testing.T) {
	s, _ := captchaScripts(t, "\n/*\n * What this file does.\n */\n'use strict';\n/* a later comment */\nmodule.exports = {};\n")
	html := mustScript(t, s, "")

	if !strings.Contains(html, "var shieldonDriver = (function (module) {\n    'use strict';\n/* a later comment */\nmodule.exports = {};\n") {
		t.Error("the driver is not inlined as expected")
	}
	for _, gone := range []string{"What this file does.", "The <script> Html::script() renders", "Shieldon CAPTCHA scripts: the shared part."} {
		if strings.Contains(html, gone) {
			t.Errorf("%q is left in", gone)
		}
	}
}

// PHP HtmlTest: "checks only what goes into the page"
func TestHTMLChecksOnlyWhatGoesIntoThePage(t *testing.T) {
	// The leading comment is left out, so what it says cannot end the element.
	s, _ := captchaScripts(t, "/* An example: </script> */\nmodule.exports = {};")
	if html := mustScript(t, s, ""); strings.Contains(html, "An example") {
		t.Error("the leading comment is left in")
	}
}

// PHP HtmlTest: "leaves marker comments inside a driver script alone"
func TestHTMLLeavesMarkerCommentsInsideADriverScriptAlone(t *testing.T) {
	s, _ := captchaScripts(t, `var marker = "/* shieldon:lib */";`)
	if html := mustScript(t, s, ""); !strings.Contains(html, `var marker = "/* shieldon:lib */";`) {
		t.Error("the marker inside the driver was replaced")
	}
}

// PHP HtmlTest: "reads each script once per process"
func TestHTMLReadsEachScriptOncePerProcess(t *testing.T) {
	s, fsys := captchaScripts(t, "module.exports = { start: function () {} };")
	first := mustScript(t, s, "")
	fsys["driver.js"] = &fstest.MapFile{Data: []byte("changed")}

	if mustScript(t, s, "") != first {
		t.Error("the script was read again")
	}
}

// PHP HtmlTest: "refuses a script that is missing"
func TestHTMLRefusesAScriptThatIsMissing(t *testing.T) {
	s, _ := captchaScripts(t, "")
	_, err := s.script("no-such-script.js", "")
	if !errors.Is(err, ErrScript) || err.Error() != `The CAPTCHA script "no-such-script.js" cannot be read.` {
		t.Fatalf("error %v", err)
	}
	// The shared files are read first, and refused the same way.
	for _, name := range []string{inlineScript, libScript} {
		s, fsys := captchaScripts(t, "")
		delete(fsys, name)
		if _, err := s.script("driver.js", ""); !errors.Is(err, ErrScript) {
			t.Errorf("without %s: %v", name, err)
		}
	}
}

// PHP HtmlTest: "refuses a script that could end the element early"
func TestHTMLRefusesAScriptThatCouldEndTheElementEarly(t *testing.T) {
	for name, source := range map[string]string{
		"closing tag":               `var html = "</SCRIPT>";`,
		"comment opener":            `var html = "<!--";`,
		"after the leading comment": "/* fine */\nvar html = '</script>';",
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := captchaScripts(t, source)
			_, err := s.script("driver.js", "")
			if !errors.Is(err, ErrScript) || !strings.HasSuffix(err.Error(), `must not contain "</script" or "<!--".`) {
				t.Fatalf("error %v", err)
			}
		})
	}
}

// The shipped scripts and stylesheet are usable (PHP checks them when it
// reads them, and throws LogicException otherwise).
func TestHTMLShipsUsableScripts(t *testing.T) {
	for _, name := range []string{powScript, sliderScript} {
		if _, err := driverScripts.script(name, ""); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	css, err := assets.ReadFile(sliderStylesheet)
	if err != nil || strings.Contains(strings.ToLower(string(css)), "</style") {
		t.Errorf("stylesheet: %v", err)
	}
}

// Go: the escaping of values, nonces and JavaScript literals.
func TestHTMLEscapes(t *testing.T) {
	if got := escape("<a href=\"x\">'&'</a>\xff"); got != "&lt;a href=&quot;x&quot;&gt;&apos;&amp;&apos;&lt;/a&gt;�" {
		t.Errorf("escape: %q", got)
	}
	if got := nonceAttribute(""); got != "" {
		t.Errorf("empty nonce: %q", got)
	}
	got, err := jsString("\"&'<>\\/\b\f\n\r\t\x01é😀a")
	want := `"\u0022\u0026\u0027\u003C\u003E\\\/\b\f\n\r\t\u0001\u00e9\ud83d\ude00a"`
	if err != nil || got != want {
		t.Errorf("jsString: %s, %v\nwant %s", got, err, want)
	}
	if _, err := jsString("\xff"); err == nil || err.Error() != "Malformed UTF-8 characters, possibly incorrectly encoded" {
		t.Errorf("invalid UTF-8: %v", err)
	}
	if got := rawURLEncode("a-_.~ /é"); got != "a-_.~%20%2F%C3%A9" {
		t.Errorf("rawURLEncode: %q", got)
	}
}
