package domain

import (
	"strings"
	"time"

	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

type RegisterCopy struct {
	CopyID       string
	Title        string
	ISBN         string
	RegisteredAt time.Time
}

func DecideRegisterCopy(state Copy, cmd RegisterCopy) ([]Event, error) {
	if strings.TrimSpace(cmd.CopyID) == "" ||
		strings.TrimSpace(cmd.Title) == "" ||
		strings.TrimSpace(cmd.ISBN) == "" ||
		cmd.RegisteredAt.IsZero() {
		return nil, ErrInvalidCopyDetails
	}
	if state.Status != CopyStatusUnknown {
		return nil, ErrCopyAlreadyRegistered
	}
	return []Event{eventsv1.CopyRegistered{
		CopyID:       cmd.CopyID,
		Title:        cmd.Title,
		ISBN:         cmd.ISBN,
		RegisteredAt: formatEventTime(cmd.RegisteredAt),
	}}, nil
}
