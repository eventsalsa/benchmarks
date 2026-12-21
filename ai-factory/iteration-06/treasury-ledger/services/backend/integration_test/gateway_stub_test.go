//go:build integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

// bankGatewayStub simulates the BankPayoutGateway HTTP API with switchable outcomes.
type bankGatewayStub struct {
	server      *httptest.Server
	calls       atomic.Int64
	mu          sync.Mutex
	status      int
	ref         string
	reason      string
	costCenters []string
}

func newBankGatewayStub(t *testing.T, status int) *bankGatewayStub {
	t.Helper()
	stub := &bankGatewayStub{
		status: status,
		ref:    "bank-ref-1",
		reason: "declined by bank payout gateway",
	}
	stub.server = httptest.NewServer(http.HandlerFunc(stub.handle))
	t.Cleanup(stub.server.Close)
	return stub
}

func (s *bankGatewayStub) URL() string { return s.server.URL }

func (s *bankGatewayStub) setStatus(status int) {
	s.mu.Lock()
	s.status = status
	s.mu.Unlock()
}

func (s *bankGatewayStub) Calls() int64 { return s.calls.Load() }

func (s *bankGatewayStub) LastCostCenter() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.costCenters) == 0 {
		return ""
	}
	return s.costCenters[len(s.costCenters)-1]
}

func (s *bankGatewayStub) handle(w http.ResponseWriter, r *http.Request) {
	s.calls.Add(1)
	if r.Method != http.MethodPost || r.URL.Path != "/payouts" {
		http.Error(w, "unexpected route", http.StatusNotFound)
		return
	}
	if r.Header.Get("Idempotency-Key") == "" {
		http.Error(w, "missing Idempotency-Key", http.StatusBadRequest)
		return
	}
	var body struct {
		CostCenter string `json:"cost_center"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	s.mu.Lock()
	status, ref, reason := s.status, s.ref, s.reason
	s.costCenters = append(s.costCenters, body.CostCenter)
	s.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if status >= 200 && status < 300 {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"gateway_ref": ref})
		return
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"decline_reason": reason})
}
