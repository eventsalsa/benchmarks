// Package pagination validates bounded list query page parameters.
package pagination

import "errors"

const (
	// DefaultPageSize is used when a caller omits limit (limit == 0).
	DefaultPageSize = 50
	// MaxPageSize caps list queries server-side.
	MaxPageSize = 100
)

// ErrInvalidPage indicates out-of-range limit or negative offset.
var ErrInvalidPage = errors.New("pagination: invalid limit or offset")

// Validate normalizes and validates limit and offset bounds for SQL queries.
func Validate(limit, offset int) (uint64, uint64, error) {
	if limit == 0 {
		limit = DefaultPageSize
	}
	if limit < 1 || limit > MaxPageSize || offset < 0 {
		return 0, 0, ErrInvalidPage
	}
	return uint64(limit), uint64(offset), nil
}
