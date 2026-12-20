//go:build darwin

package honeypot

import (
	"os"
	"syscall"
)

// changeTime returns the file's change time in nanoseconds. info comes from
// os.Stat, whose Sys is a *syscall.Stat_t on macOS.
func changeTime(info os.FileInfo) int64 {
	return info.Sys().(*syscall.Stat_t).Ctimespec.Nano()
}
