package public

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/shared"
)

// TimestampToString converts a protobuf timestamp into a canonical UTC RFC3339Nano string.
// A nil or invalid timestamp resolves to the current UTC time.
func TimestampToString(ts *timestamppb.Timestamp) string {
	if ts == nil || !ts.IsValid() {
		return shared.FormatTimestamp(time.Now())
	}
	return shared.FormatTimestamp(ts.AsTime())
}

// StringToTimestamp parses a stored RFC3339 timestamp string into a protobuf timestamp.
func StringToTimestamp(value string) *timestamppb.Timestamp {
	parsed, ok := shared.ParseTimestamp(value)
	if !ok {
		return nil
	}
	return timestamppb.New(parsed)
}
