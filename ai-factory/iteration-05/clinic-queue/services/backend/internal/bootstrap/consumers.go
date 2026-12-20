package bootstrap

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"
)

const (
	triageStreamType    = "triage_ticket"
	patientTriagedEvent = "PatientTriaged"
	relayMaxRetries     = 3
)

type PoisonRecord struct {
	HandlerName string
	EventIDs    []string
	Err         error
}

type PoisonRecorder struct {
	mu      sync.Mutex
	records []PoisonRecord
}

func (r *PoisonRecorder) Record(_ context.Context, handlerName string, events []store.PersistedEvent, cause error) error {
	ids := make([]string, len(events))
	for i := range events {
		ids[i] = events[i].EventID.String()
	}
	r.mu.Lock()
	r.records = append(r.records, PoisonRecord{
		HandlerName: handlerName,
		EventIDs:    ids,
		Err:         cause,
	})
	r.mu.Unlock()
	return nil
}

func (r *PoisonRecorder) Records() []PoisonRecord {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]PoisonRecord, len(r.records))
	copy(out, r.records)
	return out
}

func newDaemon(
	pool *pgxpool.Pool,
	rawStore *storepostgres.Store,
	reactor consumer.Reactor,
	poison *PoisonRecorder,
) (*consumer.Daemon, error) {
	registry := consumer.NewRegistry()
	if err := registry.AddReactor(
		reactor,
		consumer.OnStreamTypes(triageStreamType),
		consumer.OnEventTypes(patientTriagedEvent),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(relayMaxRetries),
		consumer.WithPoisonHandler(poison.Record),
	); err != nil {
		return nil, err
	}

	return consumer.New(
		pool,
		rawStore,
		registry,
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
	), nil
}
