package projections

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/store"

	eventsv1 "treasury-ledger/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/expenses/domain/events/v2"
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

func persistedExpenseEvent(t *testing.T, eventType string, eventVersion int, payload any, version int64, createdAt time.Time) store.PersistedEvent {
	t.Helper()
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal %s: %v", eventType, err)
	}
	return store.PersistedEvent{
		EventType:      eventType,
		EventVersion:   eventVersion,
		Payload:        encoded,
		StreamVersion:  version,
		CreatedAt:      createdAt,
		GlobalPosition: version,
	}
}

func TestExpenseSummariesInlineProjectionUpdatesProvidedTx(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		payload      any
		name         string
		eventType    string
		eventVersion int
	}{
		{
			name:         "submit",
			eventType:    "ExpenseSubmitted",
			eventVersion: 1,
			payload: eventsv1.ExpenseSubmitted{
				ExpenseID: "exp-1", SubmitterID: "emp-1", AmountCents: 5000,
				Description: "travel", SubmittedAt: now.Format(time.RFC3339),
			},
		},
		{
			name:         "receipt",
			eventType:    "ReceiptAttached",
			eventVersion: 1,
			payload: eventsv1.ReceiptAttached{
				ExpenseID: "exp-1", ReceiptID: "rcpt-1", StorageURI: "s3://r/1",
				AttachedAt: now.Format(time.RFC3339),
			},
		},
		{
			name:         "approve-v1",
			eventType:    "ExpenseApproved",
			eventVersion: 1,
			payload: eventsv1.ExpenseApproved{
				ExpenseID: "exp-1", SubmitterID: "emp-1", ApproverID: "mgr-1",
				AmountCents: 5000, ApprovedAt: now.Format(time.RFC3339),
			},
		},
		{
			name:         "approve-v2",
			eventType:    "ExpenseApproved",
			eventVersion: 2,
			payload: eventsv2.ExpenseApproved{
				ExpenseID: "exp-1", SubmitterID: "emp-1", ApproverID: "mgr-1",
				AmountCents: 5000, Currency: "EUR", CostCenter: "ENG",
				ApprovedAt: now.Format(time.RFC3339),
			},
		},
		{
			name:         "reject",
			eventType:    "ExpenseRejected",
			eventVersion: 1,
			payload: eventsv1.ExpenseRejected{
				ExpenseID: "exp-1", ApproverID: "mgr-1", Reason: "duplicate",
				RejectedAt: now.Format(time.RFC3339),
			},
		},
	}

	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tx := &recordingTx{}
			event := persistedExpenseEvent(t, tc.eventType, tc.eventVersion, tc.payload, int64(i+1), now)
			if err := (ExpenseSummaries{}).Handle(context.Background(), tx, event); err != nil {
				t.Fatalf("Handle(%s): %v", tc.name, err)
			}
			if len(tx.calls) != 1 {
				t.Fatalf("exec calls = %d, want 1", len(tx.calls))
			}
			call := tx.calls[0]
			if !strings.Contains(call.sql, "expenses.expense_summaries") {
				t.Fatalf("SQL did not target expenses.expense_summaries: %s", call.sql)
			}
			if len(call.args) == 0 || call.args[0] != "exp-1" {
				t.Fatalf("unexpected args: %#v", call.args)
			}
		})
	}
}

func TestExpenseSummariesRejectsUnknownEventType(t *testing.T) {
	t.Parallel()

	event := store.PersistedEvent{
		EventType:    "UnknownEvent",
		EventVersion: 1,
		Payload:      []byte("{}"),
	}
	if err := (ExpenseSummaries{}).Handle(context.Background(), &recordingTx{}, event); err == nil {
		t.Fatal("expected error for unknown event type")
	}
}
