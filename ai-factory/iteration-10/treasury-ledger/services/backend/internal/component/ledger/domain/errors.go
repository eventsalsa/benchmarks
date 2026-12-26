package domain

import "errors"

var (
	ErrInvalidJournalEntryInput = errors.New("invalid journal entry input")
	ErrJournalEntryNotFound     = errors.New("journal entry not found")
	ErrInvalidJournalEntryState = errors.New("invalid journal entry state transition")
)
