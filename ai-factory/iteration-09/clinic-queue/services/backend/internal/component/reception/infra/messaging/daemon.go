package messaging

import (
	"time"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/encryption/envelope"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	"clinicqueue.dev/backend/internal/component/reception/infra/reactors"
)

type DaemonConfig struct {
	WrapReactor    func(name string, r consumer.Reactor) consumer.Reactor
	LeaderStrategy consumer.LeaderStrategy
}

func NewDaemon(
	pool *pgxpool.Pool,
	recBundle *recpersistence.Bundle,
	transit *envelope.Envelope,
	poisonPublisher message.Publisher,
	relayPublisher message.Publisher,
	cfg DaemonConfig,
) (*consumer.Daemon, error) {
	registry := consumer.NewRegistry()
	var registeredRelay consumer.Reactor = reactors.NewPatientRegisteredRelay(pool, recBundle.Codec, transit, relayPublisher)
	var erasedRelay consumer.Reactor = reactors.NewPatientErasedRelay(pool, recBundle.Codec, relayPublisher)
	if cfg.WrapReactor != nil {
		registeredRelay = cfg.WrapReactor(registeredRelay.Name(), registeredRelay)
		erasedRelay = cfg.WrapReactor(erasedRelay.Name(), erasedRelay)
	}
	poisonHandler := reactors.NewPoisonHandler(poisonPublisher)
	if err := registry.AddReactor(registeredRelay,
		consumer.OnEventTypes("PatientRegistered"),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(5),
		consumer.WithPoisonHandler(poisonHandler),
	); err != nil {
		return nil, err
	}
	if err := registry.AddReactor(erasedRelay,
		consumer.OnEventTypes("PatientErased"),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(5),
		consumer.WithPoisonHandler(poisonHandler),
	); err != nil {
		return nil, err
	}

	strategy := cfg.LeaderStrategy
	if strategy == "" {
		strategy = consumer.LeaderStrategyAdvisory
	}
	daemon := consumer.New(pool, recBundle.RawEventStore(), registry,
		consumer.WithInstancesTable("reception.consumer_instances"),
		consumer.WithAssignmentsTable("reception.consumer_assignments"),
		consumer.WithCheckpointsTable("reception.consumer_checkpoints"),
		consumer.WithLeaderLeasesTable("reception.consumer_leader_leases"),
		consumer.WithLeaderLockKey(900109),
		consumer.WithLeaderStrategy(strategy),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithPollInterval(25*time.Millisecond),
		consumer.WithMaxPollInterval(100*time.Millisecond),
		consumer.WithBatchPause(10*time.Millisecond),
		consumer.WithShutdownTimeout(3*time.Second),
	)
	return daemon, nil
}
