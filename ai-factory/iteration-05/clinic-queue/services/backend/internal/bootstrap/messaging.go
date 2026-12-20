package bootstrap

import (
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
)

type messagingRuntime struct {
	broker           *gochannel.GoChannel
	relayPublisher   message.Publisher
	routerPublisher  message.Publisher
	routerSubscriber message.Subscriber
}

func newMessaging(opts Options) *messagingRuntime {
	broker := gochannel.NewGoChannel(gochannel.Config{
		OutputChannelBuffer: 1024,
	}, watermill.NopLogger{})

	relayPublisher := message.Publisher(broker)
	if opts.PublisherWrapper != nil {
		relayPublisher = opts.PublisherWrapper(broker)
	}

	routerPublisher := message.Publisher(broker)
	routerSubscriber := message.Subscriber(broker)
	if opts.SubscriberWrapper != nil {
		routerSubscriber = opts.SubscriberWrapper(broker)
	}

	return &messagingRuntime{
		broker:           broker,
		relayPublisher:   relayPublisher,
		routerPublisher:  routerPublisher,
		routerSubscriber: routerSubscriber,
	}
}
