package domain

import (
	"net/mail"
	"strings"
	"time"

	events "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
)

type RegisterPatron struct {
	PatronID     string
	FullName     string
	Email        string
	Phone        string
	Address      string
	RegisteredAt time.Time
}

func CanonicalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validateContact(email, phone, address string) (string, string, string, error) {
	canonEmail := CanonicalizeEmail(email)
	if canonEmail == "" {
		return "", "", "", ErrInvalidContactDetails
	}
	addr, err := mail.ParseAddress(canonEmail)
	if err != nil || addr.Address != canonEmail || !strings.Contains(canonEmail, ".") {
		return "", "", "", ErrInvalidContactDetails
	}
	cleanPhone := strings.TrimSpace(phone)
	cleanAddress := strings.TrimSpace(address)
	if cleanPhone == "" || cleanAddress == "" {
		return "", "", "", ErrInvalidContactDetails
	}
	return canonEmail, cleanPhone, cleanAddress, nil
}

func DecideRegisterPatron(state Patron, cmd RegisterPatron) ([]any, error) {
	fullName := strings.TrimSpace(cmd.FullName)
	if strings.TrimSpace(cmd.PatronID) == "" || fullName == "" {
		return nil, ErrInvalidContactDetails
	}
	email, phone, address, err := validateContact(cmd.Email, cmd.Phone, cmd.Address)
	if err != nil {
		return nil, err
	}
	if state.Version > 0 {
		return nil, ErrEmailAlreadyExists
	}
	return []any{
		events.PatronRegistered{
			PatronID: cmd.PatronID,
			FullName: fullName,
			Email:    email,
			Phone:    phone,
			Address:  address,
		},
	}, nil
}
