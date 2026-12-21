package domain

import (
	"strings"
	"time"

	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

// IssueKioskToken issues or rotates a reusable kiosk token.
type IssueKioskToken struct {
	KioskID     string
	TokenSecret string
	IssuedAt    time.Time
}

// DecideIssueKioskToken validates an issue command and emits KioskTokenIssued.
func DecideIssueKioskToken(_ KioskSession, cmd IssueKioskToken) ([]any, error) {
	if strings.TrimSpace(cmd.KioskID) == "" || strings.TrimSpace(cmd.TokenSecret) == "" {
		return nil, ErrInvalidKioskToken
	}
	return []any{eventsv1.KioskTokenIssued{
		KioskID:     cmd.KioskID,
		TokenSecret: cmd.TokenSecret,
		IssuedAt:    cmd.IssuedAt,
	}}, nil
}
