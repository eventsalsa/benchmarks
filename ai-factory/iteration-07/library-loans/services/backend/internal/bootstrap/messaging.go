package bootstrap

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"

	messaging "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/messaging"
	subscribers "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/subscribers"
	publiceventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events/v1"
)

const (
	loanReturnedHandlerName              = "loan_returned_subscriber"
	lateReturnRecordedHandlerName        = "late_return_recorded_subscriber"
	reservationClaimRequestedHandlerName = "reservation_claim_requested_subscriber"
	patronLateFeesHandlerName            = "patron_late_fees_projector"
	defaultBrokerChannelBuffer           = 1024
)

type messagingWiring struct {
	broker    *gochannel.GoChannel
	router    *message.Router
	forwarder *forwarder.Forwarder
}

func newMessaging(
	pool *pgxpool.Pool,
	commandBus *command.Bus,
	clock func() time.Time,
	logger watermill.LoggerAdapter,
	subscriberMiddleware func(string, message.NoPublishHandlerFunc) message.NoPublishHandlerFunc,
) (*messagingWiring, error) {
	broker := gochannel.NewGoChannel(gochannel.Config{
		OutputChannelBuffer: defaultBrokerChannelBuffer,
	}, logger)

	router, err := messaging.NewRouter(broker, logger)
	if err != nil {
		return nil, fmt.Errorf("create router: %w", err)
	}

	reservationPolicy := subscribers.NewReservationPolicySubscriber(commandBus)
	reservationPolicyHandle := reservationPolicy.Handle
	if subscriberMiddleware != nil {
		reservationPolicyHandle = subscriberMiddleware(loanReturnedHandlerName, reservationPolicyHandle)
	}
	router.AddNoPublisherHandler(
		loanReturnedHandlerName,
		publiceventsv1.TopicLoanReturnedV1,
		broker,
		reservationPolicyHandle,
	)

	lateReturnRecorded := subscribers.NewLateReturnRecordedSubscriber(commandBus, clock)
	lateReturnRecordedHandle := lateReturnRecorded.Handle
	if subscriberMiddleware != nil {
		lateReturnRecordedHandle = subscriberMiddleware(lateReturnRecordedHandlerName, lateReturnRecordedHandle)
	}
	router.AddNoPublisherHandler(
		lateReturnRecordedHandlerName,
		publiceventsv1.TopicLateReturnRecordedV1,
		broker,
		lateReturnRecordedHandle,
	)

	reservationClaimPolicy := subscribers.NewReservationClaimPolicySubscriber(commandBus)
	reservationClaimPolicyHandle := reservationClaimPolicy.Handle
	if subscriberMiddleware != nil {
		reservationClaimPolicyHandle = subscriberMiddleware(reservationClaimRequestedHandlerName, reservationClaimPolicyHandle)
	}
	router.AddNoPublisherHandler(
		reservationClaimRequestedHandlerName,
		publiceventsv1.TopicReservationClaimRequestedV1,
		broker,
		reservationClaimPolicyHandle,
	)

	projector := subscribers.NewPatronLateFeesProjector(pool)
	projectorHandle := projector.Handle
	if subscriberMiddleware != nil {
		projectorHandle = subscriberMiddleware(patronLateFeesHandlerName, projectorHandle)
	}
	router.AddNoPublisherHandler(
		patronLateFeesHandlerName,
		publiceventsv1.TopicLateFeeAssessedV1,
		broker,
		projectorHandle,
	)

	outboxForwarder, err := messaging.NewForwarder(pool, broker, router, logger)
	if err != nil {
		return nil, fmt.Errorf("create outbox forwarder: %w", err)
	}

	return &messagingWiring{
		broker:    broker,
		router:    router,
		forwarder: outboxForwarder,
	}, nil
}
