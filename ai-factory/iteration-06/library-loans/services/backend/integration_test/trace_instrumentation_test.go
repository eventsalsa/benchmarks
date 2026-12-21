//go:build integration

package integrationtest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/cqrs/command"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/bootstrap"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/messaging"
	public "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public"
)

type recordingOutboxWriter struct {
	metadata []map[string]string
	err      error
}

func (w *recordingOutboxWriter) Enqueue(
	ctx context.Context,
	_ pgx.Tx,
	_ domain.Copy,
	_ []domain.Event,
) error {
	w.metadata = append(w.metadata, messaging.MessageMetadataFromContext(ctx))
	return w.err
}

type probeRetryCommand struct{}

type probeFailedOutboxCommand struct{}

func TestTraceOutboxBuffersUntilCommit(t *testing.T) {
	rec := choreo.NewRecorder()
	inner := &recordingOutboxWriter{}
	writer := &tracedOutboxWriter{inner: inner}
	buf := &traceBuffer{}
	parent := choreo.TraceState{
		TraceID:       "trace-retry",
		CurrentStepID: "command-step",
		FlowKey:       "trace-flow",
	}
	ctx := context.WithValue(choreo.WithTraceState(context.Background(), parent), traceBufferKey{}, buf)

	first := eventsv1.CopyRegistered{
		CopyID:       "copy-trace",
		Title:        "Trace Copy",
		ISBN:         "9780000000003",
		RegisteredAt: "2026-01-01T00:00:00Z",
	}
	if err := writer.Enqueue(ctx, nil, domain.Copy{CopyID: "copy-trace", Version: 1}, []domain.Event{first}); err != nil {
		t.Fatalf("enqueue first event: %v", err)
	}
	if nodes := rec.RawNodes(); len(nodes) != 0 {
		t.Fatalf("expected zero trace nodes before commit, got %+v", nodes)
	}
	if len(buf.events) != 1 || len(inner.metadata) != 1 {
		t.Fatalf("expected one buffered event and metadata, got %d / %d", len(buf.events), len(inner.metadata))
	}
	var emittedState choreo.TraceState
	if err := json.Unmarshal([]byte(inner.metadata[0][traceStateKey]), &emittedState); err != nil {
		t.Fatalf("decode trace state metadata: %v", err)
	}
	if emittedState.TraceID != parent.TraceID ||
		emittedState.FlowKey != parent.FlowKey ||
		emittedState.CurrentStepID != buf.events[0].StepID {
		t.Fatalf("unexpected emitted trace state: %+v (event step %s)", emittedState, buf.events[0].StepID)
	}

	retried := eventsv1.CopyCheckedOut{
		CopyID:       "copy-trace",
		LoanID:       "loan-trace",
		PatronID:     "patron-trace",
		CheckedOutAt: "2026-01-02T00:00:00Z",
		DueAt:        "2026-01-05T00:00:00Z",
	}
	if err := writer.Enqueue(ctx, nil, domain.Copy{CopyID: "copy-trace", Version: 2}, []domain.Event{retried}); err != nil {
		t.Fatalf("enqueue retry event: %v", err)
	}
	if len(buf.events) != 1 || buf.events[0].Name != "CopyCheckedOut" {
		t.Fatalf("expected retry buffer reset to one CopyCheckedOut event, got %+v", buf.events)
	}
	if nodes := rec.RawNodes(); len(nodes) != 0 {
		t.Fatalf("expected zero trace nodes before retry commit, got %+v", nodes)
	}

	flushTraceBuffer(rec, buf)
	nodes := rec.RawNodes()
	if len(nodes) != 3 {
		t.Fatalf("expected event, outbound ACL, and integration event nodes, got %d", len(nodes))
	}
	if nodes[0].Kind != choreo.KindEvent || nodes[0].ID != buf.events[0].StepID || nodes[0].ParentID != parent.CurrentStepID {
		t.Fatalf("unexpected event node: %+v", nodes[0])
	}
	if nodes[1].Kind != choreo.KindBoundary || nodes[1].BoundaryRole != choreo.BoundaryOutboundACL || nodes[1].ParentID != nodes[0].ID {
		t.Fatalf("unexpected outbound ACL node: %+v", nodes[1])
	}
	if nodes[2].Kind != choreo.KindBoundary || nodes[2].BoundaryRole != choreo.BoundaryIntegrationEvent || nodes[2].ParentID != nodes[1].ID {
		t.Fatalf("unexpected integration event node: %+v", nodes[2])
	}
}

func TestTraceCommandMiddlewareDiscardsFailedOutboxEvents(t *testing.T) {
	rec := choreo.NewRecorder()
	bus, err := bootstrap.NewCommandBus(testTraceCommandMiddleware(rec))
	if err != nil {
		t.Fatalf("create command bus: %v", err)
	}
	writer := &tracedOutboxWriter{inner: &recordingOutboxWriter{err: errors.New("outbox insert failed")}}
	handler := command.Func[probeFailedOutboxCommand](func(ctx context.Context, _ probeFailedOutboxCommand) error {
		event := eventsv1.CopyRegistered{
			CopyID:       "copy-failed",
			Title:        "Failed Copy",
			ISBN:         "9780000000004",
			RegisteredAt: "2026-01-01T00:00:00Z",
		}
		return writer.Enqueue(ctx, nil, domain.Copy{CopyID: "copy-failed", Version: 1}, []domain.Event{event})
	})
	if err := command.Register(bus, handler); err != nil {
		t.Fatalf("register handler: %v", err)
	}
	ctx := choreo.WithFlowKey(context.Background(), "failed-outbox-flow")
	if err := bus.Dispatch(ctx, probeFailedOutboxCommand{}); err == nil {
		t.Fatal("expected dispatch error")
	}
	nodes := rec.RawNodes()
	if len(nodes) != 1 || nodes[0].Kind != choreo.KindCommand || nodes[0].Outcome != choreo.OutcomeRejected {
		t.Fatalf("expected only a rejected command node with zero phantom event nodes, got %+v", nodes)
	}
}

func TestTraceCommandMiddlewareWrapsRetries(t *testing.T) {
	rec := choreo.NewRecorder()
	bus, err := bootstrap.NewCommandBus(testTraceCommandMiddleware(rec))
	if err != nil {
		t.Fatalf("create command bus: %v", err)
	}
	attempts := 0
	handler := command.Func[probeRetryCommand](func(context.Context, probeRetryCommand) error {
		attempts++
		if attempts == 1 {
			return fmt.Errorf("transient conflict: %w", public.ErrConcurrencyConflict)
		}
		return nil
	})
	if err := command.Register(bus, handler); err != nil {
		t.Fatalf("register handler: %v", err)
	}
	ctx := choreo.WithFlowKey(context.Background(), "retry-flow")
	if err := bus.Dispatch(ctx, probeRetryCommand{}); err != nil {
		t.Fatalf("dispatch command: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("expected two handler attempts, got %d", attempts)
	}
	nodes := rec.RawNodes()
	if len(nodes) != 1 || nodes[0].Kind != choreo.KindCommand || nodes[0].Outcome != choreo.OutcomeSucceeded {
		t.Fatalf("expected a single succeeded command trace node, got %+v", nodes)
	}
}
