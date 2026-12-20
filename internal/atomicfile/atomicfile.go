// Package atomicfile writes a file at once: to a temporary file in the same
// directory, renamed over the old one, so a reader never sees half a file.
// httpx (refreshed edge ranges) and honeypot (the trap file) use it.
package atomicfile

import (
	"errors"
	"os"
)

// ErrCreate is wrapped by the error Write returns when the temporary file
// cannot be created: the directory is missing or not writable.
var ErrCreate = errors.New("atomicfile: cannot create the temporary file")

// Write writes data to file with permissions perm, through a temporary file
// named after pattern (os.CreateTemp) in dir, which must be file's
// directory. On failure the temporary file is removed and the error
// returned.
func Write(dir, pattern, file string, data []byte, perm os.FileMode) error {
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return errors.Join(ErrCreate, err)
	}
	_, err = f.Write(data)
	err = errors.Join(err, f.Chmod(perm), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), file)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	return nil
}
