//go:build integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestNotificationFailureIsolationAndPoison(t *testing.T) {
	env := startTestEnv(t, nil)
	env.notifier.setStatus(http.StatusInternalServerError)

	status, created, body := env.createTransfer(customerAToken, 4200)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, body = env.postWebhook(created.TransferID, "evt-settled", "transfer.settled", "prov-ref", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("settled webhook status = %d body=%s", status, body)
	}

	waitFor(t, 15*time.Second, "ledger posting despite notification failure", func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, created.TransferID)
		return code == http.StatusOK
	})
	var poisonCount int
	waitFor(t, 20*time.Second, "notification poison message", func() bool {
		if err := env.pool.QueryRow(env.ctx, `
			SELECT COUNT(*) FROM messaging.messages_treasury_poison_v1
		`).Scan(&poisonCount); err != nil {
			return false
		}
		return poisonCount >= 1
	})
	if poisonCount != 1 {
		t.Fatalf("poison message count = %d, want 1", poisonCount)
	}
	if got := len(env.notifier.notificationsSnapshot()); got != 5 {
		t.Fatalf("notification attempts = %d, want exactly 5", got)
	}
	for _, call := range env.notifier.notificationsSnapshot() {
		if got := call.Headers.Get("Idempotency-Key"); got != created.TransferID {
			t.Fatalf("retry idempotency key = %q", got)
		}
		ensureNoPlaintext(t, call.Body, "000123456789", "987654321000", "Alice Example", "Bob Example", "021000021")
	}
	var (
		poisonPayload  []byte
		poisonMetadata []byte
		poisonUUID     string
	)
	if err := env.pool.QueryRow(env.ctx, `
		SELECT payload, metadata, "uuid" FROM messaging.messages_treasury_poison_v1 ORDER BY "offset" DESC LIMIT 1
	`).Scan(&poisonPayload, &poisonMetadata, &poisonUUID); err != nil {
		t.Fatalf("select poison message: %v", err)
	}
	if len(poisonPayload) != 0 {
		t.Fatalf("poison dead-letter payload must be empty, got %d bytes", len(poisonPayload))
	}
	if poisonUUID == "" {
		t.Fatal("poison dead-letter message lost its identifier")
	}
	var metadata map[string]string
	if err := json.Unmarshal(poisonMetadata, &metadata); err != nil {
		t.Fatalf("decode poison metadata: %v", err)
	}
	assertPoisonMetadata(t, metadata, created.TransferID)
	metadataBytes, err := json.Marshal(metadata)
	if err != nil {
		t.Fatalf("marshal poison metadata: %v", err)
	}
	ensureNoPlaintext(t, metadataBytes, "000123456789", "987654321000", "Alice Example", "Bob Example", "021000021")
}
