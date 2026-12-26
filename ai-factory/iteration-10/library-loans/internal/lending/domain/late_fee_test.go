package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"library-loans/internal/lending/domain"
	eventsv1 "library-loans/internal/lending/domain/events/v1"
)

func TestLateFeeAndAuditEntrySpec(t *testing.T) {
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)

	feeSpec := spectest.For(t, domain.InitialLateFee, domain.EvolveLateFee)
	assessed := eventsv1.LateFeeAssessed{
		LateFeeID:   "fee-1",
		LoanID:      "loan-1",
		PatronID:    "patron-1",
		OverdueDays: 3,
		AmountCents: 150,
		AssessedAt:  now,
	}

	// Rule 18-19: Non-positive overdue_days and mismatched amount rejected; valid assessment emits event; repeat is no-op.
	feeSpec.When("fee-1", domain.AssessLateFee{
		LateFeeID:   "fee-1",
		LoanID:      "loan-1",
		PatronID:    "patron-1",
		OverdueDays: 0,
		AmountCents: 0,
		AssessedAt:  now,
	}, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrInvalidLateFeeInput)

	feeSpec.When("fee-1", domain.AssessLateFee{
		LateFeeID:   "fee-1",
		LoanID:      "loan-1",
		PatronID:    "patron-1",
		OverdueDays: 3,
		AmountCents: 99,
		AssessedAt:  now,
	}, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrInvalidLateFeeInput)

	feeSpec.When("fee-1", domain.AssessLateFee{
		LateFeeID:   "fee-1",
		LoanID:      "loan-1",
		PatronID:    "patron-1",
		OverdueDays: 3,
		AmountCents: 150,
		AssessedAt:  now,
	}, domain.DecideAssessLateFee).Then(assessed)

	feeSpec.Given(assessed).When("fee-1", domain.AssessLateFee{
		LateFeeID:   "fee-1",
		LoanID:      "loan-1",
		PatronID:    "patron-1",
		OverdueDays: 3,
		AmountCents: 150,
		AssessedAt:  now,
	}, domain.DecideAssessLateFee).ThenNoEvents()

	// Rule 20: Pay unknown rejected, pay unpaid emits LateFeePaid, repeat is no-op.
	feeSpec.When("fee-missing", domain.PayLateFee{
		LateFeeID: "fee-missing",
		PaidAt:    now,
	}, domain.DecidePayLateFee).ThenErrorIs(domain.ErrLateFeeNotFound)

	paid := eventsv1.LateFeePaid{LateFeeID: "fee-1", LoanID: "loan-1", PaidAt: now.Add(time.Hour)}
	feeSpec.Given(assessed).When("fee-1", domain.PayLateFee{
		LateFeeID: "fee-1",
		PaidAt:    now.Add(time.Hour),
	}, domain.DecidePayLateFee).Then(paid)

	feeSpec.Given(assessed, paid).When("fee-1", domain.PayLateFee{
		LateFeeID: "fee-1",
		PaidAt:    now.Add(2 * time.Hour),
	}, domain.DecidePayLateFee).ThenNoEvents()

	// Rule 21: Invalid audit entry rejected; valid recorded once, repeat is no-op.
	auditSpec := spectest.For(t, domain.InitialAuditEntry, domain.EvolveAuditEntry)
	auditSpec.When("audit-1", domain.RecordAuditEntry{
		AuditID:     "",
		LoanID:      "loan-1",
		CopyID:      "copy-1",
		PatronID:    "patron-1",
		Condition:   domain.ConditionDamaged,
		OverdueDays: 2,
		RecordedAt:  now,
	}, domain.DecideRecordAuditEntry).ThenErrorIs(domain.ErrInvalidAuditEntryInput)

	auditSpec.When("audit-1", domain.RecordAuditEntry{
		AuditID:     "audit-1",
		LoanID:      "loan-1",
		CopyID:      "copy-1",
		PatronID:    "patron-1",
		Condition:   "lost",
		OverdueDays: 2,
		RecordedAt:  now,
	}, domain.DecideRecordAuditEntry).ThenErrorIs(domain.ErrInvalidAuditEntryInput)

	auditSpec.When("audit-1", domain.RecordAuditEntry{
		AuditID:     "audit-1",
		LoanID:      "loan-1",
		CopyID:      "copy-1",
		PatronID:    "patron-1",
		Condition:   domain.ConditionIntact,
		OverdueDays: -1,
		RecordedAt:  now,
	}, domain.DecideRecordAuditEntry).ThenErrorIs(domain.ErrInvalidAuditEntryInput)
	rec := eventsv1.AuditEntryRecorded{
		AuditID:     "audit-1",
		LoanID:      "loan-1",
		CopyID:      "copy-1",
		PatronID:    "patron-1",
		Condition:   domain.ConditionDamaged,
		OverdueDays: 2,
		RecordedAt:  now,
	}
	auditSpec.When("audit-1", domain.RecordAuditEntry{
		AuditID:     "audit-1",
		LoanID:      "loan-1",
		CopyID:      "copy-1",
		PatronID:    "patron-1",
		Condition:   domain.ConditionDamaged,
		OverdueDays: 2,
		RecordedAt:  now,
	}, domain.DecideRecordAuditEntry).Then(rec)

	auditSpec.Given(rec).When("audit-1", domain.RecordAuditEntry{
		AuditID:     "audit-1",
		LoanID:      "loan-1",
		CopyID:      "copy-1",
		PatronID:    "patron-1",
		Condition:   domain.ConditionDamaged,
		OverdueDays: 2,
		RecordedAt:  now,
	}, domain.DecideRecordAuditEntry).ThenNoEvents()
}
