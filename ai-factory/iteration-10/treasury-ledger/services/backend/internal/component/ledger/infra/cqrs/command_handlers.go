package cqrs

import (
	"strings"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain"
	cmdv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
)

func RegisterCommandHandlers(bus *command.Bus, adapter persistence.Adapter[domain.JournalEntry, any]) error {
	postH, err := persistence.NewCommandHandler(adapter, func(c cmdv1.PostSettlementEntry) string { return c.EntryID }, adaptPostSettlementEntry)
	if err != nil {
		return err
	}
	if err := command.Register(bus, postH); err != nil {
		return err
	}
	revH, err := persistence.NewCommandHandler(adapter, func(c cmdv1.ReverseJournalEntry) string { return c.EntryID }, adaptReverseJournalEntry)
	if err != nil {
		return err
	}
	if err := command.Register(bus, revH); err != nil {
		return err
	}
	reqCompH, err := persistence.NewCommandHandler(adapter, func(c cmdv1.RequestComplianceReview) string { return c.EntryID }, adaptRequestComplianceReview)
	if err != nil {
		return err
	}
	if err := command.Register(bus, reqCompH); err != nil {
		return err
	}
	doneCompH, err := persistence.NewCommandHandler(adapter, func(c cmdv1.CompleteComplianceReview) string { return c.EntryID }, adaptCompleteComplianceReview)
	if err != nil {
		return err
	}
	return command.Register(bus, doneCompH)
}

func adaptPostSettlementEntry(state domain.JournalEntry, c cmdv1.PostSettlementEntry) ([]any, error) {
	eid, err := uuid.Parse(strings.TrimSpace(c.EntryID))
	if err != nil {
		return nil, domain.ErrInvalidJournalEntryInput
	}
	tid, err := uuid.Parse(strings.TrimSpace(c.TransferID))
	if err != nil {
		return nil, domain.ErrInvalidJournalEntryInput
	}
	postedAt := c.PostedAt
	if postedAt.IsZero() {
		postedAt = time.Now().UTC()
	}
	return domain.DecidePostSettlementEntry(state, domain.PostSettlementEntry{
		EntryID:              eid,
		TransferID:           tid,
		SourceAccountID:      c.SourceAccountID,
		DestinationAccountID: c.DestinationAccountID,
		AmountMinor:          c.AmountMinor,
		Currency:             c.Currency,
		ProviderReference:    c.ProviderReference,
		PostedAt:             postedAt,
	})
}

func adaptReverseJournalEntry(state domain.JournalEntry, c cmdv1.ReverseJournalEntry) ([]any, error) {
	eid, err := uuid.Parse(strings.TrimSpace(c.EntryID))
	if err != nil {
		return nil, domain.ErrInvalidJournalEntryInput
	}
	reversedAt := c.ReversedAt
	if reversedAt.IsZero() {
		reversedAt = time.Now().UTC()
	}
	return domain.DecideReverseJournalEntry(state, domain.ReverseJournalEntry{
		EntryID:    eid,
		Reason:     c.Reason,
		ReversedAt: reversedAt,
	})
}

func adaptRequestComplianceReview(state domain.JournalEntry, c cmdv1.RequestComplianceReview) ([]any, error) {
	eid, err := uuid.Parse(strings.TrimSpace(c.EntryID))
	if err != nil {
		return nil, domain.ErrInvalidJournalEntryInput
	}
	tid, err := uuid.Parse(strings.TrimSpace(c.TransferID))
	if err != nil {
		return nil, domain.ErrInvalidJournalEntryInput
	}
	at := c.RequestedAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	return domain.DecideRequestComplianceReview(state, domain.RequestComplianceReview{
		EntryID:           eid,
		TransferID:        tid,
		AmountMinor:       c.AmountMinor,
		Currency:          c.Currency,
		SettlementRail:    c.SettlementRail,
		SettlementBatchID: c.SettlementBatchID,
		RequestedAt:       at,
	})
}

func adaptCompleteComplianceReview(state domain.JournalEntry, c cmdv1.CompleteComplianceReview) ([]any, error) {
	eid, err := uuid.Parse(strings.TrimSpace(c.EntryID))
	if err != nil {
		return nil, domain.ErrInvalidJournalEntryInput
	}
	at := c.CompletedAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	return domain.DecideCompleteComplianceReview(state, domain.CompleteComplianceReview{
		EntryID:     eid,
		Decision:    c.Decision,
		Notes:       c.Notes,
		CompletedAt: at,
	})
}
