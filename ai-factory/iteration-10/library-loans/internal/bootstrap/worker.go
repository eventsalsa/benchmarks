package bootstrap

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	"library-loans/internal/lending/infra/messaging"
	"library-loans/internal/lending/infra/subscribers"
	pubevents "library-loans/internal/lending/public/events"
)

type Worker struct {
	forwarder *forwarder.Forwarder
	router    *message.Router
	pub       message.Publisher
	loanOpen  message.Subscriber
	loanRet   message.Subscriber
	feeSub    message.Subscriber
}

func BuildWorker(pool *pgxpool.Pool, app *LendingApp, natsURL string, logger watermill.LoggerAdapter) (*Worker, error) {
	if logger == nil {
		logger = watermill.NewStdLogger(false, false)
	}
	natsCfg := messaging.NATSConfig{
		URL:         natsURL,
		QueuePrefix: "lending-worker",
	}
	pub, err := messaging.NewNATSPublisher(natsCfg, logger)
	if err != nil {
		return nil, fmt.Errorf("create nats publisher: %w", err)
	}
	fwd, err := messaging.NewOutboxForwarder(pool, pub, logger)
	if err != nil {
		_ = pub.Close()
		return nil, fmt.Errorf("create outbox forwarder: %w", err)
	}
	loanOpenSub, err := messaging.NewNATSSubscriber(natsCfg, "lending_loan_opened", logger)
	if err != nil {
		_ = fwd.Close()
		_ = pub.Close()
		return nil, fmt.Errorf("create loan_opened subscriber: %w", err)
	}
	loanRetSub, err := messaging.NewNATSSubscriber(natsCfg, "lending_loan_returned", logger)
	if err != nil {
		_ = loanOpenSub.Close()
		_ = fwd.Close()
		_ = pub.Close()
		return nil, fmt.Errorf("create loan_returned subscriber: %w", err)
	}

	feeSub, err := messaging.NewNATSSubscriber(natsCfg, "lending_late_fee_assessed", logger)
	if err != nil {
		_ = loanRetSub.Close()
		_ = loanOpenSub.Close()
		_ = fwd.Close()
		_ = pub.Close()
		return nil, fmt.Errorf("create late_fee_assessed subscriber: %w", err)
	}

	router, err := message.NewRouter(message.RouterConfig{}, logger)
	if err != nil {
		_ = feeSub.Close()
		_ = loanRetSub.Close()
		_ = loanOpenSub.Close()
		_ = fwd.Close()
		_ = pub.Close()
		return nil, fmt.Errorf("create subscriber router: %w", err)
	}

	handlers := subscribers.NewLoanEventHandlers(app.CommandBus)
	hOpened := router.AddConsumerHandler(
		"lending.loan_opened",
		pubevents.TopicLoanOpenedV1,
		loanOpenSub,
		handlers.HandleLoanOpened,
	)
	if err := messaging.AttachSubscriberMiddlewares(hOpened, pub); err != nil {
		_ = feeSub.Close()
		_ = loanRetSub.Close()
		_ = loanOpenSub.Close()
		_ = fwd.Close()
		_ = pub.Close()
		return nil, fmt.Errorf("attach loan_opened middlewares: %w", err)
	}
	hReturned := router.AddConsumerHandler(
		"lending.loan_returned",
		pubevents.TopicLoanReturnedV1,
		loanRetSub,
		handlers.HandleLoanReturned,
	)
	if err := messaging.AttachSubscriberMiddlewares(hReturned, pub); err != nil {
		_ = feeSub.Close()
		_ = loanRetSub.Close()
		_ = loanOpenSub.Close()
		_ = fwd.Close()
		_ = pub.Close()
		return nil, fmt.Errorf("attach loan_returned middlewares: %w", err)
	}
	feeHandlers := subscribers.NewLateFeeEventHandlers(pool, app.CommandBus)
	hFeeAssessed := router.AddConsumerHandler(
		"lending.late_fee_assessed",
		pubevents.TopicLateFeeAssessedV1,
		feeSub,
		feeHandlers.HandleLateFeeAssessed,
	)
	if err := messaging.AttachSubscriberMiddlewares(hFeeAssessed, pub); err != nil {
		_ = feeSub.Close()
		_ = loanRetSub.Close()
		_ = loanOpenSub.Close()
		_ = fwd.Close()
		_ = pub.Close()
		return nil, fmt.Errorf("attach late_fee_assessed middlewares: %w", err)
	}

	return &Worker{
		forwarder: fwd,
		router:    router,
		pub:       pub,
		loanOpen:  loanOpenSub,
		loanRet:   loanRetSub,
		feeSub:    feeSub,
	}, nil
}

func (w *Worker) Run(ctx context.Context) error {
	errCh := make(chan error, 2)
	go func() {
		errCh <- w.forwarder.Run(ctx)
	}()
	go func() {
		errCh <- w.router.Run(ctx)
	}()
	select {
	case <-ctx.Done():
		w.Close()
		return nil
	case err := <-errCh:
		w.Close()
		return err
	}
}

func (w *Worker) Close() {
	_ = w.forwarder.Close()
	_ = w.router.Close()
	_ = w.feeSub.Close()
	_ = w.loanOpen.Close()
	_ = w.loanRet.Close()
	_ = w.pub.Close()
}
