package reactors

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/store"

	"treasury-ledger/backend/internal/component/payouts/domain"
	eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"
	"treasury-ledger/backend/internal/component/payouts/infra/gateways"
)

func persistedPreparedEvent(t *testing.T, eventID uuid.UUID) store.PersistedEvent {
	t.Helper()
	prepared := eventsv1.PayoutSubmissionPrepared{
		PayoutID:       "payout-exp-1",
		IdempotencyKey: "payout-exp-1",
		AmountCents:    5000,
		PreparedAt:     "2026-01-01T00:00:00Z",
	}
	payload, err := json.Marshal(prepared)
	if err != nil {
		t.Fatalf("marshal PayoutSubmissionPrepared: %v", err)
	}
	return store.PersistedEvent{
		EventType:      "PayoutSubmissionPrepared",
		EventVersion:   1,
		StreamType:     "Payout",
		StreamID:       prepared.PayoutID,
		StreamVersion:  2,
		GlobalPosition: 8,
		EventID:        eventID,
		Payload:        payload,
		CreatedAt:      time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

func TestBankTransferReactorRetriesOnServerError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	bus, err := command.NewBus()
	if err != nil {
		t.Fatalf("command bus: %v", err)
	}
	gateway := gateways.NewBankPayoutGateway(server.URL, server.Client())
	reactor := NewBankTransferReactor(bus, gateway)

	err = reactor.React(context.Background(), persistedPreparedEvent(t, uuid.New()))
	if err == nil {
		t.Fatal("expected error from 5xx response")
	}
	if !failure.IsRetryable(err) {
		t.Fatalf("error %v is not marked retryable", err)
	}
}

func TestBankTransferReactorDispatchesOutcome(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Idempotency-Key") != "payout-exp-1" {
			t.Errorf("Idempotency-Key = %q, want payout-exp-1", r.Header.Get("Idempotency-Key"))
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"failure_code":"invalid_account","reason":"account closed"}`))
	}))
	defer server.Close()

	bus, err := command.NewBus()
	if err != nil {
		t.Fatalf("command bus: %v", err)
	}
	var (
		mu       sync.Mutex
		dispatch []domain.RecordBankSubmissionOutcome
	)
	command.MustRegister(bus, command.Func[domain.RecordBankSubmissionOutcome](
		func(_ context.Context, cmd domain.RecordBankSubmissionOutcome) error {
			mu.Lock()
			dispatch = append(dispatch, cmd)
			mu.Unlock()
			return nil
		},
	))

	gateway := gateways.NewBankPayoutGateway(server.URL, server.Client())
	reactor := NewBankTransferReactor(bus, gateway)
	reactor.clock = func() time.Time {
		return time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC)
	}

	if err := reactor.React(context.Background(), persistedPreparedEvent(t, uuid.New())); err != nil {
		t.Fatalf("React: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(dispatch) != 1 {
		t.Fatalf("dispatched commands = %d, want 1", len(dispatch))
	}
	cmd := dispatch[0]
	if cmd.PayoutID != "payout-exp-1" || cmd.Succeeded ||
		cmd.FailureCode != "invalid_account" || cmd.Reason != "account closed" {
		t.Fatalf("unexpected dispatched outcome: %+v", cmd)
	}
	if cmd.OccurredAt != "2026-01-01T02:00:00Z" {
		t.Fatalf("occurred_at = %q, want 2026-01-01T02:00:00Z", cmd.OccurredAt)
	}
}
