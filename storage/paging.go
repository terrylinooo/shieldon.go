package storage

// MaxLimit is the largest page a list method returns.
const MaxLimit = 1000

// CheckPaging returns an error wrapping ErrInvalidArgument when the limit is
// not between 1 and MaxLimit or the offset is negative (PHP
// Paging::assert). Public API for store implementations.
func CheckPaging(limit, offset int) error {
	if limit < 1 || limit > MaxLimit {
		return invalid("The limit must be between 1 and %d, %d given.", MaxLimit, limit)
	}
	if offset < 0 {
		return invalid("The offset cannot be negative, %d given.", offset)
	}
	return nil
}
