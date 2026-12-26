package reactors

import (
	"context"
	"fmt"
	"log/slog"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/store"
	"github.com/nats-io/nats.go"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	domv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	pubv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
)

// Publisher publishes serialized integration contract messages to a broker subject.
type Publisher interface {
	Publish(ctx context.Context, subject string, msg *nats.Msg) error
}

// JetStreamPublisher adapts nats.JetStreamContext to Publisher.
type JetStreamPublisher struct {
	js nats.JetStreamContext
}

// NewJetStreamPublisher wraps a nats.JetStreamContext.
func NewJetStreamPublisher(js nats.JetStreamContext) *JetStreamPublisher {
	return &JetStreamPublisher{js: js}
}

// Publish publishes msg synchronously to JetStream.
func (p *JetStreamPublisher) Publish(ctx context.Context, _ string, msg *nats.Msg) error {
	_, err := p.js.PublishMsg(msg, nats.Context(ctx))
	return err
}

// IntegrationRelayReactor publishes zero-PII cross-context integration contracts onto NATS JetStream.
type IntegrationRelayReactor struct {
	redacted *persistence.Codec[struct{}]
	pub      Publisher
	logger   *slog.Logger
}

// NewIntegrationRelayReactor constructs an IntegrationRelayReactor.
func NewIntegrationRelayReactor(
	redacted *persistence.Codec[struct{}],
	pub Publisher,
	logger *slog.Logger,
) *IntegrationRelayReactor {
	if logger == nil {
		logger = slog.Default()
	}
	return &IntegrationRelayReactor{
		redacted: redacted,
		pub:      pub,
		logger:   logger,
	}
}

// Name returns the unique consumer reactor name.
func (r *IntegrationRelayReactor) Name() string {
	return "reception.integration_relay"
}

// React translates settled PatientCalled and PatientPersonalDataErased events into
// published Protobuf integration contracts (zero PII).
func (r *IntegrationRelayReactor) React(ctx context.Context, pe store.PersistedEvent) error {
	switch pe.EventType {
	case "PatientCalled":
		if pe.StreamType != domain.ClinicQueueStreamType {
			return nil
		}
		decoded, err := r.redacted.Decode(ctx, struct{}{}, pe)
		if err != nil {
			return fmt.Errorf("decode PatientCalled: %w", err)
		}
		ev, ok := decoded.(domv1.PatientCalled)
		if !ok {
			return nil
		}
		contract := &pubv1.PatientCalled{
			QueueDate: ev.QueueDate,
			TicketId:  ev.TicketID.String(),
			PatientId: ev.PatientID.String(),
			CalledAt:  timestamppb.New(ev.CalledAt.UTC()),
		}
		return r.publishProto(ctx, pubv1.TopicPatientCalled, "reception.events.v1.PatientCalled", pe, contract)

	case "PatientPersonalDataErased":
		if pe.StreamType != domain.PatientStreamType {
			return nil
		}
		decoded, err := r.redacted.Decode(ctx, struct{}{}, pe)
		if err != nil {
			return fmt.Errorf("decode PatientPersonalDataErased: %w", err)
		}
		ev, ok := decoded.(domv1.PatientPersonalDataErased)
		if !ok {
			return nil
		}
		contract := &pubv1.PatientErased{
			PatientId: ev.PatientID.String(),
			ErasedAt:  timestamppb.New(ev.ErasedAt.UTC()),
		}
		return r.publishProto(ctx, pubv1.TopicPatientErased, "reception.events.v1.PatientErased", pe, contract)

	default:
		return nil
	}
}

func (r *IntegrationRelayReactor) publishProto(
	ctx context.Context,
	topic string,
	contractType string,
	pe store.PersistedEvent,
	payload proto.Message,
) error {
	data, err := proto.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", contractType, err)
	}
	msg := nats.NewMsg(topic)
	msg.Data = data
	msg.Header.Set(messaging.MetaKind, string(messaging.KindEvent))
	msg.Header.Set(messaging.MetaScope, string(messaging.ScopeContract))
	msg.Header.Set(messaging.MetaType, contractType)
	msg.Header.Set(messaging.MetaBC, "reception")
	msg.Header.Set(messaging.MetaContentType, "application/protobuf")
	msg.Header.Set(messaging.MetaEncryption, string(messaging.EncryptionNone))
	msg.Header.Set(messaging.MetaEventID, pe.EventID.String())
	if pe.TraceID.Valid && pe.TraceID.String != "" {
		msg.Header.Set(messaging.MetaTraceID, pe.TraceID.String)
	}
	if pe.CausationID.Valid && pe.CausationID.String != "" {
		msg.Header.Set(messaging.MetaCausationID, pe.CausationID.String)
	}
	if err := r.pub.Publish(ctx, topic, msg); err != nil {
		return fmt.Errorf("publish %s: %w", topic, err)
	}
	r.logger.Info("published integration contract",
		"topic", topic,
		"event_id", pe.EventID,
	)
	return nil
}
