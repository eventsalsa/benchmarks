package rest

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"eventsalsa.dev/cqrs/command"

	transferspub "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	transfercmd "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
)

const (
	maxWebhookBodyBytes = 1 << 20 // 1 MiB
	signatureHeader     = "X-Webhook-Signature"
)

type settlementCallbackPayload struct {
	TransferID        string `json:"transfer_id"`
	ProviderReference string `json:"provider_reference"`
	Outcome           string `json:"outcome"`
	Reason            string `json:"reason"`
}

// NewSettlementWebhookHandler returns an HTTP handler verifying HMAC-SHA256 signatures
// over raw request bytes before decoding and dispatching RecordSettlementCallback.
func NewSettlementWebhookHandler(cmdBus *command.Bus, secret string) http.Handler {
	secretBytes := []byte(secret)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if len(secretBytes) == 0 {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBodyBytes+1))
		if err != nil || len(rawBody) > maxWebhookBodyBytes {
			writeJSONError(w, http.StatusBadRequest, "invalid request")
			return
		}

		sigHex := strings.TrimSpace(r.Header.Get(signatureHeader))
		sigHex = strings.TrimPrefix(sigHex, "sha256=")
		if sigHex == "" {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		presentedSig, err := hex.DecodeString(sigHex)
		if err != nil {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		mac := hmac.New(sha256.New, secretBytes)
		_, _ = mac.Write(rawBody)
		expectedSig := mac.Sum(nil)
		if !hmac.Equal(presentedSig, expectedSig) {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		var body settlementCallbackPayload
		if err := json.Unmarshal(rawBody, &body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid request")
			return
		}

		err = cmdBus.Dispatch(r.Context(), &transfercmd.RecordSettlementCallback{
			TransferId:        body.TransferID,
			ProviderReference: body.ProviderReference,
			Outcome:           body.Outcome,
			Reason:            body.Reason,
		})
		if err != nil {
			switch {
			case errors.Is(err, transferspub.ErrTransferNotFound):
				writeJSONError(w, http.StatusNotFound, "transfer not found")
			case errors.Is(err, transferspub.ErrTransferAlreadyFailed):
				writeJSONError(w, http.StatusConflict, "transfer already failed")
			case command.IsRejected(err):
				writeJSONError(w, http.StatusBadRequest, "request rejected")
			default:
				writeJSONError(w, http.StatusInternalServerError, "internal error")
			}
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"status":"accepted"}` + "\n"))
	})
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
