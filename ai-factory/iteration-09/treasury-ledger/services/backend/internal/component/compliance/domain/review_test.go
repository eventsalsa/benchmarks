package domain_test

import (
	"strings"
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"example.com/treasury-ledger/internal/component/compliance/domain"
	eventsv1 "example.com/treasury-ledger/internal/component/compliance/domain/events/v1"
)

func TestComplianceReviewRules(t *testing.T) {
	spec := spectest.For(t, domain.InitialComplianceReview, domain.EvolveComplianceReview)
	settledAt := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	requestedAt := settledAt.Add(2 * time.Second)
	decidedAt := settledAt.Add(time.Minute)
	validRequest := func() domain.RequestComplianceReview {
		return domain.RequestComplianceReview{
			TransferID:     "transfer-1",
			CustomerID:     "customer-1",
			AmountMinor:    1000000,
			Currency:       "USD",
			ThresholdMinor: 1000000,
			SettledAt:      settledAt,
			RequestedAt:    requestedAt,
		}
	}
	requested := eventsv1.ComplianceReviewRequested{
		TransferID:     "transfer-1",
		CustomerID:     "customer-1",
		AmountMinor:    1000000,
		Currency:       "USD",
		ThresholdMinor: 1000000,
		SettledAt:      settledAt,
		RequestedAt:    requestedAt,
	}
	approved := eventsv1.ComplianceReviewApproved{
		TransferID: "transfer-1",
		ReviewerID: "reviewer-1",
		Reason:     "source of funds verified",
		DecidedAt:  decidedAt,
	}
	rejected := eventsv1.ComplianceReviewRejected{
		TransferID: "transfer-1",
		ReviewerID: "reviewer-1",
		Reason:     "sanctions match",
		DecidedAt:  decidedAt,
	}

	t.Run("rules 1, 5 and 6 valid high-value request", func(t *testing.T) {
		spec.When("transfer-1", validRequest(), domain.DecideRequestComplianceReview).
			Then(requested).
			ThenState(func(state domain.ComplianceReview) {
				if state.Status != domain.StatusPending {
					t.Fatalf("status = %q, want pending", state.Status)
				}
				if state.Version != 1 {
					t.Fatalf("version = %d, want 1", state.Version)
				}
			})
	})

	t.Run("rule 1 amount below threshold rejected", func(t *testing.T) {
		cmd := validRequest()
		cmd.AmountMinor = cmd.ThresholdMinor - 1
		spec.When("transfer-1", cmd, domain.DecideRequestComplianceReview).ThenErrorIs(domain.ErrNotHighValue)
	})

	t.Run("rule 1 request validation", func(t *testing.T) {
		cmd := validRequest()
		cmd.AmountMinor = 0
		spec.When("transfer-1", cmd, domain.DecideRequestComplianceReview).ThenErrorIs(domain.ErrInvalidAmount)

		cmd = validRequest()
		cmd.Currency = "usd"
		spec.When("transfer-1", cmd, domain.DecideRequestComplianceReview).ThenErrorIs(domain.ErrInvalidCurrency)

		cmd = validRequest()
		cmd.CustomerID = " "
		spec.When("transfer-1", cmd, domain.DecideRequestComplianceReview).ThenErrorIs(domain.ErrInvalidCustomerID)

		cmd = validRequest()
		cmd.ThresholdMinor = 0
		spec.When("transfer-1", cmd, domain.DecideRequestComplianceReview).ThenErrorIs(domain.ErrInvalidThreshold)

		cmd = validRequest()
		cmd.TransferID = "transfer-2"
		spec.When("transfer-1", cmd, domain.DecideRequestComplianceReview).ThenErrorIs(domain.ErrInvalidTransferID)

		cmd = validRequest()
		cmd.TransferID = " "
		spec.When("transfer-1", cmd, domain.DecideRequestComplianceReview).ThenErrorIs(domain.ErrInvalidTransferID)
	})

	t.Run("rule 4 duplicate request is noop", func(t *testing.T) {
		spec.Given(requested).When("transfer-1", validRequest(), domain.DecideRequestComplianceReview).ThenNoEvents()
	})

	t.Run("rules 6 and 7 approval", func(t *testing.T) {
		spec.Given(requested).When("transfer-1", domain.RecordComplianceDecision{
			TransferID: "transfer-1",
			Decision:   domain.DecisionApproved,
			Reason:     " source of funds verified ",
			ReviewerID: " reviewer-1 ",
			DecidedAt:  decidedAt,
		}, domain.DecideRecordComplianceDecision).
			Then(approved).
			ThenState(func(state domain.ComplianceReview) {
				if state.Status != domain.StatusApproved || state.Decision != domain.DecisionApproved {
					t.Fatalf("unexpected terminal state: %+v", state)
				}
			})
	})

	t.Run("rules 6 and 7 rejection", func(t *testing.T) {
		spec.Given(requested).When("transfer-1", domain.RecordComplianceDecision{
			TransferID: "transfer-1",
			Decision:   domain.DecisionRejected,
			Reason:     " sanctions match ",
			ReviewerID: " reviewer-1 ",
			DecidedAt:  decidedAt,
		}, domain.DecideRecordComplianceDecision).
			Then(rejected).
			ThenState(func(state domain.ComplianceReview) {
				if state.Status != domain.StatusRejected || state.Decision != domain.DecisionRejected {
					t.Fatalf("unexpected terminal state: %+v", state)
				}
			})
	})

	t.Run("rule 9 decision on missing review rejected", func(t *testing.T) {
		spec.When("transfer-1", domain.RecordComplianceDecision{
			TransferID: "transfer-1",
			Decision:   domain.DecisionApproved,
			Reason:     "verified",
			ReviewerID: "reviewer-1",
			DecidedAt:  decidedAt,
		}, domain.DecideRecordComplianceDecision).ThenErrorIs(domain.ErrReviewNotFound)
	})

	t.Run("rule 7 decision validation", func(t *testing.T) {
		cmd := domain.RecordComplianceDecision{
			TransferID: "transfer-1",
			Decision:   domain.Decision("escalated"),
			Reason:     "reason",
			ReviewerID: "reviewer-1",
			DecidedAt:  decidedAt,
		}
		spec.Given(requested).When("transfer-1", cmd, domain.DecideRecordComplianceDecision).ThenErrorIs(domain.ErrInvalidDecision)

		cmd.Decision = domain.DecisionApproved
		cmd.Reason = " "
		spec.Given(requested).When("transfer-1", cmd, domain.DecideRecordComplianceDecision).ThenErrorIs(domain.ErrReasonMissing)

		cmd.Reason = strings.Repeat("a", 1001)
		spec.Given(requested).When("transfer-1", cmd, domain.DecideRecordComplianceDecision).ThenErrorIs(domain.ErrReasonTooLong)

		cmd.Reason = "reason"
		cmd.ReviewerID = " "
		spec.Given(requested).When("transfer-1", cmd, domain.DecideRecordComplianceDecision).ThenErrorIs(domain.ErrReviewerMissing)

		cmd.ReviewerID = "reviewer-1"
		cmd.TransferID = "transfer-2"
		spec.Given(requested).When("transfer-1", cmd, domain.DecideRecordComplianceDecision).ThenErrorIs(domain.ErrInvalidTransferID)
	})

	t.Run("rule 8 duplicate identical decision is noop", func(t *testing.T) {
		cmd := domain.RecordComplianceDecision{
			TransferID: "transfer-1",
			Decision:   domain.DecisionApproved,
			Reason:     "source of funds verified",
			ReviewerID: "reviewer-1",
			DecidedAt:  decidedAt.Add(time.Minute),
		}
		spec.Given(requested, approved).When("transfer-1", cmd, domain.DecideRecordComplianceDecision).ThenNoEvents()
	})

	t.Run("rule 8 conflicting terminal decision rejected", func(t *testing.T) {
		conflicting := domain.RecordComplianceDecision{
			TransferID: "transfer-1",
			Decision:   domain.DecisionRejected,
			Reason:     "sanctions match",
			ReviewerID: "reviewer-1",
			DecidedAt:  decidedAt,
		}
		spec.Given(requested, approved).When("transfer-1", conflicting, domain.DecideRecordComplianceDecision).ThenErrorIs(domain.ErrReviewConflict)

		differentReason := domain.RecordComplianceDecision{
			TransferID: "transfer-1",
			Decision:   domain.DecisionApproved,
			Reason:     "different reason",
			ReviewerID: "reviewer-1",
			DecidedAt:  decidedAt,
		}
		spec.Given(requested, approved).When("transfer-1", differentReason, domain.DecideRecordComplianceDecision).ThenErrorIs(domain.ErrReviewConflict)
	})
}

func TestThresholdConfiguration(t *testing.T) {
	thresholds, err := domain.ParseThresholds(" USD:1000000 , EUR:500000 ")
	if err != nil {
		t.Fatalf("ParseThresholds: %v", err)
	}
	if thresholds["USD"] != 1000000 || thresholds["EUR"] != 500000 {
		t.Fatalf("thresholds = %v", thresholds)
	}
	if err := domain.ValidateThresholds(thresholds); err != nil {
		t.Fatalf("ValidateThresholds: %v", err)
	}
	for _, raw := range []string{"", "USD", "USD:0", "USD:-1", "US:100", "USD:abc", "USD:100,USD:200", "USD:100,", ",USD:100"} {
		if _, err := domain.ParseThresholds(raw); err == nil {
			t.Fatalf("ParseThresholds(%q) succeeded, want error", raw)
		}
	}
	if err := domain.ValidateThresholds(nil); err == nil {
		t.Fatal("ValidateThresholds(nil) succeeded, want error")
	}
	if err := domain.ValidateThresholds(map[string]int64{"USD": 0}); err == nil {
		t.Fatal("ValidateThresholds accepted zero threshold")
	}
	if threshold, ok := domain.HighValueThreshold(thresholds, "USD"); !ok || threshold != 1000000 {
		t.Fatalf("USD threshold = %d/%v", threshold, ok)
	}
	if _, ok := domain.HighValueThreshold(thresholds, "GBP"); ok {
		t.Fatal("GBP threshold unexpectedly configured")
	}
}
