package http

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

const testWebhookSecret = "super-secret"

func signWebhookBody(body []byte) string {
	mac := hmac.New(sha256.New, []byte(testWebhookSecret))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestWebhookSignatureMiddlewareAcceptsValidSignature(t *testing.T) {
	t.Parallel()

	body := []byte(`{"payout_id":"payout-exp-1","status":"settled"}`)
	var received []byte
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		received, err = io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read restored body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/bank", bytes.NewReader(body))
	req.Header.Set(bankSignatureHeader, signWebhookBody(body))
	rec := httptest.NewRecorder()
	NewWebhookSignatureMiddleware(testWebhookSecret)(next).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !bytes.Equal(received, body) {
		t.Fatalf("downstream body = %q, want %q", received, body)
	}
}

func TestWebhookSignatureMiddlewareRejectsInvalidSignature(t *testing.T) {
	t.Parallel()

	body := []byte(`{"payout_id":"payout-exp-1","status":"settled"}`)
	called := false
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/bank", bytes.NewReader(body))
	req.Header.Set(bankSignatureHeader, signWebhookBody([]byte("tampered")))
	rec := httptest.NewRecorder()
	NewWebhookSignatureMiddleware(testWebhookSecret)(next).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if called {
		t.Fatal("downstream handler was called for invalid signature")
	}
}

func TestWebhookSignatureMiddlewareFailsClosedWithoutSecret(t *testing.T) {
	t.Parallel()

	body := []byte(`{"payout_id":"payout-exp-1","status":"settled"}`)
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("downstream handler should not be called without configured secret")
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/bank", bytes.NewReader(body))
	req.Header.Set(bankSignatureHeader, signWebhookBody(body))
	rec := httptest.NewRecorder()
	NewWebhookSignatureMiddleware("")(next).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}
