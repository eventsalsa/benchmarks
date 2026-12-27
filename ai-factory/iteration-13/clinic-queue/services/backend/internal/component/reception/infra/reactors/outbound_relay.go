package reactors

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/consumer"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v2"
	reccrypto "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/crypto"
	recmsg "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/messaging"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
)

// OutboundRelay publishes settled reception domain events onto versioned NATS JetStream integration topics.
type OutboundRelay struct {
	pool     *pgxpool.Pool
	codec    *persistence.EventCodec
	keyStore *encpostgres.Store
	pub      recmsg.OutboundPublisher
}

var _ consumer.Reactor = (*OutboundRelay)(nil)

// NewOutboundRelay constructs OutboundRelay.
func NewOutboundRelay(
	pool *pgxpool.Pool,
	codec *persistence.EventCodec,
	keyStore *encpostgres.Store,
	pub recmsg.OutboundPublisher,
) *OutboundRelay {
	return &OutboundRelay{pool: pool, codec: codec, keyStore: keyStore, pub: pub}
}

// Name returns the unique consumer handler name for OutboundRelay.
func (r *OutboundRelay) Name() string { return "reception_outbound_relay" }

// React decodes a settled event and publishes its corresponding cross-context integration contract.
func (r *OutboundRelay) React(ctx context.Context, pe store.PersistedEvent) error { //nolint:gocritic // hugeParam: matches consumer.Reactor
	ev, err := r.codec.DecodeSingle(ctx, r.pool, pe)
	if err != nil {
		return fmt.Errorf("decode event for relay: %w", err)
	}
	causCtx, err := cqrspostgres.ContextWithEventCausation(ctx, pe)
	if err != nil {
		causCtx = ctx
	}
	eventID := pe.EventID.String()

	switch e := ev.(type) {
	case eventsv1.PatientRegistered:
		// If patient was already erased before relay caught up, acknowledge and skip cleanly.
		destroyed, dErr := r.keyStore.IsDestroyed(ctx, r.pool, reccrypto.ScopePatientPII, e.PatientID)
		if dErr != nil {
			return dErr
		}
		if destroyed || e.FullName == "" || e.DateOfBirth == "" {
			return nil
		}
		return r.pub.PublishPatientRegistered(causCtx, eventID, e)
	case eventsv1.PatientErased:
		return r.pub.PublishPatientErased(causCtx, eventID, e)
	case eventsv1.QueueEntryCalled:
		return r.pub.PublishQueueEntryCalledV2(causCtx, eventID, eventsv2.QueueEntryCalled{
			QueueID:      e.QueueID,
			EntryID:      e.EntryID,
			PatientID:    e.PatientID,
			TicketNumber: e.TicketNumber,
			RoomCode:     e.RoomCode,
			Priority:     nil,
			CalledAt:     e.CalledAt,
		})
	case eventsv2.QueueEntryCalled:
		return r.pub.PublishQueueEntryCalledV2(causCtx, eventID, e)
	case eventsv1.QueueEntryCancelled:
		return r.pub.PublishQueueEntryClosed(causCtx, eventID, e.QueueID, e.EntryID, e.PatientID, e.TicketNumber, "cancelled", timestamppb.New(e.CancelledAt.UTC()))
	case eventsv1.QueueEntryMarkedNoShow:
		return r.pub.PublishQueueEntryClosed(causCtx, eventID, e.QueueID, e.EntryID, e.PatientID, e.TicketNumber, "no_show", timestamppb.New(e.MarkedAt.UTC()))
	default:
		return nil
	}
}
