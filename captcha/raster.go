package captcha

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"sort"
)

// The drawing the image and slider CAPTCHAs need, on the standard library
// alone where PHP uses GD. Colours with a transparency follow GD: alpha 0
// is opaque and 127 transparent.

// newCanvas returns an opaque black picture (GD imagecreatetruecolor).
func newCanvas(width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	pix := img.Pix
	for i := 3; i < len(pix); i += 4 {
		pix[i] = 0xFF
	}
	return img
}

// rgb is an opaque colour.
func rgb(r, g, b int) color.RGBA {
	return color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 0xFF}
}

// fillRect fills the rectangle from (x1, y1) to (x2, y2), both corners
// included, clipped to the picture (GD imagefilledrectangle on an opaque
// colour).
func fillRect(img *image.RGBA, x1, y1, x2, y2 int, c color.RGBA) {
	r := image.Rect(x1, y1, x2+1, y2+1).Intersect(img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

// blend draws a colour with GD's alpha (0 opaque to 127 transparent) over
// an opaque pixel of the picture, as GD's gdAlphaBlend() does.
func blend(img *image.RGBA, x, y int, c color.RGBA, alpha int) {
	i := img.PixOffset(x, y)
	p := img.Pix[i : i+3 : i+3]
	src := [3]int{int(c.R), int(c.G), int(c.B)}
	for k := range p {
		p[k] = uint8((src[k]*(127-alpha) + int(p[k])*alpha) / 127)
	}
}

// pngAlpha converts GD's alpha (0 opaque to 127 transparent) to an 8-bit
// opacity, as GD does when it writes a PNG.
func pngAlpha(alpha int) uint8 {
	return uint8(255 - (alpha<<1 + alpha>>6))
}

// thickLine draws a line two pixels thick from (x1, y1) to (x2, y2), as
// GD's imageline() with imagesetthickness(2) draws the noise lines: it
// steps along the longer axis, one point per step rounded half away from
// the start, doubled across the line (the pixel below on a flat line, the
// one to the right on a steep one), so the line has no gaps whatever its
// slope. A narrow, tall image has noise lines steeper than one.
func thickLine(img *image.RGBA, x1, y1, x2, y2 int, c color.RGBA) {
	dx, dy := x2-x1, y2-y1
	steep := abs(dy) > abs(dx)
	steps := max(abs(dx), abs(dy), 1)
	for i := 0; i <= steps; i++ {
		x, y := x1+roundDiv(dx*i, steps), y1+roundDiv(dy*i, steps)
		across := image.Point{Y: 1}
		if steep {
			across = image.Point{X: 1}
		}
		for _, p := range [2]image.Point{{X: x, Y: y}, image.Pt(x, y).Add(across)} {
			if p.In(img.Rect) {
				img.SetRGBA(p.X, p.Y, c)
			}
		}
	}
}

// roundDiv returns a / b rounded to the nearest integer, halves away from
// zero, in integers; b > 0.
func roundDiv(a, b int) int {
	if a < 0 {
		return -((-a*2 + b) / (b * 2))
	}
	return (a*2 + b) / (b * 2)
}

// resample scales the part src of img to a new width x height picture by
// area averaging: each new pixel is the mean of the source pixels it
// covers, weighted by how much of each it covers (GD
// imagecopyresampled() and imagescale() work the same way).
func resample(img *image.RGBA, src image.Rectangle, width, height int) *image.RGBA {
	columns := weights(src.Min.X, src.Dx(), width)
	rows := weights(src.Min.Y, src.Dy(), height)

	// Across, then down.
	across := make([]float64, src.Dy()*width*3)
	for y := 0; y < src.Dy(); y++ {
		for x, column := range columns {
			var sum [3]float64
			for _, w := range column {
				i := img.PixOffset(w.at, src.Min.Y+y)
				sum[0] += float64(img.Pix[i]) * w.weight
				sum[1] += float64(img.Pix[i+1]) * w.weight
				sum[2] += float64(img.Pix[i+2]) * w.weight
			}
			copy(across[(y*width+x)*3:], sum[:])
		}
	}
	out := newCanvas(width, height)
	for y, row := range rows {
		for x := 0; x < width; x++ {
			var sum [3]float64
			for _, w := range row {
				j := ((w.at-src.Min.Y)*width + x) * 3
				sum[0] += across[j] * w.weight
				sum[1] += across[j+1] * w.weight
				sum[2] += across[j+2] * w.weight
			}
			out.SetRGBA(x, y, rgb(round8(sum[0]), round8(sum[1]), round8(sum[2])))
		}
	}
	return out
}

type weight struct {
	at     int
	weight float64
}

// weights returns, for each of n new pixels, the source pixels from start
// to start+size it covers and their share of it, the shares adding up to
// one.
func weights(start, size, n int) [][]weight {
	scale := float64(size) / float64(n)
	out := make([][]weight, n)
	for i := range out {
		from, to := float64(i)*scale, float64(i+1)*scale
		for p := int(from); p < size && float64(p) < to; p++ {
			cover := min(to, float64(p+1)) - max(from, float64(p))
			if cover > 0 {
				out[i] = append(out[i], weight{at: start + p, weight: cover / scale})
			}
		}
	}
	return out
}

// round8 rounds a channel value and keeps it within 0 to 255.
func round8(v float64) int {
	return max(0, min(255, int(v+0.5)))
}

// encodePNG returns a picture as a PNG at the default compression level,
// which compresses nearly as well as the best at half the CPU (GD level 6).
// Encoding to memory cannot fail for a picture of at least one pixel.
func encodePNG(img image.Image) []byte {
	var buf bytes.Buffer
	_ = (&png.Encoder{CompressionLevel: png.DefaultCompression}).Encode(&buf, img)
	return buf.Bytes()
}

// encodeJPEG returns a picture as a JPEG of quality 70. Encoding to memory
// cannot fail.
func encodeJPEG(img image.Image) []byte {
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 70})
	return buf.Bytes()
}

// palettePNG returns an opaque picture as a PNG of at most 256 colours,
// picked by median cut and not dithered (GD imagetruecolortopalette(false,
// 256)): a full-colour PNG of a grainy picture is about three times the
// size.
func palettePNG(img *image.RGBA) []byte {
	return encodePNG(quantize(img, 256))
}

// bin is a cell of the colour histogram: 5 bits a channel.
type bin struct {
	count   int
	r, g, b int
	key     int
}

// quantize maps an opaque picture to at most n colours. Colours are
// counted in a histogram of 32 levels a channel; the cells are split by
// median cut along the widest channel of the box with the most pixels
// until there are n boxes or none can be split, and each box's colour is
// the mean of its pixels, so colours in cells of their own are kept exactly.
func quantize(img *image.RGBA, n int) *image.Paletted {
	cells := map[int]*bin{}
	bounds := img.Rect
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			i := img.PixOffset(x, y)
			r, g, b := int(img.Pix[i]), int(img.Pix[i+1]), int(img.Pix[i+2])
			key := r>>3<<10 | g>>3<<5 | b>>3
			cell := cells[key]
			if cell == nil {
				cell = &bin{key: key}
				cells[key] = cell
			}
			cell.count++
			cell.r += r
			cell.g += g
			cell.b += b
		}
	}
	all := make([]*bin, 0, len(cells))
	for _, cell := range cells {
		all = append(all, cell)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].key < all[j].key })

	boxes := []*colorBox{newColorBox(all)}
	for len(boxes) < n {
		pick := -1
		for i, box := range boxes {
			if box.width > 0 && (pick < 0 || box.pixels > boxes[pick].pixels) {
				pick = i
			}
		}
		if pick < 0 {
			break
		}
		low, high := boxes[pick].split()
		boxes[pick] = low
		boxes = append(boxes, high)
	}

	palette := make(color.Palette, len(boxes))
	index := make(map[int]uint8, len(cells))
	for i, box := range boxes {
		var count, r, g, b int
		for _, cell := range box.cells {
			count += cell.count
			r += cell.r
			g += cell.g
			b += cell.b
			index[cell.key] = uint8(i)
		}
		palette[i] = color.RGBA{R: uint8((r + count/2) / count), G: uint8((g + count/2) / count), B: uint8((b + count/2) / count), A: 0xFF}
	}
	out := image.NewPaletted(bounds, palette)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			i := img.PixOffset(x, y)
			key := int(img.Pix[i])>>3<<10 | int(img.Pix[i+1])>>3<<5 | int(img.Pix[i+2])>>3
			out.SetColorIndex(x, y, index[key])
		}
	}
	return out
}

// colorBox is a box of histogram cells, with the channel it is widest
// along and how many pixels it holds.
type colorBox struct {
	cells  []*bin
	pixels int
	axis   int
	width  int
}

func newColorBox(cells []*bin) *colorBox {
	box := &colorBox{cells: cells}
	for _, cell := range cells {
		box.pixels += cell.count
	}
	for axis := 0; axis < 3; axis++ {
		low, high := 31, 0
		for _, cell := range cells {
			v := channel(cell.key, axis)
			low, high = min(low, v), max(high, v)
		}
		if high-low > box.width {
			box.axis, box.width = axis, high-low
		}
	}
	return box
}

// channel returns the level of a histogram key along a channel (0 red,
// 1 green, 2 blue).
func channel(key, axis int) int {
	return key >> (10 - 5*axis) & 31
}

// split cuts a box of at least two levels along its widest channel, at the
// median pixel.
func (b *colorBox) split() (*colorBox, *colorBox) {
	cells := b.cells
	sort.SliceStable(cells, func(i, j int) bool { return channel(cells[i].key, b.axis) < channel(cells[j].key, b.axis) })
	cut, seen := 1, 0
	for i, cell := range cells[:len(cells)-1] {
		seen += cell.count
		cut = i + 1
		if seen*2 >= b.pixels {
			break
		}
	}
	return newColorBox(cells[:cut]), newColorBox(cells[cut:])
}
