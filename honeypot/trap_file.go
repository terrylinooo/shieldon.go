package honeypot

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/terrylinooo/shieldon.go/internal/atomicfile"
)

// MaxTrapFileBytes is the largest trap file read: one of the most traps is
// about 60 KB.
const MaxTrapFileBytes = 1_048_576

// TrapFile is the trap file on disk (a TrapSet as JSON), read on requests
// and written by the command that generates it. It is safe for concurrent
// use.
//
// What it read is kept and used again for as long as the file stays the
// same file (os.SameFile: device and inode) with the same size,
// modification time and, where the platform has one, change time, so each
// Load after the first costs one stat of the file. Keep one TrapFile for
// the process.
//
// Load never fails: a missing file, one that cannot be read and one that
// does not hold a valid trap set all give nil, and the stage does nothing
// (Problem says why). Writing goes to a temporary file renamed over the
// old one, so a request never reads half a file.
//
// Like os.ReadFile, the methods take no context: a local file read is not
// cancellable.
type TrapFile struct {
	path string

	mu   sync.Mutex
	read *trapRead
}

type trapRead struct {
	info    os.FileInfo
	ctime   int64
	set     *TrapSet
	problem string
}

// NewTrapFile returns the trap file at path.
func NewTrapFile(path string) *TrapFile { return &TrapFile{path: path} }

// Path returns the file's path.
func (f *TrapFile) Path() string { return f.path }

// Load returns the traps, or nil when the file is missing or cannot be
// used.
func (f *TrapFile) Load() *TrapSet { return f.entry().set }

// Problem returns why Load gives nil ("missing", or what is wrong with the
// file), or "" when it gives the traps.
func (f *TrapFile) Problem() string { return f.entry().problem }

// Exists reports whether the file is there, as a regular file.
func (f *TrapFile) Exists() bool {
	info, err := os.Stat(f.path)
	return err == nil && info.Mode().IsRegular()
}

// Write writes traps over the file, at once: to a temporary file in the
// same directory, renamed into place, readable by the owner and the group
// only. It returns an error wrapping ErrWriteFailed when the file cannot
// be written.
func (f *TrapFile) Write(traps *TrapSet) error {
	directory := filepath.Dir(f.path)
	if info, err := os.Stat(f.path); err == nil && info.IsDir() {
		return &sentenceError{msg: fmt.Sprintf("Cannot write the trap file %s: it is a directory.", f.path), kind: ErrWriteFailed}
	}
	err := atomicfile.Write(directory, ".shieldon-honeypot-*", f.path, traps.ToJSON(), 0o640)
	if errors.Is(err, atomicfile.ErrCreate) {
		return &sentenceError{msg: fmt.Sprintf("Cannot write the trap file in %s: the directory is not writable.", directory), kind: ErrWriteFailed, cause: err}
	}
	if err != nil {
		// The temporary file was made in the directory, but the write or
		// the rename failed (a file name too long, a race, ...).
		return &sentenceError{msg: fmt.Sprintf("Cannot write the trap file %s.", f.path), kind: ErrWriteFailed, cause: err}
	}
	f.mu.Lock()
	f.read = nil
	f.mu.Unlock()
	return nil
}

func (f *TrapFile) entry() *trapRead {
	info, err := os.Stat(f.path)
	if err != nil {
		return &trapRead{problem: "missing"}
	}
	ctime := changeTime(info)
	f.mu.Lock()
	defer f.mu.Unlock()
	if r := f.read; r != nil && os.SameFile(r.info, info) && r.info.Size() == info.Size() &&
		r.info.ModTime().Equal(info.ModTime()) && r.ctime == ctime {
		return r
	}
	r := &trapRead{info: info, ctime: ctime}
	r.set, r.problem = parseTrapFile(f.path, info)
	f.read = r
	return r
}

func parseTrapFile(path string, info os.FileInfo) (*TrapSet, string) {
	if info.Size() > MaxTrapFileBytes {
		return nil, fmt.Sprintf("larger than %d bytes", MaxTrapFileBytes)
	}
	// Only a regular file is read: a FIFO would block the request.
	if !info.Mode().IsRegular() {
		return nil, "cannot be read"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "cannot be read"
	}
	set, err := TrapSetFromJSON(data)
	if err != nil {
		return nil, err.Error()
	}
	return set, ""
}
