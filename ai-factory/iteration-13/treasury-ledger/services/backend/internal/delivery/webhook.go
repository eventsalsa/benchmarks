package delivery

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/command"

	transferspublic "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	transferscommandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
)

const (
	// HeaderSignatureTimestamp carries the Unix epoch seconds timestamp of the webhook signature.
	HeaderSignatureTimestamp = "X-Signature-Timestamp"
	// HeaderSignatureSHA256 carries the hex-encoded HMAC-SHA256 signature over "<timestamp>.<raw_body>".
	HeaderSignatureSHA256 = "X-Signature-SHA256"
	maxWebhookBodyBytes   = 1 << 20
)

// WebhookHandler verifies HMAC-SHA256 payment-provider callbacks over raw bytes
// before decoding JSON or dispatching commands.
type WebhookHandler struct {
	secret     []byte
	skewWindow time.Duration
	now        func() time.Time
	cmdBus     *command.Bus
}

// NewWebhookHandler constructs a WebhookHandler.
func NewWebhookHandler(secret []byte, skewWindow time.Duration, cmdBus *command.Bus) (*WebhookHandler, error) {
	if len(secret) == 0 {
		return nil, errors.New("webhook secret must not be empty")
	}
	if cmdBus == nil {
		return nil, errors.New("webhook cmdBus must not be nil")
	}
	if skewWindow <= 0 {
		skewWindow = 5 * time.Minute
	}
	return &WebhookHandler{
		secret:     append([]byte(nil), secret...),
		skewWindow: skewWindow,
		now:        time.Now,
		cmdBus:     cmdBus,
	}, nil
}

// WithClock overrides the clock used for timestamp skew checks (for tests).
func (h *WebhookHandler) WithClock(now func() time.Time) {
	if now != nil {
		h.now = now
	}
}

type settlementWebhookPayload struct {
	TransferID  string    `json:"transfer_id"`
	Status      string    `json:"status"`
	AmountMinor int64     `json:"amount_minor"`
	Currency    string    `json:"currency"`
	ProviderRef string    `json:"provider_ref"`
	Reason      string    `json:"reason,omitempty"`
	OccurredAt  time.Time `json:"occurred_at"`
}

// ServeHTTP verifies the HMAC-SHA256 signature and timestamp skew BEFORE decoding
// or dispatching SettleTransfer / FailTransfer.
func (h *WebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	tsHeader := strings.TrimSpace(r.Header.Get(HeaderSignatureTimestamp))
	sigHeader := strings.TrimSpace(r.Header.Get(HeaderSignatureSHA256))
	if tsHeader == "" || sigHeader == "" {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	tsSec, err := strconv.ParseInt(tsHeader, 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	signedAt := time.Unix(tsSec, 0).UTC()
	diff := h.now().UTC().Sub(signedAt)
	if diff < 0 {
		diff = -diff
	}
	if diff > h.skewWindow {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBodyBytes+1))
	if err != nil || len(rawBody) > maxWebhookBodyBytes {
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}

	sigHex := strings.TrimPrefix(sigHeader, "sha256=")
	providedMAC, err := hex.DecodeString(sigHex)
	if err != nil || len(providedMAC) != sha256.Size {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	expectedMAC := ComputeWebhookMAC(h.secret, tsHeader, rawBody)
	if !hmac.Equal(providedMAC, expectedMAC) {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	// Only after signature verification succeeds do we decode or dispatch commands.
	var payload settlementWebhookPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}
	occurredAt := payload.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = h.now().UTC()
	}

	switch strings.ToLower(strings.TrimSpace(payload.Status)) {
	case "settled":
		cmd := &transferscommandsv1.SettleTransfer{
			TransferId:  payload.TransferID,
			AmountMinor: payload.AmountMinor,
			Currency:    payload.Currency,
			ProviderRef: payload.ProviderRef,
			SettledAt:   timestamppb.New(occurredAt.UTC()),
		}
		if err := h.cmdBus.Dispatch(r.Context(), cmd); err != nil {
			h.writeCommandError(w, err)
			return
		}
	case "failed":
		cmd := &transferscommandsv1.FailTransfer{
			TransferId: payload.TransferID,
			Reason:     payload.Reason,
			FailedAt:   timestamppb.New(occurredAt.UTC()),
		}
		if err := h.cmdBus.Dispatch(r.Context(), cmd); err != nil {
			h.writeCommandError(w, err)
			return
		}
	default:
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_, _ = w.Write([]byte(`{"status":"accepted"}`))
}

func (h *WebhookHandler) writeCommandError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, transferspublic.ErrTransferNotFound):
		writeJSONError(w, http.StatusNotFound, "transfer not found")
	case errors.Is(err, transferspublic.ErrAmountOrCurrencyMismatch):
		writeJSONError(w, http.StatusConflict, "amount or currency mismatch")
	case errors.Is(err, transferspublic.ErrTransferNotSettleable):
		writeJSONError(w, http.StatusConflict, "transfer not settleable")
	case errors.Is(err, transferspublic.ErrTransferAlreadyFinalized):
		writeJSONError(w, http.StatusConflict, "transfer already finalized")
	case errors.Is(err, transferspublic.ErrInvalidTransferRequest), command.IsRejected(err):
		writeJSONError(w, http.StatusBadRequest, "invalid request")
	default:
		writeJSONError(w, http.StatusInternalServerError, "internal error")
	}
}

// ComputeWebhookMAC calculates HMAC-SHA256(secret, "<timestamp>.<rawBody>").
func ComputeWebhookMAC(secret []byte, timestamp string, rawBody []byte) []byte {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(timestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(rawBody)
	return mac.Sum(nil)
}
