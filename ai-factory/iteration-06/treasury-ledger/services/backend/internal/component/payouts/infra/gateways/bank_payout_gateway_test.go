package gateways

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type capturedRequest struct {
	method         string
	path           string
	idempotencyKey string
	contentType    string
	body           Request
}

func TestHTTPBankPayoutGateway_Execute(t *testing.T) {
	req := Request{
		PayoutID:    "payout-exp-1",
		ExpenseID:   "exp-1",
		EmployeeID:  "emp-1",
		AmountCents: 12500,
		Currency:    "USD",
		CostCenter:  "TREASURY-OPS",
	}

	t.Run("2xx sends idempotency key and parses reference", func(t *testing.T) {
		captured := make(chan capturedRequest, 1)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			var body Request
			_ = json.Unmarshal(raw, &body)
			captured <- capturedRequest{
				method:         r.Method,
				path:           r.URL.Path,
				idempotencyKey: r.Header.Get("Idempotency-Key"),
				contentType:    r.Header.Get("Content-Type"),
				body:           body,
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"gateway_ref":"bank-ref-1"}`))
		}))
		t.Cleanup(srv.Close)

		gw := NewHTTPBankPayoutGateway(srv.Client(), srv.URL)
		resp, err := gw.Execute(context.Background(), req)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		got := <-captured
		if got.method != http.MethodPost || got.path != "/payouts" {
			t.Fatalf("request = %s %s, want POST /payouts", got.method, got.path)
		}
		if got.idempotencyKey != req.PayoutID {
			t.Fatalf("Idempotency-Key = %q, want %q", got.idempotencyKey, req.PayoutID)
		}
		if got.contentType != "application/json" {
			t.Fatalf("Content-Type = %q, want application/json", got.contentType)
		}
		if got.body != req {
			t.Fatalf("body = %+v, want %+v", got.body, req)
		}
		if resp.StatusCode != http.StatusOK || resp.Reference != "bank-ref-1" || resp.DeclineReason != "" {
			t.Fatalf("response = %+v, want 200 bank-ref-1", resp)
		}
	})

	t.Run("422 parses decline reason", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"decline_reason":"account closed"}`))
		}))
		t.Cleanup(srv.Close)

		gw := NewHTTPBankPayoutGateway(srv.Client(), srv.URL)
		resp, err := gw.Execute(context.Background(), req)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if resp.StatusCode != http.StatusUnprocessableEntity || resp.DeclineReason != "account closed" {
			t.Fatalf("response = %+v, want 422 account closed", resp)
		}
	})

	t.Run("5xx is returned as response for policy classification", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		t.Cleanup(srv.Close)

		gw := NewHTTPBankPayoutGateway(srv.Client(), srv.URL)
		resp, err := gw.Execute(context.Background(), req)
		if err != nil {
			t.Fatalf("Execute() error = %v, want nil for HTTP 503", err)
		}
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("StatusCode = %d, want 503", resp.StatusCode)
		}
	})

	t.Run("timeout returns transport error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			time.Sleep(200 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(srv.Close)

		gw := NewHTTPBankPayoutGateway(srv.Client(), srv.URL)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		defer cancel()
		if _, err := gw.Execute(ctx, req); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Execute() error = %v, want context deadline exceeded", err)
		}
	})
}
