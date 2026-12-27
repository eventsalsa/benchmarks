package reactors

import (
	"context"
	"errors"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	pbeventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// TransferSettledRelay relays TransferSettled events onto transfers.integration.transfer_settled.v1.
type TransferSettledRelay struct {
	codec *persistence.TransferEventCodec
	pub   message.Publisher
}

var _ consumer.Reactor = (*TransferSettledRelay)(nil)

// NewTransferSettledRelay constructs a TransferSettledRelay.
func NewTransferSettledRelay(codec *persistence.TransferEventCodec, pub message.Publisher) (*TransferSettledRelay, error) {
	if codec == nil || pub == nil {
		return nil, errors.New("transfers reactors: codec and publisher are required")
	}
	return &TransferSettledRelay{codec: codec, pub: pub}, nil
}

// Name returns the unique consumer handler name.
func (r *TransferSettledRelay) Name() string {
	return "transfers_settled_outbound_relay"
}

// React maps TransferSettled to its non-sensitive Protobuf integration contract and publishes.
//
//nolint:gocritic // hugeParam: matches consumer.Reactor interface.
func (r *TransferSettledRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	if pe.EventType != "TransferSettled" {
		return nil
	}
	ev, err := r.codec.DecodeRedacted(ctx, pe)
	if err != nil {
		return fmt.Errorf("decode TransferSettled: %w", err)
	}
	s, ok := ev.(eventsv1.TransferSettled)
	if !ok {
		return fmt.Errorf("unexpected event type %T", ev)
	}

	contract := &pbeventsv1.TransferSettled{
		TransferId:           s.TransferID,
		SourceAccountId:      s.SourceAccountID,
		DestinationAccountId: s.DestinationAccountID,
		AmountMinor:          s.AmountMinor,
		Currency:             s.Currency,
		ProviderRef:          s.ProviderRef,
		SettledAt:            timestamps.FromTime(s.SettledAt),
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return fmt.Errorf("marshal TransferSettled contract: %w", err)
	}

	msg := message.NewMessage(pe.EventID.String(), payload)
	msg.SetContext(context.WithoutCancel(ctx))
	env := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        public.TopicTransferSettled,
		BC:          persistence.BoundedContextName,
		ContentType: messaging.ContentTypeProtobuf,
		Encryption:  messaging.EncryptionNone,
		EventID:     pe.EventID.String(),
		TraceID:     pe.TraceID.String,
		CausationID: pe.CausationID.String,
	}
	if err := env.ApplyToMap(msg.Metadata); err != nil {
		return fmt.Errorf("apply messaging envelope: %w", err)
	}
	return r.pub.Publish(public.TopicTransferSettled, msg)
}
