package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/audit/domain"
	events "github.com/example/library-loans/services/backend/internal/component/audit/domain/events/v1"
)

func TestAuditEntryLifecycle(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialAuditEntry, domain.EvolveAuditEntry)

	ev := events.LoanReturnAudited{
		AuditID:     "a-1",
		LoanID:      "l-1",
		PatronID:    "p-1",
		CopyID:      "c-1",
		Condition:   "damaged",
		OverdueDays: 2,
		ReturnedAt:  now,
		DueAt:       now.Add(-48 * time.Hour),
		RecordedAt:  now,
	}

	spec.Given().
		When("a-1", domain.RecordLoanReturnAudit{
			AuditID:     "a-1",
			LoanID:      "l-1",
			PatronID:    "p-1",
			CopyID:      "c-1",
			Condition:   "damaged",
			OverdueDays: 2,
			ReturnedAt:  now,
			DueAt:       now.Add(-48 * time.Hour),
			RecordedAt:  now,
		}, domain.DecideRecordLoanReturnAudit).
		Then(ev)

	// Duplicate loan_id is idempotent no-op
	spec.Given(ev).
		When("a-1", domain.RecordLoanReturnAudit{
			AuditID:     "a-1",
			LoanID:      "l-1",
			PatronID:    "p-1",
			CopyID:      "c-1",
			Condition:   "damaged",
			OverdueDays: 2,
			ReturnedAt:  now,
			DueAt:       now.Add(-48 * time.Hour),
			RecordedAt:  now,
		}, domain.DecideRecordLoanReturnAudit).
		ThenNoEvents()

	spec.Given().
		When("a-2", domain.RecordLoanReturnAudit{
			AuditID:     "a-2",
			LoanID:      "l-2",
			PatronID:    "p-1",
			CopyID:      "c-1",
			Condition:   "invalid",
			OverdueDays: 0,
			ReturnedAt:  now,
			DueAt:       now,
			RecordedAt:  now,
		}, domain.DecideRecordLoanReturnAudit).
		ThenErrorIs(domain.ErrInvalidAuditInput)
}
