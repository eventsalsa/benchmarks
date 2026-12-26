package reactors

import (
	"context"
	"encoding/json"
	"fmt"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v1"
	v2 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v2"
	"github.com/clinic-queue/backend/internal/component/reception/infra/persistence"
	pubEvents "github.com/clinic-queue/backend/internal/component/reception/public/events"
)

// OutboundRelay publishes reception integration contracts onto Watermill/NATS.
type OutboundRelay struct {
	pool       *pgxpool.Pool
	crypto     *persistence.CryptoDeps
	fc         *persistence.Codec[*persistence.SessionCache]
	transitEnv *envelope.Envelope
	publisher  message.Publisher
}

func NewOutboundRelay(
	pool *pgxpool.Pool,
	crypto *persistence.CryptoDeps,
	fc *persistence.Codec[*persistence.SessionCache],
	transitEnv *envelope.Envelope,
	publisher message.Publisher,
) *OutboundRelay {
	return &OutboundRelay{
		pool:       pool,
		crypto:     crypto,
		fc:         fc,
		transitEnv: transitEnv,
		publisher:  publisher,
	}
}

func (r *OutboundRelay) Name() string { return "reception.outbound_relay" }

func (r *OutboundRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	sc := r.crypto.NewSessionCache(r.pool)
	defer sc.Close()

	ev, err := r.fc.Decode(ctx, sc, pe)
	if err != nil {
		return failure.Retryable(fmt.Errorf("reception relay decode %s: %w", pe.EventType, err))
	}

	switch e := ev.(type) {
	case v2.PatientCalled:
		msgID := pe.EventID.String()
		aad, err := messaging.BuildAAD(msgID, pubEvents.TopicPatientCalledV1, pubEvents.BoundedContext)
		if err != nil {
			return failure.Permanent(err)
		}
		sensitiveJSON, err := json.Marshal(&pubEvents.PatientCalledSensitiveV1{
			TriageReason: e.TriageReason,
		})
		if err != nil {
			return failure.Permanent(err)
		}
		sealed, err := r.transitEnv.Seal(ctx, sensitiveJSON, aad)
		if err != nil {
			return failure.Retryable(fmt.Errorf("reception relay seal patient_called: %w", err))
		}
		contract := &pubEvents.PatientCalledV1{
			EventId:   msgID,
			EntryId:   e.EntryID.String(),
			PatientId: e.PatientID.String(),
			Room:      e.Room,
			SensitiveData: &pubEvents.SealedPayload{
				Algorithm:  pubEvents.AlgorithmAES256GCM,
				KekId:      sealed.KEKID,
				WrappedDek: sealed.WrappedDEK,
				Ciphertext: sealed.Ciphertext,
			},
			CalledAt: timestamppb.New(e.CalledAt),
		}
		return r.publish(msgID, pubEvents.TopicPatientCalledV1, pe, contract)

	case v1.PatientErased:
		msgID := pe.EventID.String()
		contract := &pubEvents.PatientErasedV1{
			EventId:   msgID,
			PatientId: e.PatientID.String(),
			Reason:    e.Reason,
			ErasedAt:  timestamppb.New(e.ErasedAt),
		}
		return r.publish(msgID, pubEvents.TopicPatientErasedV1, pe, contract)
	}
	return nil
}

func (r *OutboundRelay) publish(msgID, topic string, pe store.PersistedEvent, contract proto.Message) error {
	payload, err := proto.Marshal(contract)
	if err != nil {
		return failure.Permanent(err)
	}
	msg := message.NewMessage(msgID, payload)
	msg.Metadata.Set(messaging.MetaKind, string(messaging.KindEvent))
	msg.Metadata.Set(messaging.MetaScope, string(messaging.ScopeContract))
	msg.Metadata.Set(messaging.MetaType, topic)
	msg.Metadata.Set(messaging.MetaBC, pubEvents.BoundedContext)
	msg.Metadata.Set(messaging.MetaContentType, string(messaging.ContentTypeProtobuf))
	msg.Metadata.Set(messaging.MetaEncryption, string(messaging.EncryptionNone))
	msg.Metadata.Set(messaging.MetaEventID, msgID)
	if pe.TraceID.Valid {
		msg.Metadata.Set(messaging.MetaTraceID, pe.TraceID.String)
	}
	if pe.CausationID.Valid {
		msg.Metadata.Set(messaging.MetaCausationID, pe.CausationID.String)
	}
	if err := r.publisher.Publish(topic, msg); err != nil {
		return failure.Retryable(fmt.Errorf("reception relay publish %s: %w", topic, err))
	}
	return nil
}
