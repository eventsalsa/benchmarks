package domain

import (
	"strings"

	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// RegisterCopy registers a physical library copy.
type RegisterCopy struct {
	CopyID       string
	ISBN         string
	Title        string
	RegisteredAt string
}

// DecideRegisterCopy validates input, enforces metadata idempotency, and emits
// CopyRegistered for a new copy.
func DecideRegisterCopy(state CopyState, cmd RegisterCopy) ([]eventsv1.Event, error) {
	if err := validateCopyID(cmd.CopyID); err != nil {
		return nil, err
	}
	isbn, err := normalizeISBN(cmd.ISBN)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(cmd.Title)
	if title == "" {
		return nil, ErrBlankTitle
	}
	if _, err := parseTimestamp(cmd.RegisteredAt); err != nil {
		return nil, err
	}
	if state.Registered {
		if state.ISBN == isbn && state.Title == title {
			return nil, nil
		}
		return nil, ErrCopyMetadataConflict
	}
	return []eventsv1.Event{
		eventsv1.CopyRegistered{
			CopyID:       cmd.CopyID,
			ISBN:         isbn,
			Title:        title,
			RegisteredAt: cmd.RegisteredAt,
		},
	}, nil
}
