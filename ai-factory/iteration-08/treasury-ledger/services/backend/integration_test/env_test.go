//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrsper "eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"

	"treasury-ledger/backend/internal/bootstrap"
	expensesdomain "treasury-ledger/backend/internal/component/expenses/domain"
	expensescqrs "treasury-ledger/backend/internal/component/expenses/infra/cqrs"
	expensespersistence "treasury-ledger/backend/internal/component/expenses/infra/persistence"
	expensesprojections "treasury-ledger/backend/internal/component/expenses/infra/projections"
	expensesreactors "treasury-ledger/backend/internal/component/expenses/infra/reactors"
	expensescontracts "treasury-ledger/backend/internal/component/expenses/public/events"
	payoutsdomain "treasury-ledger/backend/internal/component/payouts/domain"
	payoutscqrs "treasury-ledger/backend/internal/component/payouts/infra/cqrs"
	payoutsgateways "treasury-ledger/backend/internal/component/payouts/infra/gateways"
	payoutsmessaging "treasury-ledger/backend/internal/component/payouts/infra/messaging"
	payoutspersistence "treasury-ledger/backend/internal/component/payouts/infra/persistence"
	payoutsprojections "treasury-ledger/backend/internal/component/payouts/infra/projections"
	payoutsreactors "treasury-ledger/backend/internal/component/payouts/infra/reactors"
	payoutssubscribers "treasury-ledger/backend/internal/component/payouts/infra/subscribers"
	deliveryhttp "treasury-ledger/backend/internal/delivery/http"
	"treasury-ledger/backend/internal/shared"
)

type poisonMessageRecord struct {
	Topic    string
	Metadata map[string]string
	Payload  []byte
}

type capturingPublisher struct {
	inner    message.Publisher
	onPoison func(poisonMessageRecord)
}

func (p *capturingPublisher) Publish(topic string, msgs ...*message.Message) error {
	if topic == payoutsmessaging.TopicPoison && p.onPoison != nil {
		for _, msg := range msgs {
			meta := make(map[string]string, len(msg.Metadata))
			for k, v := range msg.Metadata {
				meta[k] = v
			}
			p.onPoison(poisonMessageRecord{
				Topic:    topic,
				Metadata: meta,
				Payload:  append([]byte(nil), msg.Payload...),
			})
		}
	}
	return p.inner.Publish(topic, msgs...)
}

func (p *capturingPublisher) Close() error {
	return p.inner.Close()
}

type consumerPoisonRecord struct {
	HandlerName string
	Events      []store.PersistedEvent
	Cause       error
}

type testEnv struct {
	rec *choreo.Recorder

	cmdBus   *command.Bus
	queryBus *query.Bus

	rawPubSub    *gochannel.GoChannel
	capturePub   *capturingPublisher
	tracedPub    message.Publisher
	router       *message.Router
	forwarder    *forwarder.Forwarder
	expensesDmn  *consumer.Daemon
	payoutsDmn   *consumer.Daemon
	httpServer   *httptest.Server
	httpClient   *http.Client
	bankStub     *bankStub
	watermillLog watermill.LoggerAdapter

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	runErr chan error

	mu                  sync.Mutex
	poisonMessages      []poisonMessageRecord
	consumerPoison      []consumerPoisonRecord
	subscriberAttempts  map[string]int
	subscriberSuccesses map[string]int
	auditFailPayout     string
	auditAttempts       int
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	resetDB(t)

	e := &testEnv{
		rec:                 testRecorder,
		runErr:              make(chan error, 8),
		subscriberAttempts:  make(map[string]int),
		subscriberSuccesses: make(map[string]int),
	}
	t.Cleanup(func() { e.stop(t) })
	e.bankStub = newBankStub(t)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	e.watermillLog = watermill.NewSlogLogger(logger)
	storeLogger := shared.NewStoreLogger(logger)

	var err error
	e.cmdBus, err = newTracedCommandBus(e.rec)
	if err != nil {
		t.Fatalf("command bus: %v", err)
	}
	e.queryBus, err = bootstrap.NewQueryBus()
	if err != nil {
		t.Fatalf("query bus: %v", err)
	}

	e.rawPubSub = gochannel.NewGoChannel(gochannel.Config{
		OutputChannelBuffer: 1024,
		Persistent:          true,
		PreserveContext:     true,
	}, e.watermillLog)
	e.capturePub = &capturingPublisher{inner: e.rawPubSub, onPoison: e.recordPoisonMessage}
	e.tracedPub = newTracedWatermillPublisher(e.rec, e.capturePub)

	expensesDaemon, err := e.setupExpensesModule(storeLogger)
	if err != nil {
		t.Fatalf("setup expenses module: %v", err)
	}
	payoutsDaemon, err := e.setupPayoutsModule(storeLogger)
	if err != nil {
		t.Fatalf("setup payouts module: %v", err)
	}
	e.expensesDmn = expensesDaemon
	e.payoutsDmn = payoutsDaemon

	if err := e.setupMessaging(storeLogger); err != nil {
		t.Fatalf("setup messaging: %v", err)
	}
	if err := e.setupHTTP(); err != nil {
		t.Fatalf("setup http server: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	e.ctx = ctx
	e.cancel = cancel
	e.startRunner(ctx, "router", e.router.Run)
	e.startRunner(ctx, "forwarder", e.forwarder.Run)
	e.startRunner(ctx, "expenses daemon", e.expensesDmn.Start)
	e.startRunner(ctx, "payouts daemon", e.payoutsDmn.Start)

	readyCtx, readyCancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer readyCancel()
	select {
	case <-e.router.Running():
	case <-readyCtx.Done():
		t.Fatalf("watermill router not ready: %v", readyCtx.Err())
	}
	select {
	case <-e.forwarder.Running():
	case <-readyCtx.Done():
		t.Fatalf("outbox forwarder not ready: %v", readyCtx.Err())
	}
	if err := e.expensesDmn.WaitReady(readyCtx); err != nil {
		t.Fatalf("expenses daemon ready: %v", err)
	}
	if err := e.payoutsDmn.WaitReady(readyCtx); err != nil {
		t.Fatalf("payouts daemon ready: %v", err)
	}

	return e
}

func (e *testEnv) startRunner(ctx context.Context, name string, run func(context.Context) error) {
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		if err := run(ctx); err != nil &&
			!errors.Is(err, context.Canceled) &&
			!errors.Is(err, context.DeadlineExceeded) {
			e.runErr <- fmt.Errorf("%s: %w", name, err)
		}
	}()
}

func (e *testEnv) stop(t *testing.T) {
	t.Helper()
	if e.cancel != nil {
		e.cancel()
	}
	e.wg.Wait()
	close(e.runErr)
	for err := range e.runErr {
		t.Errorf("integration runner exited with error: %v", err)
	}
	if e.httpServer != nil {
		e.httpServer.Close()
	}
	if e.bankStub != nil {
		e.bankStub.close()
	}
	if e.rawPubSub != nil {
		_ = e.rawPubSub.Close()
	}
}

func (e *testEnv) setupExpensesModule(storeLogger store.Logger) (*consumer.Daemon, error) {
	rawStore := expensespersistence.NewEventStore()
	gatedStore := newGatedEventStore(e.rec, "expenses", rawStore)

	codec, err := expensespersistence.NewExpenseCodec()
	if err != nil {
		return nil, fmt.Errorf("expenses codec: %w", err)
	}
	inlineProjection := newGatedInlineProjection(e.rec, "expenses", "expense_summaries", expensesprojections.ExpenseSummaries{})

	adapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[expensesdomain.Expense, any]{
		Decider: cqrsper.Decider[expensesdomain.Expense, any]{
			Initial: expensesdomain.InitialExpense,
			Evolve:  expensesdomain.EvolveExpense,
		},
		EventRepository: cqrspostgres.EventRepositoryConfig[any]{
			DB:          testPool,
			EventStore:  gatedStore,
			Reader:      gatedStore,
			Codec:       codec,
			StreamType:  expensespersistence.StreamTypeExpense,
			Projections: []cqrspostgres.Projection{inlineProjection},
		},
		Snapshot: cqrspostgres.SnapshotConfig[expensesdomain.Expense]{
			Store:         expensespersistence.NewSnapshotStore(),
			Codec:         snapshot.JSON[expensesdomain.Expense](),
			Policy:        expensespersistence.NewSnapshotPolicy(),
			SchemaVersion: 1,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("expenses adapter: %w", err)
	}
	if err := expensescqrs.RegisterCommands(e.cmdBus, adapter); err != nil {
		return nil, fmt.Errorf("register expenses commands: %w", err)
	}
	if err := expensescqrs.RegisterQueries(e.queryBus, testPool); err != nil {
		return nil, fmt.Errorf("register expenses queries: %w", err)
	}

	relayRaw := expensesreactors.NewExpenseApprovedRelay(e.tracedPub)
	relayTraced := trace.WrapReactor(e.rec, "expenses", relayRaw, trace.WithReactorAsRelay())
	relay := &gatedReactor{rec: e.rec, raw: relayRaw, traced: relayTraced}

	registry := consumer.NewRegistry()
	if err := registry.AddReactor(
		relay,
		consumer.OnStreamTypes(expensespersistence.StreamTypeExpense),
		consumer.OnEventTypes("ExpenseApproved"),
		consumer.WithPoisonHandler(e.recordConsumerPoison),
	); err != nil {
		return nil, fmt.Errorf("register expense approval relay: %w", err)
	}

	return consumer.New(
		testPool,
		rawStore,
		registry,
		consumer.WithLogger(storeLogger),
		consumer.WithObserver(consumer.NoopObserver{}),
		consumer.WithInstancesTable(expensesConsumerInstancesTable),
		consumer.WithAssignmentsTable(expensesConsumerAssignmentsTable),
		consumer.WithCheckpointsTable(expensesConsumerCheckpointsTable),
		consumer.WithLeaderLeasesTable(expensesConsumerLeaderLeases),
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithPollInterval(50*time.Millisecond),
		consumer.WithDispatcherInterval(50*time.Millisecond),
		consumer.WithBatchPause(50*time.Millisecond),
		consumer.WithHeartbeatInterval(time.Second),
		consumer.WithHeartbeatTimeout(10*time.Second),
		consumer.WithShutdownTimeout(3*time.Second),
	), nil
}

func (e *testEnv) setupPayoutsModule(storeLogger store.Logger) (*consumer.Daemon, error) {
	rawStore := payoutspersistence.NewEventStore()
	gatedStore := newGatedEventStore(e.rec, "payouts", rawStore)

	payoutCodec, err := payoutspersistence.NewPayoutCodec()
	if err != nil {
		return nil, fmt.Errorf("payout codec: %w", err)
	}
	payoutAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[payoutsdomain.Payout, any]{
		Decider: cqrsper.Decider[payoutsdomain.Payout, any]{
			Initial: payoutsdomain.InitialPayout,
			Evolve:  payoutsdomain.EvolvePayout,
		},
		EventRepository: cqrspostgres.EventRepositoryConfig[any]{
			DB:         testPool,
			EventStore: gatedStore,
			Reader:     gatedStore,
			Codec:      payoutCodec,
			StreamType: payoutspersistence.StreamTypePayout,
		},
		Snapshot: cqrspostgres.SnapshotConfig[payoutsdomain.Payout]{
			Store:         payoutspersistence.NewSnapshotStore(),
			Codec:         snapshot.JSON[payoutsdomain.Payout](),
			Policy:        payoutspersistence.NewSnapshotPolicy(),
			SchemaVersion: 1,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("payout adapter: %w", err)
	}
	auditAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[payoutsdomain.PayoutAudit, any]{
		Decider: cqrsper.Decider[payoutsdomain.PayoutAudit, any]{
			Initial: payoutsdomain.InitialPayoutAudit,
			Evolve:  payoutsdomain.EvolvePayoutAudit,
		},
		EventRepository: cqrspostgres.EventRepositoryConfig[any]{
			DB:         testPool,
			EventStore: gatedStore,
			Reader:     gatedStore,
			Codec:      payoutCodec,
			StreamType: payoutspersistence.StreamTypePayoutAudit,
		},
		Snapshot: cqrspostgres.SnapshotConfig[payoutsdomain.PayoutAudit]{
			Store:         payoutspersistence.NewSnapshotStore(),
			Codec:         snapshot.JSON[payoutsdomain.PayoutAudit](),
			Policy:        payoutspersistence.NewSnapshotPolicy(),
			SchemaVersion: 1,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("payout audit adapter: %w", err)
	}
	if err := payoutscqrs.RegisterCommands(e.cmdBus, payoutAdapter, auditAdapter); err != nil {
		return nil, fmt.Errorf("register payouts commands: %w", err)
	}
	if err := payoutscqrs.RegisterQueries(e.queryBus, testPool); err != nil {
		return nil, fmt.Errorf("register payouts queries: %w", err)
	}

	bankClient := trace.WrapHTTPClient(
		e.rec,
		"payouts",
		"BankPayoutGateway",
		&http.Client{Timeout: 5 * time.Second},
		trace.WithOutboundACL("Bank Payout Gateway ACL"),
	)
	gateway := payoutsgateways.NewBankPayoutGateway(e.bankStub.url(), bankClient)

	dispatchRaw := payoutsreactors.NewPayoutDispatchReactor(e.watermillLog)
	dispatchCapture := &outboxPolicyCapture{inner: dispatchRaw, rec: e.rec}
	dispatchTraced := trace.WrapTxReactor(
		e.rec,
		"payouts",
		dispatchCapture,
		trace.WithPolicyName("PayoutDispatchPolicy"),
	)
	dispatchReactor := &gatedTxReactor{rec: e.rec, raw: dispatchRaw, traced: dispatchTraced}

	bankTransferRaw := payoutsreactors.NewBankTransferReactor(e.cmdBus, gateway)
	bankTransferTraced := trace.WrapReactor(
		e.rec,
		"payouts",
		bankTransferRaw,
		trace.WithPolicyName("BankTransferPolicy"),
	)
	bankTransferReactor := &gatedReactor{rec: e.rec, raw: bankTransferRaw, traced: bankTransferTraced}

	retryRaw := payoutsreactors.NewPayoutRetryReactor(e.cmdBus)
	retryTraced := trace.WrapReactor(
		e.rec,
		"payouts",
		retryRaw,
		trace.WithPolicyName("PayoutRetryPolicy"),
	)
	retryReactor := &gatedReactor{rec: e.rec, raw: retryRaw, traced: retryTraced}

	ledgerRaw := payoutsprojections.PayoutLedger{}
	ledgerTraced := trace.WrapTxProjection(
		e.rec,
		"payouts",
		ledgerRaw,
		trace.WithProjectionName("payout_ledger"),
		trace.WithReadModel("payouts.payout_ledger"),
		trace.WithOperation("upsert"),
	)
	ledgerProjection := &gatedTxProjection{rec: e.rec, raw: ledgerRaw, traced: ledgerTraced}

	registry := consumer.NewRegistry()
	if err := registry.AddTxReactor(
		dispatchReactor,
		consumer.OnStreamTypes(payoutspersistence.StreamTypePayout),
		consumer.OnEventTypes("PayoutQueued"),
		consumer.WithPoisonHandler(e.recordConsumerPoison),
	); err != nil {
		return nil, fmt.Errorf("register payout dispatch reactor: %w", err)
	}
	if err := registry.AddReactor(
		bankTransferReactor,
		consumer.OnStreamTypes(payoutspersistence.StreamTypePayout),
		consumer.OnEventTypes("PayoutSubmissionPrepared"),
		consumer.WithMaxRetries(payoutReactorMaxRetries),
		consumer.WithPoisonHandler(e.recordConsumerPoison),
	); err != nil {
		return nil, fmt.Errorf("register bank transfer reactor: %w", err)
	}
	if err := registry.AddReactor(
		retryReactor,
		consumer.OnStreamTypes(payoutspersistence.StreamTypePayout),
		consumer.OnEventTypes("PayoutFailed"),
		consumer.WithMaxRetries(payoutReactorMaxRetries),
		consumer.WithPoisonHandler(e.recordConsumerPoison),
	); err != nil {
		return nil, fmt.Errorf("register payout retry reactor: %w", err)
	}
	if err := registry.AddTxProjection(
		ledgerProjection,
		consumer.OnStreamTypes(
			payoutspersistence.StreamTypePayout,
			payoutspersistence.StreamTypePayoutAudit,
		),
		consumer.WithPoisonHandler(e.recordConsumerPoison),
	); err != nil {
		return nil, fmt.Errorf("register payout ledger projection: %w", err)
	}

	return consumer.New(
		testPool,
		rawStore,
		registry,
		consumer.WithLogger(storeLogger),
		consumer.WithObserver(consumer.NoopObserver{}),
		consumer.WithInstancesTable(payoutsConsumerInstancesTable),
		consumer.WithAssignmentsTable(payoutsConsumerAssignmentsTable),
		consumer.WithCheckpointsTable(payoutsConsumerCheckpointsTable),
		consumer.WithLeaderLeasesTable(payoutsConsumerLeaderLeases),
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithPollInterval(50*time.Millisecond),
		consumer.WithDispatcherInterval(50*time.Millisecond),
		consumer.WithBatchPause(50*time.Millisecond),
		consumer.WithHeartbeatInterval(time.Second),
		consumer.WithHeartbeatTimeout(10*time.Second),
		consumer.WithShutdownTimeout(3*time.Second),
	), nil
}

func (e *testEnv) setupMessaging(storeLogger store.Logger) error {
	router, err := payoutsmessaging.NewRouter(e.watermillLog)
	if err != nil {
		return fmt.Errorf("messaging router: %w", err)
	}
	e.router = router

	expenseApproved := payoutssubscribers.NewExpenseApprovedSubscriber(e.cmdBus)
	prepareBank := payoutssubscribers.NewPrepareBankSubmissionSubscriber(e.cmdBus)
	recordAudit := payoutssubscribers.NewRecordPayoutAuditSubscriber(e.cmdBus)

	handlers := []struct {
		name   string
		topic  string
		handle message.NoPublishHandlerFunc
	}{
		{
			name:   "expense_approved_subscriber",
			topic:  expensescontracts.TopicExpenseApprovedV2,
			handle: expenseApproved.Handle,
		},
		{
			name:   "prepare_bank_submission_subscriber",
			topic:  payoutsmessaging.TopicPrepareBankSubmission,
			handle: prepareBank.Handle,
		},
		{
			name:   "record_payout_audit_subscriber",
			topic:  payoutsmessaging.TopicRecordPayoutAudit,
			handle: recordAudit.Handle,
		},
	}
	for _, handler := range handlers {
		wrapped := e.wrapSubscriberHandler(handler.name, handler.topic, handler.handle)
		if _, err := payoutsmessaging.AddConsumerHandler(
			router,
			handler.name,
			handler.topic,
			e.rawPubSub,
			e.tracedPub,
			wrapped,
		); err != nil {
			return fmt.Errorf("register %s: %w", handler.name, err)
		}
	}

	middlewares, err := payoutsmessaging.HandlerMiddlewares(e.tracedPub)
	if err != nil {
		return fmt.Errorf("outbox forwarder middlewares: %w", err)
	}
	outboxForwarder, err := payoutsmessaging.NewOutboxForwarder(testPool, e.tracedPub, e.watermillLog, middlewares)
	if err != nil {
		return fmt.Errorf("outbox forwarder: %w", err)
	}
	e.forwarder = outboxForwarder
	return nil
}

func (e *testEnv) setupHTTP() error {
	handler := deliveryhttp.NewHandler(e.cmdBus, e.queryBus)
	authenticator := deliveryhttp.NewBearerAuthenticator(testAuthTokens())
	base, err := deliveryhttp.NewServer(handler, authenticator, testWebhookSecret)
	if err != nil {
		return err
	}
	e.httpServer = httptest.NewServer(wrapTracedHTTPHandler(e.rec, base))
	e.httpClient = &http.Client{Timeout: 15 * time.Second}
	return nil
}

func (e *testEnv) recordPoisonMessage(record poisonMessageRecord) {
	e.mu.Lock()
	e.poisonMessages = append(e.poisonMessages, record)
	e.mu.Unlock()
}

func (e *testEnv) recordConsumerPoison(_ context.Context, handlerName string, events []store.PersistedEvent, cause error) error {
	e.mu.Lock()
	e.consumerPoison = append(e.consumerPoison, consumerPoisonRecord{
		HandlerName: handlerName,
		Events:      append([]store.PersistedEvent(nil), events...),
		Cause:       cause,
	})
	e.mu.Unlock()
	return nil
}

func (e *testEnv) poisonMessagesSnapshot() []poisonMessageRecord {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]poisonMessageRecord, len(e.poisonMessages))
	copy(out, e.poisonMessages)
	return out
}

func (e *testEnv) consumerPoisonSnapshot() []consumerPoisonRecord {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]consumerPoisonRecord, len(e.consumerPoison))
	copy(out, e.consumerPoison)
	return out
}

func (e *testEnv) recordSubscriberAttempt(handlerName, _ string) {
	e.mu.Lock()
	e.subscriberAttempts[handlerName]++
	e.mu.Unlock()
}

func (e *testEnv) recordSubscriberSuccess(handlerName string) {
	e.mu.Lock()
	e.subscriberSuccesses[handlerName]++
	e.mu.Unlock()
}

func (e *testEnv) subscriberAttemptCount(handlerName string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.subscriberAttempts[handlerName]
}

func (e *testEnv) subscriberSuccessCount(handlerName string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.subscriberSuccesses[handlerName]
}

func (e *testEnv) setAuditFailurePayout(payoutID string) {
	e.mu.Lock()
	e.auditFailPayout = payoutID
	e.mu.Unlock()
}

func (e *testEnv) shouldFailAudit(payoutID string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.auditFailPayout != "" && e.auditFailPayout == payoutID {
		e.auditAttempts++
		return true
	}
	return false
}

func (e *testEnv) auditRetryAttempts() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.auditAttempts
}
