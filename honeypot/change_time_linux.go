//go:build linux

package honeypot

import (
	"os"
	"syscall"
)

// changeTime returns the file's change time in nanoseconds, which moves on
// with an edit in place even when the size and the modification time are
// put back. info comes from os.Stat, whose Sys is a *syscall.Stat_t on
// Linux.
func changeTime(info os.FileInfo) int64 {
	return info.Sys().(*syscall.Stat_t).Ctim.Nano()
}
