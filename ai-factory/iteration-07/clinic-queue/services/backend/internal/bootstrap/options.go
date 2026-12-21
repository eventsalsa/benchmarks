package bootstrap

import (
	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
)

// Options configures optional composition decorators and inner command middlewares.
type Options struct {
	commandMiddlewares  []command.Middleware
	eventStoreDecorator func(bc string, inner store.EventStore) store.EventStore
	projectionDecorator func(bc string, inner cqrspostgres.Projection) cqrspostgres.Projection
	reactorDecorator    func(bc string, inner consumer.Reactor) consumer.Reactor
	publisherDecorator  func(inner message.Publisher) message.Publisher
	subscriberDecorator func(inner message.Subscriber) message.Subscriber
}

// Option configures bootstrap Options.
type Option func(*Options)

// WithCommandMiddlewares injects inner command middlewares after DisallowNestedCommandMiddleware
// and before RetryMiddleware.
func WithCommandMiddlewares(mws ...command.Middleware) Option {
	return func(o *Options) {
		o.commandMiddlewares = append(o.commandMiddlewares, mws...)
	}
}

// WithEventStoreDecorator wraps each bounded context's event store.
func WithEventStoreDecorator(fn func(bc string, inner store.EventStore) store.EventStore) Option {
	return func(o *Options) { o.eventStoreDecorator = fn }
}

// WithProjectionDecorator wraps each inline projection.
func WithProjectionDecorator(fn func(bc string, inner cqrspostgres.Projection) cqrspostgres.Projection) Option {
	return func(o *Options) { o.projectionDecorator = fn }
}

// WithReactorDecorator wraps each outbound relay reactor.
func WithReactorDecorator(fn func(bc string, inner consumer.Reactor) consumer.Reactor) Option {
	return func(o *Options) { o.reactorDecorator = fn }
}

// WithPublisherDecorator wraps the cross-context Watermill publisher.
func WithPublisherDecorator(fn func(inner message.Publisher) message.Publisher) Option {
	return func(o *Options) { o.publisherDecorator = fn }
}

// WithSubscriberDecorator wraps the cross-context Watermill subscriber.
func WithSubscriberDecorator(fn func(inner message.Subscriber) message.Subscriber) Option {
	return func(o *Options) { o.subscriberDecorator = fn }
}
