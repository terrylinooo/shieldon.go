package storage

import "github.com/terrylinooo/shieldon.go/internal/paging"

// MaxLimit is the largest page a list method returns.
const MaxLimit = paging.MaxLimit

// CheckPaging returns an error wrapping ErrInvalidArgument when the limit is
// not between 1 and MaxLimit or the offset is negative (PHP
// Paging::assert). Public API for store implementations.
func CheckPaging(limit, offset int) error {
	if problem := paging.Problem(limit, offset); problem != "" {
		return invalid("%s", problem)
	}
	return nil
}
