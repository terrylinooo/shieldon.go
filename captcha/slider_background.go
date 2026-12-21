package captcha

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif" // backgrounds may be GIF files
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// ErrBackground is wrapped by the error Form returns when a background
// file changed since the constructor checked it and can no longer be read
// (PHP RuntimeException).
var ErrBackground = errors.New("captcha: unreadable slider background")

// backgroundError is an ErrBackground naming the file.
type backgroundError struct{ file string }

func (e *backgroundError) Error() string {
	return fmt.Sprintf(`The slider CAPTCHA background "%s" cannot be read.`, e.file)
}
func (e *backgroundError) Unwrap() error { return ErrBackground }

// backgrounds holds each background decoded and scaled, for the rest of
// the process: one picture per file and puzzle size, the one of the
// file's latest version (its stamp), so a background replaced on a
// running server takes the place of the old one instead of adding to it.
var backgrounds = struct {
	sync.Mutex
	byFile map[string]heldBackground
}{byFile: map[string]heldBackground{}}

// heldBackground is a scaled background and the stamp of the version it
// was scaled from.
type heldBackground struct {
	stamp   string
	picture *image.RGBA
}

// checkPicture checks a background file's header only, so a picture too
// large to decode is refused here and not on a visitor's page.
func checkPicture(file string) error {
	config, format, err := decodeConfig(file)
	if err != nil || (format != "jpeg" && format != "png" && format != "gif") {
		return invalid(`The slider CAPTCHA background "%s" must be a readable JPEG, PNG or GIF file.`, file)
	}
	if config.Width*config.Height > SliderMaxBackgroundPixels {
		return invalid(
			"The slider CAPTCHA background \"%s\" is %dx%d pixels; at most %d megapixels are taken, since decoding a larger picture may not fit in memory. Scale it down, to about twice the puzzle's size.",
			file, config.Width, config.Height, SliderMaxBackgroundPixels/1_000_000,
		)
	}
	return nil
}

// decodeConfig reads the size and format of a regular file's picture.
func decodeConfig(file string) (image.Config, string, error) {
	f, err := os.Open(file)
	if err != nil {
		return image.Config{}, "", err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return image.Config{}, "", errors.New("not a regular file")
	}
	return image.DecodeConfig(f)
}

// picture returns the picture to cut the puzzle from, and whether it is a
// photo of the site's.
func (c *SliderCaptcha) picture() (*image.RGBA, bool, error) {
	if len(c.options.Backgrounds) == 0 {
		return c.paint(), false, nil
	}
	source, err := c.background(c.options.Backgrounds[randomInt(0, len(c.options.Backgrounds)-1)])
	if err != nil {
		return nil, false, err
	}
	return c.crop(source), true, nil
}

// background returns a background file, decoded once and scaled down to
// cover twice the picture (enough for a varied crop), kept for the rest of
// the process. With a cache directory the scaled copy is kept there too,
// so the full picture is decoded once per server rather than once per
// process.
func (c *SliderCaptcha) background(file string) (*image.RGBA, error) {
	real, err := realPath(file)
	var info fs.FileInfo
	if err == nil {
		info, err = os.Stat(real)
	}
	if err != nil {
		return nil, &backgroundError{file: file}
	}
	width, height := strconv.Itoa(c.options.Width), strconv.Itoa(c.options.Height)
	stamp := strings.Join([]string{
		real, strconv.FormatInt(info.ModTime().Unix(), 10), strconv.FormatInt(info.Size(), 10), width, height,
	}, "|")
	key := strings.Join([]string{real, width, height}, "|")

	// As in PHP, a picture already held costs a stat, not a header read.
	backgrounds.Lock()
	held, ok := backgrounds.byFile[key]
	backgrounds.Unlock()
	if ok && held.stamp == stamp {
		return held.picture, nil
	}
	f, err := os.Open(real)
	var config image.Config
	if err == nil {
		defer f.Close()
		config, _, err = image.DecodeConfig(f)
	}
	if err != nil {
		return nil, &backgroundError{file: file}
	}
	sourceWidth, sourceHeight := float64(config.Width), float64(config.Height)
	scale := math.Min(1.0, math.Max(2*float64(c.options.Width)/sourceWidth, 2*float64(c.options.Height)/sourceHeight))
	size := image.Point{X: max(1, int(math.Ceil(sourceWidth*scale))), Y: max(1, int(math.Ceil(sourceHeight*scale)))}

	// A smaller picture is decoded as quickly as its copy would be.
	var cache, family string
	var picture *image.RGBA
	if scale < 1.0 && c.options.CacheDirectory != "" {
		cache, family = c.cacheFile(real, stamp)
		picture = cached(cache, size, c.owned)
	}

	if picture == nil {
		picture, err = decodeAll(f)
		if err != nil {
			return nil, &backgroundError{file: file}
		}
		if scale < 1.0 {
			picture = resample(picture, picture.Rect, size.X, size.Y)
		}
		if cache != "" {
			keep(picture, cache, family)
		}
	}

	backgrounds.Lock()
	backgrounds.byFile[key] = heldBackground{stamp: stamp, picture: picture}
	backgrounds.Unlock()
	return picture, nil
}

// realPath is PHP's realpath(): absolute, with symbolic links resolved.
func realPath(file string) (string, error) {
	abs, err := filepath.Abs(file)
	if err == nil {
		abs, err = filepath.EvalSymlinks(abs)
	}
	return abs, err
}

// decodeAll decodes the picture of an open file from its start, drawn
// over black.
func decodeAll(f *os.File) (*image.RGBA, error) {
	_, err := f.Seek(0, io.SeekStart)
	var source image.Image
	if err == nil {
		source, _, err = image.Decode(f)
	}
	if err != nil {
		return nil, err
	}
	bounds := source.Bounds()
	picture := newCanvas(bounds.Dx(), bounds.Dy())
	draw.Draw(picture, picture.Rect, source, bounds.Min, draw.Over)
	return picture, nil
}

// cacheFile returns where a background's scaled copy is kept, and the
// start of the names of every copy of that file. The name's first half
// stands for the file, its second for its version and the puzzle's size,
// so a new version's copy, or one for a new size, is written beside the
// old one, which keep removes. Both are keyed with the secret: nobody can
// work out a name to plant a picture under.
func (c *SliderCaptcha) cacheFile(real, stamp string) (string, string) {
	family := "shieldon-slider-" + hmacHex(c.secret, real)[:24] + "-"
	name := family + hmacHex(c.secret, stamp)[:16] + ".png"
	return strings.TrimRight(c.options.CacheDirectory, `/\`) + string(os.PathSeparator) + name, family
}

// hmacHex is PHP's hash_hmac('sha256', ...).
func hmacHex(secret, value string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(value))
	return hex.EncodeToString(h.Sum(nil))
}

// cached returns a kept copy, if it can be trusted: a regular file owned
// by this process's user (owned; on systems with owners), a PNG and
// exactly the size the copy has, so a file left by someone else, or a
// huge one, is not decoded. Else nil, and the background is decoded again.
func cached(cache string, size image.Point, owned func(fs.FileInfo) bool) *image.RGBA {
	f, err := os.Open(cache)
	if err != nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !owned(info) {
		return nil
	}
	config, format, err := image.DecodeConfig(f)
	if err != nil || format != "png" || config.Width != size.X || config.Height != size.Y {
		return nil
	}
	picture, err := decodeAll(f)
	if err != nil {
		return nil
	}
	return picture
}

// keep writes a scaled copy, readable by this process's user alone, under
// a temporary name then renamed into place, so a reader never meets half a
// file; then removes the other copies of the same file (older versions,
// other sizes). The directory is made when missing, with the default mode
// less the umask: whoever runs the site must be able to write it, and the
// copies' owner, checked by cached, is what keeps a planted file out. A
// failure leaves no file behind and only costs the next process a decode.
func keep(picture *image.RGBA, cache, family string) {
	directory := filepath.Dir(cache)
	if err := os.MkdirAll(directory, 0o777); err != nil {
		return
	}
	partial := cache + "." + randomHex(4)
	err := os.WriteFile(partial, encodePNG(picture), 0o600)
	if err == nil {
		err = os.Rename(partial, cache)
	}
	if err != nil {
		_ = os.Remove(partial)
		return
	}
	entries, _ := os.ReadDir(directory)
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, family) && strings.HasSuffix(name, ".png") && name != filepath.Base(cache) {
			_ = os.Remove(filepath.Join(directory, name))
		}
	}
}

// crop returns a background scaled to cover the picture and cropped at a
// random place.
func (c *SliderCaptcha) crop(source *image.RGBA) *image.RGBA {
	width, height := source.Rect.Dx(), source.Rect.Dy()
	scale := math.Max(float64(c.options.Width)/float64(width), float64(c.options.Height)/float64(height))
	cropWidth := min(width, int(math.Ceil(float64(c.options.Width)/scale)))
	cropHeight := min(height, int(math.Ceil(float64(c.options.Height)/scale)))
	x, y := randomInt(0, width-cropWidth), randomInt(0, height-cropHeight)
	return resample(source, image.Rect(x, y, x+cropWidth, y+cropHeight), c.options.Width, c.options.Height)
}
