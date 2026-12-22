package http

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

const (
	bankSignatureHeader = "X-Bank-Signature"
	maxWebhookBodyBytes = 1 << 20
)

// NewWebhookSignatureMiddleware verifies HMAC-SHA256 over the exact raw request body
// before restoring the body for downstream decoding.
func NewWebhookSignatureMiddleware(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if secret == "" {
				writeWebhookError(w, http.StatusInternalServerError, "webhook secret not configured")
				return
			}
			body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBodyBytes+1))
			if err != nil {
				writeWebhookError(w, http.StatusBadRequest, "cannot read webhook body")
				return
			}
			if len(body) > maxWebhookBodyBytes {
				writeWebhookError(w, http.StatusRequestEntityTooLarge, "webhook body too large")
				return
			}
			if !validBankSignature(secret, body, r.Header.Get(bankSignatureHeader)) {
				writeWebhookError(w, http.StatusUnauthorized, "invalid webhook signature")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			next.ServeHTTP(w, r)
		})
	}
}

func validBankSignature(secret string, body []byte, signatureHeader string) bool {
	signature := strings.TrimSpace(signatureHeader)
	signature = strings.TrimPrefix(signature, "sha256=")
	provided, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	expected := mac.Sum(nil)
	return subtle.ConstantTimeCompare(expected, provided) == 1
}

func writeWebhookError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
