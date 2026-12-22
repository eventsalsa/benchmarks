package persistence

import (
	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"clinic-queue/backend/internal/component/consultation/domain/events/v1"
)

// NewEventRepository wires the consultation event repository with its inline projection and the
// follow-up erasure routing projection.
func NewEventRepository(
	db eventsalsaenc.TxBeginner,
	eventStore store.EventStore,
	reader store.StreamReader,
	codec *EventCodec,
	projection *ConsultationProjection,
	followUpEraseProjection *FollowUpEraseProjection,
) (*eventsalsaenc.EventRepository[v1.Event], error) {
	return eventsalsaenc.NewEventRepository(eventsalsaenc.EventRepositoryConfig[v1.Event]{
		DB:          db,
		EventStore:  eventStore,
		Reader:      reader,
		Codec:       codec,
		StreamType:  "consultation",
		Projections: []eventsalsaenc.Projection{projection, followUpEraseProjection},
	})
}

// NewFollowUpEventRepository wires the secondary follow-up aggregate repository with its inline projection.
func NewFollowUpEventRepository(
	db eventsalsaenc.TxBeginner,
	eventStore store.EventStore,
	reader store.StreamReader,
	codec *EventCodec,
	projection *FollowUpProjection,
) (*eventsalsaenc.EventRepository[v1.Event], error) {
	return eventsalsaenc.NewEventRepository(eventsalsaenc.EventRepositoryConfig[v1.Event]{
		DB:          db,
		EventStore:  eventStore,
		Reader:      reader,
		Codec:       codec,
		StreamType:  "follow_up",
		Projections: []eventsalsaenc.Projection{projection},
	})
}
