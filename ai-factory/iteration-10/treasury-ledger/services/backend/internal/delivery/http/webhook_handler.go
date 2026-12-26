package httpdelivery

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

	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public"
	cmdv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
)

const (
	HeaderProviderSignature = "X-Provider-Signature"
	HeaderProviderTimestamp = "X-Provider-Timestamp"
	maxWebhookBodyBytes     = 1 << 20 // 1 MiB
	maxWebhookSkew          = 5 * time.Minute
)

type WebhookHandler struct {
	cmdBus *command.Bus
	secret []byte
	now    func() time.Time
}

func NewWebhookHandler(cmdBus *command.Bus, secret []byte) *WebhookHandler {
	return &WebhookHandler{
		cmdBus: cmdBus,
		secret: append([]byte(nil), secret...),
		now:    func() time.Time { return time.Now().UTC() },
	}
}

type providerWebhookPayload struct {
	Event             string `json:"event"` // "transfer.settled" | "transfer.failed"
	TransferID        string `json:"transfer_id"`
	ProviderReference string `json:"provider_reference"`
	SettlementRail    string `json:"settlement_rail"`
	SettlementBatchID string `json:"settlement_batch_id"`
	Reason            string `json:"reason"`
	OccurredAt        string `json:"occurred_at"`
}

func (w *WebhookHandler) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(rw, http.StatusMethodNotAllowed, errorResponse("method_not_allowed", "method not allowed"))
		return
	}

	tsHeader := strings.TrimSpace(r.Header.Get(HeaderProviderTimestamp))
	sigHeader := strings.TrimSpace(r.Header.Get(HeaderProviderSignature))
	if tsHeader == "" || sigHeader == "" {
		writeJSON(rw, http.StatusUnauthorized, errorResponse("unauthorized", "invalid webhook signature"))
		return
	}

	unixSec, err := strconv.ParseInt(tsHeader, 10, 64)
	if err != nil {
		writeJSON(rw, http.StatusUnauthorized, errorResponse("unauthorized", "invalid webhook signature"))
		return
	}
	ts := time.Unix(unixSec, 0).UTC()
	diff := w.now().Sub(ts)
	if diff < 0 {
		diff = -diff
	}
	if diff > maxWebhookSkew {
		writeJSON(rw, http.StatusUnauthorized, errorResponse("unauthorized", "invalid webhook signature"))
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBodyBytes+1))
	if err != nil || len(body) > maxWebhookBodyBytes {
		writeJSON(rw, http.StatusBadRequest, errorResponse("invalid_request", "invalid webhook payload"))
		return
	}

	if !verifyHMAC(w.secret, tsHeader, body, sigHeader) {
		writeJSON(rw, http.StatusUnauthorized, errorResponse("unauthorized", "invalid webhook signature"))
		return
	}

	var payload providerWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		writeJSON(rw, http.StatusBadRequest, errorResponse("invalid_request", "invalid webhook payload"))
		return
	}

	occurredAt := w.now()
	if strings.TrimSpace(payload.OccurredAt) != "" {
		parsed, err := time.Parse(time.RFC3339, payload.OccurredAt)
		if err != nil {
			writeJSON(rw, http.StatusBadRequest, errorResponse("invalid_request", "invalid webhook payload"))
			return
		}
		occurredAt = parsed.UTC()
	}

	if strings.TrimSpace(payload.TransferID) == "" {
		writeJSON(rw, http.StatusBadRequest, errorResponse("invalid_request", "invalid webhook payload"))
		return
	}

	switch payload.Event {
	case "transfer.settled":
		err = w.cmdBus.Dispatch(r.Context(), cmdv1.RecordProviderSettlement{
			TransferID:        payload.TransferID,
			ProviderReference: payload.ProviderReference,
			SettlementRail:    payload.SettlementRail,
			SettlementBatchID: payload.SettlementBatchID,
			SettledAt:         occurredAt,
		})
	case "transfer.failed":
		err = w.cmdBus.Dispatch(r.Context(), cmdv1.RecordProviderFailure{
			TransferID: payload.TransferID,
			Reason:     payload.Reason,
			FailedAt:   occurredAt,
		})
	default:
		writeJSON(rw, http.StatusBadRequest, errorResponse("invalid_request", "invalid webhook payload"))
		return
	}

	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidTransferInput):
			writeJSON(rw, http.StatusBadRequest, errorResponse("invalid_request", "invalid webhook payload"))
		case errors.Is(err, public.ErrTransferNotFound):
			writeJSON(rw, http.StatusNotFound, errorResponse("not_found", "transfer not found"))
		case errors.Is(err, public.ErrInvalidTransferState):
			writeJSON(rw, http.StatusConflict, errorResponse("conflict", "invalid transfer state transition"))
		default:
			writeJSON(rw, http.StatusInternalServerError, errorResponse("internal_error", "internal server error"))
		}
		return
	}

	writeJSON(rw, http.StatusOK, map[string]string{"status": "accepted"})
}

func verifyHMAC(secret []byte, timestamp string, body []byte, sigHex string) bool {
	if len(secret) == 0 || !strings.HasPrefix(sigHex, "sha256=") {
		return false
	}
	sigHex = strings.TrimPrefix(sigHex, "sha256=")
	gotSig, err := hex.DecodeString(sigHex)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	expected := mac.Sum(nil)
	return hmac.Equal(gotSig, expected)
}

func writeJSON(rw http.ResponseWriter, status int, body any) {
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(status)
	_ = json.NewEncoder(rw).Encode(body)
}
