//go:build unix

package captcha

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// PHP SliderCaptchaTest: "makes a missing cache directory as a file cache
// would, and replaces the copy for another size, in a directory glob()
// would misread"
func TestSliderMakesAMissingCacheDirectoryAndReplacesTheCopyForAnotherSize(t *testing.T) {
	s := newSlider(t)
	file := sliderBackground(t, 2000, 1000, red)
	// "[x]" is a pattern to glob(): it would match "x", not itself.
	directory := filepath.Join(t.TempDir(), "[x]", "slider")
	umask := syscall.Umask(0o022)
	defer syscall.Umask(umask)

	names := func() []string {
		t.Helper()
		entries, err := os.ReadDir(directory)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, entry := range entries {
			out = append(out, entry.Name())
		}
		return out
	}
	mustForm(t, s.make(t, func(o *SliderOptions) { o.Backgrounds, o.CacheDirectory = []string{file}, directory }), s.visitor, FormOptions{})
	first := names()
	// The same file for a wider puzzle.
	mustForm(t, s.make(t, func(o *SliderOptions) { o.Width, o.Backgrounds, o.CacheDirectory = 400, []string{file}, directory }), s.visitor, FormOptions{})
	second := names()
	info, err := os.Stat(directory)
	if err != nil {
		t.Fatal(err)
	}

	// The default mode less the umask, as a file cache makes its own.
	if info.Mode().Perm() != 0o755 {
		t.Errorf("mode %v", info.Mode())
	}
	if len(first) != 1 || len(second) != 1 || first[0] == second[0] {
		t.Errorf("first %v, then %v", first, second)
	}
}
