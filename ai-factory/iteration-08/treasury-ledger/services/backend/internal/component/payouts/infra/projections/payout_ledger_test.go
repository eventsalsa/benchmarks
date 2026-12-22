package projections

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/store"

	eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/payouts/domain/events/v2"
)

type execCall struct {
	sql  string
	args []any
}

type recordingTx struct {
	pgx.Tx
	calls []execCall
}

func (tx *recordingTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	tx.calls = append(tx.calls, execCall{sql: sql, args: args})
	return pgconn.CommandTag{}, nil
}

func persistedPayoutEvent(t *testing.T, eventType string, eventVersion int, payload any, position int64, createdAt time.Time) store.PersistedEvent {
	t.Helper()
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal %s: %v", eventType, err)
	}
	return store.PersistedEvent{
		EventType:      eventType,
		EventVersion:   eventVersion,
		Payload:        encoded,
		StreamVersion:  1,
		CreatedAt:      createdAt,
		GlobalPosition: position,
	}
}

func TestPayoutLedgerIsTxProjection(t *testing.T) {
	t.Parallel()

	var projection consumer.TxProjection = PayoutLedger{}
	if projection.Name() != "payout_ledger" {
		t.Fatalf("Name() = %q, want payout_ledger", projection.Name())
	}
}

func TestPayoutLedgerProjectionUpdatesProvidedTx(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		payload      any
		name         string
		wantArg      string
		eventType    string
		eventVersion int
	}{
		{
			name:         "queued-v1",
			eventType:    "PayoutQueued",
			eventVersion: 1,
			wantArg:      "payout-exp-1",
			payload: eventsv1.PayoutQueued{
				PayoutID: "payout-exp-1", ExpenseID: "exp-1", RecipientID: "emp-1",
				AmountCents: 5000, QueuedAt: now.Format(time.RFC3339),
			},
		},
		{
			name:         "queued-v2",
			eventType:    "PayoutQueued",
			eventVersion: 2,
			wantArg:      "payout-exp-1",
			payload: eventsv2.PayoutQueued{
				PayoutID: "payout-exp-1", ExpenseID: "exp-1", RecipientID: "emp-1",
				AmountCents: 5000, Currency: "EUR", CostCenter: "ENG",
				QueuedAt: now.Format(time.RFC3339),
			},
		},
		{
			name:         "prepared",
			eventType:    "PayoutSubmissionPrepared",
			eventVersion: 1,
			wantArg:      "payout-exp-1",
			payload: eventsv1.PayoutSubmissionPrepared{
				PayoutID: "payout-exp-1", IdempotencyKey: "payout-exp-1",
				AmountCents: 5000, PreparedAt: now.Format(time.RFC3339),
			},
		},
		{
			name:         "audit",
			eventType:    "PayoutAuditRecorded",
			eventVersion: 1,
			wantArg:      "payout-exp-1",
			payload: eventsv1.PayoutAuditRecorded{
				AuditID: "audit-payout-exp-1", PayoutID: "payout-exp-1",
				ExpenseID: "exp-1", AmountCents: 5000, RecordedAt: now.Format(time.RFC3339),
			},
		},
		{
			name:         "submitted",
			eventType:    "PayoutSubmitted",
			eventVersion: 1,
			wantArg:      "payout-exp-1",
			payload: eventsv1.PayoutSubmitted{
				PayoutID: "payout-exp-1", ExternalRef: "bank-ref-1",
				SubmittedAt: now.Format(time.RFC3339),
			},
		},
		{
			name:         "failed",
			eventType:    "PayoutFailed",
			eventVersion: 1,
			wantArg:      "payout-exp-1",
			payload: eventsv1.PayoutFailed{
				PayoutID: "payout-exp-1", FailureCode: "bank_rejected",
				Reason: "account closed", FailedAt: now.Format(time.RFC3339),
			},
		},
		{
			name:         "settled",
			eventType:    "PayoutSettled",
			eventVersion: 1,
			wantArg:      "payout-exp-1",
			payload: eventsv1.PayoutSettled{
				PayoutID: "payout-exp-1", ExternalRef: "bank-ref-1",
				SettledAt: now.Format(time.RFC3339),
			},
		},
		{
			name:         "retried",
			eventType:    "PayoutRetried",
			eventVersion: 1,
			wantArg:      "payout-exp-1",
			payload: eventsv1.PayoutRetried{
				PayoutID: "payout-exp-1", RetryCount: 1,
				RequestedBy: "finance-1", RetriedAt: now.Format(time.RFC3339),
			},
		},
	}

	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tx := &recordingTx{}
			event := persistedPayoutEvent(t, tc.eventType, tc.eventVersion, tc.payload, int64(i+1), now)
			if err := (PayoutLedger{}).Handle(context.Background(), tx, event); err != nil {
				t.Fatalf("Handle(%s): %v", tc.name, err)
			}
			if len(tx.calls) != 1 {
				t.Fatalf("exec calls = %d, want 1", len(tx.calls))
			}
			call := tx.calls[0]
			if !strings.Contains(call.sql, "payouts.payout_ledger") {
				t.Fatalf("SQL did not target payouts.payout_ledger: %s", call.sql)
			}
			if len(call.args) == 0 || call.args[0] != tc.wantArg {
				t.Fatalf("unexpected args: %#v", call.args)
			}
		})
	}
}

func TestPayoutLedgerRejectsUnknownEventType(t *testing.T) {
	t.Parallel()

	event := store.PersistedEvent{
		EventType:    "UnknownEvent",
		EventVersion: 1,
		Payload:      []byte("{}"),
	}
	if err := (PayoutLedger{}).Handle(context.Background(), &recordingTx{}, event); err == nil {
		t.Fatal("expected error for unknown event type")
	}
}
