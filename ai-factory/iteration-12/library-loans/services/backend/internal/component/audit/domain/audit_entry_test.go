package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/audit/domain"
	events "github.com/example/library-loans/services/backend/internal/component/audit/domain/events/v1"
)

func TestAuditEntrySpec(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialAuditEntry, domain.EvolveAuditEntry)

	t.Run("record return audit and idempotency", func(t *testing.T) {
		spec.Given().
			When("entry-1", domain.RecordReturnAudit{
				EntryID: "entry-1", LoanID: "loan-1", PatronID: "p1", CopyID: "c1",
				ReturnedAt: now, Damaged: true, OverdueDays: 2, RecordedAt: now,
			}, domain.DecideRecordReturnAudit).
			Then(events.ReturnAuditRecorded{
				EntryID: "entry-1", LoanID: "loan-1", PatronID: "p1", CopyID: "c1",
				ReturnedAt: now, Damaged: true, OverdueDays: 2,
			})

		spec.Given(events.ReturnAuditRecorded{
			EntryID: "entry-1", LoanID: "loan-1", PatronID: "p1", CopyID: "c1",
			ReturnedAt: now, Damaged: true, OverdueDays: 2,
		}).When("entry-1", domain.RecordReturnAudit{
			EntryID: "entry-1", LoanID: "loan-1", PatronID: "p1", CopyID: "c1",
			ReturnedAt: now, Damaged: true, OverdueDays: 2, RecordedAt: now,
		}, domain.DecideRecordReturnAudit).
			Then()

		spec.Given().
			When("entry-1", domain.RecordReturnAudit{EntryID: "entry-1", LoanID: "", PatronID: "p1", CopyID: "c1", ReturnedAt: now, OverdueDays: -1}, domain.DecideRecordReturnAudit).
			ThenErrorIs(domain.ErrInvalidAuditPayload)
	})

	t.Run("ReturnAuditPolicy maps copy return notice unconditionally", func(t *testing.T) {
		notice := domain.CopyReturnedNotice{
			EntryID: "entry-9", LoanID: "loan-9", PatronID: "p9", CopyID: "c9",
			ReturnedAt: now, Damaged: false, OverdueDays: 0, RecordedAt: now,
		}
		cmd := domain.ReturnAuditPolicy(notice)
		if cmd.EntryID != "entry-9" || cmd.LoanID != "loan-9" || cmd.PatronID != "p9" || cmd.CopyID != "c9" {
			t.Fatalf("unexpected audit command: %#v", cmd)
		}
	})
}
