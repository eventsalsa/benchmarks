package cqrs

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func timeOrNow(ts *timestamppb.Timestamp) time.Time {
	if ts != nil && ts.IsValid() {
		if t := ts.AsTime(); !t.IsZero() {
			return t
		}
	}
	return time.Now().UTC()
}

func timestampOrNil(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}
