package bootstrap

import (
	"context"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"

	"eventsalsa.dev/consumer"

	expensesreactors "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/infra/reactors"
	expensespublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public"
	payoutsmessaging "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/infra/messaging"
	payoutssubscribers "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/infra/subscribers"
	payoutspublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public"
)

const (
	goChannelBufferSize = 1024
	subscriberHandler   = "expense-approved-subscriber"
)

func (a *App) initMessaging(ctx context.Context, cfg Config) (consumer.Reactor, error) {
	channel := gochannel.NewGoChannel(gochannel.Config{
		OutputChannelBuffer: goChannelBufferSize,
		Persistent:          false,
	}, watermill.NopLogger{})
	a.channel = channel

	rawPublisher := message.Publisher(channel)
	rawSubscriber := message.Subscriber(channel)
	if cfg.Hooks.OnBroker != nil {
		cfg.Hooks.OnBroker(rawPublisher, rawSubscriber)
	}

	relayPublisher := rawPublisher
	if cfg.Hooks.WrapPublisher != nil {
		relayPublisher = cfg.Hooks.WrapPublisher(rawPublisher)
	}
	var relay consumer.Reactor = expensesreactors.NewApprovedRelay(
		relayPublisher,
		expensespublic.ExpenseApprovedV2Topic,
	)
	if cfg.Hooks.WrapExpensesRelay != nil {
		relay = cfg.Hooks.WrapExpensesRelay(relay)
	}

	subscriber := payoutssubscribers.NewExpenseApprovedSubscriber(a.commands)
	var handler message.NoPublishHandlerFunc = func(msg *message.Message) error {
		return subscriber.HandleMessage(msg)
	}
	if cfg.Hooks.WrapInboundHandler != nil {
		handler = cfg.Hooks.WrapInboundHandler(handler)
	}

	router, err := payoutsmessaging.NewRouter(payoutsmessaging.RouterConfig{
		Publisher:   rawPublisher,
		Subscriber:  rawSubscriber,
		Topic:       expensespublic.ExpenseApprovedV2Topic,
		DLQTopic:    payoutspublic.DLQTopic,
		HandlerName: subscriberHandler,
		Handler:     handler,
	})
	if err != nil {
		return nil, err
	}

	routerCtx, routerCancel := context.WithCancel(context.Background())
	a.router = router
	a.routerCancel = routerCancel
	go func() {
		_ = router.Run(routerCtx)
	}()

	select {
	case <-router.Running():
		return relay, nil
	case <-ctx.Done():
		routerCancel()
		_ = channel.Close()
		return nil, ctx.Err()
	}
}
