//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
	"example.com/library-loans/services/backend/internal/component/lending/public/events"
	deliveryhttp "example.com/library-loans/services/backend/internal/delivery/http"
)

const (
	traceBC                        = "lending"
	traceFlowKeyHeader             = "X-Choreo-Flow-Key"
	flowRegisterCopy               = "register-copy"
	flowCheckoutAndReturn          = "checkout-and-return-on-time"
	flowReturnLateAndFee           = "return-late-and-assess-fee"
	flowIdempotentNoops            = "idempotent-noops"
	flowRejections                 = "rejections"
	flowSiblingReturns             = "sibling-returns"
	flowReservationQueueAndClaim   = "reservation-queue-and-claim"
	flowCancelReservation          = "cancel-reservation"
	flowReturnLateWithReservation  = "return-late-with-reservation"
	flowReservationNoopsRejections = "reservation-noops-and-rejections"
	evtKeyPrefix                   = "evt:"
	traceConsumerWaitLimit         = 2 * time.Second
)

type pendingTrace struct {
	done chan struct{}
	once sync.Once
}

func (p *pendingTrace) release() {
	p.once.Do(func() { close(p.done) })
}

// traceCoordinator bridges test-only trace state between transactional command execution and
// the asynchronous outbox/subscriber pipeline without adding any hooks to production packages.
type traceCoordinator struct {
	rec     *choreo.Recorder
	mu      sync.Mutex
	pending map[string]*pendingTrace
}

func newTraceCoordinator(rec *choreo.Recorder) *traceCoordinator {
	return &traceCoordinator{
		rec:     rec,
		pending: make(map[string]*pendingTrace),
	}
}

func (c *traceCoordinator) register(eventID string) {
	if eventID == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.pending[eventID]; !ok {
		c.pending[eventID] = &pendingTrace{done: make(chan struct{})}
	}
}

func (c *traceCoordinator) wait(ctx context.Context, eventID string) {
	if eventID == "" {
		return
	}
	c.mu.Lock()
	entry := c.pending[eventID]
	c.mu.Unlock()
	if entry == nil {
		return
	}
	timer := time.NewTimer(traceConsumerWaitLimit)
	defer timer.Stop()
	select {
	case <-entry.done:
	case <-ctx.Done():
	case <-timer.C:
	}
}

func (c *traceCoordinator) release(eventID string) {
	if eventID == "" {
		return
	}
	c.mu.Lock()
	entry := c.pending[eventID]
	delete(c.pending, eventID)
	c.mu.Unlock()
	if entry != nil {
		entry.release()
	}
}

func (c *traceCoordinator) reset() {
	c.mu.Lock()
	entries := c.pending
	c.pending = make(map[string]*pendingTrace)
	c.mu.Unlock()
	for _, entry := range entries {
		entry.release()
	}
}

type outboxTraceRecord struct {
	topic     string
	eventID   string
	fallback  choreo.TraceState
	recordSeq int
}

type traceCollector struct {
	coord  *traceCoordinator
	mu     sync.Mutex
	next   int
	queued []outboxTraceRecord
}

func newTraceCollector(coord *traceCoordinator) *traceCollector {
	return &traceCollector{coord: coord}
}

func (c *traceCollector) record(ctx context.Context, topic, eventID string) {
	if c == nil || c.coord == nil || eventID == "" {
		return
	}
	state, _ := choreo.TraceStateFromContext(ctx)
	c.mu.Lock()
	c.next++
	record := outboxTraceRecord{
		topic:   topic,
		eventID: eventID,
		fallback: choreo.TraceState{
			TraceID:       state.TraceID,
			CurrentStepID: eventID,
			FlowKey:       state.FlowKey,
		},
		recordSeq: c.next,
	}
	c.queued = append(c.queued, record)
	c.mu.Unlock()
	c.coord.register(eventID)
}

func (c *traceCollector) abort() {
	if c == nil || c.coord == nil {
		return
	}
	c.mu.Lock()
	queued := c.queued
	c.queued = nil
	c.mu.Unlock()
	for _, record := range queued {
		c.coord.release(record.eventID)
	}
}

func (c *traceCollector) flush() {
	if c == nil || c.coord == nil {
		return
	}
	c.mu.Lock()
	queued := c.queued
	c.queued = nil
	c.mu.Unlock()
	for _, record := range queued {
		_ = c.coord.recordBoundaries(record)
		c.coord.release(record.eventID)
	}
}

func (c *traceCoordinator) recordBoundaries(record outboxTraceRecord) error {
	parentState, ok := c.rec.LookupTraceState(evtKeyPrefix + record.eventID)
	if !ok || parentState.CurrentStepID == "" {
		parentState = record.fallback
	}
	if parentState.CurrentStepID == "" {
		parentState.CurrentStepID = record.eventID
	}
	parentCtx := choreo.WithTraceState(context.Background(), parentState)
	bc := c.rec.BoundedContext(traceBC)

	switch record.topic {
	case events.CopyRegisteredV1:
		outCtx, _ := bc.RecordStepCtx(parentCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryOutboundACL,
			Name:         "CopyRegistered Outbound ACL",
			Contract:     events.CopyRegisteredV1,
			Mapping:      fmt.Sprintf("domain.CopyRegistered -> %s", events.CopyRegisteredV1),
		})
		bc.RecordStepCtx(outCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryIntegrationEvent,
			Name:         "CopyRegistered v1",
			Contract:     events.CopyRegisteredV1,
			Mapping:      "Published integration contract",
		})
		return nil
	case events.LoanReturnedLateV1:
		outCtx, _ := bc.RecordStepCtx(parentCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryOutboundACL,
			Name:         "LoanReturnedLate Outbound ACL",
			Contract:     events.LoanReturnedLateV1,
			Mapping:      fmt.Sprintf("domain.LoanReturnedLate -> %s", events.LoanReturnedLateV1),
		})
		integrationCtx, _ := bc.RecordStepCtx(outCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryIntegrationEvent,
			Name:         "LoanReturnedLate v1",
			Contract:     events.LoanReturnedLateV1,
			Mapping:      "Published integration contract",
		})
		inboundCtx, _ := bc.RecordStepCtx(integrationCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryInboundACL,
			Name:         "LoanReturnedLate Inbound ACL",
			Contract:     events.LoanReturnedLateV1,
		})
		policyCtx, _ := bc.RecordStepCtx(inboundCtx, &choreo.Step{
			Kind: choreo.KindPolicy,
			Name: "LateFeePolicy",
		})
		if state, ok := choreo.TraceStateFromContext(policyCtx); ok {
			c.rec.BindTraceState(evtKeyPrefix+record.eventID, state)
		}
		return nil
	default:
		return nil
	}
}

type traceCollectorContextKey struct{}

func withTraceCollector(ctx context.Context, collector *traceCollector) context.Context {
	return context.WithValue(ctx, traceCollectorContextKey{}, collector)
}

func traceCollectorFromContext(ctx context.Context) *traceCollector {
	if ctx == nil {
		return nil
	}
	collector, _ := ctx.Value(traceCollectorContextKey{}).(*traceCollector)
	return collector
}

type txBufferContextKey struct{}

func withTxBuffer(ctx context.Context, buf *trace.TxBuffer) context.Context {
	return context.WithValue(ctx, txBufferContextKey{}, buf)
}

func txBufferFromContext(ctx context.Context) *trace.TxBuffer {
	if ctx == nil {
		return nil
	}
	buf, _ := ctx.Value(txBufferContextKey{}).(*trace.TxBuffer)
	return buf
}

// traceOutboxWriter records outbox intents in the active test collector while delegating storage
// to the production outbox writer.
type traceOutboxWriter struct {
	inner persistence.OutboxWriter
}

func (w *traceOutboxWriter) Write(ctx context.Context, tx pgx.Tx, msg persistence.OutboxMessage) error {
	if err := w.inner.Write(ctx, tx, msg); err != nil {
		return err
	}
	if collector := traceCollectorFromContext(ctx); collector != nil {
		collector.record(ctx, msg.Topic, msg.UUID)
	}
	return nil
}

func decorateTraceOutboxWriter(coord *traceCoordinator) func(persistence.OutboxWriter) persistence.OutboxWriter {
	return func(inner persistence.OutboxWriter) persistence.OutboxWriter {
		if coord == nil || coord.rec == nil {
			return inner
		}
		return &traceOutboxWriter{inner: inner}
	}
}

func newTraceCommandMiddleware(rec *choreo.Recorder, coord *traceCoordinator) command.Middleware {
	traced := trace.CommandMiddleware(rec, traceBC, trace.WithActorExtractor(func(ctx context.Context) string {
		principal, ok := deliveryhttp.PrincipalFromContext(ctx)
		if !ok {
			return ""
		}
		switch principal.Role {
		case deliveryhttp.RoleLibrarian:
			return "Librarian"
		case deliveryhttp.RolePatron:
			return "Patron"
		default:
			return ""
		}
	}))
	return func(next command.UntypedFunc) command.UntypedFunc {
		wrapped := traced(next)
		return func(ctx context.Context, cmd any) error {
			if strings.TrimSpace(choreo.FlowKeyFromContext(ctx)) == "" {
				return next(ctx, cmd)
			}
			buf := trace.NewTxBuffer(rec, traceBC)
			collector := newTraceCollector(coord)
			ctx = withTxBuffer(withTraceCollector(ctx, collector), buf)
			err := wrapped(ctx, cmd)
			if err != nil {
				buf.Discard()
				collector.abort()
				return err
			}
			buf.Commit()
			collector.flush()
			return nil
		}
	}
}

func newTraceConsumerMiddleware(rec *choreo.Recorder, coord *traceCoordinator) message.HandlerMiddleware {
	return func(next message.HandlerFunc) message.HandlerFunc {
		return func(msg *message.Message) ([]*message.Message, error) {
			eventID := strings.TrimSpace(msg.Metadata[messaging.MetaEventID])
			if eventID == "" {
				eventID = strings.TrimSpace(msg.UUID)
			}
			coord.wait(msg.Context(), eventID)
			ctx := trace.ForMessageMetadata(msg.Context(), rec, map[string]string(msg.Metadata))
			msg.SetContext(ctx)
			return next(msg)
		}
	}
}

func recordDomainEvent(buf *trace.TxBuffer, ctx context.Context, eventName, eventID string) context.Context {
	return buf.RecordEventEmission(ctx, eventName, map[string]any{"eventVersion": 1}, trace.WithEventStepID(eventID))
}

func recordCatalogProjection(buf *trace.TxBuffer, evCtx context.Context) {
	buf.RecordProjectionUpdate(evCtx, trace.ProjectionStep{
		Name:      "catalog_entries",
		ReadModel: "lending.catalog_entries",
		Operation: "upsert",
		Delivery:  choreo.DeliveryInline,
	})
}

func recordLateFeeProjection(buf *trace.TxBuffer, evCtx context.Context) {
	buf.RecordProjectionUpdate(evCtx, trace.ProjectionStep{
		Name:      "late_fee_ledger",
		ReadModel: "lending.late_fee_ledger",
		Operation: "upsert",
		Delivery:  choreo.DeliveryInline,
	})
}

func recordReservationProjection(buf *trace.TxBuffer, evCtx context.Context) {
	buf.RecordProjectionUpdate(evCtx, trace.ProjectionStep{
		Name:      "reservations",
		ReadModel: "lending.reservations",
		Operation: "upsert",
		Delivery:  choreo.DeliveryInline,
	})
}

func recordPatronLateFeeSummaryProjection(buf *trace.TxBuffer, evCtx context.Context) {
	buf.RecordProjectionUpdate(evCtx, trace.ProjectionStep{
		Name:      "patron_late_fee_summaries",
		ReadModel: "lending.patron_late_fee_summaries",
		Operation: "upsert",
		Delivery:  choreo.DeliveryInline,
	})
}

// traceCopyEffect records Copy domain event emissions and catalog projection updates into the
// transaction-scoped trace buffer supplied by the test command middleware.
type traceCopyEffect struct{}

func newTraceCopyEffect() persistence.CopyEventEffect {
	return &traceCopyEffect{}
}

func (e *traceCopyEffect) ApplyCopyEvent(ctx context.Context, _ pgx.Tx, eventID string, event domain.CopyEvent) error {
	buf := txBufferFromContext(ctx)
	if buf == nil {
		return nil
	}
	eventName := event.EventName()
	evCtx := recordDomainEvent(buf, ctx, eventName, eventID)
	switch eventName {
	case "CopyRegistered", "CopyCheckedOut", "LoanReturnedOnTime", "LoanReturnedLate", "ReservationReady", "ReservationCancelled":
		recordCatalogProjection(buf, evCtx)
	}
	switch eventName {
	case "CopyReserved", "ReservationCancelled", "ReservationReady", "ReservationClaimed":
		recordReservationProjection(buf, evCtx)
	}
	return nil
}

// traceLateFeeEffect records LateFeeAssessed events and late_fee_ledger projection updates.
type traceLateFeeEffect struct{}

func newTraceLateFeeEffect() persistence.LateFeeEventEffect {
	return &traceLateFeeEffect{}
}

func (e *traceLateFeeEffect) ApplyLateFeeEvent(ctx context.Context, _ pgx.Tx, eventID string, event domain.LateFeeEvent) error {
	buf := txBufferFromContext(ctx)
	if buf == nil {
		return nil
	}
	eventName := event.EventName()
	evCtx := recordDomainEvent(buf, ctx, eventName, eventID)
	if eventName == "LateFeeAssessed" {
		recordLateFeeProjection(buf, evCtx)
		recordPatronLateFeeSummaryProjection(buf, evCtx)
	}
	return nil
}
