package bootstrap

import (
	"fmt"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"

	expensescontracts "treasury-ledger/backend/internal/component/expenses/public/events"
	payoutsmessaging "treasury-ledger/backend/internal/component/payouts/infra/messaging"
	"treasury-ledger/backend/internal/component/payouts/infra/subscribers"
)

const defaultPubSubBuffer = 1024

// PubSub combines Watermill publisher and subscriber capabilities for the broker.
type PubSub interface {
	message.Publisher
	message.Subscriber
}

type routerHandler struct {
	handle message.NoPublishHandlerFunc
	name   string
	topic  string
}

func newDefaultPubSub(logger watermill.LoggerAdapter) *gochannel.GoChannel {
	return gochannel.NewGoChannel(
		gochannel.Config{
			OutputChannelBuffer: defaultPubSubBuffer,
			Persistent:          true,
			PreserveContext:     false,
		},
		logger,
	)
}

func setupMessaging(
	pool *pgxpool.Pool,
	pubsub PubSub,
	router *message.Router,
	cmdBus *command.Bus,
	logger watermill.LoggerAdapter,
) (*message.Router, *forwarder.Forwarder, error) {
	if router == nil {
		created, err := payoutsmessaging.NewRouter(logger)
		if err != nil {
			return nil, nil, fmt.Errorf("messaging router: %w", err)
		}
		router = created
	}

	expenseApproved := subscribers.NewExpenseApprovedSubscriber(cmdBus)
	prepareBank := subscribers.NewPrepareBankSubmissionSubscriber(cmdBus)
	recordAudit := subscribers.NewRecordPayoutAuditSubscriber(cmdBus)

	var (
		publisher  message.Publisher  = pubsub
		subscriber message.Subscriber = pubsub
	)

	handlers := []routerHandler{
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
		if _, err := payoutsmessaging.AddConsumerHandler(
			router,
			handler.name,
			handler.topic,
			subscriber,
			publisher,
			handler.handle,
		); err != nil {
			return nil, nil, fmt.Errorf("register %s: %w", handler.name, err)
		}
	}

	middlewares, err := payoutsmessaging.HandlerMiddlewares(publisher)
	if err != nil {
		return nil, nil, fmt.Errorf("outbox forwarder middlewares: %w", err)
	}
	outboxForwarder, err := payoutsmessaging.NewOutboxForwarder(pool, publisher, logger, middlewares)
	if err != nil {
		return nil, nil, fmt.Errorf("outbox forwarder: %w", err)
	}
	return router, outboxForwarder, nil
}
