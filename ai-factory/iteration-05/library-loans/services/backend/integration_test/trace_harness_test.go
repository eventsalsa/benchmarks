//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain/events/v1"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/persistence"
	publiceventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/events/v1"
)

type traceActorKey struct{}

type eventKey struct {
	name   string
	copyID string
	loanID string
}

type eventTrace struct {
	state choreo.TraceState
}

type traceHarness struct {
	rec    *choreo.Recorder
	mu     sync.Mutex
	events map[eventKey]eventTrace
}

func newTraceHarness(rec *choreo.Recorder) *traceHarness {
	return &traceHarness{
		rec:    rec,
		events: make(map[eventKey]eventTrace),
	}
}

func (h *traceHarness) reset() {
	h.mu.Lock()
	h.events = make(map[eventKey]eventTrace)
	h.mu.Unlock()
}

func (h *traceHarness) actorFromContext(ctx context.Context) string {
	actor, _ := ctx.Value(traceActorKey{}).(string)
	return actor
}

func (h *traceHarness) lookup(name, copyID, loanID string) (eventTrace, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	found, ok := h.events[eventKey{name: name, copyID: copyID, loanID: loanID}]
	return found, ok
}

func (h *traceHarness) recordEvent(ctx context.Context, event domain.Event) context.Context {
	key, name, ok := eventIdentity(event)
	if !ok {
		return ctx
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if existing, found := h.events[key]; found {
		return choreo.WithTraceState(ctx, existing.state)
	}
	childCtx := trace.RecordEventEmission(ctx, h.rec, "lending", name, nil)
	state, _ := choreo.TraceStateFromContext(childCtx)
	h.events[key] = eventTrace{state: state}
	return childCtx
}

func eventIdentity(event domain.Event) (eventKey, string, bool) {
	switch ev := event.(type) {
	case eventsv1.CopyCataloged:
		return eventKey{name: ev.EventName(), copyID: ev.CopyID}, ev.EventName(), true
	case eventsv1.LoanCheckedOut:
		return eventKey{name: ev.EventName(), copyID: ev.CopyID, loanID: ev.LoanID}, ev.EventName(), true
	case eventsv1.LoanReturned:
		return eventKey{name: ev.EventName(), copyID: ev.CopyID, loanID: ev.LoanID}, ev.EventName(), true
	case eventsv1.CopyRestocked:
		return eventKey{name: ev.EventName(), copyID: ev.CopyID, loanID: ev.LoanID}, ev.EventName(), true
	case eventsv1.CopyQuarantined:
		return eventKey{name: ev.EventName(), copyID: ev.CopyID, loanID: ev.LoanID}, ev.EventName(), true
	case eventsv1.DamagedCopyCleared:
		return eventKey{name: ev.EventName(), copyID: ev.CopyID}, ev.EventName(), true
	default:
		return eventKey{}, "", false
	}
}

type projectionWriterFunc func(context.Context, pgx.Tx, domain.LoanCopy, []domain.Event) error

func (f projectionWriterFunc) Apply(ctx context.Context, tx pgx.Tx, state domain.LoanCopy, events []domain.Event) error {
	return f(ctx, tx, state, events)
}

func (h *traceHarness) wrapProjection(inner persistence.ProjectionWriter) persistence.ProjectionWriter {
	return projectionWriterFunc(func(ctx context.Context, tx pgx.Tx, state domain.LoanCopy, events []domain.Event) error {
		if err := inner.Apply(ctx, tx, state, events); err != nil {
			return err
		}
		for _, event := range events {
			eventCtx := h.recordEvent(ctx, event)
			trace.RecordProjectionUpdate(eventCtx, h.rec, "lending", trace.ProjectionStep{
				Name:      "catalog_copies",
				ReadModel: "lending.catalog_copies",
				Operation: "upsert",
				Delivery:  "inline",
			})
		}
		return nil
	})
}

type eventSinkFunc func(context.Context, pgx.Tx, string, []domain.Event) error

func (f eventSinkFunc) Publish(ctx context.Context, tx pgx.Tx, aggregateID string, events []domain.Event) error {
	return f(ctx, tx, aggregateID, events)
}

func (h *traceHarness) wrapEventSink(inner persistence.EventSink) persistence.EventSink {
	return eventSinkFunc(func(ctx context.Context, tx pgx.Tx, aggregateID string, events []domain.Event) error {
		for _, event := range events {
			h.recordEvent(ctx, event)
		}
		return inner.Publish(ctx, tx, aggregateID, events)
	})
}

type tracedPublisher struct {
	inner   message.Publisher
	harness *traceHarness
}

func (h *traceHarness) wrapForwarderPublisher(inner message.Publisher) message.Publisher {
	return &tracedPublisher{inner: inner, harness: h}
}

func (p *tracedPublisher) Publish(topic string, msgs ...*message.Message) error {
	if len(msgs) == 0 || topic != publiceventsv1.TopicLoanReturnedV1 {
		return p.inner.Publish(topic, msgs...)
	}
	for _, msg := range msgs {
		if err := p.publishTraced(topic, msg); err != nil {
			return err
		}
	}
	return nil
}

func (p *tracedPublisher) publishTraced(topic string, msg *message.Message) error {
	var payload publiceventsv1.LoanReturnedV1
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		return p.inner.Publish(topic, msg)
	}
	found, ok := p.harness.lookup("LoanReturned", payload.CopyID, payload.LoanID)
	if !ok {
		return p.inner.Publish(topic, msg)
	}
	baseCtx := choreo.WithTraceState(context.Background(), found.state)
	bc := p.harness.rec.BoundedContext("lending")
	return bc.RunInStep(baseCtx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		Name:         "LoanReturned Outbound ACL",
		Contract:     publiceventsv1.TopicLoanReturnedV1,
		Mapping:      "domain.LoanReturned -> lending.integration.loan_returned.v1",
		BoundaryRole: choreo.BoundaryOutboundACL,
	}, func(aclCtx context.Context) error {
		return bc.RunInStep(aclCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			Name:         "Loan Returned v1",
			Contract:     publiceventsv1.TopicLoanReturnedV1,
			Mapping:      "Published integration contract",
			BoundaryRole: choreo.BoundaryIntegrationEvent,
		}, func(intCtx context.Context) error {
			msg.SetContext(intCtx)
			return p.inner.Publish(topic, msg)
		})
	})
}

func (p *tracedPublisher) Close() error {
	return p.inner.Close()
}

func (h *traceHarness) policyMiddleware() message.HandlerMiddleware {
	return func(next message.HandlerFunc) message.HandlerFunc {
		return func(msg *message.Message) ([]*message.Message, error) {
			var payload publiceventsv1.LoanReturnedV1
			if err := json.Unmarshal(msg.Payload, &payload); err != nil {
				return next(msg)
			}
			found, ok := h.lookup("LoanReturned", payload.CopyID, payload.LoanID)
			if !ok {
				return next(msg)
			}
			baseCtx := choreo.WithTraceState(msg.Context(), found.state)
			var produced []*message.Message
			err := h.rec.BoundedContext("lending").RunInStep(baseCtx, &choreo.Step{
				Kind: choreo.KindPolicy,
				Name: "ReturnDispositionPolicy",
			}, func(stepCtx context.Context) error {
				msg.SetContext(stepCtx)
				var nextErr error
				produced, nextErr = next(msg)
				return nextErr
			})
			return produced, err
		}
	}
}

func withFlowMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		switch strings.TrimSpace(r.Header.Get(headerActorRole)) {
		case "librarian":
			ctx = context.WithValue(ctx, traceActorKey{}, "Librarian")
		case "patron":
			ctx = context.WithValue(ctx, traceActorKey{}, "Patron")
		}
		if flowKey := strings.TrimSpace(r.Header.Get(headerTestFlowKey)); flowKey != "" {
			ctx = choreo.WithFlowKey(ctx, flowKey)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
