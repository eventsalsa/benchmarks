package domain_test

import (
	"regexp"
	"testing"
	"time"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

func TestLateFeePolicy_Rule24(t *testing.T) {
	spec := lateFeeSpec(t)
	copyID := "11111111-1111-4111-8111-111111111111"
	patronID := "22222222-2222-4222-8222-222222222222"
	assessedAt := time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC)

	notice := domain.LoanReturnedLateNotice{
		CopyID:     copyID,
		PatronID:   patronID,
		ReturnRef:  "return-late-1",
		DaysLate:   3,
		FeeCents:   150,
		AssessedAt: assessedAt,
	}
	cmd := domain.LateFeePolicy{}.Assess(notice)

	feeID := domain.DeriveLateFeeID(copyID, notice.ReturnRef)
	if cmd.FeeID != feeID {
		t.Fatalf("fee_id = %q, want deterministic %q", cmd.FeeID, feeID)
	}
	if domain.DeriveLateFeeID(copyID, notice.ReturnRef) != feeID {
		t.Fatal("DeriveLateFeeID is not deterministic for identical inputs")
	}
	if domain.DeriveLateFeeID(copyID, "return-late-2") == feeID {
		t.Fatal("DeriveLateFeeID should differ for different return refs")
	}
	if domain.DeriveLateFeeID("99999999-9999-4999-8999-999999999999", notice.ReturnRef) == feeID {
		t.Fatal("DeriveLateFeeID should differ for different copy IDs")
	}
	uuidV5 := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-5[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !uuidV5.MatchString(feeID) {
		t.Fatalf("fee_id %q is not a UUID v5", feeID)
	}
	if cmd.CopyID != notice.CopyID || cmd.PatronID != notice.PatronID || cmd.ReturnRef != notice.ReturnRef {
		t.Fatalf("policy did not map identity fields: %+v", cmd)
	}
	if cmd.DaysLate != notice.DaysLate || cmd.AmountCents != notice.FeeCents {
		t.Fatalf("policy did not map days_late/fee_cents: %+v", cmd)
	}
	if !cmd.AssessedAt.Equal(assessedAt) {
		t.Fatalf("policy did not map assessed_at: %+v", cmd)
	}

	spec.When(feeID, cmd, domain.DecideAssessLateFee).Then(v1.LateFeeAssessed{
		FeeID:       feeID,
		CopyID:      copyID,
		PatronID:    patronID,
		ReturnRef:   "return-late-1",
		DaysLate:    3,
		AmountCents: 150,
		AssessedAt:  assessedAt,
	})
}
