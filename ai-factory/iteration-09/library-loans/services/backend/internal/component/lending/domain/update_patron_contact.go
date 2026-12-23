package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

type UpdatePatronContact struct {
	PatronID  string
	Email     string
	Phone     string
	UpdatedAt time.Time
}

func DecideUpdatePatronContact(state PatronState, cmd UpdatePatronContact) ([]eventsv1.Event, error) {
	if !state.Registered {
		return nil, ErrPatronNotFound
	}
	if state.ContactErased {
		return nil, ErrPatronContactErased
	}
	if !isValidEmail(cmd.Email) {
		return nil, ErrInvalidEmail
	}
	if !isValidPhone(cmd.Phone) {
		return nil, ErrInvalidPhone
	}
	return []eventsv1.Event{eventsv1.PatronContactUpdated{
		PatronID:  state.ID,
		Email:     cmd.Email,
		Phone:     cmd.Phone,
		UpdatedAt: cmd.UpdatedAt,
	}}, nil
}
