package captcha

import (
	"image/color"
	"testing"
)

// Go: a picture of few colours keeps them exactly in its palette.
func TestQuantizeKeepsAFewColoursExactly(t *testing.T) {
	img := newCanvas(4, 2)
	fillRect(img, 0, 0, 1, 1, rgb(200, 30, 30))
	fillRect(img, 2, 0, 3, 1, rgb(30, 30, 200))

	out := quantize(img, 256)

	if len(out.Palette) != 2 {
		t.Fatalf("palette %v", out.Palette)
	}
	if got := out.At(0, 0); got != (color.RGBA{R: 200, G: 30, B: 30, A: 255}) {
		t.Errorf("left %v", got)
	}
	if got := out.At(3, 1); got != (color.RGBA{R: 30, G: 30, B: 200, A: 255}) {
		t.Errorf("right %v", got)
	}
}

// Go: a picture of more colours than the palette holds is cut down to it.
func TestQuantizeCutsManyColoursDownToThePalette(t *testing.T) {
	img := newCanvas(64, 64)
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			img.SetRGBA(x, y, rgb(x*4, y*4, (x+y)*2))
		}
	}
	if out := quantize(img, 16); len(out.Palette) != 16 {
		t.Errorf("palette of %d", len(out.Palette))
	}
}

// Go: a noise line steeper than one (a narrow, tall image: 80 wide and
// 200 high) has no gaps, as GD's imageline() has none: every row it
// crosses has its two pixels (one at the image's right edge, which clips
// the other). Regression: it stepped by column only and
// broke into dashes.
func TestThickLineHasNoGapsWhenSteep(t *testing.T) {
	ink := rgb(1, 2, 3)
	for _, ends := range [][4]int{{0, 0, 79, 199}, {0, 199, 79, 0}} {
		img := newCanvas(80, 200)
		thickLine(img, ends[0], ends[1], ends[2], ends[3], ink)
		top, bottom := min(ends[1], ends[3]), max(ends[1], ends[3])
		for y := top; y <= bottom; y++ {
			inked := 0
			for x := 0; x < 80; x++ {
				if img.RGBAAt(x, y) == ink {
					inked++
				}
			}
			if inked == 0 || inked > 2 || (inked == 1 && y != top && y != bottom && y != top+1 && y != bottom-1) {
				t.Errorf("line %v: row %d has %d pixels", ends, y, inked)
			}
		}
		if img.RGBAAt(ends[0], ends[1]) != ink || img.RGBAAt(ends[2], ends[3]) != ink {
			t.Errorf("line %v misses an end", ends)
		}
	}
	// A line of no length is a point (no division by zero).
	img := newCanvas(10, 10)
	thickLine(img, 5, 5, 5, 5, ink)
	if img.RGBAAt(5, 5) != ink || img.RGBAAt(5, 6) != ink {
		t.Error("a point was not drawn")
	}
}

// Go: the noise lines are two pixels thick, rising or falling.
func TestThickLineDrawsTwoPixelsThick(t *testing.T) {
	ink := rgb(1, 2, 3)
	for _, ends := range [][2]int{{0, 9}, {9, 0}} {
		img := newCanvas(10, 10)
		thickLine(img, 0, ends[0], 9, ends[1], ink)
		if img.RGBAAt(0, ends[0]) != ink || img.RGBAAt(9, ends[1]) != ink || img.RGBAAt(5, 0) == ink {
			t.Errorf("line %v", ends)
		}
	}
}
