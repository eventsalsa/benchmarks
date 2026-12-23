package messaging

import (
	"errors"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/command"
	"example.com/library-lending/backend/internal/component/lending/infra/reactors"
	"example.com/library-lending/backend/internal/component/lending/infra/subscribers"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
)

const PoisonTopic = "eventsalsa.poison"

// PolicyHandlerWrapper optionally decorates each policy handler at composition time.
type PolicyHandlerWrapper func(policyName string, next message.NoPublishHandlerFunc) message.NoPublishHandlerFunc

// NewPolicyRouter registers the five lending policies behind the standard poison/retry/recoverer chain.
func NewPolicyRouter(
	logger watermill.LoggerAdapter,
	broker message.Subscriber,
	handlers subscribers.Handlers,
	wrap PolicyHandlerWrapper,
) (*message.Router, error) {
	brokerPub, ok := broker.(message.Publisher)
	if !ok {
		return nil, fmt.Errorf("policy router broker must implement message.Publisher")
	}
	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: 5 * time.Second}, logger)
	if err != nil {
		return nil, fmt.Errorf("create policy router: %w", err)
	}
	poison, err := middleware.PoisonQueueWithFilter(brokerPub, PoisonTopic, func(error) bool { return true })
	if err != nil {
		return nil, fmt.Errorf("create poison queue middleware: %w", err)
	}
	retry := middleware.Retry{
		MaxRetries:      3,
		InitialInterval: 50 * time.Millisecond,
		MaxInterval:     500 * time.Millisecond,
		Multiplier:      2,
		ShouldRetry: func(params middleware.RetryParams) bool {
			if params.Err == nil {
				return false
			}
			if command.IsRejected(params.Err) || errors.Is(params.Err, subscribers.ErrPermanent) {
				return false
			}
			return true
		},
		Logger: logger,
	}
	router.AddMiddleware(poison, retry.Middleware, middleware.Recoverer)

	add := func(policyName, topic string, fn message.NoPublishHandlerFunc) {
		if wrap != nil {
			fn = wrap(policyName, fn)
		}
		router.AddConsumerHandler(policyName, topic, broker, fn)
	}
	add("CheckoutCopyPolicy", reactors.InternalTopicLoanCheckedOut, handlers.CheckoutCopyPolicy)
	add("CopyDispositionPolicy", reactors.InternalTopicLoanReturned, handlers.CopyDispositionPolicy)
	add("LateFeePolicy", reactors.InternalTopicLoanReturned, handlers.LateFeePolicy)
	add("ReturnAuditPolicy", reactors.InternalTopicLoanReturned, handlers.ReturnAuditPolicy)
	add("PatronSuspensionPolicy", reactors.InternalTopicLateFee, handlers.PatronSuspensionPolicy)
	return router, nil
}
