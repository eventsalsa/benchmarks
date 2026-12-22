package reactors

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	cqrsmessaging "eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/store"

	eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/payouts/domain/events/v2"
	payoutsmessaging "treasury-ledger/backend/internal/component/payouts/infra/messaging"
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

type forwarderEnvelope struct {
	DestinationTopic string            `json:"destination_topic"`
	UUID             string            `json:"uuid"`
	Metadata         map[string]string `json:"metadata"`
}

func TestPayoutDispatchReactorWritesBothCommandsToOutbox(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		event        any
		eventVersion int
	}{
		{
			name:         "historical v1",
			eventVersion: 1,
			event: eventsv1.PayoutQueued{
				PayoutID:    "payout-exp-1",
				ExpenseID:   "exp-1",
				RecipientID: "emp-1",
				AmountCents: 5000,
				QueuedAt:    "2026-01-01T00:00:00Z",
			},
		},
		{
			name:         "live v2",
			eventVersion: 2,
			event: eventsv2.PayoutQueued{
				PayoutID:    "payout-exp-1",
				ExpenseID:   "exp-1",
				RecipientID: "emp-1",
				AmountCents: 5000,
				Currency:    "EUR",
				CostCenter:  "ENG",
				QueuedAt:    "2026-01-01T00:00:00Z",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			eventID := uuid.New()
			payload, err := json.Marshal(tc.event)
			if err != nil {
				t.Fatalf("marshal PayoutQueued: %v", err)
			}
			persisted := store.PersistedEvent{
				EventType:      "PayoutQueued",
				EventVersion:   tc.eventVersion,
				StreamType:     "Payout",
				StreamID:       "payout-exp-1",
				StreamVersion:  1,
				GlobalPosition: 7,
				EventID:        eventID,
				Payload:        payload,
				TraceID:        store.NullString{String: "trace-payout-1", Valid: true},
				CreatedAt:      time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			}

			tx := &recordingTx{}
			reactor := NewPayoutDispatchReactor(watermill.NopLogger{})
			if err := reactor.React(context.Background(), tx, persisted); err != nil {
				t.Fatalf("React: %v", err)
			}
			if len(tx.calls) != 2 {
				t.Fatalf("outbox inserts = %d, want 2", len(tx.calls))
			}

			wantTopics := []string{payoutsmessaging.TopicPrepareBankSubmission, payoutsmessaging.TopicRecordPayoutAudit}
			wantTypes := []string{"PrepareBankSubmission", "RecordPayoutAudit"}
			for i, call := range tx.calls {
				if !strings.Contains(call.sql, payoutsmessaging.OutboxMessagesTable) {
					t.Fatalf("call %d SQL does not target outbox: %s", i, call.sql)
				}
				if len(call.args) != 3 {
					t.Fatalf("call %d args = %d, want 3", i, len(call.args))
				}
				if _, ok := call.args[2].(string); !ok {
					t.Fatalf("call %d metadata arg type = %T, want string for QueryExecModeExec", i, call.args[2])
				}

				rawEnvelope, ok := call.args[1].([]byte)
				if !ok {
					t.Fatalf("call %d payload arg type = %T, want []byte", i, call.args[1])
				}
				var envelope forwarderEnvelope
				if err := json.Unmarshal(rawEnvelope, &envelope); err != nil {
					t.Fatalf("call %d decode forwarder envelope: %v", i, err)
				}
				if envelope.DestinationTopic != wantTopics[i] {
					t.Errorf("call %d destination topic = %q, want %q", i, envelope.DestinationTopic, wantTopics[i])
				}

				wantMetadata := map[string]string{
					cqrsmessaging.MetaKind:        "command",
					cqrsmessaging.MetaScope:       "internal",
					cqrsmessaging.MetaType:        wantTypes[i],
					cqrsmessaging.MetaBC:          "payouts",
					cqrsmessaging.MetaContentType: "application/json",
					cqrsmessaging.MetaTraceID:     "trace-payout-1",
					cqrsmessaging.MetaCausationID: eventID.String(),
					cqrsmessaging.MetaEventID:     eventID.String(),
					cqrsmessaging.MetaEncryption:  "none",
				}
				for key, want := range wantMetadata {
					if got := envelope.Metadata[key]; got != want {
						t.Errorf("call %d metadata %s = %q, want %q", i, key, got, want)
					}
				}
			}
		})
	}
}
