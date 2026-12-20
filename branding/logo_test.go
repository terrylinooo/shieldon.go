package branding

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
)

// logoProblem returns why data is refused, or "" when it is kept.
func logoProblem(data []byte, max int) enums.LogoProblem {
	_, err := ParseLogoLimit(data, max)
	var invalid *InvalidLogoError
	if errors.As(err, &invalid) {
		return invalid.Problem
	}
	return ""
}

func TestAcceptsPNGJPEGWebPAndSVGImagesByTheirContent(t *testing.T) {
	cases := []struct {
		name   string
		data   []byte
		format enums.LogoFormat
		mime   string
	}{
		{"png", logoPNG(), enums.LogoFormatPNG, "image/png"},
		{"jpeg", logoJPEG(), enums.LogoFormatJPEG, "image/jpeg"},
		{"webp", logoWebP(), enums.LogoFormatWebP, "image/webp"},
		{"svg", []byte(logoSVG), enums.LogoFormatSVG, "image/svg+xml"},
		{
			"svg with a declaration, comments, a BOM and CSS",
			[]byte("\xef\xbb\xbf<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!-- Made by hand -->\n<svg width=\"40\" height=\"10\" xmlns=\"http://www.w3.org/2000/svg\"><style><![CDATA[rect{fill:#123}]]></style><rect width=\"40\" height=\"10\"/></svg>"),
			enums.LogoFormatSVG, "image/svg+xml",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			logo, err := ParseLogo(c.data)
			if err != nil {
				t.Fatal(err)
			}
			if logo.Format() != c.format || logo.MIMEType() != c.mime || !bytes.Equal(logo.Bytes(), c.data) {
				t.Errorf("got %s, %s", logo.Format(), logo.MIMEType())
			}
		})
	}
}

func TestRefusesOtherFilesWhateverTheyClaimToBe(t *testing.T) {
	cases := map[string][]byte{
		"empty":                             {},
		"gif":                               logoGIF(),
		"html":                              []byte("<html><body><script>alert(1)</script></body></html>"),
		"php":                               []byte(`<?php echo "hi";`),
		"a png signature and nothing else":  []byte("\x89PNG\r\n\x1a\n"),
		"a jpeg truncated after its header": logoJPEG()[:20],
		"svg without its namespace":         []byte(`<svg viewBox="0 0 1 1"></svg>`),
		"svg inside another element":        []byte(`<html><svg xmlns="http://www.w3.org/2000/svg"></svg></html>`),
		"svg that is not UTF-8":             []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"><text>\xff</text></svg>"),
		"text that mentions svg":            []byte(`hello <svg xmlns="http://www.w3.org/2000/svg"/>`),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if got := logoProblem(data, MaxLogoBytes); got != enums.LogoProblemUnsupported {
				t.Errorf("problem = %q, want unsupported", got)
			}
		})
	}
	_, err := ParseLogo(nil)
	if err == nil || err.Error() != "The logo must be a PNG, JPEG, WebP or SVG image." {
		t.Errorf("message = %v", err)
	}
}

func TestRefusesAnSVGThatCouldRunScriptLoadADocumentOrExpandEntities(t *testing.T) {
	cases := map[string]string{
		"script":                            `<script>alert(1)</script>`,
		"script with odd case and space":    `< SCRIPT href="x.js"/>`,
		"event handler":                     `<rect width="10" height="10" onload="alert(1)"/>`,
		"event handler after a slash":       `<rect/onclick=alert(1)>`,
		"javascript link":                   `<a href="JavaScript:alert(1)"><rect width="1" height="1"/></a>`,
		"vbscript link":                     `<a href="vbscript :x"/>`,
		"foreignObject":                     `<foreignObject><div xmlns="http://www.w3.org/1999/xhtml">x</div></foreignObject>`,
		"iframe":                            `<iframe src="https://example.com"/>`,
		"embed":                             `<embed src="x"/>`,
		"object":                            `<object data="x"/>`,
		"handler":                           `<handler type="application/ecmascript">x</handler>`,
		"processing instruction":            `<?xml-stylesheet href="x.css"?>`,
		"processing instruction at the end": `<?xm`,
		"script in odd case":                `<ScRiPt/>`,
	}
	for name, inner := range cases {
		t.Run(name, func(t *testing.T) {
			svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10">` + inner + `</svg>`
			if got := logoProblem([]byte(svg), MaxLogoBytes); got != enums.LogoProblemUnsafeSVG {
				t.Errorf("problem = %q, want unsafe_svg", got)
			}
		})
	}
	_, err := ParseLogo([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script/></svg>`))
	if err == nil || err.Error() != "The SVG logo must not contain scripts, event handlers, declarations or embedded documents." {
		t.Errorf("message = %v", err)
	}
}

func TestRefusesAnSVGWithADocumentTypeAsUnsafeSinceItCanDeclareEntities(t *testing.T) {
	cases := map[string]string{
		"internal subset with an entity": `<?xml version="1.0"?><!DOCTYPE svg [<!ENTITY a "aaaa">]><svg xmlns="http://www.w3.org/2000/svg">&a;</svg>`,
		"SVG 1.1 export":                 "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<!-- Generator: Adobe Illustrator 16.0.0, SVG Export Plug-In -->\n<!DOCTYPE svg PUBLIC \"-//W3C//DTD SVG 1.1//EN\" \"http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd\">\n<svg version=\"1.1\" xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 10 10\"><rect width=\"10\" height=\"10\"/></svg>",
		"entity inside the root":         `<svg xmlns="http://www.w3.org/2000/svg"><!ENTITY a "x"></svg>`,
	}
	for name, svg := range cases {
		t.Run(name, func(t *testing.T) {
			if got := logoProblem([]byte(svg), MaxLogoBytes); got != enums.LogoProblemUnsafeSVG {
				t.Errorf("problem = %q, want unsafe_svg", got)
			}
		})
	}
}

// The two PHP patterns with a look-ahead, rewritten for RE2.
func TestAllowsCommentsCDATAAndTheXMLDeclarationOnly(t *testing.T) {
	safe := []string{
		`<!-- a --><![CDATA[x]]><![cdata[y]]>`,
		`<?xml version="1.0"?>`,
		`<?XML	version="1.0"?>`,
	}
	for _, s := range safe {
		if unsafe([]byte(s)) {
			t.Errorf("%q was refused", s)
		}
	}
	refused := []string{`<!-x`, `<!`, `<!-- ok --><!DOCTYPE x>`, `<?xml`, `<?xmlfoo `, `<?xml version="1"?><?php ?>`}
	for _, s := range refused {
		if !unsafe([]byte(s)) {
			t.Errorf("%q was kept", s)
		}
	}
}

func TestRefusesAFileOverTheLimitBeforeLookingAtIt(t *testing.T) {
	png := logoPNG()
	if got := logoProblem(png, len(png)-1); got != enums.LogoProblemTooLarge {
		t.Errorf("one byte over: %q", got)
	}
	if got := logoProblem(png, len(png)); got != "" {
		t.Errorf("at the limit: %q", got)
	}
	if got := logoProblem([]byte(strings.Repeat("a", MaxLogoBytes+1)), MaxLogoBytes); got != enums.LogoProblemTooLarge {
		t.Errorf("default limit: %q", got)
	}
	_, err := ParseLogoLimit(png, 10)
	if want := fmt.Sprintf("The logo must be at most 10 bytes, %d given.", len(png)); err == nil || err.Error() != want {
		t.Errorf("message = %v, want %q", err, want)
	}
}

func TestHasAVersionThatChangesWithTheBytes(t *testing.T) {
	one, _ := ParseLogo([]byte(logoSVG))
	again, _ := ParseLogo([]byte(logoSVG))
	two, _ := ParseLogo([]byte(strings.ReplaceAll(logoSVG, "#08796d", "#175eaa")))
	if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(one.Version()) {
		t.Errorf("version = %q", one.Version())
	}
	if one.Version() != again.Version() || two.Version() == one.Version() {
		t.Error("the version does not follow the bytes")
	}
}

// PHP's /i folds ASCII only: the long s (U+017F) and the Kelvin sign
// (U+212A) are not "s" and "k", and browsers do not read them as such.
func TestFoldsOnlyASCIICaseAsPHPDoes(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg"><text>\u017fcript: <\u017fcript> javascript\u212A</text></svg>`
	if got := logoProblem([]byte(svg), MaxLogoBytes); got != "" {
		t.Errorf("problem = %q, want none", got)
	}
}

func TestKeepsItsOwnCopyOfTheBytes(t *testing.T) {
	data := []byte(logoSVG)
	logo, _ := ParseLogo(data)
	data[0] = 'X'
	logo.Bytes()[1] = 'X'
	if string(logo.Bytes()) != logoSVG {
		t.Error("the logo's bytes changed")
	}
}
