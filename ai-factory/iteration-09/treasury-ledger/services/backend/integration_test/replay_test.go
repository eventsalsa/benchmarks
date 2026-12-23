//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"example.com/treasury-ledger/internal/bootstrap"
)

func TestSettlementReplayFromCheckpoint(t *testing.T) {
	env := startTestEnv(t, nil)
	env.app.StopWorker()

	status, created, body := env.createTransfer(customerAToken, 8100)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, body = env.postWebhook(created.TransferID, "evt-processing", "transfer.processing", "prov-ref", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("processing webhook status = %d body=%s", status, body)
	}
	status, body = env.postWebhook(created.TransferID, "evt-settled", "transfer.settled", "prov-ref", "", occurredAt.Add(time.Minute), validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("settled webhook status = %d body=%s", status, body)
	}
	if got := len(env.provider.submissionsSnapshot()); got != 0 {
		t.Fatalf("worker processed provider submission while stopped: %d", got)
	}
	// rule 12: ledger posting read models are eventually consistent because the
	// settlement contract is consumed asynchronously from the outbox topic.
	code, _, _ := env.getLedgerPosting(ledgerToken, created.TransferID)
	if code != http.StatusNotFound {
		t.Fatalf("rule 12: ledger posting exists while worker stopped: status=%d", code)
	}
	env.app.Close()

	workerCtx, workerCancel := context.WithCancel(context.Background())
	restarted, err := bootstrap.New(workerCtx, env.cfg, env.hooks)
	if err != nil {
		workerCancel()
		t.Fatalf("build restarted app: %v", err)
	}
	t.Cleanup(func() {
		restarted.StopWorker()
		restarted.Close()
		workerCancel()
	})
	if err := restarted.StartWorker(workerCtx); err != nil {
		t.Fatalf("restart worker: %v", err)
	}
	env.server.Close()
	env.server = newHTTPTestServer(t, restarted, env.httpMiddlewares...)

	waitFor(t, 15*time.Second, "provider submission after replay", func() bool {
		return len(env.provider.submissionsSnapshot()) == 1
	})
	waitFor(t, 15*time.Second, "ledger posting after replay", func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, created.TransferID)
		return code == http.StatusOK
	})
	waitFor(t, 15*time.Second, "notification after replay", func() bool {
		return len(env.notifier.notificationsSnapshot()) == 1
	})
	assertOutboxFanoutAtomic(t, env, created.TransferID)
}
