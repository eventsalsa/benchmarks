package domain

import (
	"fmt"
	"testing"
)

func TestBankPayoutPolicy_Name(t *testing.T) {
	if got := (BankPayoutPolicy{}).Name(); got != "BankPayoutPolicy" {
		t.Fatalf("Name() = %q, want BankPayoutPolicy", got)
	}
}

func TestBankPayoutPolicy_Decide(t *testing.T) {
	policy := BankPayoutPolicy{}
	payout := Payout{
		ID:          "payout-exp-1",
		ExpenseID:   "exp-1",
		EmployeeID:  "emp-1",
		AmountCents: 12500,
		Currency:    "USD",
		Status:      StatusQueued,
	}
	const (
		executedAt = "2026-01-01T12:00:05Z"
		failedAt   = "2026-01-01T12:00:06Z"
	)

	t.Run("2xx maps to RecordPayoutExecuted", func(t *testing.T) {
		for _, status := range []int{200, 201, 204} {
			decision := policy.Decide(payout, BankPayoutOutcome{
				StatusCode: status,
				Reference:  "bank-ref-1",
			}, executedAt, failedAt)
			want := RecordPayoutExecuted{
				PayoutID:   payout.ID,
				GatewayRef: "bank-ref-1",
				ExecutedAt: executedAt,
			}
			if decision.Retryable || decision.RetryReason != "" {
				t.Fatalf("status %d decision retry fields = %+v, want none", status, decision)
			}
			if decision.Command != want {
				t.Fatalf("status %d command = %#v, want %#v", status, decision.Command, want)
			}
		}
	})

	declineCases := []struct {
		name       string
		statusCode int
		reason     string
		wantReason string
	}{
		{"400 without reason", 400, "", "declined by bank payout gateway"},
		{"400 with reason", 400, "invalid account", "invalid account"},
		{"422 without reason", 422, "", "declined by bank payout gateway"},
		{"422 with reason", 422, "account closed", "account closed"},
	}
	for _, tc := range declineCases {
		t.Run(tc.name, func(t *testing.T) {
			decision := policy.Decide(payout, BankPayoutOutcome{
				StatusCode:    tc.statusCode,
				DeclineReason: tc.reason,
			}, executedAt, failedAt)
			want := RecordPayoutFailed{
				PayoutID: payout.ID,
				Reason:   tc.wantReason,
				FailedAt: failedAt,
			}
			if decision.Retryable || decision.RetryReason != "" {
				t.Fatalf("decision retry fields = %+v, want none", decision)
			}
			if decision.Command != want {
				t.Fatalf("command = %#v, want %#v", decision.Command, want)
			}
		})
	}

	t.Run("5xx is retryable", func(t *testing.T) {
		for _, status := range []int{500, 502, 503} {
			decision := policy.Decide(payout, BankPayoutOutcome{StatusCode: status}, executedAt, failedAt)
			if !decision.Retryable || decision.Command != nil {
				t.Fatalf("status %d decision = %+v, want retryable without command", status, decision)
			}
			wantReason := fmt.Sprintf("bank payout gateway status %d", status)
			if decision.RetryReason != wantReason {
				t.Fatalf("status %d reason = %q, want %q", status, decision.RetryReason, wantReason)
			}
		}
	})

	t.Run("transport error is retryable", func(t *testing.T) {
		decision := policy.Decide(payout, BankPayoutOutcome{
			TransportError: "dial tcp: connection refused",
		}, executedAt, failedAt)
		if !decision.Retryable || decision.Command != nil {
			t.Fatalf("decision = %+v, want retryable without command", decision)
		}
		if decision.RetryReason != "dial tcp: connection refused" {
			t.Fatalf("reason = %q, want transport error", decision.RetryReason)
		}
	})
}
