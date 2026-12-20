package captcha

import (
	"image"
	"image/color"
	"math"
	"sync"
)

// shapeKey names a piece shape: the piece's size, and whether it is the
// decoy's, turned upside down.
type shapeKey struct {
	size   int
	turned bool
}

// outsidePixel is a pixel of the outline around a shape.
type outsidePixel struct {
	i, j     int
	distance float64
}

// insidePixel is a pixel of a shape, with how much of it the shape covers.
type insidePixel struct {
	i, j     int
	distance float64
	cover    float64
}

type shapePixels struct {
	outside []outsidePixel
	inside  []insidePixel
}

// shapes holds the pixels of each piece shape, worked out once per piece
// size and process.
var shapes = struct {
	sync.Mutex
	byKey map[shapeKey]*shapePixels
}{byKey: map[shapeKey]*shapePixels{}}

// decoy returns where a decoy gap goes: right of the real one and clear of
// it, or false when there is no room there. It is for people, not against
// machines. Never on the left: a visitor drags from the left and would
// meet it first, and a drop there is a miss.
func (c *SliderCaptcha) decoy(x int) (image.Point, bool) {
	from := x + c.span + 4
	if from > c.lastX() {
		return image.Point{}, false
	}
	return image.Point{X: randomInt(from, c.lastX()), Y: randomInt(4, c.options.Height-c.span-4)}, true
}

// draw returns the picture with the gap at (x, y) and the decoy, its MIME
// type, and the piece as a column with alpha, both encoded.
//
// The gap's look changes with every render (how dark, tinted towards which
// colour, how noisy, how bright and wide its rim), and so does the piece's
// outline, so the gap is never the piece times a fixed factor. The decoy
// is fainter and to the right.
func (c *SliderCaptcha) draw(x, y int, decoy image.Point, hasDecoy bool) ([]byte, string, []byte, error) {
	picture, photo, err := c.picture()
	if err != nil {
		return nil, "", nil, err
	}

	// A column as high as the picture, transparent but for the piece.
	piece := image.NewNRGBA(image.Rect(0, 0, c.span, c.options.Height))
	edgeLight := between(0.45, 0.8)
	edgeWidth := between(1.2, 2.6)
	outline := [3]uint8{uint8(randomInt(0, 40)), uint8(randomInt(0, 40)), uint8(randomInt(20, 60))}
	outlineStrength := between(0.3, 0.6)
	shape := c.shape(false)

	for _, p := range shape.outside {
		// An outline outside the piece, so it shows on any picture.
		piece.SetNRGBA(p.i, y+p.j, color.NRGBA{R: outline[0], G: outline[1], B: outline[2], A: pngAlpha(gdAlpha(outlineStrength * (3.0 - p.distance) / 2.5))})
	}
	for _, p := range shape.inside {
		i := picture.PixOffset(x+p.i, y+p.j)
		red, green, blue := float64(picture.Pix[i]), float64(picture.Pix[i+1]), float64(picture.Pix[i+2])
		edge := 0.0
		if p.distance > -edgeWidth {
			edge = edgeLight
		}
		piece.SetNRGBA(p.i, y+p.j, color.NRGBA{
			R: uint8(red + (255-red)*edge), G: uint8(green + (255-green)*edge), B: uint8(blue + (255-blue)*edge),
			A: pngAlpha(gdAlpha(p.cover)),
		})
	}

	look := gapLook{
		darken:     between(0.3, 0.55),
		rimLight:   between(0.3, 0.6),
		tint:       hue(),
		tintAmount: between(0.0, 0.25),
		grain:      randomInt(6, 18),
		rimWidth:   between(1.2, 2.6),
	}
	cut(picture, x, y, shape.inside, look)
	if hasDecoy {
		// Fainter, and of another shape (the piece turned upside down), so
		// a person sees at once which gap the piece fits.
		faint := look
		faint.darken *= 0.45
		faint.rimLight *= 0.4
		cut(picture, decoy.X, decoy.Y, c.shape(true).inside, faint)
	}

	if photo {
		return encodeJPEG(picture), "image/jpeg", encodePNG(piece), nil
	}
	return palettePNG(picture), "image/png", encodePNG(piece), nil
}

// gapLook is how a gap is shaded.
type gapLook struct {
	darken, rimLight     float64
	tint                 [3]int
	tintAmount, rimWidth float64
	grain                int
}

// cut cuts a gap into the picture at (x, y): the picture's colour
// darkened, tinted and grained inside, lightened along the rim.
func cut(picture *image.RGBA, x, y int, pixels []insidePixel, look gapLook) {
	// Inside: colour × keep + tint × amount, worked out once.
	keep := (1 - look.darken) * (1 - look.tintAmount)
	tint := [3]float64{float64(look.tint[0]) * look.tintAmount, float64(look.tint[1]) * look.tintAmount, float64(look.tint[2]) * look.tintAmount}

	for _, p := range pixels {
		i := picture.PixOffset(x+p.i, y+p.j)
		rgb := [3]float64{float64(picture.Pix[i]), float64(picture.Pix[i+1]), float64(picture.Pix[i+2])}
		if p.distance > -look.rimWidth {
			light := look.rimLight * p.cover
			for k := range rgb {
				rgb[k] += (255 - rgb[k]) * light
			}
		} else {
			// Subtle pixel grain inside the cut-out.
			noise := float64(randomInt(-look.grain, look.grain))
			for k := range rgb {
				rgb[k] = rgb[k]*keep + tint[k] + noise
			}
		}
		for k := range rgb {
			picture.Pix[i+k] = uint8(max(0, min(255, int(rgb[k]))))
		}
	}
}

// shape returns the pixels of the piece's column near its shape: those of
// the outline outside it and those inside it. Turned is the decoy's shape,
// the piece upside down.
func (c *SliderCaptcha) shape(turned bool) *shapePixels {
	key := shapeKey{size: c.options.PieceSize, turned: turned}
	shapes.Lock()
	defer shapes.Unlock()
	if s, ok := shapes.byKey[key]; ok {
		return s
	}
	s := &shapePixels{}
	for j := 0; j < c.span; j++ {
		for i := 0; i < c.span; i++ {
			distance := c.distance(i, j)
			if turned {
				distance = c.distance(c.span-1-i, c.span-1-j)
			}
			if distance > 0.5 && distance < 3.0 {
				s.outside = append(s.outside, outsidePixel{i: i, j: j, distance: distance})
			} else if distance <= 0.5 {
				s.inside = append(s.inside, insidePixel{i: i, j: j, distance: distance, cover: math.Max(0.0, math.Min(1.0, 0.5-distance))})
			}
		}
	}
	shapes.byKey[key] = s
	return s
}

// distance returns how far (i, j) of the piece's column is outside the
// piece, in pixels; negative inside. The piece is a square with a round
// tab on its top and right sides and a round notch in its left side: the
// union of a box and two circles, less a third circle.
func (c *SliderCaptcha) distance(i, j int) float64 {
	size := float64(c.options.PieceSize)
	tab := float64(c.tab)
	// The square's corner, below the top tab and inside the padding.
	px := float64(i) + 0.5 - padding
	py := float64(j) + 0.5 - (padding + tab)

	dx := math.Max(math.Max(-px, px-size), 0.0)
	dy := math.Max(math.Max(-py, py-size), 0.0)
	inside := math.Min(math.Max(math.Max(-px, px-size), math.Max(-py, py-size)), 0.0)
	box := math.Sqrt(dx*dx+dy*dy) + inside

	topTab := math.Hypot(px-size/2, py) - tab
	rightTab := math.Hypot(px-size, py-size/2) - tab
	notch := math.Hypot(px, py-size/2) - tab*0.8

	return math.Max(math.Min(box, math.Min(topTab, rightTab)), -notch)
}

// paint draws a picture from scratch: a gradient between two random
// colours, overlapping translucent shapes and a little grain, so the gap
// is not the only edge in it.
func (c *SliderCaptcha) paint() *image.RGBA {
	width, height := c.options.Width, c.options.Height
	img := newCanvas(width, height)
	from, to := hue(), hue()

	// Bands of four rows: a smooth enough gradient at a quarter of the work.
	for row := 0; row < height; row += 4 {
		t := float64(row) / float64(max(1, height-1))
		fillRect(img, 0, row, width-1, row+3, rgb(mix(from[0], to[0], t), mix(from[1], to[1], t), mix(from[2], to[2], t)))
	}

	for i := randomInt(14, 20); i > 0; i-- {
		h := hue()
		ink := rgb(h[0], h[1], h[2])
		transparency := randomInt(40, 90)
		cx, cy := randomInt(0, width), randomInt(0, height)
		size := randomInt(height/6, height)

		switch randomInt(0, 2) {
		case 0:
			fillEllipse(img, cx, cy, size, randomInt(size/2, size), ink, transparency)
		case 1:
			fillBlend(img, image.Rect(cx, cy, cx+size+1, cy+size/2+1), ink, transparency, func(int, int) bool { return true })
		default:
			fillTriangle(img, [3]image.Point{
				{X: cx, Y: cy},
				{X: cx + randomInt(-size, size), Y: cy + randomInt(-size, size)},
				{X: cx + randomInt(-size, size), Y: cy + randomInt(-size, size)},
			}, ink, transparency)
		}
	}

	for i := width * height / 40; i > 0; i-- {
		// A translucent grey.
		grey := randomInt(0, 255)
		blend(img, randomInt(0, width-1), randomInt(0, height-1), rgb(grey, grey, grey), 100)
	}
	return img
}

// fillBlend blends a colour over the pixels of a rectangle, clipped to the
// picture, that the test keeps.
func fillBlend(img *image.RGBA, r image.Rectangle, c color.RGBA, alpha int, inside func(x, y int) bool) {
	r = r.Intersect(img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if inside(x, y) {
				blend(img, x, y, c, alpha)
			}
		}
	}
}

// fillEllipse blends a filled ellipse of width w and height h centred on
// (cx, cy) (GD imagefilledellipse).
func fillEllipse(img *image.RGBA, cx, cy, w, h int, c color.RGBA, alpha int) {
	a, b := float64(w)/2, float64(h)/2
	fillBlend(img, image.Rect(cx-w/2, cy-h/2, cx+w/2+1, cy+h/2+1), c, alpha, func(x, y int) bool {
		dx, dy := float64(x-cx)/a, float64(y-cy)/b
		return dx*dx+dy*dy <= 1
	})
}

// fillTriangle blends a filled triangle (GD imagefilledpolygon with three
// points).
func fillTriangle(img *image.RGBA, p [3]image.Point, c color.RGBA, alpha int) {
	bounds := image.Rect(
		min(p[0].X, p[1].X, p[2].X), min(p[0].Y, p[1].Y, p[2].Y),
		max(p[0].X, p[1].X, p[2].X)+1, max(p[0].Y, p[1].Y, p[2].Y)+1,
	)
	side := func(a, b image.Point, x, y int) int {
		return (b.X-a.X)*(y-a.Y) - (b.Y-a.Y)*(x-a.X)
	}
	fillBlend(img, bounds, c, alpha, func(x, y int) bool {
		d1, d2, d3 := side(p[0], p[1], x, y), side(p[1], p[2], x, y), side(p[2], p[0], x, y)
		negative := d1 < 0 || d2 < 0 || d3 < 0
		positive := d1 > 0 || d2 > 0 || d3 > 0
		return !(negative && positive)
	})
}

// hue returns a random colour, neither too dark nor too pale.
func hue() [3]int {
	return [3]int{randomInt(40, 220), randomInt(40, 220), randomInt(40, 220)}
}

// between returns a random number from low to high, in thousandths of the
// range.
func between(low, high float64) float64 {
	return low + (high-low)*float64(randomInt(0, 1000))/1000
}

// gdAlpha returns GD's alpha (0 opaque, 127 transparent) for an opacity from
// 0 to 1.
func gdAlpha(opacity float64) int {
	return max(0, min(127, 127-int(math.Round(127*opacity))))
}

// mix returns the channel value amount of the way from one to the other.
func mix(from, to int, amount float64) int {
	return max(0, min(255, int(math.Round(float64(from)+float64(to-from)*amount))))
}
