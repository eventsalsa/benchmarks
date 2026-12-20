package domain

import (
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// ClearDamagedCopy returns a quarantined copy to circulation after damage clearance.
type ClearDamagedCopy struct {
	CopyID    string
	ClearedBy string
	Notes     string
	ClearedAt string
}

// DecideClearDamagedCopy validates Rule 14 of the lending domain specification.
func DecideClearDamagedCopy(state LoanCopy, cmd ClearDamagedCopy) ([]Event, error) {
	copyID := strings.TrimSpace(cmd.CopyID)
	clearedBy := strings.TrimSpace(cmd.ClearedBy)
	notes := strings.TrimSpace(cmd.Notes)
	clearedAt := strings.TrimSpace(cmd.ClearedAt)

	if copyID == "" || clearedBy == "" {
		return nil, ErrInvalidClearance
	}
	if _, err := parseTimestamp(clearedAt); err != nil {
		return nil, ErrInvalidClearance
	}
	if state.Status == "" {
		return nil, ErrCopyNotFound
	}
	if state.Status != StatusQuarantined {
		return nil, ErrCopyNotQuarantined
	}
	return []Event{
		eventsv1.DamagedCopyCleared{
			CopyID:    copyID,
			ClearedBy: clearedBy,
			Notes:     notes,
			ClearedAt: clearedAt,
		},
	}, nil
}
