package captcha

import (
	"errors"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// otherProcess renders the puzzle as the next process would, where nothing
// is kept from this one: the in-process copies are forgotten first. adjust
// changes the captcha before it draws.
func (s *sliderT) otherProcess(t *testing.T, file, directory string, adjust ...func(*SliderCaptcha)) string {
	t.Helper()
	backgrounds.Lock()
	backgrounds.byFile = map[string]heldBackground{}
	backgrounds.Unlock()
	captcha := s.make(t, func(o *SliderOptions) { o.Backgrounds, o.CacheDirectory = []string{file}, directory })
	for _, a := range adjust {
		a(captcha)
	}
	return mustForm(t, captcha, s.visitor, FormOptions{})
}

// sliderBlue reports whether a rendered picture's corner is more blue than
// red.
func sliderBlue(t *testing.T, html string) bool {
	t.Helper()
	r, _, b, _ := rgbAt(decodeImage(t, sliderImages(t, html)[0]), 2, 2)
	return b > r
}

func copies(t *testing.T, directory string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(directory, "*"))
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

func pngSize(t *testing.T, file string) (int, int) {
	t.Helper()
	config, _, err := decodeConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	return config.Width, config.Height
}

// PHP SliderCaptchaTest: "keeps no scaled copy on disk without a cache directory"
func TestSliderKeepsNoScaledCopyOnDiskWithoutACacheDirectory(t *testing.T) {
	s := newSlider(t)
	file := sliderBackground(t, 2000, 1000, red)
	pattern := filepath.Join(os.TempDir(), "shieldon-slider-*.png")
	before, _ := filepath.Glob(pattern)

	html := mustForm(t, s.make(t, func(o *SliderOptions) { o.Backgrounds = []string{file} }), s.visitor, FormOptions{})

	after, _ := filepath.Glob(pattern)
	if len(after) != len(before) {
		t.Errorf("copies %v, before %v", after, before)
	}
	if img := decodeImage(t, sliderImages(t, html)[0]); img.Bounds().Dx() != 320 || img.Bounds().Dy() != 160 {
		t.Errorf("picture %v", img.Bounds())
	}
}

// PHP SliderCaptchaTest: "keeps a large background's scaled copy in the
// cache directory, for the user alone and for other processes"
func TestSliderKeepsALargeBackgroundsScaledCopyInTheCacheDirectory(t *testing.T) {
	s := newSlider(t)
	file := sliderBackground(t, 2000, 1000, red)
	directory := t.TempDir()
	captcha := s.make(t, func(o *SliderOptions) { o.Backgrounds, o.CacheDirectory = []string{file}, directory+"/" })
	html := mustForm(t, captcha, s.visitor, FormOptions{})
	kept := copies(t, directory)

	// Twice the picture's size covers 2000 x 1000 at 640 x 320.
	if len(kept) != 1 || !regexp.MustCompile(`^shieldon-slider-[a-f0-9]{24}-[a-f0-9]{16}\.png\z`).MatchString(filepath.Base(kept[0])) {
		t.Fatalf("copies %v", kept)
	}
	if w, h := pngSize(t, kept[0]); w != 640 || h != 320 {
		t.Errorf("copy %dx%d", w, h)
	}
	if info, _ := os.Stat(kept[0]); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
	if !mustVerify(t, captcha, s.visitor, sliderRight(t, html)) {
		t.Error("refused")
	}

	// Another process takes the copy rather than the file: a blue copy
	// shows through a red picture.
	writePNG(t, kept[0], 640, 320, blue)
	if !sliderBlue(t, s.otherProcess(t, file, directory)) {
		t.Error("the copy was not used")
	}
}

// PHP SliderCaptchaTest: "ignores a copy that is not the size of a scaled
// copy, and writes it again"
func TestSliderIgnoresACopyThatIsNotTheSizeOfAScaledCopyAndWritesItAgain(t *testing.T) {
	for name, size := range map[string][2]int{"larger": {4000, 2000}, "a pixel off": {641, 320}} {
		t.Run(name, func(t *testing.T) {
			s := newSlider(t)
			file := sliderBackground(t, 2000, 1000, red)
			directory := t.TempDir()
			mustForm(t, s.make(t, func(o *SliderOptions) { o.Backgrounds, o.CacheDirectory = []string{file}, directory }), s.visitor, FormOptions{})
			kept := copies(t, directory)[0]
			writePNG(t, kept, size[0], size[1], blue)

			if sliderBlue(t, s.otherProcess(t, file, directory)) {
				t.Error("the copy was used")
			}
			if w, h := pngSize(t, kept); w != 640 || h != 320 {
				t.Errorf("copy %dx%d", w, h)
			}
		})
	}
}

// PHP SliderCaptchaTest: "ignores a copy another user owns" (PHP needs root
// to give the file away; Go stands in for the owner check)
func TestSliderIgnoresACopyAnotherUserOwns(t *testing.T) {
	s := newSlider(t)
	file := sliderBackground(t, 2000, 1000, red)
	directory := t.TempDir()
	mustForm(t, s.make(t, func(o *SliderOptions) { o.Backgrounds, o.CacheDirectory = []string{file}, directory }), s.visitor, FormOptions{})
	writePNG(t, copies(t, directory)[0], 640, 320, blue)

	another := func(c *SliderCaptcha) { c.owned = func(fs.FileInfo) bool { return false } }
	if sliderBlue(t, s.otherProcess(t, file, directory, another)) {
		t.Error("the copy was used")
	}
}

// PHP SliderCaptchaTest: "replaces the copy of a background's older version"
func TestSliderReplacesTheCopyOfABackgroundsOlderVersion(t *testing.T) {
	s := newSlider(t)
	file := sliderBackground(t, 2000, 1000, red)
	directory := t.TempDir()
	captcha := s.make(t, func(o *SliderOptions) { o.Backgrounds, o.CacheDirectory = []string{file}, directory })
	mustForm(t, captcha, s.visitor, FormOptions{})
	old := copies(t, directory)

	// A new version of the picture, of another colour.
	writePNG(t, file, 2000, 1000, blue)
	later := time.Now().Add(10 * time.Second)
	if err := os.Chtimes(file, later, later); err != nil {
		t.Fatal(err)
	}
	html := mustForm(t, captcha, s.visitor, FormOptions{})
	kept := copies(t, directory)

	if !sliderBlue(t, html) || len(kept) != 1 || kept[0] == old[0] {
		t.Fatalf("copies %v, before %v", kept, old)
	}
	// The file's half of the name stays; its version's changes.
	if filepath.Base(kept[0])[:41] != filepath.Base(old[0])[:41] {
		t.Errorf("%s and %s", kept[0], old[0])
	}
}

// cachePath is where a background's copy goes, worked out as PHP does.
func cachePath(t *testing.T, directory, file string, width, height int) string {
	t.Helper()
	real, err := realPath(file)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(real)
	if err != nil {
		t.Fatal(err)
	}
	stamp := strings.Join([]string{real, strconv.FormatInt(info.ModTime().Unix(), 10), strconv.FormatInt(info.Size(), 10), strconv.Itoa(width), strconv.Itoa(height)}, "|")
	family := "shieldon-slider-" + hmacHex(sliderCaptchaSecret, real)[:24] + "-"
	return filepath.Join(directory, family+hmacHex(sliderCaptchaSecret, stamp)[:16]+".png")
}

// PHP CoverageEdgesTest: "SliderCaptcha background disk cache reads valid
// entries, ignores corrupt entries and tolerates unwritable cache paths"
func TestSliderBackgroundDiskCacheReadsValidEntriesIgnoresCorruptEntriesAndToleratesUnwritableCachePaths(t *testing.T) {
	s := newSlider(t)
	root := t.TempDir()
	backgroundsAt := make([]string, 6)
	for i := range backgroundsAt {
		backgroundsAt[i] = filepath.Join(root, "bg"+strconv.Itoa(i+1)+".png")
		writePNG(t, backgroundsAt[i], 800, 400, red)
	}
	cacheDir := filepath.Join(root, "cache")
	render := func(file, directory string) string {
		t.Helper()
		return mustForm(t, s.make(t, func(o *SliderOptions) { o.Backgrounds, o.CacheDirectory = []string{file}, directory }), s.visitor, FormOptions{})
	}

	// 1. The first render scales 800x400 to 640x320 and writes a copy.
	mustContain(t, render(backgroundsAt[0], cacheDir), "data:image/")
	written := copies(t, cacheDir)
	if len(written) != 1 {
		t.Fatalf("copies %v", written)
	}

	// 2. A valid copy for bg2, read from disk.
	data, _ := os.ReadFile(written[0])
	writePNG(t, written[0], 640, 320, blue)
	blueCopy, _ := os.ReadFile(written[0])
	_ = os.WriteFile(written[0], data, 0o600)
	if err := os.WriteFile(cachePath(t, cacheDir, backgroundsAt[1], 320, 160), blueCopy, 0o600); err != nil {
		t.Fatal(err)
	}
	if !sliderBlue(t, render(backgroundsAt[1], cacheDir)) {
		t.Error("the copy of bg2 was not read")
	}

	// 3. A corrupt copy for bg3 is refused, and the file decoded again.
	_ = os.WriteFile(cachePath(t, cacheDir, backgroundsAt[2], 320, 160), []byte("not-a-png"), 0o600)
	if sliderBlue(t, render(backgroundsAt[2], cacheDir)) {
		t.Error("bg3 is blue")
	}

	// Go: a copy with the right header but no picture is refused too.
	writePNGHeader(t, cachePath(t, cacheDir, backgroundsAt[5], 320, 160), 640, 320)
	if sliderBlue(t, render(backgroundsAt[5], cacheDir)) {
		t.Error("bg6 is blue")
	}

	// 4. A cache directory that cannot be made (its parent is a file).
	blocker := filepath.Join(root, "blocker")
	_ = os.WriteFile(blocker, []byte("x"), 0o600)
	mustContain(t, render(backgroundsAt[3], filepath.Join(blocker, "nested")), "data:image/")

	// 5. A directory at the copy's path: the rename fails, even as root,
	// and nothing is left behind.
	readonly := filepath.Join(root, "readonly")
	if err := os.MkdirAll(cachePath(t, readonly, backgroundsAt[4], 320, 160), 0o777); err != nil {
		t.Fatal(err)
	}
	mustContain(t, render(backgroundsAt[4], readonly), "data:image/")
	if left := copies(t, readonly); len(left) != 1 {
		t.Errorf("left behind %v", left)
	}
}

// Go: a background that changed since the constructor checked it is an
// error from Form, as GD's failure is a RuntimeException in PHP.
func TestSliderReportsABackgroundThatCannotBeReadAnyMore(t *testing.T) {
	for name, spoil := range map[string]func(t *testing.T, file string){
		"removed":                 func(t *testing.T, file string) { _ = os.Remove(file) },
		"not a picture":           func(t *testing.T, file string) { _ = os.WriteFile(file, []byte("garbage"), 0o644) },
		"a header and no picture": func(t *testing.T, file string) { writePNGHeader(t, file, 800, 400) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newSlider(t)
			file := sliderBackground(t, 800, 400, red)
			captcha := s.make(t, func(o *SliderOptions) { o.Backgrounds = []string{file} })
			spoil(t, file)
			_, err := captcha.Form(ctx, s.visitor, FormOptions{})
			if !errors.Is(err, ErrBackground) || err.Error() != `The slider CAPTCHA background "`+file+`" cannot be read.` {
				t.Fatalf("error %v", err)
			}
		})
	}
}

// Go only: the process holds one picture per background file and puzzle
// size, that of the file's latest version, so replacing backgrounds on a
// running server does not keep every old version in memory. Regression:
// one scaled copy was held per version for good.
func TestSliderHoldsOnlyTheLatestVersionOfABackground(t *testing.T) {
	s := newSlider(t)
	file := sliderBackground(t, 2000, 1000, red)
	captcha := s.make(t, func(o *SliderOptions) { o.Backgrounds = []string{file} })
	real, err := realPath(file)
	if err != nil {
		t.Fatal(err)
	}
	held := func() int {
		backgrounds.Lock()
		defer backgrounds.Unlock()
		n := 0
		for key := range backgrounds.byFile {
			if strings.HasPrefix(key, real+"|") {
				n++
			}
		}
		return n
	}
	for i, c := range []color.RGBA{red, blue, red} {
		writePNG(t, file, 2000, 1000, c)
		later := time.Now().Add(time.Duration(10*(i+1)) * time.Second)
		if err := os.Chtimes(file, later, later); err != nil {
			t.Fatal(err)
		}
		if html := mustForm(t, captcha, s.visitor, FormOptions{}); sliderBlue(t, html) != (c == blue) {
			t.Errorf("version %d: an older version was drawn", i)
		}
	}
	if n := held(); n != 1 {
		t.Errorf("%d pictures held for one file", n)
	}
}

// Go only: as in PHP, a picture already held is checked with a stat, not
// opened and its header read again on every form.
func TestSliderDrawsAHeldBackgroundWithoutReadingTheFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file of mode 0")
	}
	s := newSlider(t)
	file := sliderBackground(t, 2000, 1000, red)
	captcha := s.make(t, func(o *SliderOptions) { o.Backgrounds = []string{file} })
	mustForm(t, captcha, s.visitor, FormOptions{})
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(file, 0o600) }()
	if _, err := captcha.Form(t.Context(), s.visitor, FormOptions{}); err != nil {
		t.Errorf("form = %v", err)
	}
}
