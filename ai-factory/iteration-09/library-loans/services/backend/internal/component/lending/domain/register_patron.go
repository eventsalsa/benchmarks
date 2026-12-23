package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

type RegisterPatron struct {
	PatronID     string
	FullName     string
	Email        string
	Phone        string
	RegisteredAt time.Time
}

func DecideRegisterPatron(state PatronState, cmd RegisterPatron) ([]eventsv1.Event, error) {
	if state.Registered {
		return nil, ErrPatronAlreadyRegistered
	}
	if !isValidFullName(cmd.FullName) {
		return nil, ErrInvalidFullName
	}
	if !isValidEmail(cmd.Email) {
		return nil, ErrInvalidEmail
	}
	if !isValidPhone(cmd.Phone) {
		return nil, ErrInvalidPhone
	}
	return []eventsv1.Event{eventsv1.PatronRegistered{
		PatronID:     state.ID,
		FullName:     cmd.FullName,
		Email:        cmd.Email,
		Phone:        cmd.Phone,
		RegisteredAt: cmd.RegisteredAt,
	}}, nil
}
