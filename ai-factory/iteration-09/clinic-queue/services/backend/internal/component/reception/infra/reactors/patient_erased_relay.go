package reactors

import (
	"context"
	"fmt"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	events "clinicqueue.dev/backend/internal/component/reception/public/events"
)

type PatientErasedRelay struct {
	pool      *pgxpool.Pool
	codec     *recpersistence.EventCodec
	publisher message.Publisher
}

func NewPatientErasedRelay(pool *pgxpool.Pool, codec *recpersistence.EventCodec, publisher message.Publisher) *PatientErasedRelay {
	return &PatientErasedRelay{pool: pool, codec: codec, publisher: publisher}
}

func (r *PatientErasedRelay) Name() string {
	return "reception.patient_erased_relay"
}

func (r *PatientErasedRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	decoded, err := r.codec.DecodeOne(ctx, r.pool, pe)
	if err != nil {
		return fmt.Errorf("decode PatientErased: %w", err)
	}
	ev, ok := decoded.(eventsv1.PatientErased)
	if !ok {
		return fmt.Errorf("unexpected decoded event type %T", decoded)
	}
	eventID := pe.EventID.String()
	payload, err := erasedPayload(ctx, ev.PatientID, ev.ErasedAt)
	if err != nil {
		return fmt.Errorf("marshal PatientErased contract: %w", err)
	}
	traceID := ""
	if pe.TraceID.Valid {
		traceID = pe.TraceID.String
	}
	return publishContract(ctx, r.publisher, events.PatientErasedTopic, events.PatientErasedType, eventID, traceID, payload)
}

var _ consumer.Reactor = (*PatientErasedRelay)(nil)
