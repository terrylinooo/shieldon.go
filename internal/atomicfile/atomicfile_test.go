package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWritesAtOnce(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.json")
	if err := Write(dir, ".tmp-*", file, []byte("one"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, ".tmp-*", file, []byte("two"), 0o640); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(file)
	info, _ := os.Stat(file)
	entries, _ := os.ReadDir(dir)
	if string(got) != "two" || info.Mode().Perm() != 0o640 || len(entries) != 1 {
		t.Fatalf("got %q, %v, %d entries", got, info.Mode().Perm(), len(entries))
	}
}

func TestFailsWithoutADirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	if err := Write(dir, ".tmp-*", filepath.Join(dir, "a"), nil, 0o640); !errors.Is(err, ErrCreate) {
		t.Fatalf("got %v", err)
	}
}

func TestLeavesNoTemporaryFileWhenTheRenameFails(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "taken")
	if err := os.MkdirAll(filepath.Join(target, "inside"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, ".tmp-*", target, []byte("x"), 0o640); err == nil || errors.Is(err, ErrCreate) {
		t.Fatalf("got %v", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("%d entries left", len(entries))
	}
}
