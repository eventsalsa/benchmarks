// Package queryutil provides safe dynamic SQL helpers for pagination and LIKE escaping.
package queryutil

import "strings"

const (
	// DefaultLimit is applied when callers omit a page size.
	DefaultLimit uint64 = 50
	// MaxLimit caps caller-requested page sizes server-side.
	MaxLimit uint64 = 200
)

// NormalizePagination validates and bounds limit and offset into non-negative uint64 values.
func NormalizePagination(limit, offset int32) (uint64, uint64) {
	var lim uint64
	switch {
	case limit <= 0:
		lim = DefaultLimit
	case int64(limit) > int64(MaxLimit):
		lim = MaxLimit
	default:
		lim = uint64(limit)
	}
	var off uint64
	if offset > 0 {
		off = uint64(offset)
	}
	return lim, off
}

// EscapeLikePattern escapes LIKE/ILIKE metacharacters (\, %, _) for ESCAPE '\'.
func EscapeLikePattern(raw string) string {
	r := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	)
	return r.Replace(raw)
}
