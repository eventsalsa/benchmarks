//go:build integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

type bankTransferRequest struct {
	Method         string
	Path           string
	PayoutID       string
	AmountCents    int64
	IdempotencyKey string
	Status         int
}

type bankStub struct {
	mu       sync.Mutex
	status   int
	requests []bankTransferRequest
	server   *httptest.Server
}

func newBankStub(t *testing.T) *bankStub {
	t.Helper()
	stub := &bankStub{status: http.StatusOK}
	stub.server = httptest.NewServer(http.HandlerFunc(stub.handle))
	t.Cleanup(stub.close)
	return stub
}

func (b *bankStub) close() {
	if b != nil && b.server != nil {
		b.server.Close()
	}
}

func (b *bankStub) url() string {
	return b.server.URL
}

func (b *bankStub) setStatus(status int) {
	b.mu.Lock()
	b.status = status
	b.mu.Unlock()
}

func (b *bankStub) requestsSnapshot() []bankTransferRequest {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]bankTransferRequest, len(b.requests))
	copy(out, b.requests)
	return out
}

func (b *bankStub) requestCountFor(payoutID string) int {
	count := 0
	for _, req := range b.requestsSnapshot() {
		if req.PayoutID == payoutID {
			count++
		}
	}
	return count
}

func (b *bankStub) handle(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "cannot read body", http.StatusBadRequest)
		return
	}
	var payload struct {
		PayoutID    string `json:"payout_id"`
		AmountCents int64  `json:"amount_cents"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	b.mu.Lock()
	status := b.status
	record := bankTransferRequest{
		Method:         r.Method,
		Path:           r.URL.Path,
		PayoutID:       payload.PayoutID,
		AmountCents:    payload.AmountCents,
		IdempotencyKey: r.Header.Get("Idempotency-Key"),
		Status:         status,
	}
	keyMatches := record.IdempotencyKey == payload.PayoutID
	if !keyMatches {
		status = http.StatusBadRequest
		record.Status = status
	}
	b.requests = append(b.requests, record)
	b.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if !keyMatches || record.Method != http.MethodPost || record.Path != "/transfers" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"failure_code":"idempotency_key_mismatch","reason":"Idempotency-Key must match payout_id"}`))
		return
	}

	switch status {
	case http.StatusOK:
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(w, `{"external_ref":"ext-%s"}`, payload.PayoutID)
	case http.StatusUnprocessableEntity:
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"failure_code":"bank_rejected","reason":"bank rejected payout"}`))
	case http.StatusInternalServerError:
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"bank temporarily unavailable"}`))
	default:
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `{"error":"unexpected status %d"}`, status)
	}
}
