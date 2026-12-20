package branding

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"regexp"
	"unicode/utf8"

	"github.com/terrylinooo/shieldon.go/enums"
)

// MaxLogoBytes is the default size limit of a logo, 256 KB.
const MaxLogoBytes = 262_144

// Logo is a custom logo for an admin panel: the bytes of a PNG, JPEG, WebP
// or SVG image, checked by their content. The file's name and the type a
// browser declared for it are never trusted, so a script renamed logo.png
// is refused and a PNG named logo.svg is kept as a PNG.
//
// An SVG can carry script. A panel must therefore show a logo only through
// <img>, where SVG never runs script, and serve it with its own
// Content-Type, nosniff and a sandboxing Content-Security-Policy, so that
// opening its address directly runs nothing either. Refusing SVGs with
// scripts, event handlers, declarations or embedded documents here is a
// further layer, not the guarantee.
type Logo struct {
	format enums.LogoFormat
	data   []byte
}

// unsafeSVG is anything in an SVG that can run script, load a document or
// expand entities. PHP matches with /i, which folds ASCII letters only, so
// the patterns are lower case and run on an ASCII-lower-cased copy (RE2's
// (?i) would also fold the long s and the Kelvin sign). The two PHP
// patterns with a look-ahead (declarations and processing instructions)
// are hasDeclaration and hasProcessingInstruction. \s is spelled out as
// PCRE's ASCII set, which has \v.
var unsafeSVG = []*regexp.Regexp{
	regexp.MustCompile(`<[\t\n\v\f\r ]*script\b`),
	regexp.MustCompile(`<[\t\n\v\f\r ]*(?:foreignobject|iframe|embed|object|handler|listener)\b`),
	regexp.MustCompile(`[\t\n\v\f\r /"']on[a-z]+[\t\n\v\f\r ]*=`),
	regexp.MustCompile(`(?:java|vb)script[\t\n\v\f\r ]*:`),
}

// svgRoot is UTF-8 text whose root element is <svg>, after an optional XML
// declaration, comments and a document type.
var svgRoot = regexp.MustCompile(`\A[\t\n\v\f\r ]*(?:<\?xml[\t\n\v\f\r ][^>]*\?>[\t\n\v\f\r ]*)?(?s:(?:(?:<!--.*?-->|<!DOCTYPE[^>\[]*(?:\[.*?\])?[\t\n\v\f\r ]*>)[\t\n\v\f\r ]*)*)<svg[\t\n\v\f\r >]`)

// ParseLogo checks data as a logo of at most MaxLogoBytes.
func ParseLogo(data []byte) (Logo, error) { return ParseLogoLimit(data, MaxLogoBytes) }

// ParseLogoLimit checks data as a logo of at most maxBytes. It returns an
// *InvalidLogoError when the bytes are larger than maxBytes, are not an
// image in one of the formats, or are an SVG that could run script.
func ParseLogoLimit(data []byte, maxBytes int) (Logo, error) {
	if len(data) > maxBytes {
		return Logo{}, &InvalidLogoError{
			Problem: enums.LogoProblemTooLarge,
			Message: fmt.Sprintf("The logo must be at most %d bytes, %d given.", maxBytes, len(data)),
		}
	}
	format, ok := raster(data)
	if !ok {
		if !isSVG(data) {
			return Logo{}, &InvalidLogoError{Problem: enums.LogoProblemUnsupported, Message: "The logo must be a PNG, JPEG, WebP or SVG image."}
		}
		format = enums.LogoFormatSVG
		if unsafe(data) {
			return Logo{}, &InvalidLogoError{
				Problem: enums.LogoProblemUnsafeSVG,
				Message: "The SVG logo must not contain scripts, event handlers, declarations or embedded documents.",
			}
		}
	}
	return Logo{format: format, data: bytes.Clone(data)}, nil
}

// Format returns the image format found in the bytes.
func (l Logo) Format() enums.LogoFormat { return l.format }

// Bytes returns a copy of the logo's bytes.
func (l Logo) Bytes() []byte { return bytes.Clone(l.data) }

// MIMEType returns the Content-Type to serve the logo with.
func (l Logo) MIMEType() string { return l.format.MIMEType() }

// Version returns a short fingerprint of the bytes, which changes whenever
// the logo does; a URL that carries it can be cached for good.
func (l Logo) Version() string {
	sum := sha256.Sum256(l.data)
	return hex.EncodeToString(sum[:])[:16]
}

func unsafe(data []byte) bool {
	data = asciiLower(data)
	for _, pattern := range unsafeSVG {
		if pattern.Match(data) {
			return true
		}
	}
	return hasDeclaration(data) || hasProcessingInstruction(data)
}

// hasDeclaration is PHP's /<!(?!--|\[CDATA\[)/i on lower-cased data: a "<!"
// that opens neither a comment nor a CDATA section.
func hasDeclaration(data []byte) bool {
	for i := 0; ; {
		j := bytes.Index(data[i:], []byte("<!"))
		if j < 0 {
			return false
		}
		rest := data[i+j+2:]
		if !bytes.HasPrefix(rest, []byte("--")) && !bytes.HasPrefix(rest, []byte("[cdata[")) {
			return true
		}
		i += j + 2
	}
}

// hasProcessingInstruction is PHP's /<\?(?!xml\s)/i on lower-cased data: a
// "<?" other than an XML declaration.
func hasProcessingInstruction(data []byte) bool {
	for i := 0; ; {
		j := bytes.Index(data[i:], []byte("<?"))
		if j < 0 {
			return false
		}
		rest := data[i+j+2:]
		if !bytes.HasPrefix(rest, []byte("xml")) || len(rest) < 4 || !isSpace(rest[3]) {
			return true
		}
		i += j + 2
	}
}

// asciiLower returns a copy of data with ASCII letters lower-cased.
func asciiLower(data []byte) []byte {
	out := bytes.Clone(data)
	for i, c := range out {
		if 'A' <= c && c <= 'Z' {
			out[i] = c + ('a' - 'A')
		}
	}
	return out
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\v' || c == '\f' || c == '\r'
}

// isSVG reports UTF-8 text whose root element is an <svg> in the SVG
// namespace. A document type (SVG 1.1 exports carry one) still makes it an
// SVG, so that it is refused as unsafe, for the right reason, rather than
// as not an SVG at all.
func isSVG(data []byte) bool {
	if !utf8.Valid(data) {
		return false
	}
	text := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	return svgRoot.Match(text) && bytes.Contains(text, []byte("http://www.w3.org/2000/svg"))
}

// raster finds a PNG, JPEG or WebP image with a width and height of at
// least one pixel, reading the headers the way PHP's
// getimagesizefromstring() does.
func raster(data []byte) (enums.LogoFormat, bool) {
	var format enums.LogoFormat
	var width, height uint32
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		format = enums.LogoFormatPNG
		width, height = pngSize(data)
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		format = enums.LogoFormatJPEG
		width, height = jpegSize(data)
	// PHP compares three bytes of "RIFF".
	case len(data) >= 12 && bytes.HasPrefix(data, []byte("RIF")) && string(data[8:12]) == "WEBP":
		format = enums.LogoFormatWebP
		width, height = webpSize(data)
	default:
		return "", false
	}
	return format, width >= 1 && height >= 1
}

// pngSize reads the width and height of the first chunk (IHDR), after the
// signature, its length and its type.
func pngSize(data []byte) (uint32, uint32) {
	if len(data) < 25 {
		return 0, 0
	}
	return binary.BigEndian.Uint32(data[16:20]), binary.BigEndian.Uint32(data[20:24])
}

// webpSize reads the size from the VP8, VP8L or VP8X chunk after the RIFF
// header.
func webpSize(data []byte) (uint32, uint32) {
	if len(data) < 30 {
		return 0, 0
	}
	b := data[12:30]
	if string(b[:3]) != "VP8" {
		return 0, 0
	}
	u := func(i int) uint32 { return uint32(b[i]) }
	switch b[3] {
	case ' ':
		return u(14) + (u(15)&0x3F)<<8, u(16) + (u(17)&0x3F)<<8
	case 'L':
		return u(9) + (u(10)&0x3F)<<8 + 1, u(10)>>6 + u(11)<<2 + (u(12)&0x0F)<<10 + 1
	case 'X':
		return u(12) + u(13)<<8 + u(14)<<16 + 1, u(15) + u(16)<<8 + u(17)<<16 + 1
	}
	return 0, 0
}

// jpegSize walks the markers after the SOI to the first start-of-frame, as
// PHP's php_handle_jpeg() does: it stops with no size at the start of scan,
// the end of image or the end of the data.
func jpegSize(data []byte) (uint32, uint32) {
	pos := 3 // after FF D8 FF; the first marker's FF is already read
	getc := func() int {
		if pos >= len(data) {
			return -1
		}
		c := data[pos]
		pos++
		return int(c)
	}
	read2 := func() uint32 {
		if pos+2 > len(data) {
			pos = len(data)
			return 0
		}
		v := uint32(binary.BigEndian.Uint16(data[pos:]))
		pos += 2
		return v
	}
	skip := func() bool {
		length := read2()
		if length < 2 {
			return false
		}
		pos += int(length) - 2
		return true
	}
	ffRead := true
	for {
		marker := nextMarker(getc, ffRead)
		ffRead = false
		switch {
		case marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC:
			read2() // length
			getc()  // bits
			h := read2()
			w := read2()
			return w, h
		case marker == 0xDA || marker == 0xD9: // SOS, EOI
			return 0, 0
		default:
			if !skip() {
				return 0, 0
			}
		}
	}
}

// nextMarker is PHP's php_next_marker(): skip to an FF (unless one was
// just read), swallow FF padding, and return the marker byte.
func nextMarker(getc func() int, ffRead bool) int {
	if !ffRead {
		for {
			c := getc()
			if c == -1 {
				return 0xD9
			}
			if c == 0xFF {
				break
			}
		}
	}
	for {
		c := getc()
		if c == -1 {
			return 0xD9
		}
		if c != 0xFF {
			return c
		}
	}
}
