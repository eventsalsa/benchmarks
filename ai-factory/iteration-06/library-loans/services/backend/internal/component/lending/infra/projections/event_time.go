package projections

import (
	"fmt"
	"time"
)

func parseEventTimestamp(raw string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, raw)
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("parse event timestamp %q: %w", raw, err)
	}
	return parsed.UTC(), nil
}
