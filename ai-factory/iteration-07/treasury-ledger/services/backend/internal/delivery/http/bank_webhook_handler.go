package deliveryhttp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/public/commands"
)

const webhookMaxSkew = 5 * time.Minute

// BankWebhookHandler validates and dispatches signed BankWebhook callbacks.
type BankWebhookHandler struct {
	commands *command.Bus
	secret   []byte
}

// NewBankWebhookHandler constructs the inbound BankWebhook ACL handler.
func NewBankWebhookHandler(commands *command.Bus, secret []byte) *BankWebhookHandler {
	return &BankWebhookHandler{commands: commands, secret: secret}
}

// Handle verifies HMAC-SHA256 and timestamp freshness before dispatching RecordBankWebhook.
func (h *BankWebhookHandler) Handle(w http.ResponseWriter, r *http.Request) {
	payload, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if !verifyBankSignature(h.secret, payload, r.Header.Get("X-Bank-Signature")) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid signature"})
		return
	}
	if !verifyBankTimestamp(r.Header.Get("X-Bank-Timestamp"), time.Now().UTC()) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "stale timestamp"})
		return
	}

	var cmd commands.RecordBankWebhook
	if err := json.Unmarshal(payload, &cmd); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid webhook payload"})
		return
	}
	if err := h.commands.Dispatch(r.Context(), cmd); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func verifyBankSignature(secret, payload []byte, header string) bool {
	if !strings.HasPrefix(header, "sha256=") {
		return false
	}
	provided, err := hex.DecodeString(strings.TrimPrefix(header, "sha256="))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	return hmac.Equal(provided, mac.Sum(nil))
}

func verifyBankTimestamp(header string, now time.Time) bool {
	timestamp, err := time.Parse(time.RFC3339, strings.TrimSpace(header))
	if err != nil {
		return false
	}
	skew := now.Sub(timestamp)
	if skew < 0 {
		skew = -skew
	}
	return skew <= webhookMaxSkew
}
