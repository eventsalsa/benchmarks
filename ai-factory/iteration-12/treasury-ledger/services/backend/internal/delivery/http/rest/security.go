package rest

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/example/treasury-ledger/services/backend/internal/delivery/http/rest/oapi"
)

const (
	// HeaderWebhookSignature carries the hex-encoded HMAC-SHA256 digest.
	HeaderWebhookSignature = "X-Signature"
	// HeaderWebhookTimestamp carries the Unix epoch seconds of the callback.
	HeaderWebhookTimestamp = "X-Timestamp"

	webhookMaxSkew = 5 * time.Minute
)

var errUnauthorized = errors.New("unauthorized")

type rawWebhookKey struct{}

// SecurityHandler enforces bearer token authentication on operator REST endpoints.
type SecurityHandler struct {
	expectedToken []byte
}

// NewSecurityHandler creates a fail-closed BearerAuth SecurityHandler.
func NewSecurityHandler(token string) *SecurityHandler {
	return &SecurityHandler{expectedToken: []byte(token)}
}

// HandleBearerAuth checks the presented bearer token in constant time.
func (s *SecurityHandler) HandleBearerAuth(ctx context.Context, _ oapi.OperationName, t oapi.BearerAuth) (context.Context, error) {
	if len(s.expectedToken) == 0 || subtle.ConstantTimeCompare([]byte(t.Token), s.expectedToken) != 1 {
		return nil, errUnauthorized
	}
	return ctx, nil
}

// WebhookVerifier authenticates payment-provider webhook callbacks using
// HMAC-SHA256 over "<timestamp>.<raw_body>" within a 5-minute replay window.
type WebhookVerifier struct {
	secret []byte
	now    func() time.Time
}

// NewWebhookVerifier creates a WebhookVerifier.
func NewWebhookVerifier(secret string) *WebhookVerifier {
	return &WebhookVerifier{
		secret: []byte(secret),
		now:    time.Now,
	}
}

// VerifyMiddleware validates the HMAC signature and timestamp on the webhook route
// before ogen decodes the body or any command is dispatched.
func (v *WebhookVerifier) VerifyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/webhooks/payment-provider" {
			next.ServeHTTP(w, r)
			return
		}
		if len(v.secret) == 0 {
			writeUnauthorized(w)
			return
		}
		sigHex := strings.TrimSpace(r.Header.Get(HeaderWebhookSignature))
		tsRaw := strings.TrimSpace(r.Header.Get(HeaderWebhookTimestamp))
		if sigHex == "" || tsRaw == "" {
			writeUnauthorized(w)
			return
		}
		tsSec, err := strconv.ParseInt(tsRaw, 10, 64)
		if err != nil {
			writeUnauthorized(w)
			return
		}
		ts := time.Unix(tsSec, 0)
		diff := v.now().Sub(ts)
		if diff < 0 {
			diff = -diff
		}
		if diff > webhookMaxSkew {
			writeUnauthorized(w)
			return
		}

		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			writeUnauthorized(w)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))

		mac := hmac.New(sha256.New, v.secret)
		mac.Write([]byte(tsRaw))
		mac.Write([]byte("."))
		mac.Write(body)
		expected := mac.Sum(nil)

		got, err := hex.DecodeString(strings.TrimPrefix(sigHex, "sha256="))
		if err != nil || !hmac.Equal(got, expected) {
			writeUnauthorized(w)
			return
		}

		ctx := context.WithValue(r.Context(), rawWebhookKey{}, true)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func isWebhookVerified(ctx context.Context) bool {
	ok, _ := ctx.Value(rawWebhookKey{}).(bool)
	return ok
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
}
