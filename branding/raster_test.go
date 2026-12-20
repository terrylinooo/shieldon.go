package branding

import (
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
)

// The expected sizes are what PHP 8.4's getimagesizefromstring() reports for
// the same bytes (no format: it returns false). Shieldon keeps an image only
// when both are at least one pixel.
func TestReadsImageHeadersAsPHPDoes(t *testing.T) {
	cases := []struct {
		name   string
		data   string // base64
		format enums.LogoFormat
		width  uint32
		height uint32
	}{
		{"png ok 3x2", "iVBORw0KGgoAAAANSUhEUgAAAAMAAAACCA==", enums.LogoFormatPNG, 3, 2},
		{"png 24 bytes", "iVBORw0KGgoAAAANSUhEUgAAAAMAAAAC", "", 0, 0},
		{"png zero width", "iVBORw0KGgoAAAANSUhEUgAAAAAAAAACCA==", enums.LogoFormatPNG, 0, 2},
		{"png no IHDR name", "iVBORw0KGgoAAAANQUJDRAAAAAUAAAAGCA==", enums.LogoFormatPNG, 5, 6},
		{"png bad sig", "iVBOeA0KGgoAAAANSUhEUgAAAAMAAAACCA==", "", 0, 0},
		{"jpeg direct sof0", "/9j/wAALCAAJAAcDAREA", enums.LogoFormatJPEG, 7, 9},
		{"jpeg sof2 after app0", "/9j/4AAEYWL/wgALCAAFAAQDAREA", enums.LogoFormatJPEG, 4, 5},
		{"jpeg padding ff", "/9j/4AAC////wQALCAAFAAQDAREA", enums.LogoFormatJPEG, 4, 5},
		{"jpeg garbage before marker", "/9j/4AACeHl6/8MACwgABQAEAwERAA==", enums.LogoFormatJPEG, 4, 5},
		{"jpeg sos first", "/9j/2gAC/8AACwgABQAEAwERAA==", "", 0, 0},
		{"jpeg eoi", "/9j/2Q==", "", 0, 0},
		{"jpeg dht then sof", "/9j/xAADeP/JAAsIAAUABAMBEQA=", enums.LogoFormatJPEG, 4, 5},
		{"jpeg length 1", "/9j/4AAB/8AACwgABQAEAwERAA==", "", 0, 0},
		{"jpeg skip past end", "/9j/4BAA", "", 0, 0},
		{"jpeg truncated sof", "/9j/wAALCAA=", enums.LogoFormatJPEG, 0, 0},
		{"jpeg truncated length", "/9j/4AA=", "", 0, 0},
		{"jpeg ff only", "/9j///8=", "", 0, 0},
		{"jpeg c8 skipped", "/9j/yAAC/88ACwgABQAEAwERAA==", enums.LogoFormatJPEG, 4, 5},
		{"jpeg zero height", "/9j/wAALCAAAAAQDAREA", enums.LogoFormatJPEG, 4, 0},
		{"webp vp8l", "UklGRgAAAABXRUJQVlA4TAAAAAAvCcACAAAAAAAAAA==", enums.LogoFormatWebP, 10, 12},
		{"webp vp8x", "UklGRgAAAABXRUJQVlA4WAAAAAAAAAAACQEABAAA", enums.LogoFormatWebP, 266, 5},
		{"webp vp8 ", "UklGRgAAAABXRUJQVlA4IAAAAAAAAAAAAAADQAKA", enums.LogoFormatWebP, 3, 2},
		{"webp short", "UklGRgAAAABXRUJQVlA4WAAAAAAA", "", 0, 0},
		{"webp bad chunk", "UklGRgAAAABXRUJQQUJDRAAAAAAAAAAAAAAAAAAA", "", 0, 0},
		{"webp bad format", "UklGRgAAAABXRUJQVlA4WgAAAAAAAAAAAAAAAAAA", "", 0, 0},
		{"riff not webp", "UklGRgAAAABXQVZFZm10IAAAAAAAAAAAAAAAAAAA", "", 0, 0},
		{"rifx webp", "UklGWAAAAABXRUJQVlA4WAAAAAAAAAAACQEABAAA", enums.LogoFormatWebP, 266, 5},
		{"short riff", "UklGRgAA", "", 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data := logoDecode(c.data)
			var w, h uint32
			var format enums.LogoFormat
			switch c.format {
			case enums.LogoFormatPNG:
				w, h = pngSize(data)
			case enums.LogoFormatJPEG:
				w, h = jpegSize(data)
			case enums.LogoFormatWebP:
				w, h = webpSize(data)
			}
			if c.format != "" && (w != c.width || h != c.height) {
				t.Errorf("size = %dx%d, want %dx%d", w, h, c.width, c.height)
			}
			got, ok := raster(data)
			if want := c.format != "" && c.width >= 1 && c.height >= 1; ok != want {
				t.Errorf("raster ok = %v, want %v", ok, want)
			}
			if ok {
				format = got
			}
			if ok && format != c.format {
				t.Errorf("format = %s, want %s", format, c.format)
			}
		})
	}
}
