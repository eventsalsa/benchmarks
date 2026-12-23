package bootstrap

import (
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	consmessaging "clinicqueue.dev/backend/internal/component/consultation/infra/messaging"
	recmessaging "clinicqueue.dev/backend/internal/component/reception/infra/messaging"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
)

type messagingRuntime struct {
	rawPublisher   *gochannel.GoChannel
	relayPublisher message.Publisher
	router         *consmessaging.Router
	daemon         *consumer.Daemon
}

func newMessagingRuntime(
	cfg Config,
	pool *pgxpool.Pool,
	recBundle *recpersistence.Bundle,
	consultationBus *command.Bus,
	crypto *cryptoStack,
) (*messagingRuntime, error) {
	broker, err := consmessaging.NewRouter(consultationBus, crypto.transitEnv, pool, consmessaging.RouterConfig{
		WrapSubscriberHandler: cfg.Hooks.WrapSubscriberHandler,
	})
	if err != nil {
		return nil, err
	}
	var relayPublisher message.Publisher = broker.RawPublisher()
	if cfg.Hooks.WrapPublisher != nil {
		relayPublisher = cfg.Hooks.WrapPublisher(relayPublisher)
	}
	leaderStrategy := consumer.LeaderStrategyAdvisory
	if cfg.PgBouncer {
		leaderStrategy = consumer.LeaderStrategyLease
	}
	daemon, err := recmessaging.NewDaemon(pool, recBundle, crypto.transitEnv, broker.PoisonPublisher(), relayPublisher, recmessaging.DaemonConfig{
		WrapReactor:    cfg.Hooks.WrapReactor,
		LeaderStrategy: leaderStrategy,
	})
	if err != nil {
		_ = broker.Close()
		return nil, err
	}
	return &messagingRuntime{
		rawPublisher:   broker.RawPublisher(),
		relayPublisher: relayPublisher,
		router:         broker,
		daemon:         daemon,
	}, nil
}
