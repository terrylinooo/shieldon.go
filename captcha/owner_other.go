//go:build !unix

package captcha

import "io/fs"

// ownedByCurrentUser is always true where files have no owners to compare
// (PHP skips the check without posix_geteuid()).
func ownedByCurrentUser(fs.FileInfo) bool { return true }
