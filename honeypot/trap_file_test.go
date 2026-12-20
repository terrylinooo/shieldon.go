package honeypot_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/honeypot"
)

type fileFixture struct {
	directory string
	path      string
	traps     *honeypot.TrapSet
}

func newFileFixture(t *testing.T) fileFixture {
	directory := t.TempDir()
	traps, err := honeypot.NewTrapSet([]honeypot.Trap{{Path: "/checkout/paypal/capture/7f3a9c2e", Family: "paypal", Name: "checkoutPaypalCapture"}}, generatedAt)
	if err != nil {
		t.Fatal(err)
	}
	return fileFixture{directory: directory, path: filepath.Join(directory, "shieldon-honeypot.json"), traps: traps}
}

func entries(t *testing.T, directory string) []string {
	t.Helper()
	list, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range list {
		names = append(names, e.Name())
	}
	return names
}

func write(t *testing.T, file *honeypot.TrapFile, traps *honeypot.TrapSet) {
	t.Helper()
	if err := file.Write(traps); err != nil {
		t.Fatal(err)
	}
}

// PHP TrapFileTest: "writes the traps and reads them back"
func TestTrapFileWritesTheTrapsAndReadsThemBack(t *testing.T) {
	f := newFileFixture(t)
	file := honeypot.NewTrapFile(f.path)
	write(t, file, f.traps)
	data, _ := os.ReadFile(f.path)
	info, _ := os.Stat(f.path)
	if !file.Exists() || file.Load() == nil || !reflect.DeepEqual(file.Load().Traps(), f.traps.Traps()) || file.Problem() != "" || file.Path() != f.path {
		t.Fatal("read back")
	}
	if string(data) != string(f.traps.ToJSON()) || info.Mode().Perm() != 0o640 {
		t.Fatalf("%s %v", data, info.Mode())
	}
	// Only the file: the temporary one was renamed into place.
	if got := entries(t, f.directory); !reflect.DeepEqual(got, []string{"shieldon-honeypot.json"}) {
		t.Fatal(got)
	}
}

// PHP TrapFileTest: "does nothing without a file"
func TestTrapFileDoesNothingWithoutAFile(t *testing.T) {
	file := honeypot.NewTrapFile(newFileFixture(t).path)
	if file.Exists() || file.Load() != nil || file.Problem() != "missing" {
		t.Fatal("missing")
	}
}

// PHP TrapFileTest: "says what is wrong with a file it cannot use"
func TestTrapFileSaysWhatIsWrongWithAFileItCannotUse(t *testing.T) {
	for name, c := range map[string][2]string{
		"not JSON":        {"nope", "not valid JSON"},
		"another version": {`{"version": 9}`, `"version": 1`},
		"a bad path":      {`{"version": 1, "generated_at": "2026-12-13T08:00:00Z", "traps": [{"path": "/", "family": "x", "name": "x"}]}`, "is not a trap path"},
	} {
		f := newFileFixture(t)
		if err := os.WriteFile(f.path, []byte(c[0]), 0o600); err != nil {
			t.Fatal(err)
		}
		file := honeypot.NewTrapFile(f.path)
		if file.Load() != nil || !strings.Contains(file.Problem(), c[1]) {
			t.Errorf("%s: %q", name, file.Problem())
		}
	}
}

// PHP TrapFileTest: "refuses a file larger than a trap file can be"
func TestTrapFileRefusesAFileLargerThanATrapFileCanBe(t *testing.T) {
	f := newFileFixture(t)
	if err := os.WriteFile(f.path, []byte(strings.Repeat(" ", honeypot.MaxTrapFileBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := honeypot.NewTrapFile(f.path).Problem(); got != "larger than 1048576 bytes" {
		t.Fatal(got)
	}
}

// PHP TrapFileTest: "refuses a directory in place of the file"
func TestTrapFileRefusesADirectoryInPlaceOfTheFile(t *testing.T) {
	f := newFileFixture(t)
	if err := os.Mkdir(f.path, 0o755); err != nil {
		t.Fatal(err)
	}
	file := honeypot.NewTrapFile(f.path)
	if got := file.Problem(); got != "cannot be read" || file.Exists() {
		t.Fatal(got)
	}
}

// Go: a file that cannot be opened (no read permission) cannot be read
// either.
func TestTrapFileCannotReadAFileWithoutPermission(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads anything")
	}
	f := newFileFixture(t)
	if err := os.WriteFile(f.path, f.traps.ToJSON(), 0o200); err != nil {
		t.Fatal(err)
	}
	if got := honeypot.NewTrapFile(f.path).Problem(); got != "cannot be read" {
		t.Fatal(got)
	}
}

// PHP TrapFileTest: "reads the file once while it stays the same"
func TestTrapFileReadsTheFileOnceWhileItStaysTheSame(t *testing.T) {
	f := newFileFixture(t)
	file := honeypot.NewTrapFile(f.path)
	write(t, file, f.traps)
	first := file.Load()
	// Another instance reads for itself: nothing is shared between them.
	other := honeypot.NewTrapFile(f.path).Load()
	if first == nil || file.Load() != first || other == first || !reflect.DeepEqual(other, first) {
		t.Fatal("cache")
	}
}

// PHP TrapFileTest: "writes through a symbolic link to its directory"
func TestTrapFileWritesThroughASymbolicLinkToItsDirectory(t *testing.T) {
	f := newFileFixture(t)
	real := filepath.Join(f.directory, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(f.directory, "current")); err != nil {
		t.Fatal(err)
	}
	file := honeypot.NewTrapFile(filepath.Join(f.directory, "current", "shieldon-honeypot.json"))
	write(t, file, f.traps)
	if file.Load() == nil || !reflect.DeepEqual(file.Load().Traps(), f.traps.Traps()) {
		t.Fatal("read back")
	}
	if info, err := os.Stat(filepath.Join(real, "shieldon-honeypot.json")); err != nil || !info.Mode().IsRegular() {
		t.Fatal(err)
	}
}

// PHP TrapFileTest: "writes to a path relative to the working directory"
func TestTrapFileWritesToAPathRelativeToTheWorkingDirectory(t *testing.T) {
	f := newFileFixture(t)
	t.Chdir(f.directory)
	file := honeypot.NewTrapFile("shieldon-honeypot.json")
	write(t, file, f.traps)
	if file.Load() == nil || !reflect.DeepEqual(file.Load().Traps(), f.traps.Traps()) {
		t.Fatal("read back")
	}
	if _, err := os.Stat(f.path); err != nil {
		t.Fatal(err)
	}
}

// PHP TrapFileTest: "notices a file edited in place, even with its size and modification time kept"
func TestTrapFileNoticesAFileEditedInPlace(t *testing.T) {
	f := newFileFixture(t)
	file := honeypot.NewTrapFile(f.path)
	write(t, file, f.traps)
	first := file.Load()
	info, _ := os.Stat(f.path)
	mtime := info.ModTime()
	// The change time moves on with the edit.
	time.Sleep(20 * time.Millisecond)
	data, _ := os.ReadFile(f.path)
	handle, err := os.OpenFile(f.path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = handle.Write([]byte(strings.ReplaceAll(string(data), "7f3a9c2e", "7f3a9c2f")))
	if err = errors.Join(err, handle.Close(), os.Chtimes(f.path, mtime, mtime)); err != nil {
		t.Fatal(err)
	}
	if again := file.Load(); again == first || again == nil || !again.Has("/checkout/paypal/capture/7f3a9c2f") {
		t.Fatal("edit not noticed")
	}
}

// PHP TrapFileTest: "reads a new file at once"
func TestTrapFileReadsANewFileAtOnce(t *testing.T) {
	f := newFileFixture(t)
	file := honeypot.NewTrapFile(f.path)
	write(t, file, f.traps)
	before := file.Load()
	// Written by another process: renamed into place, so a new inode.
	other, _ := honeypot.NewTrapSet([]honeypot.Trap{{Path: "/internal/invoices/export/3e9a1c77", Family: "invoice", Name: "invoicesExport"}}, generatedAt.Add(24*time.Hour))
	if err := os.WriteFile(f.path+".new", other.ToJSON(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(f.path+".new", f.path); err != nil {
		t.Fatal(err)
	}
	if got := file.Load(); got == before || !reflect.DeepEqual(got.Traps(), other.Traps()) {
		t.Fatal("new file not read")
	}
	if err := os.Remove(f.path); err != nil {
		t.Fatal(err)
	}
	if file.Load() != nil || file.Problem() != "missing" {
		t.Fatal("removed file")
	}
}

// PHP TrapFileTest: "fails to write where it cannot"
func TestTrapFileFailsToWriteWhereItCannot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	f := newFileFixture(t)
	if err := os.Chmod(f.directory, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(f.directory, 0o755) })
	err := honeypot.NewTrapFile(f.path).Write(f.traps)
	if !errors.Is(err, honeypot.ErrWriteFailed) || !strings.Contains(err.Error(), "the directory is not writable") {
		t.Fatal(err)
	}
	if _, err := os.Stat(f.path); !os.IsNotExist(err) {
		t.Fatal("file written")
	}
}

// PHP TrapFileTest: "fails to write over a directory"
func TestTrapFileFailsToWriteOverADirectory(t *testing.T) {
	f := newFileFixture(t)
	if err := os.Mkdir(f.path, 0o755); err != nil {
		t.Fatal(err)
	}
	err := honeypot.NewTrapFile(f.path).Write(f.traps)
	if !errors.Is(err, honeypot.ErrWriteFailed) || !strings.Contains(err.Error(), "it is a directory") {
		t.Fatal(err)
	}
	if got := entries(t, f.directory); !reflect.DeepEqual(got, []string{"shieldon-honeypot.json"}) {
		t.Fatal(got)
	}
}

// The temporary file is made, but renaming it to a name too long for the
// file system fails: the error names the file, and nothing is left behind.
func TestTrapFileFailsToRenameToANameTooLong(t *testing.T) {
	f := newFileFixture(t)
	path := filepath.Join(f.directory, strings.Repeat("a", 300))
	err := honeypot.NewTrapFile(path).Write(f.traps)
	if !errors.Is(err, honeypot.ErrWriteFailed) || err.Error() != "Cannot write the trap file "+path+"." {
		t.Fatal(err)
	}
	if got := entries(t, f.directory); len(got) != 0 {
		t.Fatal(got)
	}
}
