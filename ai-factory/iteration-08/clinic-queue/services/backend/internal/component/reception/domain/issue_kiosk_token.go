package domain

import (
	"time"

	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// IssueKioskToken provisions a reusable operational credential for a kiosk.
type IssueKioskToken struct {
	KioskID  string
	Token    string
	IssuedAt time.Time
}

// DecideIssueKioskToken emits KioskTokenIssued when the kiosk has no active token.
func DecideIssueKioskToken(state KioskTokenState, cmd IssueKioskToken) ([]v1.Event, error) {
	if state.Active {
		return nil, nil
	}
	return []v1.Event{
		v1.KioskTokenIssued{KioskID: cmd.KioskID, Token: cmd.Token, IssuedAt: cmd.IssuedAt},
	}, nil
}
