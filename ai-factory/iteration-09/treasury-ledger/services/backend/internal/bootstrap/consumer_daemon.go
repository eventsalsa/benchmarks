package bootstrap

import (
	"time"

	"eventsalsa.dev/consumer"
	storepostgres "eventsalsa.dev/store/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newConsumerDaemon(pool *pgxpool.Pool, rawStore *storepostgres.Store, registry *consumer.Registry, prefix string) *consumer.Daemon {
	return consumer.New(pool, rawStore, registry,
		consumer.WithInstancesTable(prefix+"_instances"),
		consumer.WithAssignmentsTable(prefix+"_assignments"),
		consumer.WithCheckpointsTable(prefix+"_checkpoints"),
		consumer.WithLeaderLeasesTable(prefix+"_leader_leases"),
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithPollInterval(50*time.Millisecond),
		consumer.WithDispatcherInterval(50*time.Millisecond),
		consumer.WithBatchSize(10),
		consumer.WithBatchPause(10*time.Millisecond),
	)
}
