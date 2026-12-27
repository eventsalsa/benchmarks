package reactors

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v2"
	conmsg "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/messaging"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
)

// OutboundRelay publishes settled ConsultationCompleted events onto NATS JetStream.
type OutboundRelay struct {
	pool  *pgxpool.Pool
	codec *persistence.EventCodec
	pub   conmsg.OutboundPublisher
}

var _ consumer.Reactor = (*OutboundRelay)(nil)

// NewOutboundRelay constructs consultations OutboundRelay.
func NewOutboundRelay(pool *pgxpool.Pool, codec *persistence.EventCodec, pub conmsg.OutboundPublisher) *OutboundRelay {
	return &OutboundRelay{pool: pool, codec: codec, pub: pub}
}

// Name returns the unique consumer handler name for OutboundRelay.
func (r *OutboundRelay) Name() string { return "consultations_outbound_relay" }

// React decodes a settled ConsultationCompleted event and publishes the integration contract.
func (r *OutboundRelay) React(ctx context.Context, pe store.PersistedEvent) error { //nolint:gocritic // hugeParam: matches consumer.Reactor
	ev, err := r.codec.DecodeSingle(ctx, r.pool, pe)
	if err != nil {
		return fmt.Errorf("decode consultation event for relay: %w", err)
	}
	causCtx, err := cqrspostgres.ContextWithEventCausation(ctx, pe)
	if err != nil {
		causCtx = ctx
	}
	switch completed := ev.(type) {
	case eventsv2.ConsultationCompleted:
		return r.pub.PublishConsultationCompletedV2(causCtx, pe.EventID.String(), completed)
	case eventsv1.ConsultationCompleted:
		return r.pub.PublishConsultationCompletedV2(causCtx, pe.EventID.String(), eventsv2.ConsultationCompleted{
			ConsultationID: completed.ConsultationID,
			QueueID:        completed.QueueID,
			EntryID:        completed.EntryID,
			PatientID:      completed.PatientID,
			OutcomeCode:    completed.OutcomeCode,
			CompletedAt:    completed.CompletedAt,
		})
	default:
		return nil
	}
}
