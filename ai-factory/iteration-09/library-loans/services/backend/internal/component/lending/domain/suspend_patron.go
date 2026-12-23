package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

const (
	SuspensionLateFeeThreshold int64 = 2
	SuspensionLookback               = 90 * 24 * time.Hour
)

type SuspendPatron struct {
	PatronID     string
	LateFeeCount int64
	SuspendedAt  time.Time
}

func DecideSuspendPatron(state PatronState, cmd SuspendPatron) ([]eventsv1.Event, error) {
	if !state.Registered {
		return nil, ErrPatronNotFound
	}
	if state.Suspended {
		return nil, nil
	}
	if cmd.LateFeeCount < SuspensionLateFeeThreshold {
		return nil, nil
	}
	return []eventsv1.Event{eventsv1.PatronSuspended{
		PatronID:     state.ID,
		LateFeeCount: cmd.LateFeeCount,
		SuspendedAt:  cmd.SuspendedAt,
	}}, nil
}

// LateFeeRecord is the minimal late-fee fact needed for suspension counting.
type LateFeeRecord struct {
	LoanID     string
	AssessedAt time.Time
}

// SuspensionWindowStart returns the inclusive start of the rolling 90-day late-fee window.
func SuspensionWindowStart(triggeredAt time.Time) time.Time {
	return triggeredAt.Add(-SuspensionLookback)
}

// LateFeeCountsTowardSuspension reports whether a late fee falls in the suspension window
// and after a previous suspension-cleared baseline.
func LateFeeCountsTowardSuspension(assessedAt, triggeredAt, clearedAt time.Time) bool {
	if assessedAt.After(triggeredAt) {
		return false
	}
	if assessedAt.Before(SuspensionWindowStart(triggeredAt)) {
		return false
	}
	if !clearedAt.IsZero() && !assessedAt.After(clearedAt) {
		return false
	}
	return true
}

// CountEligibleLateFees counts distinct loans with an eligible late fee, independent of input ordering.
func CountEligibleLateFees(records []LateFeeRecord, triggeredAt, clearedAt time.Time) int64 {
	seen := make(map[string]struct{}, len(records))
	var count int64
	for _, record := range records {
		if record.LoanID == "" {
			continue
		}
		if _, ok := seen[record.LoanID]; ok {
			continue
		}
		if !LateFeeCountsTowardSuspension(record.AssessedAt, triggeredAt, clearedAt) {
			continue
		}
		seen[record.LoanID] = struct{}{}
		count++
	}
	return count
}
