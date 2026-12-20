//go:build !linux && !darwin

package honeypot

import "os"

// changeTime is not read on this platform: the file is compared by
// os.SameFile, size and modification time only.
func changeTime(os.FileInfo) int64 { return 0 }
