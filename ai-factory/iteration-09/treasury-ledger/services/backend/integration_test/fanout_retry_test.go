//go:build integration

package integration_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"example.com/treasury-ledger/internal/bootstrap"
)

type transientFailingTxReactor struct {
	inner    consumer.TxReactor
	attempts atomic.Int32
}

func (r *transientFailingTxReactor) Name() string {
	return r.inner.Name()
}

func (r *transientFailingTxReactor) React(context.Context, pgx.Tx, store.PersistedEvent) error {
	r.attempts.Add(1)
	// Unclassified failure exercises the reactor's explicit FailurePolicyRetry.
	return errors.New("simulated transient settlement fanout failure")
}

func TestSettlementFanoutRetriesTransientFailureAndPoisonsAfterExhaustion(t *testing.T) {
	var reactor *transientFailingTxReactor
	env := startTestEnv(t, func(hooks *bootstrap.Hooks, _ *bootstrap.Config) {
		hooks.SettlementFanoutReactor = func(inner consumer.TxReactor) consumer.TxReactor {
			reactor = &transientFailingTxReactor{inner: inner}
			return reactor
		}
	})

	status, created, body := env.createTransfer(customerAToken, 5400)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, body = env.postWebhook(created.TransferID, "evt-settled", "transfer.settled", "prov-ref", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("settled webhook status = %d body=%s", status, body)
	}

	var poisonCount int
	waitFor(t, 20*time.Second, "settlement fanout poison record", func() bool {
		if err := env.pool.QueryRow(env.ctx, `
			SELECT COUNT(*) FROM transfers.consumer_poison
			WHERE handler_name = 'transfers.settlement_fanout' AND stream_id = $1
		`, created.TransferID).Scan(&poisonCount); err != nil {
			return false
		}
		return poisonCount >= 1
	})
	if poisonCount != 1 {
		t.Fatalf("settlement fanout poison count = %d, want 1", poisonCount)
	}
	if got := int(reactor.attempts.Load()); got != 5 {
		t.Fatalf("settlement fanout attempts = %d, want exactly 5", got)
	}

	var outboxCount int
	if err := env.pool.QueryRow(env.ctx, `SELECT COUNT(*) FROM transfers.outbox_messages`).Scan(&outboxCount); err != nil {
		t.Fatalf("count outbox messages: %v", err)
	}
	if outboxCount != 0 {
		t.Fatalf("outbox message count after rolled-back fanout = %d, want 0", outboxCount)
	}
	if got := len(env.notifier.notificationsSnapshot()); got != 0 {
		t.Fatalf("notifications after failed fanout = %d, want 0", got)
	}
	var ledgerPostings int
	if err := env.pool.QueryRow(env.ctx, `
		SELECT COUNT(*) FROM ledger.ledger_postings WHERE transfer_id = $1
	`, created.TransferID).Scan(&ledgerPostings); err != nil {
		t.Fatalf("count ledger postings: %v", err)
	}
	if ledgerPostings != 0 {
		t.Fatalf("ledger postings after failed fanout = %d, want 0", ledgerPostings)
	}

	var (
		eventType     string
		streamVersion int64
		globalPos     int64
		traceID       sql.NullString
		causationID   sql.NullString
		metadata      sql.NullString
		eventCreated  sql.NullTime
	)
	if err := env.pool.QueryRow(env.ctx, `
		SELECT event_type, stream_version, global_position, trace_id, causation_id, metadata::text, event_created_at
		FROM transfers.consumer_poison
		WHERE handler_name = 'transfers.settlement_fanout' AND stream_id = $1
	`, created.TransferID).Scan(&eventType, &streamVersion, &globalPos, &traceID, &causationID, &metadata, &eventCreated); err != nil {
		t.Fatalf("select fanout poison envelope: %v", err)
	}
	if eventType != "TransferSettled" || streamVersion != 2 || globalPos <= 0 {
		t.Fatalf("unexpected fanout poison event metadata: type=%s version=%d position=%d", eventType, streamVersion, globalPos)
	}
	if !traceID.Valid || traceID.String == "" || !causationID.Valid || causationID.String == "" {
		t.Fatalf("fanout poison trace/causation not retained: trace=%+v causation=%+v", traceID, causationID)
	}
	if !metadata.Valid || !json.Valid([]byte(metadata.String)) {
		t.Fatalf("fanout poison metadata not retained as JSON: %+v", metadata)
	}
	if !eventCreated.Valid || eventCreated.Time.IsZero() {
		t.Fatalf("fanout poison event_created_at not retained: %+v", eventCreated)
	}
}
