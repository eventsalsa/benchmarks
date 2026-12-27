package domain

import (
	"math"
	"slices"
	"strings"
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v2"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
)

// JournalEntry holds reconstructed state for a JournalEntry aggregate.
type JournalEntry struct {
	ID               string
	SourceTransferID string
	EntryType        string
	ReversesEntryID  string
	IdempotencyKey   string
	Currency         string
	TotalMinor       int64
	Description      string
	PostedBy         string
	PostedAt         time.Time
	Posted           bool
	Lines            []eventsv2.JournalLine
}

// InitialJournalEntry returns the initial empty JournalEntry state.
func InitialJournalEntry(id string) JournalEntry {
	return JournalEntry{ID: id}
}

// EvolveJournalEntry applies a JournalEntry domain event (v1 upcasted or v2) to produce the next state.
func EvolveJournalEntry(state JournalEntry, ev any) JournalEntry {
	switch e := ev.(type) {
	case eventsv1.JournalEntryPosted:
		return EvolveJournalEntry(state, eventsv2.UpcastJournalEntryPostedV1ToV2(e))
	case eventsv2.JournalEntryPosted:
		state.ID = e.EntryID
		if e.SourceTransferID != nil {
			state.SourceTransferID = *e.SourceTransferID
		} else {
			state.SourceTransferID = ""
		}
		state.EntryType = e.EntryType
		if e.ReversesEntryID != nil {
			state.ReversesEntryID = *e.ReversesEntryID
		} else {
			state.ReversesEntryID = ""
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

// DecidePostJournalEntry validates double-entry balance, entry type metadata, currency uniformity, and idempotency.
func DecidePostJournalEntry(state JournalEntry, cmd PostJournalEntry) ([]any, error) {
	entryID := strings.TrimSpace(cmd.EntryID)
	srcTransferID := strings.TrimSpace(cmd.SourceTransferID)
	entryType := strings.TrimSpace(cmd.EntryType)
	reversesEntryID := strings.TrimSpace(cmd.ReversesEntryID)
	idempotencyKey := strings.TrimSpace(cmd.IdempotencyKey)
	currency := strings.TrimSpace(cmd.Currency)
	postedBy := strings.TrimSpace(cmd.PostedBy)

	if entryType == "" {
		if srcTransferID != "" {
			entryType = EntryTypeSettlement
		} else {
			entryType = EntryTypeManual
		}
	}

	if !shared.IsValidUUID(entryID) ||
		(srcTransferID != "" && !shared.IsValidUUID(srcTransferID)) ||
		!IsValidEntryType(entryType) ||
		(reversesEntryID != "" && !shared.IsValidUUID(reversesEntryID)) ||
		(entryType == EntryTypeReversal && reversesEntryID == "") ||
		(entryType != EntryTypeReversal && reversesEntryID != "") ||
		idempotencyKey == "" ||
		!shared.IsValidCurrency(currency) ||
		postedBy == "" ||
		cmd.PostedAt.IsZero() ||
		len(cmd.Lines) < 2 {
		return nil, ErrInvalidJournalEntry
	}

	var debitTotal, creditTotal int64
	normalized := make([]eventsv2.JournalLine, len(cmd.Lines))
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
		normalized[i] = eventsv2.JournalLine{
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
			state.EntryType == entryType &&
			state.ReversesEntryID == reversesEntryID &&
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
	var revPtr *string
	if reversesEntryID != "" {
		v := reversesEntryID
		revPtr = &v
	}

	return []any{
		eventsv2.JournalEntryPosted{
			EntryID:          entryID,
			SourceTransferID: srcPtr,
			EntryType:        entryType,
			ReversesEntryID:  revPtr,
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

func equalLines(a, b []eventsv2.JournalLine) bool {
	if len(a) != len(b) {
		return false
	}
	ac := slices.Clone(a)
	bc := slices.Clone(b)
	cmp := func(x, y eventsv2.JournalLine) int {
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
