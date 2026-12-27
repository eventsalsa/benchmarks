package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/audit/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/audit/domain/events/v1"
)

func TestAuditRecordDecider(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialAuditRecord, domain.EvolveAuditRecord)

	t.Run("records checkout and return audit entries idempotently", func(t *testing.T) {
		checkoutEv := eventsv1.AuditEntryRecorded{
			RecordID: "r-1", Action: domain.ActionCopyCheckedOut,
			LoanID: "l-1", PatronID: "p-1", CopyID: "c-1", OccurredAt: now,
		}
		spec.Given().
			When("r-1", domain.RecordAuditEntry{
				RecordID: "r-1", Action: domain.ActionCopyCheckedOut,
				LoanID: "l-1", PatronID: "p-1", CopyID: "c-1", OccurredAt: now,
			}, domain.DecideRecordAuditEntry).
			Then(checkoutEv)

		spec.Given(checkoutEv).
			When("r-1", domain.RecordAuditEntry{
				RecordID: "r-1", Action: domain.ActionCopyCheckedOut,
				LoanID: "l-1", PatronID: "p-1", CopyID: "c-1", OccurredAt: now,
			}, domain.DecideRecordAuditEntry).
			ThenNoEvents()

		spec.Given().
			When("r-2", domain.RecordAuditEntry{
				RecordID: "r-2", Action: domain.ActionCopyReturned,
				LoanID: "l-1", PatronID: "p-1", CopyID: "c-1",
				Damaged: true, OverdueDays: 3, OccurredAt: now.Add(time.Hour),
			}, domain.DecideRecordAuditEntry).
			Then(eventsv1.AuditEntryRecorded{
				RecordID: "r-2", Action: domain.ActionCopyReturned,
				LoanID: "l-1", PatronID: "p-1", CopyID: "c-1",
				Damaged: true, OverdueDays: 3, OccurredAt: now.Add(time.Hour),
			})
	})

	t.Run("rejects invalid action or missing required fields", func(t *testing.T) {
		spec.Given().
			When("r-1", domain.RecordAuditEntry{
				RecordID: "r-1", Action: "unknown_action",
				LoanID: "l-1", PatronID: "p-1", CopyID: "c-1", OccurredAt: now,
			}, domain.DecideRecordAuditEntry).
			ThenErrorIs(domain.ErrInvalidAuditEntry)

		spec.Given().
			When("r-1", domain.RecordAuditEntry{
				RecordID: "r-1", Action: domain.ActionCopyReturned,
				LoanID: "", PatronID: "p-1", CopyID: "c-1", OccurredAt: now,
			}, domain.DecideRecordAuditEntry).
			ThenErrorIs(domain.ErrInvalidAuditEntry)
	})
}
