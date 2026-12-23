package httpapi

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	// maxWebhookUnixSeconds is 9999-12-31T23:59:59Z, the upper calendar bound
	// that keeps second-based skew subtraction within int64.
	maxWebhookUnixSeconds = 253402300799
	webhookPath           = "/v1/webhooks/payment-provider"
	maxWebhookBodyBytes   = 64 * 1024
	signatureHeader       = "X-Payment-Provider-Signature"
	timestampHeader       = "X-Payment-Provider-Timestamp"
)

// WebhookVerifier verifies payment-provider HMAC signatures over raw request bodies.
type WebhookVerifier struct {
	secret    []byte
	tolerance time.Duration
	clock     func() time.Time
}

// NewWebhookVerifier creates a verifier with a non-empty shared secret and clock-skew limit.
func NewWebhookVerifier(secret []byte, tolerance time.Duration, clock func() time.Time) (*WebhookVerifier, error) {
	if len(secret) == 0 {
		return nil, fmt.Errorf("webhook secret is required")
	}
	if tolerance <= 0 {
		return nil, fmt.Errorf("webhook tolerance must be positive")
	}
	if clock == nil {
		clock = time.Now
	}
	return &WebhookVerifier{secret: secret, tolerance: tolerance, clock: clock}, nil
}

// Middleware verifies signed webhook requests before ogen decodes the body.
func (v *WebhookVerifier) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != webhookPath || r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBodyBytes+1))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "unable to read request body")
			return
		}
		_ = r.Body.Close()
		if len(body) > maxWebhookBodyBytes {
			writeJSONError(w, http.StatusBadRequest, "payload_too_large", "webhook body exceeds limit")
			return
		}
		if err := v.Verify(r.Header.Get(timestampHeader), r.Header.Get(signatureHeader), body); err != nil {
			writeJSONError(w, http.StatusUnauthorized, "invalid_webhook_signature", "webhook signature is invalid or stale")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(w, r)
	})
}

// Verify checks the timestamp window and HMAC-SHA256 signature.
func (v *WebhookVerifier) Verify(timestampHeaderValue, signatureHeaderValue string, body []byte) error {
	if strings.TrimSpace(timestampHeaderValue) == "" || strings.TrimSpace(signatureHeaderValue) == "" {
		return errors.New("missing signature headers")
	}
	unixSeconds, err := strconv.ParseInt(strings.TrimSpace(timestampHeaderValue), 10, 64)
	if err != nil || unixSeconds <= 0 {
		return errors.New("invalid timestamp header")
	}
	if unixSeconds > maxWebhookUnixSeconds {
		return errors.New("timestamp outside representable bounds")
	}
	now := v.clock().Unix()
	if now < 1 || now > maxWebhookUnixSeconds {
		return errors.New("clock outside representable bounds")
	}
	skew := unixSeconds - now
	if skew < 0 {
		skew = -skew
	}
	toleranceSeconds := int64(v.tolerance / time.Second)
	if v.tolerance%time.Second != 0 {
		toleranceSeconds++
	}
	if skew > toleranceSeconds {
		return errors.New("timestamp outside tolerance")
	}
	signatureValue := strings.TrimSpace(signatureHeaderValue)
	if !strings.HasPrefix(signatureValue, "v1=") {
		return errors.New("unsupported signature version")
	}
	provided, err := hex.DecodeString(strings.TrimPrefix(signatureValue, "v1="))
	if err != nil || len(provided) != sha256.Size {
		return errors.New("malformed signature")
	}
	mac := hmac.New(sha256.New, v.secret)
	mac.Write([]byte(timestampHeaderValue))
	mac.Write([]byte("."))
	mac.Write(body)
	expected := mac.Sum(nil)
	if !hmac.Equal(expected, provided) {
		return errors.New("signature mismatch")
	}
	return nil
}

func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": message,
		},
	})
}
