package persistence

import (
	"fmt"

	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5/pgxpool"

	"example.com/treasury-ledger/internal/component/compliance/domain"
)

const (
	// StreamTypeComplianceReview is the event-store stream type for ComplianceReview aggregates.
	StreamTypeComplianceReview = "ComplianceReview"
	// SnapshotSchemaVersionComplianceReview is the current compliance snapshot schema version.
	SnapshotSchemaVersionComplianceReview = 1
)

// Stores groups compliance event-sourcing persistence components.
type Stores struct {
	EventStore    store.EventStore
	SnapshotStore *snapshotpostgres.Store
	Adapter       persistence.Adapter[domain.ComplianceReview, any]
	Codec         *EventCodec
}

// NewStores constructs the compliance event repository and snapshot adapter.
func NewStores(
	pool *pgxpool.Pool,
	eventStore store.EventStore,
	codec *EventCodec,
	projections ...cqrspostgres.Projection,
) (*Stores, error) {
	if codec == nil {
		return nil, fmt.Errorf("compliance event codec is required")
	}
	snapshotStore := snapshotpostgres.NewStore(&snapshotpostgres.StoreConfig{
		SnapshotsTable: "compliance.snapshots",
	})
	repoConfig := cqrspostgres.EventRepositoryConfig[any]{
		DB:          pool,
		EventStore:  eventStore,
		Codec:       codec,
		StreamType:  StreamTypeComplianceReview,
		Projections: projections,
	}
	adapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[domain.ComplianceReview, any]{
		Decider: persistence.Decider[domain.ComplianceReview, any]{
			Initial: domain.InitialComplianceReview,
			Evolve:  domain.EvolveComplianceReview,
		},
		EventRepository: repoConfig,
		Snapshot: cqrspostgres.SnapshotConfig[domain.ComplianceReview]{
			Store:  snapshotStore,
			Codec:  snapshot.JSON[domain.ComplianceReview](),
			Policy: snapshot.EveryNEvents(2),
			Version: func(state domain.ComplianceReview) int64 {
				return state.Version
			},
			SchemaVersion:           SnapshotSchemaVersionComplianceReview,
			FailOnCorruptSnapshot:   false,
			FailOnSnapshotSaveError: false,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create compliance snapshot adapter: %w", err)
	}
	return &Stores{
		EventStore:    eventStore,
		SnapshotStore: snapshotStore,
		Adapter:       adapter,
		Codec:         codec,
	}, nil
}
