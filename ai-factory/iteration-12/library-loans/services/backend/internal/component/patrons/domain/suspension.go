package domain

import (
	"strings"

	events "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
)

const FineSuspensionThresholdCents int64 = 1000

type SuspendPatron struct {
	PatronID    string
	Reason      string
	UnpaidCents int64
}

type LiftPatronSuspension struct {
	PatronID string
	LiftedBy string
	Reason   string
}

func DecideSuspendPatron(state Patron, cmd SuspendPatron) ([]any, error) {
	if state.Version == 0 {
		return nil, ErrPatronNotFound
	}
	if state.Erased {
		return nil, ErrPatronErased
	}
	if state.Suspended {
		return nil, nil
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		reason = "unpaid fines threshold reached"
	}
	return []any{
		events.PatronSuspended{
			PatronID:    state.ID,
			Reason:      reason,
			UnpaidCents: cmd.UnpaidCents,
		},
	}, nil
}

func DecideLiftPatronSuspension(state Patron, cmd LiftPatronSuspension) ([]any, error) {
	if state.Version == 0 {
		return nil, ErrPatronNotFound
	}
	if state.Erased {
		return nil, ErrPatronErased
	}
	if !state.Suspended {
		return nil, ErrPatronNotSuspended
	}
	liftedBy := strings.TrimSpace(cmd.LiftedBy)
	if liftedBy == "" {
		liftedBy = "manager"
	}
	return []any{
		events.PatronSuspensionLifted{
			PatronID: state.ID,
			LiftedBy: liftedBy,
			Reason:   strings.TrimSpace(cmd.Reason),
		},
	}, nil
}

type LateFeeAssessedNotice struct {
	PatronID         string
	TotalUnpaidCents int64
}

func FineSuspensionPolicy(notice LateFeeAssessedNotice) (SuspendPatron, bool) {
	if notice.TotalUnpaidCents < FineSuspensionThresholdCents {
		return SuspendPatron{}, false
	}
	return SuspendPatron{
		PatronID:    notice.PatronID,
		Reason:      "unpaid fines reached $10.00 threshold",
		UnpaidCents: notice.TotalUnpaidCents,
	}, true
}
