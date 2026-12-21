// Package shared holds small stdlib-only value helpers used by public contracts across bounded contexts.
package shared

import "time"

// FormatTimestamp formats a time as a canonical UTC RFC3339Nano string.
func FormatTimestamp(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

// ParseTimestamp parses a stored RFC3339 timestamp string.
func ParseTimestamp(value string) (time.Time, bool) {
	if value == "" {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, value)
	}
	if err != nil {
		return time.Time{}, false
	}
	return parsed.UTC(), true
}
