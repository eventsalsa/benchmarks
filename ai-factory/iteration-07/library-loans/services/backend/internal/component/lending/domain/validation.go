package domain

import (
	"strings"
	"time"
	"uuid"
)

func isUUID(raw string) bool {
	if raw == "" {
		return false
	}
	parsed, err := uuid.Parse(raw)
	return err == nil && parsed != uuid.Nil()
}

func validateCopyID(raw string) error {
	if !isUUID(raw) {
		return ErrInvalidCopyID
	}
	return nil
}

func validateLoanID(raw string) error {
	if !isUUID(raw) {
		return ErrInvalidLoanID
	}
	return nil
}

func validatePatronID(raw string) error {
	if !isUUID(raw) {
		return ErrInvalidPatronID
	}
	return nil
}

func validateReservationID(raw string) error {
	if !isUUID(raw) {
		return ErrInvalidReservationID
	}
	return nil
}

// normalizeISBN removes hyphens and spaces and validates 10 or 13 digits.
func normalizeISBN(raw string) (string, error) {
	var digits strings.Builder
	for _, r := range raw {
		switch {
		case r == '-' || r == ' ':
			continue
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
		default:
			return "", ErrInvalidISBN
		}
	}
	normalized := digits.String()
	if len(normalized) != 10 && len(normalized) != 13 {
		return "", ErrInvalidISBN
	}
	return normalized, nil
}

func parseTimestamp(raw string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, ErrInvalidTimestamp
	}
	return parsed, nil
}
