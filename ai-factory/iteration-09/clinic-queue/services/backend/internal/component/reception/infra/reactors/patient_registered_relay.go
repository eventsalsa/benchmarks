package reactors

import (
	"context"
	"fmt"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	events "clinicqueue.dev/backend/internal/component/reception/public/events"
)

type PatientRegisteredRelay struct {
	pool      *pgxpool.Pool
	codec     *recpersistence.EventCodec
	transit   *envelope.Envelope
	publisher message.Publisher
}

func NewPatientRegisteredRelay(pool *pgxpool.Pool, codec *recpersistence.EventCodec, transit *envelope.Envelope, publisher message.Publisher) *PatientRegisteredRelay {
	return &PatientRegisteredRelay{pool: pool, codec: codec, transit: transit, publisher: publisher}
}

func (r *PatientRegisteredRelay) Name() string {
	return "reception.patient_registered_relay"
}

func (r *PatientRegisteredRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	decoded, err := r.codec.DecodeOne(ctx, r.pool, pe)
	if err != nil {
		return fmt.Errorf("decode PatientRegistered: %w", err)
	}
	ev, ok := decoded.(eventsv1.PatientRegistered)
	if !ok {
		return fmt.Errorf("unexpected decoded event type %T", decoded)
	}
	eventID := pe.EventID.String()
	payload, err := sealedRegisteredPayload(ctx, r.transit, eventID, ev.PatientID, ev.FullName, ev.DateOfBirth, ev.Email, ev.Phone, ev.RegisteredAt)
	if err != nil {
		return fmt.Errorf("seal patient profile: %w", err)
	}
	traceID := ""
	if pe.TraceID.Valid {
		traceID = pe.TraceID.String
	}
	return publishContract(ctx, r.publisher, events.PatientRegisteredTopic, events.PatientRegisteredType, eventID, traceID, payload)
}

var _ consumer.Reactor = (*PatientRegisteredRelay)(nil)
