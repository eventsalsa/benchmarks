package rest

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func signWebhook(secret, ts string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts))
	mac.Write([]byte("."))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestWebhookVerifier(t *testing.T) {
	secret := "test-webhook-secret"
	fixedNow := time.Date(2026, 12, 26, 18, 0, 0, 0, time.UTC)
	v := NewWebhookVerifier(secret)
	v.now = func() time.Time { return fixedNow }

	okHandler := v.VerifyMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isWebhookVerified(r.Context()) {
			t.Fatal("expected verified context flag")
		}
		w.WriteHeader(http.StatusOK)
	}))

	body := []byte(`{"transfer_id":"11111111-1111-1111-1111-111111111111","provider_event_id":"ev-1","status":"settled"}`)
	tsValid := fmt.Sprintf("%d", fixedNow.Unix())
	tsExpired := fmt.Sprintf("%d", fixedNow.Add(-10*time.Minute).Unix())
	sigValid := signWebhook(secret, tsValid, body)

	cases := []struct {
		name string
		ts   string
		sig  string
		want int
	}{
		{"valid signature", tsValid, sigValid, http.StatusOK},
		{"valid sha256 prefix", tsValid, "sha256=" + sigValid, http.StatusOK},
		{"missing headers", "", "", http.StatusUnauthorized},
		{"missing signature", tsValid, "", http.StatusUnauthorized},
		{"wrong signature", tsValid, "deadbeef", http.StatusUnauthorized},
		{"malformed timestamp", "not-a-number", sigValid, http.StatusUnauthorized},
		{"expired timestamp", tsExpired, signWebhook(secret, tsExpired, body), http.StatusUnauthorized},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/payment-provider", bytes.NewReader(body))
			if tc.ts != "" {
				req.Header.Set(HeaderWebhookTimestamp, tc.ts)
			}
			if tc.sig != "" {
				req.Header.Set(HeaderWebhookSignature, tc.sig)
			}
			rec := httptest.NewRecorder()
			okHandler.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("got status %d, want %d (body=%s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}
