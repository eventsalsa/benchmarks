package delivery

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/command"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	cmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
)

const (
	// WebhookPath is the payment-provider settlement callback ingress route.
	WebhookPath = "/v1/webhooks/payment-provider/settlement"

	webhookTimestampHeader = "X-Signature-Timestamp"
	webhookSignatureHeader = "X-Signature"
	webhookMaxBodyBytes    = 1 << 20 // 1 MiB
	webhookMaxClockSkew    = 5 * time.Minute
)

// SettlementWebhookHandler verifies HMAC-SHA256 webhook signatures fail-closed before dispatch.
type SettlementWebhookHandler struct {
	secret []byte
	cmdBus *command.Bus
	logger *slog.Logger
	now    func() time.Time
}

// NewSettlementWebhookHandler constructs a SettlementWebhookHandler.
func NewSettlementWebhookHandler(secret string, cmdBus *command.Bus, logger *slog.Logger) (*SettlementWebhookHandler, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("delivery webhook: PAYMENT_WEBHOOK_SECRET must not be empty")
	}
	if cmdBus == nil {
		return nil, errors.New("delivery webhook: cmdBus must not be nil")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &SettlementWebhookHandler{
		secret: []byte(secret),
		cmdBus: cmdBus,
		logger: logger,
		now:    func() time.Time { return time.Now().UTC() },
	}, nil
}

type webhookSettlementPayload struct {
	TransferID  string    `json:"transfer_id"`
	Outcome     string    `json:"outcome"`
	AmountMinor int64     `json:"amount_minor"`
	Currency    string    `json:"currency"`
	ProviderRef string    `json:"provider_ref"`
	ReasonCode  string    `json:"reason_code"`
	OccurredAt  time.Time `json:"occurred_at"`
}

// ServeHTTP verifies timestamp skew + HMAC-SHA256 over "<timestamp>.<raw_body>" prior to JSON decode.
func (h *SettlementWebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tsStr := strings.TrimSpace(r.Header.Get(webhookTimestampHeader))
	sigHeader := strings.TrimSpace(r.Header.Get(webhookSignatureHeader))
	if tsStr == "" || !strings.HasPrefix(sigHeader, "sha256=") {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}

	tsUnix, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	now := h.now()
	skew := now.Sub(time.Unix(tsUnix, 0).UTC())
	if skew < -webhookMaxClockSkew || skew > webhookMaxClockSkew {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}

	providedSig, err := hex.DecodeString(strings.TrimPrefix(sigHeader, "sha256="))
	if err != nil || len(providedSig) != sha256.Size {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}

	limited := http.MaxBytesReader(w, r.Body, webhookMaxBodyBytes)
	rawBody, err := io.ReadAll(limited)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "request body too large")
			return
		}
		writeJSONError(w, http.StatusBadRequest, "invalid_request", "invalid request")
		return
	}

	mac := hmac.New(sha256.New, h.secret)
	_, _ = mac.Write([]byte(tsStr))
	_, _ = mac.Write([]byte{'.'})
	_, _ = mac.Write(rawBody)
	expectedSig := mac.Sum(nil)
	if !hmac.Equal(providedSig, expectedSig) {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}

	var payload webhookSettlementPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_request", "invalid request")
		return
	}

	var outcome cmdsv1.SettlementOutcome
	switch strings.ToLower(strings.TrimSpace(payload.Outcome)) {
	case "settled":
		outcome = cmdsv1.SettlementOutcome_SETTLEMENT_OUTCOME_SETTLED
	case "failed":
		outcome = cmdsv1.SettlementOutcome_SETTLEMENT_OUTCOME_FAILED
	default:
		writeJSONError(w, http.StatusBadRequest, "invalid_request", "invalid request")
		return
	}
	occurredAt := payload.OccurredAt.UTC()
	if occurredAt.IsZero() {
		occurredAt = now
	}

	cmd := &cmdsv1.RecordSettlementCallback{
		TransferId:  payload.TransferID,
		Outcome:     outcome,
		AmountMinor: payload.AmountMinor,
		Currency:    payload.Currency,
		ProviderRef: payload.ProviderRef,
		ReasonCode:  payload.ReasonCode,
		OccurredAt:  timestamppb.New(occurredAt),
	}
	if err := h.cmdBus.Dispatch(r.Context(), cmd); err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidRequest):
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "invalid request")
		case errors.Is(err, public.ErrNotFound):
			writeJSONError(w, http.StatusNotFound, "not_found", "transfer not found")
		case errors.Is(err, public.ErrConflict):
			writeJSONError(w, http.StatusConflict, "conflict", "settlement conflict")
		default:
			h.logger.Error("settlement webhook failed", "error", err)
			writeJSONError(w, http.StatusInternalServerError, "internal_error", "internal server error")
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "accepted"})
}
