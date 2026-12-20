// Package paging holds the bounds of the list methods' limit and offset
// (PHP Storage\Paging), shared by storage, which re-exports them as
// storage.MaxLimit and storage.CheckPaging, and logs, which storage imports.
package paging

import "fmt"

// MaxLimit is the largest page a list method returns.
const MaxLimit = 1000

// Problem returns the PHP message for a limit that is not between 1 and
// MaxLimit or a negative offset, and "" when both are fine.
func Problem(limit, offset int) string {
	if limit < 1 || limit > MaxLimit {
		return fmt.Sprintf("The limit must be between 1 and %d, %d given.", MaxLimit, limit)
	}
	if offset < 0 {
		return fmt.Sprintf("The offset cannot be negative, %d given.", offset)
	}
	return ""
}
