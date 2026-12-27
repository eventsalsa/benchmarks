package domain

import (
	"math"
	"slices"
	"strings"
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
)

// JournalEntry holds reconstructed state for a JournalEntry aggregate.
type JournalEntry struct {
	ID               string
	SourceTransferID string
	IdempotencyKey   string
	Currency         string
	TotalMinor       int64
	Description      string
	PostedBy         string
	PostedAt         time.Time
	Posted           bool
	Lines            []eventsv1.JournalLine
}

// InitialJournalEntry returns the initial empty JournalEntry state.
func InitialJournalEntry(id string) JournalEntry {
	return JournalEntry{ID: id}
}

// EvolveJournalEntry applies a JournalEntry domain event to produce the next state.
func EvolveJournalEntry(state JournalEntry, ev any) JournalEntry {
	if e, ok := ev.(eventsv1.JournalEntryPosted); ok {
		state.ID = e.EntryID
		if e.SourceTransferID != nil {
			state.SourceTransferID = *e.SourceTransferID
		} else {
			state.SourceTransferID = ""
		}
		state.IdempotencyKey = e.IdempotencyKey
		state.Currency = e.Currency
		state.TotalMinor = e.TotalMinor
		state.Description = e.Description
		state.PostedBy = e.PostedBy
		state.PostedAt = e.PostedAt.UTC()
		state.Posted = true
		state.Lines = slices.Clone(e.Lines)
	}
	return state
}

// DecidePostJournalEntry validates double-entry balance, currency uniformity, and idempotency.
func DecidePostJournalEntry(state JournalEntry, cmd PostJournalEntry) ([]any, error) {
	entryID := strings.TrimSpace(cmd.EntryID)
	srcTransferID := strings.TrimSpace(cmd.SourceTransferID)
	idempotencyKey := strings.TrimSpace(cmd.IdempotencyKey)
	currency := strings.TrimSpace(cmd.Currency)
	postedBy := strings.TrimSpace(cmd.PostedBy)

	if !shared.IsValidUUID(entryID) ||
		(srcTransferID != "" && !shared.IsValidUUID(srcTransferID)) ||
		idempotencyKey == "" ||
		!shared.IsValidCurrency(currency) ||
		postedBy == "" ||
		cmd.PostedAt.IsZero() ||
		len(cmd.Lines) < 2 {
		return nil, ErrInvalidJournalEntry
	}

	var debitTotal, creditTotal int64
	normalized := make([]eventsv1.JournalLine, len(cmd.Lines))
	for i, line := range cmd.Lines {
		acctID := strings.TrimSpace(line.AccountID)
		dir := strings.TrimSpace(line.Direction)
		lineCurrency := strings.TrimSpace(line.Currency)

		if !shared.IsValidUUID(acctID) ||
			(dir != DirectionDebit && dir != DirectionCredit) ||
			line.AmountMinor <= 0 ||
			!shared.IsValidCurrency(lineCurrency) {
			return nil, ErrInvalidJournalEntry
		}
		if lineCurrency != currency {
			return nil, ErrCurrencyMismatch
		}
		if dir == DirectionDebit {
			if debitTotal > math.MaxInt64-line.AmountMinor {
				return nil, ErrInvalidJournalEntry
			}
			debitTotal += line.AmountMinor
		} else {
			if creditTotal > math.MaxInt64-line.AmountMinor {
				return nil, ErrInvalidJournalEntry
			}
			creditTotal += line.AmountMinor
		}
		normalized[i] = eventsv1.JournalLine{
			AccountID:   acctID,
			Direction:   dir,
			AmountMinor: line.AmountMinor,
			Currency:    lineCurrency,
		}
	}

	if debitTotal <= 0 || debitTotal != creditTotal {
		return nil, ErrUnbalancedJournalEntry
	}

	if state.Posted {
		if state.SourceTransferID == srcTransferID &&
			state.IdempotencyKey == idempotencyKey &&
			state.Currency == currency &&
			state.TotalMinor == debitTotal &&
			equalLines(state.Lines, normalized) {
			return nil, nil
		}
		return nil, ErrJournalEntryConflict
	}

	var srcPtr *string
	if srcTransferID != "" {
		v := srcTransferID
		srcPtr = &v
	}

	return []any{
		eventsv1.JournalEntryPosted{
			EntryID:          entryID,
			SourceTransferID: srcPtr,
			IdempotencyKey:   idempotencyKey,
			Currency:         currency,
			TotalMinor:       debitTotal,
			Description:      strings.TrimSpace(cmd.Description),
			PostedBy:         postedBy,
			PostedAt:         cmd.PostedAt.UTC(),
			Lines:            normalized,
		},
	}, nil
}

func equalLines(a, b []eventsv1.JournalLine) bool {
	if len(a) != len(b) {
		return false
	}
	ac := slices.Clone(a)
	bc := slices.Clone(b)
	cmp := func(x, y eventsv1.JournalLine) int {
		if c := strings.Compare(x.AccountID, y.AccountID); c != 0 {
			return c
		}
		if c := strings.Compare(x.Direction, y.Direction); c != 0 {
			return c
		}
		if x.AmountMinor < y.AmountMinor {
			return -1
		}
		if x.AmountMinor > y.AmountMinor {
			return 1
		}
		return strings.Compare(x.Currency, y.Currency)
	}
	slices.SortFunc(ac, cmp)
	slices.SortFunc(bc, cmp)
	return slices.Equal(ac, bc)
}
