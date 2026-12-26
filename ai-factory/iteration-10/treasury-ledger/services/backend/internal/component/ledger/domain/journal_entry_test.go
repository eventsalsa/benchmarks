package domain_test

import (
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/spectest"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain"
	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

func testLedgerSpec(t *testing.T) *spectest.Spec[domain.JournalEntry, any] {
	return spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry)
}

func TestJournalEntry_PostAndReverse(t *testing.T) {
	tid := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	eid := domain.EntryIDForTransfer(tid)
	t0 := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(5 * time.Minute)

	postedEv := eventsv1.JournalEntryPosted{
		EntryID:              eid,
		TransferID:           tid,
		SourceAccountID:      "acct-src-001",
		DestinationAccountID: "acct-dst-002",
		AmountMinor:          250000,
		Currency:             "USD",
		ProviderReference:    "prov-ref-1",
		PostedAt:             t0,
	}
	reversedEv := eventsv1.JournalEntryReversed{
		EntryID:              eid,
		TransferID:           tid,
		SourceAccountID:      "acct-src-001",
		DestinationAccountID: "acct-dst-002",
		AmountMinor:          250000,
		Currency:             "USD",
		Reason:               "duplicate settlement dispute",
		ReversedAt:           t1,
	}

	t.Run("EntryIDForTransfer is deterministic", func(t *testing.T) {
		if got := domain.EntryIDForTransfer(tid); got != eid {
			t.Fatalf("expected deterministic entry ID %s, got %s", eid, got)
		}
	})

	t.Run("post emits JournalEntryPosted and repeats idempotently", func(t *testing.T) {
		testLedgerSpec(t).When(
			eid.String(),
			domain.PostSettlementEntry{
				EntryID:              eid,
				TransferID:           tid,
				SourceAccountID:      "acct-src-001",
				DestinationAccountID: "acct-dst-002",
				AmountMinor:          250000,
				Currency:             "USD",
				ProviderReference:    "prov-ref-1",
				PostedAt:             t0,
			},
			domain.DecidePostSettlementEntry,
		).Then(postedEv)

		testLedgerSpec(t).Given(postedEv).When(
			eid.String(),
			domain.PostSettlementEntry{
				EntryID:              eid,
				TransferID:           tid,
				SourceAccountID:      "acct-src-001",
				DestinationAccountID: "acct-dst-002",
				AmountMinor:          250000,
				Currency:             "USD",
				ProviderReference:    "prov-ref-1",
				PostedAt:             t0,
			},
			domain.DecidePostSettlementEntry,
		).ThenNoEvents()
	})

	t.Run("post rejects invalid inputs", func(t *testing.T) {
		cases := []struct {
			name string
			cmd  domain.PostSettlementEntry
		}{
			{"zero amount", domain.PostSettlementEntry{EntryID: eid, TransferID: tid, SourceAccountID: "a", DestinationAccountID: "b", AmountMinor: 0, Currency: "USD", ProviderReference: "ref", PostedAt: t0}},
			{"unsupported currency", domain.PostSettlementEntry{EntryID: eid, TransferID: tid, SourceAccountID: "a", DestinationAccountID: "b", AmountMinor: 100, Currency: "JPY", ProviderReference: "ref", PostedAt: t0}},
			{"empty source", domain.PostSettlementEntry{EntryID: eid, TransferID: tid, SourceAccountID: "", DestinationAccountID: "b", AmountMinor: 100, Currency: "USD", ProviderReference: "ref", PostedAt: t0}},
			{"empty dest", domain.PostSettlementEntry{EntryID: eid, TransferID: tid, SourceAccountID: "a", DestinationAccountID: " ", AmountMinor: 100, Currency: "USD", ProviderReference: "ref", PostedAt: t0}},
			{"identical accounts", domain.PostSettlementEntry{EntryID: eid, TransferID: tid, SourceAccountID: "same", DestinationAccountID: "same", AmountMinor: 100, Currency: "USD", ProviderReference: "ref", PostedAt: t0}},
			{"empty provider reference", domain.PostSettlementEntry{EntryID: eid, TransferID: tid, SourceAccountID: "a", DestinationAccountID: "b", AmountMinor: 100, Currency: "USD", ProviderReference: " ", PostedAt: t0}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				testLedgerSpec(t).When(eid.String(), tc.cmd, domain.DecidePostSettlementEntry).
					ThenErrorIs(domain.ErrInvalidJournalEntryInput)
			})
		}
	})

	t.Run("post on reversed entry is idempotent no-op", func(t *testing.T) {
		testLedgerSpec(t).Given(postedEv, reversedEv).When(
			eid.String(),
			domain.PostSettlementEntry{
				EntryID:              eid,
				TransferID:           tid,
				SourceAccountID:      "acct-src-001",
				DestinationAccountID: "acct-dst-002",
				AmountMinor:          250000,
				Currency:             "USD",
				ProviderReference:    "prov-ref-1",
				PostedAt:             t0,
			},
			domain.DecidePostSettlementEntry,
		).ThenNoEvents()
	})

	t.Run("reverse succeeds, repeats idempotently, and rejects empty reason, conflict or missing", func(t *testing.T) {
		testLedgerSpec(t).Given(postedEv).When(
			eid.String(),
			domain.ReverseJournalEntry{EntryID: eid, Reason: " ", ReversedAt: t1},
			domain.DecideReverseJournalEntry,
		).ThenErrorIs(domain.ErrInvalidJournalEntryInput)
		testLedgerSpec(t).When(
			eid.String(),
			domain.ReverseJournalEntry{EntryID: eid, Reason: "missing", ReversedAt: t1},
			domain.DecideReverseJournalEntry,
		).ThenErrorIs(domain.ErrJournalEntryNotFound)

		testLedgerSpec(t).Given(postedEv).When(
			eid.String(),
			domain.ReverseJournalEntry{EntryID: eid, Reason: "duplicate settlement dispute", ReversedAt: t1},
			domain.DecideReverseJournalEntry,
		).Then(reversedEv)

		testLedgerSpec(t).Given(postedEv, reversedEv).When(
			eid.String(),
			domain.ReverseJournalEntry{EntryID: eid, Reason: "duplicate settlement dispute", ReversedAt: t1},
			domain.DecideReverseJournalEntry,
		).ThenNoEvents()

		testLedgerSpec(t).Given(postedEv, reversedEv).When(
			eid.String(),
			domain.ReverseJournalEntry{EntryID: eid, Reason: "different reason", ReversedAt: t1},
			domain.DecideReverseJournalEntry,
		).ThenErrorIs(domain.ErrInvalidJournalEntryState)
	})
}

func TestJournalEntry_ComplianceReview(t *testing.T) {
	tid := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	eid := domain.EntryIDForTransfer(tid)
	t0 := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(2 * time.Minute)

	reqEv := eventsv1.ComplianceReviewRequested{
		EntryID:           eid,
		TransferID:        tid,
		AmountMinor:       1_500_000,
		Currency:          "USD",
		SettlementRail:    "WIRE",
		SettlementBatchID: "batch-hv-1",
		RequestedAt:       t0,
	}
	doneEv := eventsv1.ComplianceReviewCompleted{
		EntryID:     eid,
		TransferID:  tid,
		Decision:    "approved",
		Notes:       "verified source of funds",
		CompletedAt: t1,
	}

	t.Run("request compliance review succeeds and repeats idempotently", func(t *testing.T) {
		testLedgerSpec(t).When(
			eid.String(),
			domain.RequestComplianceReview{
				EntryID:           eid,
				TransferID:        tid,
				AmountMinor:       1_500_000,
				Currency:          "USD",
				SettlementRail:    "WIRE",
				SettlementBatchID: "batch-hv-1",
				RequestedAt:       t0,
			},
			domain.DecideRequestComplianceReview,
		).Then(reqEv)

		testLedgerSpec(t).Given(reqEv).When(
			eid.String(),
			domain.RequestComplianceReview{
				EntryID:           eid,
				TransferID:        tid,
				AmountMinor:       1_500_000,
				Currency:          "USD",
				SettlementRail:    "WIRE",
				SettlementBatchID: "batch-hv-1",
				RequestedAt:       t0,
			},
			domain.DecideRequestComplianceReview,
		).ThenNoEvents()
	})

	t.Run("request compliance review validates inputs", func(t *testing.T) {
		cases := []struct {
			name string
			cmd  domain.RequestComplianceReview
		}{
			{"zero amount", domain.RequestComplianceReview{EntryID: eid, TransferID: tid, AmountMinor: 0, Currency: "USD", SettlementRail: "WIRE", SettlementBatchID: "b", RequestedAt: t0}},
			{"unsupported currency", domain.RequestComplianceReview{EntryID: eid, TransferID: tid, AmountMinor: 1_000_000, Currency: "JPY", SettlementRail: "WIRE", SettlementBatchID: "b", RequestedAt: t0}},
			{"empty rail", domain.RequestComplianceReview{EntryID: eid, TransferID: tid, AmountMinor: 1_000_000, Currency: "USD", SettlementRail: " ", SettlementBatchID: "b", RequestedAt: t0}},
			{"empty batch", domain.RequestComplianceReview{EntryID: eid, TransferID: tid, AmountMinor: 1_000_000, Currency: "USD", SettlementRail: "WIRE", SettlementBatchID: "", RequestedAt: t0}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				testLedgerSpec(t).When(eid.String(), tc.cmd, domain.DecideRequestComplianceReview).
					ThenErrorIs(domain.ErrInvalidJournalEntryInput)
			})
		}
	})

	t.Run("complete compliance review validates decision, state, idempotency, and conflict", func(t *testing.T) {
		testLedgerSpec(t).Given(reqEv).When(
			eid.String(),
			domain.CompleteComplianceReview{EntryID: eid, Decision: " FLAGGED ", Notes: "manual check", CompletedAt: t1},
			domain.DecideCompleteComplianceReview,
		).Then(eventsv1.ComplianceReviewCompleted{
			EntryID:     eid,
			TransferID:  tid,
			Decision:    "flagged",
			Notes:       "manual check",
			CompletedAt: t1,
		})
		testLedgerSpec(t).When(
			eid.String(),
			domain.CompleteComplianceReview{EntryID: eid, Decision: "approved", CompletedAt: t1},
			domain.DecideCompleteComplianceReview,
		).ThenErrorIs(domain.ErrJournalEntryNotFound)

		testLedgerSpec(t).Given(reqEv).When(
			eid.String(),
			domain.CompleteComplianceReview{EntryID: eid, Decision: "maybe", CompletedAt: t1},
			domain.DecideCompleteComplianceReview,
		).ThenErrorIs(domain.ErrInvalidJournalEntryInput)

		testLedgerSpec(t).Given(reqEv).When(
			eid.String(),
			domain.CompleteComplianceReview{EntryID: eid, Decision: "approved", Notes: "verified source of funds", CompletedAt: t1},
			domain.DecideCompleteComplianceReview,
		).Then(doneEv)

		testLedgerSpec(t).Given(reqEv, doneEv).When(
			eid.String(),
			domain.CompleteComplianceReview{EntryID: eid, Decision: "approved", Notes: "verified source of funds", CompletedAt: t1},
			domain.DecideCompleteComplianceReview,
		).ThenNoEvents()

		testLedgerSpec(t).Given(reqEv, doneEv).When(
			eid.String(),
			domain.CompleteComplianceReview{EntryID: eid, Decision: "flagged", Notes: "conflict", CompletedAt: t1},
			domain.DecideCompleteComplianceReview,
		).ThenErrorIs(domain.ErrInvalidJournalEntryState)
	})
}
