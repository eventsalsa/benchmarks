//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	cqrsmessaging "eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	expensesdomain "treasury-ledger/backend/internal/component/expenses/domain"
	expensescqrs "treasury-ledger/backend/internal/component/expenses/infra/cqrs"
	expensescommands "treasury-ledger/backend/internal/component/expenses/public/commands"
	expensescontracts "treasury-ledger/backend/internal/component/expenses/public/events"
	payoutsdomain "treasury-ledger/backend/internal/component/payouts/domain"
	payoutscqrs "treasury-ledger/backend/internal/component/payouts/infra/cqrs"
	payoutsmessaging "treasury-ledger/backend/internal/component/payouts/infra/messaging"
	payoutscommands "treasury-ledger/backend/internal/component/payouts/public/commands"
)

const (
	commandMaxAttempts = 3
	commandBaseBackoff = 25 * time.Millisecond
	commandMaxBackoff  = 500 * time.Millisecond
)

type actorContextKey struct{}

type externalContextKey struct{}

func bearerToken(header string) string {
	scheme, token, ok := strings.Cut(strings.TrimSpace(header), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

func traceActorExtractor(ctx context.Context) string {
	actor, _ := ctx.Value(actorContextKey{}).(string)
	return strings.TrimSpace(actor)
}

func traceExternalExtractor(ctx context.Context) string {
	external, _ := ctx.Value(externalContextKey{}).(string)
	return strings.TrimSpace(external)
}

func resolveCommandBC(cmd any) string {
	switch cmd.(type) {
	case expensescommands.SubmitExpense,
		expensescommands.AttachReceipt,
		expensescommands.ApproveExpense,
		expensescommands.RejectExpense,
		expensesdomain.SubmitExpense,
		expensesdomain.AttachReceipt,
		expensesdomain.ApproveExpense,
		expensesdomain.RejectExpense:
		return "expenses"
	case payoutscommands.QueuePayout,
		payoutscommands.PrepareBankSubmission,
		payoutscommands.RecordPayoutAudit,
		payoutscommands.RecordBankSubmissionOutcome,
		payoutscommands.RecordBankWebhook,
		payoutscommands.RetryPayout,
		payoutsdomain.QueuePayout,
		payoutsdomain.PrepareBankSubmission,
		payoutsdomain.RecordPayoutAudit,
		payoutsdomain.RecordBankSubmissionOutcome,
		payoutsdomain.RecordBankWebhook,
		payoutsdomain.RetryPayout:
		return "payouts"
	default:
		return ""
	}
}

func isTracedContext(ctx context.Context) bool {
	return choreo.FlowKeyFromContext(ctx) != ""
}

func isTracedEvent(rec *choreo.Recorder, event store.PersistedEvent) bool {
	if rec == nil || event.EventID.String() == "" {
		return false
	}
	state, ok := rec.LookupTraceState("evt:" + event.EventID.String())
	return ok && state.FlowKey != ""
}

func newTracedCommandBus(rec *choreo.Recorder) (*command.Bus, error) {
	traced := trace.RoutedCommandMiddleware(
		rec,
		resolveCommandBC,
		trace.WithActorExtractor(traceActorExtractor),
		trace.WithExternalExtractor(traceExternalExtractor),
		trace.WithRejectionClassifier(func(err error) bool {
			return command.IsRejected(classifyCommandError(err))
		}),
	)
	gated := func(next command.UntypedFunc) command.UntypedFunc {
		tracedNext := traced(next)
		return func(ctx context.Context, cmd any) error {
			if !isTracedContext(ctx) {
				return next(ctx, cmd)
			}
			return tracedNext(ctx, cmd)
		}
	}

	return command.NewBus(
		command.WithErrorClassifier(classifyCommandError),
		command.WithMiddleware(
			command.ObservabilityMiddleware(),
			command.DisallowNestedCommandMiddleware(),
			gated,
			command.RetryMiddleware(command.RetryConfig{
				RetryIf:     retryableCommandError,
				MaxAttempts: commandMaxAttempts,
				BaseBackoff: commandBaseBackoff,
				MaxBackoff:  commandMaxBackoff,
			}),
		),
	)
}

func classifyCommandError(err error) error {
	if mapped := expensescqrs.ClassifyError(err); mapped != nil {
		return mapped
	}
	return payoutscqrs.ClassifyError(err)
}

func retryableCommandError(err error) bool {
	if command.IsRejected(err) {
		return false
	}
	if cqrspostgres.IsConcurrencyConflict(err) {
		return true
	}
	if errors.Is(err, store.ErrOptimisticConcurrency) {
		return true
	}
	return pgconn.SafeToRetry(err)
}

func wrapTracedHTTPHandler(rec *choreo.Recorder, base http.Handler) http.Handler {
	webhookMiddleware := trace.ExternalWebhookMiddleware(
		rec,
		"payouts",
		"BankWebhook",
		trace.WithInboundACL("Bank Webhook ACL"),
		trace.WithWebhookMatcher(func(r *http.Request) bool {
			return r.Method == http.MethodPost &&
				r.URL.Path == testWebhookPath &&
				choreo.FlowKeyFromContext(r.Context()) != ""
		}),
	)(base)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if flowKey := strings.TrimSpace(r.Header.Get(flowHeader)); flowKey != "" {
			ctx = choreo.WithFlowKey(ctx, flowKey)
		}
		if token := bearerToken(r.Header.Get("Authorization")); token != "" {
			if actor := actorForToken(token); actor != "" {
				ctx = context.WithValue(ctx, actorContextKey{}, actor)
			}
		}
		if r.URL.Path == testWebhookPath {
			ctx = context.WithValue(ctx, externalContextKey{}, "BankWebhook")
		}
		webhookMiddleware.ServeHTTP(w, r.WithContext(ctx))
	})
}

type gatedEventStore struct {
	raw    *storepostgres.Store
	traced *trace.EventStoreWrapper
}

func newGatedEventStore(rec *choreo.Recorder, bc string, raw *storepostgres.Store) *gatedEventStore {
	return &gatedEventStore{
		raw:    raw,
		traced: trace.WrapEventStore(rec, bc, raw),
	}
}

func (g *gatedEventStore) Append(
	ctx context.Context,
	tx pgx.Tx,
	expectedVersion store.ExpectedVersion,
	events []store.Event,
) (store.AppendResult, error) {
	if !isTracedContext(ctx) {
		return g.raw.Append(ctx, tx, expectedVersion, events)
	}
	return g.traced.Append(ctx, tx, expectedVersion, events)
}

func (g *gatedEventStore) ReadStream(
	ctx context.Context,
	tx pgx.Tx,
	streamType, streamID string,
	fromVersion, toVersion *int64,
) (store.Stream, error) {
	return g.raw.ReadStream(ctx, tx, streamType, streamID, fromVersion, toVersion)
}

type gatedInlineProjection struct {
	rec    *choreo.Recorder
	raw    cqrspostgres.Projection
	traced cqrspostgres.Projection
}

func newGatedInlineProjection(
	rec *choreo.Recorder,
	bc, readModel string,
	raw cqrspostgres.Projection,
) cqrspostgres.Projection {
	traced := trace.WrapInlineProjection(
		rec,
		bc,
		readModel,
		raw,
		trace.WithProjectionName(readModel),
		trace.WithReadModel(bc+"."+readModel),
		trace.WithOperation("upsert"),
	)
	return &gatedInlineProjection{rec: rec, raw: raw, traced: traced}
}

func (g *gatedInlineProjection) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	if !isTracedContext(ctx) && !isTracedEvent(g.rec, event) {
		return g.raw.Handle(ctx, tx, event)
	}
	return g.traced.Handle(ctx, tx, event)
}

type gatedTxProjection struct {
	rec    *choreo.Recorder
	raw    consumer.TxProjection
	traced consumer.TxProjection
}

func (g *gatedTxProjection) Name() string {
	return g.raw.Name()
}

func (g *gatedTxProjection) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	if !isTracedEvent(g.rec, event) {
		return g.raw.Handle(ctx, tx, event)
	}
	return g.traced.Handle(ctx, tx, event)
}

type gatedReactor struct {
	rec    *choreo.Recorder
	raw    consumer.Reactor
	traced consumer.Reactor
}

func (g *gatedReactor) Name() string {
	return g.raw.Name()
}

func (g *gatedReactor) React(ctx context.Context, event store.PersistedEvent) error {
	if !isTracedEvent(g.rec, event) {
		return g.raw.React(ctx, event)
	}
	return g.traced.React(ctx, event)
}

type gatedTxReactor struct {
	rec    *choreo.Recorder
	raw    consumer.TxReactor
	traced consumer.TxReactor
}

func (g *gatedTxReactor) Name() string {
	return g.raw.Name()
}

func (g *gatedTxReactor) React(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	if !isTracedEvent(g.rec, event) {
		return g.raw.React(ctx, tx, event)
	}
	return g.traced.React(ctx, tx, event)
}

func outboxPolicyKey(eventID string) string {
	return "outbox-policy:" + strings.TrimSpace(eventID)
}

// outboxPolicyCapture runs inside trace.WrapTxReactor and binds the policy
// step for each outbox message's event id so downstream router subscribers can
// re-attach the command to PayoutDispatchPolicy after the SQL outbox hop.
type outboxPolicyCapture struct {
	inner consumer.TxReactor
	rec   *choreo.Recorder
}

func (c *outboxPolicyCapture) Name() string {
	return c.inner.Name()
}

func (c *outboxPolicyCapture) React(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	if state, ok := choreo.TraceStateFromContext(ctx); ok && state.CurrentStepID != "" {
		c.rec.BindTraceState(outboxPolicyKey(event.EventID.String()), state)
	}
	return c.inner.React(ctx, tx, event)
}

type tracedWatermillPublisher struct {
	rec   *choreo.Recorder
	inner message.Publisher
}

func newTracedWatermillPublisher(rec *choreo.Recorder, inner message.Publisher) *tracedWatermillPublisher {
	return &tracedWatermillPublisher{rec: rec, inner: inner}
}

func (p *tracedWatermillPublisher) Publish(topic string, msgs ...*message.Message) error {
	for _, msg := range msgs {
		msg.SetContext(context.WithoutCancel(msg.Context()))
		p.traceOutboundContract(msg, topic)
	}
	return p.inner.Publish(topic, msgs...)
}

func (p *tracedWatermillPublisher) Close() error {
	return p.inner.Close()
}

func (p *tracedWatermillPublisher) traceOutboundContract(msg *message.Message, topic string) {
	meta := msg.Metadata
	if cqrsmessaging.Kind(meta.Get(cqrsmessaging.MetaKind)) != cqrsmessaging.KindEvent ||
		cqrsmessaging.Scope(meta.Get(cqrsmessaging.MetaScope)) != cqrsmessaging.ScopeContract ||
		meta.Get(cqrsmessaging.MetaBC) != "expenses" ||
		topic != expensescontracts.TopicExpenseApprovedV2 {
		return
	}

	state, ok := choreo.TraceStateFromContext(msg.Context())
	if !ok || state.FlowKey == "" {
		return
	}
	contract := strings.TrimSpace(meta.Get(cqrsmessaging.MetaType))
	if contract == "" {
		contract = topic
	}

	outboundCtx, _ := p.rec.BoundedContext("expenses").RecordStepCtx(msg.Context(), &choreo.Step{
		Kind:         choreo.KindBoundary,
		BoundaryRole: choreo.BoundaryOutboundACL,
		Name:         "ExpenseApproved Outbound ACL",
		Contract:     contract,
		Mapping:      "expenses -> " + contract,
	})
	integrationCtx, integrationStepID := p.rec.BoundedContext("expenses").RecordStepCtx(outboundCtx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		BoundaryRole: choreo.BoundaryIntegrationEvent,
		Name:         "Expense Approved v2",
		Contract:     contract,
	})
	msg.SetContext(integrationCtx)

	if eventID := strings.TrimSpace(meta.Get(cqrsmessaging.MetaEventID)); eventID != "" {
		p.rec.BindTraceState("evt:"+eventID, choreo.TraceState{
			TraceID:       state.TraceID,
			CurrentStepID: integrationStepID,
			FlowKey:       state.FlowKey,
		})
	}
}

func (e *testEnv) wrapSubscriberHandler(
	handlerName, topic string,
	inner message.NoPublishHandlerFunc,
) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		e.recordSubscriberAttempt(handlerName, topic)
		if err := e.applySubscriberTestHook(handlerName, msg); err != nil {
			return err
		}
		err := e.handleTracedSubscriber(topic, msg, inner)
		if err == nil {
			e.recordSubscriberSuccess(handlerName)
		}
		return err
	}
}

func (e *testEnv) applySubscriberTestHook(handlerName string, msg *message.Message) error {
	if handlerName != "record_payout_audit_subscriber" {
		return nil
	}
	var cmd payoutscommands.RecordPayoutAudit
	if err := json.Unmarshal(msg.Payload, &cmd); err != nil {
		return nil
	}
	if e.shouldFailAudit(cmd.PayoutID) {
		return failure.Retryable(errors.New("injected transient record_payout_audit failure"))
	}
	return nil
}

func (e *testEnv) handleTracedSubscriber(
	topic string,
	msg *message.Message,
	inner message.NoPublishHandlerFunc,
) error {
	meta := make(map[string]string, len(msg.Metadata))
	for key, value := range msg.Metadata {
		meta[key] = value
	}
	ctx := trace.ForMessageMetadata(msg.Context(), e.rec, meta)

	switch topic {
	case payoutsmessaging.TopicPrepareBankSubmission, payoutsmessaging.TopicRecordPayoutAudit:
		if eventID := strings.TrimSpace(meta[cqrsmessaging.MetaEventID]); eventID != "" {
			if policyState, ok := e.rec.LookupTraceState(outboxPolicyKey(eventID)); ok && policyState.FlowKey != "" {
				ctx = choreo.WithTraceState(ctx, policyState)
			}
		}
	}

	if choreo.FlowKeyFromContext(ctx) == "" {
		return inner(msg)
	}

	switch topic {
	case expensescontracts.TopicExpenseApprovedV2:
		contract := strings.TrimSpace(meta[cqrsmessaging.MetaType])
		if contract == "" {
			contract = topic
		}
		return e.rec.BoundedContext("payouts").RunInStep(ctx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryInboundACL,
			Name:         "ExpenseApproved Inbound ACL",
			Contract:     contract,
			Mapping:      contract + " -> payouts",
		}, func(aclCtx context.Context) error {
			msg.SetContext(aclCtx)
			return e.rec.BoundedContext("payouts").RunInStep(aclCtx, &choreo.Step{
				Kind: choreo.KindPolicy,
				Name: "ExpenseApprovedPolicy",
			}, func(policyCtx context.Context) error {
				msg.SetContext(policyCtx)
				return inner(msg)
			})
		})
	case payoutsmessaging.TopicPrepareBankSubmission, payoutsmessaging.TopicRecordPayoutAudit:
		msg.SetContext(ctx)
		return inner(msg)
	default:
		msg.SetContext(ctx)
		return inner(msg)
	}
}
