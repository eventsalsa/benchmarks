//go:generate go -C ../../.. tool buf generate --template ../../contracts/protos/buf.gen.yaml ../../contracts/protos

package protohelp

import (
	"math"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
)

// ClampInt32 safely narrows an int into non-negative int32 range.
func ClampInt32(v int) int32 {
	if v < 0 {
		return 0
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}

// TimeFromProto safely converts a protobuf Timestamp, returning zero time when nil or invalid.
func TimeFromProto(ts *timestamppb.Timestamp) time.Time {
	if ts == nil || !ts.IsValid() {
		return time.Time{}
	}
	return ts.AsTime().UTC()
}

// ProtoFromTime converts a time.Time to a protobuf Timestamp, returning nil for zero time.
func ProtoFromTime(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t.UTC())
}

// ProtoFromTimePtr converts a *time.Time to a protobuf Timestamp.
func ProtoFromTimePtr(t *time.Time) *timestamppb.Timestamp {
	if t == nil || t.IsZero() {
		return nil
	}
	return timestamppb.New(t.UTC())
}
