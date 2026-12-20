package gateways

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"eventsalsa.dev/consumer/failure"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain"
)

func TestBankPayoutGatewayDecodeBounds(t *testing.T) {
	t.Run("4xx decline reason truncated to 200 UTF-8 bytes", func(t *testing.T) {
		longReason := strings.Repeat("é", 120) // 240 bytes UTF-8
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = io.WriteString(w, `{"reason":"`+longReason+`"}`)
		}))
		t.Cleanup(srv.Close)

		gw := NewBankPayoutGateway(srv.Client(), srv.URL)
		res, err := gw.Transfer(context.Background(), domain.BankPayoutRequest{
			ReimbursementID: "r-1",
			ExpenseID:       "e-1",
			EmployeeID:      "emp-1",
			Currency:        "USD",
			AmountCents:     500,
		})
		if err != nil {
			t.Fatalf("expected declined result, got error: %v", err)
		}
		if !res.Declined {
			t.Fatalf("expected Declined=true, got %+v", res)
		}
		if len(res.FailureReason) == 0 || len(res.FailureReason) > maxFailureReasonLen {
			t.Fatalf("expected bounded failure reason in (0, %d], got %d bytes", maxFailureReasonLen, len(res.FailureReason))
		}
		if !utf8.ValidString(res.FailureReason) {
			t.Fatalf("expected valid UTF-8 truncated reason, got %q", res.FailureReason)
		}
	})

	t.Run("2xx bank_reference over 120 bytes fails permanently", func(t *testing.T) {
		longRef := strings.Repeat("R", 121)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"bank_reference":"`+longRef+`"}`)
		}))
		t.Cleanup(srv.Close)

		gw := NewBankPayoutGateway(srv.Client(), srv.URL)
		_, err := gw.Transfer(context.Background(), domain.BankPayoutRequest{ReimbursementID: "r-2"})
		if err == nil {
			t.Fatal("expected permanent error for over-length bank_reference")
		}
		if !failure.IsPermanent(err) {
			t.Fatalf("expected permanent error, got %v", err)
		}
	})

	t.Run("2xx missing bank_reference fails permanently", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{}`)
		}))
		t.Cleanup(srv.Close)

		gw := NewBankPayoutGateway(srv.Client(), srv.URL)
		_, err := gw.Transfer(context.Background(), domain.BankPayoutRequest{ReimbursementID: "r-3"})
		if err == nil {
			t.Fatal("expected permanent error for missing bank_reference")
		}
		if !failure.IsPermanent(err) {
			t.Fatalf("expected permanent error, got %v", err)
		}
	})
}
