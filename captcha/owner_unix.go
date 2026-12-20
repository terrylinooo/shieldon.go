//go:build unix

package captcha

import (
	"io/fs"
	"os"
	"syscall"
)

// ownedByCurrentUser reports whether a file belongs to the effective user
// of this process (PHP compares fileowner() with posix_geteuid()).
func ownedByCurrentUser(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid()
}
