package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"golang.org/x/sync/errgroup"

	ledgerpersist "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	ledgerproj "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/projections"
	ledgersub "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/subscribers"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/gateways"
	transfermsg "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/messaging"
	transferpersist "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	transferproj "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/projections"
	transferreact "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/reactors"
	transfersub "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/subscribers"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public"
)

type Worker struct {
	TransfersDaemon *consumer.Daemon
	LedgerDaemon    *consumer.Daemon
	Forwarder       interface{ Run(context.Context) error }
	Router          *message.Router
	Close           func() error
}

func NewWorker(_ context.Context, cfg Config, app *App) (w *Worker, retErr error) {
	wmLogger := watermill.NewStdLogger(false, false)

	var closers []func() error
	defer func() {
		if retErr != nil {
			for i := len(closers) - 1; i >= 0; i-- {
				_ = closers[i]()
			}
		}
	}()

	// 1. NATS JetStream publisher & subscribers.
	natsPub, err := transfermsg.NewNATSPublisher(cfg.NATSURL, wmLogger)
	if err != nil {
		return nil, err
	}
	closers = append(closers, natsPub.Close)

	natsNotifySub, err := transfermsg.NewNATSSubscriber(cfg.NATSURL, "transfers-notify-customer", wmLogger)
	if err != nil {
		return nil, err
	}
	closers = append(closers, natsNotifySub.Close)

	natsLedgerSub, err := transfermsg.NewNATSSubscriber(cfg.NATSURL, "ledger-transfer-settled", wmLogger)
	if err != nil {
		return nil, err
	}
	closers = append(closers, natsLedgerSub.Close)

	natsLedgerV2Sub, err := transfermsg.NewNATSSubscriber(cfg.NATSURL, "ledger-transfer-settled-v2", wmLogger)
	if err != nil {
		return nil, err
	}
	closers = append(closers, natsLedgerV2Sub.Close)

	// 2. Transactional SQL outbox forwarder (isolated from consumer middleware!).
	outboxSub, err := transfermsg.NewOutboxSubscriber(app.Pool, wmLogger)
	if err != nil {
		return nil, err
	}
	closers = append(closers, outboxSub.Close)

	fwd, err := transfermsg.NewOutboxForwarder(outboxSub, natsPub, wmLogger)
	if err != nil {
		return nil, err
	}

	// 3. Consumer router with per-handler middleware order:
	//    PoisonQueueWithFilter -> bounded Retry -> Recoverer -> handler.
	router, err := message.NewRouter(message.RouterConfig{}, wmLogger)
	if err != nil {
		return nil, err
	}
	closers = append(closers, router.Close)
	poisonMW, err := middleware.PoisonQueueWithFilter(natsPub, public.TopicPoison, func(err error) bool {
		return failure.IsPermanent(err) || command.IsRejected(err)
	})
	if err != nil {
		return nil, err
	}
	retryMW := middleware.Retry{
		MaxRetries:      3,
		InitialInterval: 200 * time.Millisecond,
		MaxInterval:     2 * time.Second,
		ShouldRetry: func(params middleware.RetryParams) bool {
			err := params.Err
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return false
			}
			if failure.IsPermanent(err) || command.IsRejected(err) {
				return false
			}
			return true
		},
	}

	notifyHandler := router.AddConsumerHandler(
		"transfers.notify_customer_of_settlement",
		public.TopicNotifyCustomerOfSettlementV1,
		natsNotifySub,
		transfersub.NewNotifyCustomerSubscriber(app.CmdBus),
	)
	notifyHandler.AddMiddleware(poisonMW, retryMW.Middleware, middleware.Recoverer)

	ledgerHandler := router.AddConsumerHandler(
		"ledger.transfer_settled_inbound_acl",
		public.TopicTransferSettledV1,
		natsLedgerSub,
		ledgersub.NewTransferSettledSubscriber(app.CmdBus),
	)
	ledgerHandler.AddMiddleware(poisonMW, retryMW.Middleware, middleware.Recoverer)

	ledgerV2Handler := router.AddConsumerHandler(
		"ledger.transfer_settled_v2_inbound_acl",
		public.TopicTransferSettledV2,
		natsLedgerV2Sub,
		ledgersub.NewTransferSettledV2Subscriber(app.CmdBus),
	)
	ledgerV2Handler.AddMiddleware(poisonMW, retryMW.Middleware, middleware.Recoverer)

	// 4. Outbound HTTP gateway clients (bounded timeouts).
	httpClient := &http.Client{Timeout: 5 * time.Second}
	providerClient := gateways.NewPaymentProviderClient(cfg.PaymentProviderURL, httpClient)
	notifClient := gateways.NewNotificationGatewayClient(cfg.NotificationGatewayURL, httpClient)

	// 5. Transfers consumer.Daemon (schema-qualified transfers.consumer_*).
	tReg := consumer.NewRegistry()
	if err := tReg.AddTxProjection(transferproj.NewTransferAuditLogProjection(app.Crypto.RedactedCodec), consumer.WithStartFromBeginning()); err != nil {
		return nil, err
	}
	if err := tReg.AddTxReactor(
		transferreact.NewSettlementOutboxReactor(app.Crypto.RedactedCodec, wmLogger),
		consumer.WithStartFromBeginning(),
		consumer.OnEventTypes("TransferSettled"),
	); err != nil {
		return nil, err
	}
	if err := tReg.AddReactor(
		transferreact.NewProviderSubmissionReactor(app.Crypto.RedactedCodec, providerClient, app.CmdBus),
		consumer.WithStartFromBeginning(),
		consumer.OnEventTypes("TransferInitiated"),
	); err != nil {
		return nil, err
	}
	if err := tReg.AddReactor(
		transferreact.NewNotificationReactor(app.Crypto.RedactedCodec, notifClient),
		consumer.WithStartFromBeginning(),
		consumer.OnEventTypes("TransferNotificationDispatched", "TransferFailed"),
	); err != nil {
		return nil, err
	}

	tStore := transferpersist.NewEventStore()
	tDaemon, err := consumer.New(
		app.Pool,
		tStore,
		tReg,
		consumer.WithInstancesTable(transferpersist.ConsumerInstances),
		consumer.WithAssignmentsTable(transferpersist.ConsumerAssignments),
		consumer.WithCheckpointsTable(transferpersist.ConsumerCheckpoints),
		consumer.WithLeaderLeasesTable(transferpersist.ConsumerLeaderLeases),
	)
	if err != nil {
		return nil, fmt.Errorf("create transfers consumer daemon: %w", err)
	}

	// 6. Ledger consumer.Daemon (schema-qualified ledger.consumer_*).
	lReg := consumer.NewRegistry()
	if err := lReg.AddTxProjection(ledgerproj.NewJournalEntriesProjection(), consumer.WithStartFromBeginning()); err != nil {
		return nil, err
	}
	if err := lReg.AddTxProjection(ledgerproj.NewComplianceReviewsProjection(), consumer.WithStartFromBeginning()); err != nil {
		return nil, err
	}
	lStore := ledgerpersist.NewEventStore()
	lDaemon, err := consumer.New(
		app.Pool,
		lStore,
		lReg,
		consumer.WithInstancesTable(ledgerpersist.ConsumerInstances),
		consumer.WithAssignmentsTable(ledgerpersist.ConsumerAssignments),
		consumer.WithCheckpointsTable(ledgerpersist.ConsumerCheckpoints),
		consumer.WithLeaderLeasesTable(ledgerpersist.ConsumerLeaderLeases),
	)
	if err != nil {
		return nil, fmt.Errorf("create ledger consumer daemon: %w", err)
	}

	closeFn := func() error {
		var errs []error
		if err := router.Close(); err != nil {
			errs = append(errs, err)
		}
		if err := outboxSub.Close(); err != nil {
			errs = append(errs, err)
		}
		if err := natsNotifySub.Close(); err != nil {
			errs = append(errs, err)
		}
		if err := natsLedgerSub.Close(); err != nil {
			errs = append(errs, err)
		}
		if err := natsLedgerV2Sub.Close(); err != nil {
			errs = append(errs, err)
		}
		if err := natsPub.Close(); err != nil {
			errs = append(errs, err)
		}
		return errors.Join(errs...)
	}

	return &Worker{
		TransfersDaemon: tDaemon,
		LedgerDaemon:    lDaemon,
		Forwarder:       fwd,
		Router:          router,
		Close:           closeFn,
	}, nil
}

func (w *Worker) Run(ctx context.Context) error {
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error { return w.Forwarder.Run(gctx) })
	g.Go(func() error { return w.Router.Run(gctx) })
	g.Go(func() error { return w.TransfersDaemon.Start(gctx) })
	g.Go(func() error { return w.LedgerDaemon.Start(gctx) })
	return g.Wait()
}
