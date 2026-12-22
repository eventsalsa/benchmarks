package gateways

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"treasury-ledger/backend/internal/component/payouts/domain"
)

func TestBankPayoutGatewaySubmitTransfer(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		body       string
		wantOut    func(t *testing.T, outcome domain.BankTransferOutcome)
		wantErr    bool
		statusCode int
	}{
		{
			name:       "accepted with external ref",
			statusCode: http.StatusOK,
			body:       `{"external_ref":"bank-ref-1"}`,
			wantOut: func(t *testing.T, outcome domain.BankTransferOutcome) {
				if outcome.Status != domain.BankTransferAccepted || outcome.ExternalRef != "bank-ref-1" {
					t.Fatalf("unexpected outcome: %+v", outcome)
				}
			},
		},
		{
			name:       "accepted without body",
			statusCode: http.StatusCreated,
			wantOut: func(t *testing.T, outcome domain.BankTransferOutcome) {
				if outcome.Status != domain.BankTransferAccepted || outcome.ExternalRef != "payout-exp-1" {
					t.Fatalf("unexpected outcome: %+v", outcome)
				}
			},
		},
		{
			name:       "rejected 400",
			statusCode: http.StatusBadRequest,
			body:       `{"failure_code":"invalid_account","reason":"account closed"}`,
			wantOut: func(t *testing.T, outcome domain.BankTransferOutcome) {
				if outcome.Status != domain.BankTransferRejected ||
					outcome.FailureCode != "invalid_account" ||
					outcome.Reason != "account closed" {
					t.Fatalf("unexpected outcome: %+v", outcome)
				}
			},
		},
		{
			name:       "rejected 422 fallback code",
			statusCode: http.StatusUnprocessableEntity,
			body:       `{"error":"bad payload"}`,
			wantOut: func(t *testing.T, outcome domain.BankTransferOutcome) {
				if outcome.Status != domain.BankTransferRejected ||
					outcome.FailureCode != "bank_http_422" ||
					outcome.Reason != "bad payload" {
					t.Fatalf("unexpected outcome: %+v", outcome)
				}
			},
		},
		{
			name:       "server error",
			statusCode: http.StatusInternalServerError,
			body:       "boom",
			wantErr:    true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/transfers" {
					t.Errorf("request = %s %s, want POST /transfers", r.Method, r.URL.Path)
				}
				if r.Header.Get("Idempotency-Key") != "payout-exp-1" {
					t.Errorf("Idempotency-Key = %q, want payout-exp-1", r.Header.Get("Idempotency-Key"))
				}
				w.WriteHeader(tc.statusCode)
				if tc.body != "" {
					_, _ = w.Write([]byte(tc.body))
				}
			}))
			defer server.Close()

			gateway := NewBankPayoutGateway(server.URL, server.Client())
			outcome, err := gateway.SubmitTransfer(context.Background(), "payout-exp-1", 5000)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("SubmitTransfer: %v", err)
			}
			tc.wantOut(t, outcome)
		})
	}
}

func TestBankPayoutGatewayTransportError(t *testing.T) {
	t.Parallel()

	gateway := NewBankPayoutGateway("http://127.0.0.1:0", http.DefaultClient)
	if _, err := gateway.SubmitTransfer(context.Background(), "payout-exp-1", 5000); err == nil {
		t.Fatal("expected transport error, got nil")
	}
}
