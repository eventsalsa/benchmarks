package domain

import (
	events "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
)

type UpdatePatronContact struct {
	PatronID string
	Email    string
	Phone    string
	Address  string
}

func DecideUpdatePatronContact(state Patron, cmd UpdatePatronContact) ([]any, error) {
	if state.Version == 0 {
		return nil, ErrPatronNotFound
	}
	if state.Erased {
		return nil, ErrPatronErased
	}
	email, phone, address, err := validateContact(cmd.Email, cmd.Phone, cmd.Address)
	if err != nil {
		return nil, err
	}
	return []any{
		events.PatronContactUpdated{
			PatronID: state.ID,
			Email:    email,
			Phone:    phone,
			Address:  address,
		},
	}, nil
}
