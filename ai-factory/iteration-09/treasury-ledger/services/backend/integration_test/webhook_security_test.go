//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"eventsalsa.dev/cqrs/command"
	"example.com/treasury-ledger/internal/bootstrap"
	transferscommands "example.com/treasury-ledger/internal/component/transfers/public/commands/v1"
)

func TestWebhookSecurityAndNoops(t *testing.T) {
	env := startTestEnv(t, nil)
	status, created, body := env.createTransfer(customerAToken, 2500)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	transferID := created.TransferID
	occurredAt := time.Now().UTC().Truncate(time.Second)

	validPayload, err := json.Marshal(map[string]any{
		"id":          "evt-1",
		"type":        "transfer.processing",
		"occurred_at": occurredAt.Format(time.RFC3339),
		"data": map[string]any{
			"transfer_id":        transferID,
			"provider_reference": "prov-ref",
		},
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	nowString := strconv.FormatInt(time.Now().Unix(), 10)
	staleString := strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10)
	futureString := strconv.FormatInt(time.Now().Add(10*time.Minute).Unix(), 10)

	status, body = env.postRawWebhook(validPayload, "", "")
	if status != http.StatusUnauthorized {
		t.Fatalf("missing headers status = %d body=%s", status, body)
	}
	status, body = env.postRawWebhook(validPayload, nowString, "v1=deadbeef")
	if status != http.StatusUnauthorized {
		t.Fatalf("malformed signature status = %d body=%s", status, body)
	}
	status, body = env.postRawWebhook(validPayload, nowString, "v2=00")
	if status != http.StatusUnauthorized {
		t.Fatalf("unsupported signature version status = %d body=%s", status, body)
	}
	status, body = env.postRawWebhook(validPayload, nowString, signatureFor("wrong-webhook-secret", nowString, validPayload))
	if status != http.StatusUnauthorized {
		t.Fatalf("wrong secret signature status = %d body=%s", status, body)
	}
	extremeTimestamp := strconv.FormatInt(math.MaxInt64, 10)
	status, body = env.postRawWebhook(validPayload, extremeTimestamp, signatureFor(webhookSecret, extremeTimestamp, validPayload))
	if status != http.StatusUnauthorized {
		t.Fatalf("extreme timestamp status = %d body=%s", status, body)
	}
	status, body = env.postRawWebhook(validPayload, "not-a-timestamp", "v1=00")
	if status != http.StatusUnauthorized {
		t.Fatalf("invalid timestamp header status = %d body=%s", status, body)
	}
	status, body = env.postWebhookPayload(validPayload, staleString)
	if status != http.StatusUnauthorized {
		t.Fatalf("stale webhook status = %d body=%s", status, body)
	}
	status, body = env.postWebhookPayload(validPayload, futureString)
	if status != http.StatusUnauthorized {
		t.Fatalf("future webhook status = %d body=%s", status, body)
	}
	status, body = env.postWebhookPayload([]byte("{not-json"), nowString)
	if status != http.StatusBadRequest {
		t.Fatalf("malformed JSON status = %d body=%s", status, body)
	}
	unsupportedPayload, _ := json.Marshal(map[string]any{
		"id":          "evt-unsupported",
		"type":        "transfer.cancelled",
		"occurred_at": occurredAt.Format(time.RFC3339),
		"data":        map[string]any{"transfer_id": transferID, "provider_reference": "prov-ref"},
	})
	status, body = env.postWebhookPayload(unsupportedPayload, nowString)
	if status != http.StatusBadRequest {
		t.Fatalf("unsupported event type status = %d body=%s", status, body)
	}
	zeroTimePayload, _ := json.Marshal(map[string]any{
		"id":          "evt-zero",
		"type":        "transfer.processing",
		"occurred_at": "0001-01-01T00:00:00Z",
		"data":        map[string]any{"transfer_id": transferID, "provider_reference": "prov-ref"},
	})
	status, body = env.postWebhookPayload(zeroTimePayload, nowString)
	if status != http.StatusBadRequest {
		t.Fatalf("zero timestamp status = %d body=%s", status, body)
	}
	for _, tc := range []struct {
		name       string
		occurredAt string
	}{
		{name: "unix epoch timestamp", occurredAt: "1970-01-01T00:00:00Z"},
		{name: "pre-epoch timestamp", occurredAt: "1969-12-31T23:59:59Z"},
	} {
		payload, _ := json.Marshal(map[string]any{
			"id":          "evt-nonpositive-" + tc.name,
			"type":        "transfer.processing",
			"occurred_at": tc.occurredAt,
			"data":        map[string]any{"transfer_id": transferID, "provider_reference": "prov-ref"},
		})
		status, body = env.postWebhookPayload(payload, nowString)
		if status != http.StatusBadRequest {
			t.Fatalf("%s status = %d body=%s", tc.name, status, body)
		}
		if got := decodeError(body).Error.Code; got != "invalid_webhook_payload" {
			t.Fatalf("%s error code = %q body=%s", tc.name, got, body)
		}
	}
	whitespaceIDPayload, _ := json.Marshal(map[string]any{
		"id":          "   ",
		"type":        "transfer.processing",
		"occurred_at": occurredAt.Format(time.RFC3339),
		"data":        map[string]any{"transfer_id": transferID, "provider_reference": "prov-ref"},
	})
	status, body = env.postWebhookPayload(whitespaceIDPayload, nowString)
	if status != http.StatusBadRequest {
		t.Fatalf("whitespace callback id status = %d body=%s", status, body)
	}
	if got := decodeError(body).Error.Code; got != "invalid_webhook_payload" {
		t.Fatalf("whitespace callback id error code = %q body=%s", got, body)
	}
	missingIDPayload, _ := json.Marshal(map[string]any{
		"type":        "transfer.processing",
		"occurred_at": occurredAt.Format(time.RFC3339),
		"data":        map[string]any{"transfer_id": transferID, "provider_reference": "prov-ref"},
	})
	status, body = env.postWebhookPayload(missingIDPayload, nowString)
	if status != http.StatusBadRequest {
		t.Fatalf("missing callback id status = %d body=%s", status, body)
	}
	unknownPayload, _ := json.Marshal(map[string]any{
		"id":          "evt-unknown",
		"type":        "transfer.processing",
		"occurred_at": occurredAt.Format(time.RFC3339),
		"data":        map[string]any{"transfer_id": "33333333-3333-4333-8333-333333333333", "provider_reference": "prov-ref"},
	})
	status, body = env.postWebhookPayload(unknownPayload, nowString)
	if status != http.StatusNotFound {
		t.Fatalf("unknown transfer webhook status = %d body=%s", status, body)
	}

	status, body = env.postWebhook(transferID, "evt-no-ref", "transfer.processing", "", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusBadRequest {
		t.Fatalf("missing provider reference status = %d body=%s", status, body)
	}
	status, body = env.postWebhook(transferID, "evt-no-code", "transfer.failed", "prov-ref", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusBadRequest {
		t.Fatalf("missing failure code status = %d body=%s", status, body)
	}

	status, body = env.postWebhook(transferID, "evt-processing", "transfer.processing", "prov-ref", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("processing webhook status = %d body=%s", status, body)
	}
	status, body = env.postWebhook(transferID, "evt-processing-dup", "transfer.processing", "prov-ref", "", occurredAt.Add(time.Second), validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("duplicate processing webhook status = %d body=%s", status, body)
	}
	waitFor(t, 10*time.Second, "processing summary", func() bool {
		code, summary, _ := env.getTransfer(customerAToken, transferID)
		return code == http.StatusOK && summary.Status == "processing"
	})

	status, body = env.postWebhook(transferID, "evt-settled", "transfer.settled", "prov-ref", "", occurredAt.Add(2*time.Minute), validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("settled webhook status = %d body=%s", status, body)
	}
	waitFor(t, 15*time.Second, "settled summary", func() bool {
		code, summary, _ := env.getTransfer(customerAToken, transferID)
		return code == http.StatusOK && summary.Status == "settled"
	})
	waitFor(t, 15*time.Second, "ledger posting", func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, transferID)
		return code == http.StatusOK
	})
	waitFor(t, 15*time.Second, "customer notification", func() bool {
		return len(env.notifier.notificationsSnapshot()) == 1
	})

	// Conflicting terminal callbacks are acknowledged as no-ops.
	for _, tc := range []struct {
		id         string
		eventType  string
		failure    string
		occurredAt time.Time
	}{
		{id: "evt-stale-processing", eventType: "transfer.processing", occurredAt: occurredAt.Add(3 * time.Minute)},
		{id: "evt-conflict-failed", eventType: "transfer.failed", failure: "AC01", occurredAt: occurredAt.Add(4 * time.Minute)},
		{id: "evt-dup-settled", eventType: "transfer.settled", occurredAt: occurredAt.Add(5 * time.Minute)},
	} {
		status, body = env.postWebhook(transferID, tc.id, tc.eventType, "prov-ref", tc.failure, tc.occurredAt, validSigner(webhookSecret))
		if status != http.StatusOK {
			t.Fatalf("terminal callback %s status = %d body=%s", tc.id, status, body)
		}
	}
	time.Sleep(250 * time.Millisecond)

	_, summary, _ := env.getTransfer(customerAToken, transferID)
	if summary.Status != "settled" || summary.FailureCode != nil {
		t.Fatalf("terminal state changed after conflicting callbacks: %+v", summary)
	}
	var eventCount int
	if err := env.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM transfers.events WHERE stream_id = $1`, transferID).Scan(&eventCount); err != nil {
		t.Fatalf("count transfer events: %v", err)
	}
	if eventCount != 3 {
		t.Fatalf("transfer event count = %d, want 3", eventCount)
	}
	if got := len(env.notifier.notificationsSnapshot()); got != 1 {
		t.Fatalf("notification count = %d, want 1", got)
	}
	var postingCount int
	if err := env.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM ledger.ledger_postings WHERE transfer_id = $1`, transferID).Scan(&postingCount); err != nil {
		t.Fatalf("count postings: %v", err)
	}
	if postingCount != 1 {
		t.Fatalf("posting count = %d, want 1", postingCount)
	}
}

func TestFailedTransferTerminalNoop(t *testing.T) {
	env := startTestEnv(t, nil)
	status, created, body := env.createTransfer(customerAToken, 3000)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, body = env.postWebhook(created.TransferID, "evt-failed", "transfer.failed", "prov-ref-fail", "AC01", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("failed webhook status = %d body=%s", status, body)
	}
	waitFor(t, 10*time.Second, "failed summary", func() bool {
		code, summary, _ := env.getTransfer(customerAToken, created.TransferID)
		return code == http.StatusOK && summary.Status == "failed" && summary.FailureCode != nil && *summary.FailureCode == "AC01"
	})

	status, body = env.postWebhook(created.TransferID, "evt-late-settled", "transfer.settled", "prov-ref-fail", "", occurredAt.Add(time.Minute), validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("late settled webhook status = %d body=%s", status, body)
	}
	time.Sleep(300 * time.Millisecond)

	_, summary, _ := env.getTransfer(customerAToken, created.TransferID)
	if summary.Status != "failed" || summary.SettledAt != nil {
		t.Fatalf("failed transfer changed after stale settled callback: %+v", summary)
	}
	if got := len(env.notifier.notificationsSnapshot()); got != 0 {
		t.Fatalf("notifications for failed transfer = %d, want 0", got)
	}
	code, _, _ := env.getLedgerPosting(ledgerToken, created.TransferID)
	if code != http.StatusNotFound {
		t.Fatalf("posting for failed transfer status = %d, want 404", code)
	}
}

func TestWebhookWhitespaceProviderReferenceRejectedAtEdge(t *testing.T) {
	var dispatched atomic.Int32
	env := startTestEnv(t, func(hooks *bootstrap.Hooks, _ *bootstrap.Config) {
		hooks.CommandMiddlewares = append(hooks.CommandMiddlewares, func(next command.UntypedFunc) command.UntypedFunc {
			return func(ctx context.Context, cmd any) error {
				if _, ok := cmd.(transferscommands.RecordPaymentProviderWebhook); ok {
					dispatched.Add(1)
				}
				return next(ctx, cmd)
			}
		})
	})
	status, created, body := env.createTransfer(customerAToken, 2600)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	payload, err := json.Marshal(map[string]any{
		"id":          "evt-whitespace-provider-ref",
		"type":        "transfer.processing",
		"occurred_at": occurredAt.Format(time.RFC3339),
		"data": map[string]any{
			"transfer_id":        created.TransferID,
			"provider_reference": "   ",
		},
	})
	if err != nil {
		t.Fatalf("marshal whitespace provider reference payload: %v", err)
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	status, body = env.postWebhookPayload(payload, timestamp)
	if status != http.StatusBadRequest {
		t.Fatalf("whitespace provider reference status = %d body=%s", status, body)
	}
	if got := decodeError(body).Error.Code; got != "invalid_webhook_payload" {
		t.Fatalf("whitespace provider reference error code = %q body=%s", got, body)
	}
	if got := dispatched.Load(); got != 0 {
		t.Fatalf("whitespace provider reference dispatched %d webhook commands, want 0", got)
	}
	_, summary, _ := env.getTransfer(customerAToken, created.TransferID)
	if summary.Status != "pending" {
		t.Fatalf("transfer status after rejected webhook = %q, want pending", summary.Status)
	}
	var eventCount int
	if err := env.pool.QueryRow(env.ctx, `SELECT COUNT(*) FROM transfers.events WHERE stream_id = $1`, created.TransferID).Scan(&eventCount); err != nil {
		t.Fatalf("count transfer events: %v", err)
	}
	if eventCount != 1 {
		t.Fatalf("transfer event count after rejected webhook = %d, want 1", eventCount)
	}
}
