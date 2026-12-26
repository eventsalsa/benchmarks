package public

import "errors"

var (
	ErrInvalidJournalEntryInput = errors.New("ledger: invalid journal entry input")
	ErrJournalEntryNotFound     = errors.New("ledger: journal entry not found")
	ErrInvalidJournalEntryState = errors.New("ledger: invalid journal entry state transition")
)
