package timestamps

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
)

// ToTime safely converts a Protobuf Timestamp to UTC time.Time.
// Returns (zero, false) if ts is nil or invalid.
func ToTime(ts *timestamppb.Timestamp) (time.Time, bool) {
	if ts == nil || !ts.IsValid() {
		return time.Time{}, false
	}
	return ts.AsTime().UTC(), true
}

// FromTime converts a time.Time to a Protobuf Timestamp (nil if zero).
func FromTime(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t.UTC())
}
